package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	connectTimeout = 5 * time.Second
	headerTimeout  = 10 * time.Second
	ioTimeout      = 30 * time.Second
)

type proxy struct {
	pools   map[string]*roundRobin
	limiter *fixedWindow
}

type streamReader struct {
	conn      net.Conn
	streaming bool
}

func (reader *streamReader) Read(data []byte) (int, error) {
	if reader.streaming {
		if err := reader.conn.SetReadDeadline(time.Now().Add(ioTimeout)); err != nil {
			return 0, err
		}
	}
	return reader.conn.Read(data)
}

type streamWriter struct{ net.Conn }

func (writer streamWriter) Write(data []byte) (int, error) {
	if err := writer.SetWriteDeadline(time.Now().Add(ioTimeout)); err != nil {
		return 0, err
	}
	return writer.Conn.Write(data)
}

func (p *proxy) handleHTTP(ctx context.Context, client net.Conn, listener httpListener, log *slog.Logger, ip, id string) {
	log.Info("received")
	status, version, method := 0, "HTTP/1.1", ""
	defer func() { log.Info("finished", "status", status) }()
	reject := func(code int, reason string, extra ...header) {
		status = code
		if err := sendError(streamWriter{client}, version, id, code, reason, method == "HEAD", extra); err != nil {
			log.Debug("error_response_failed", "error", err)
		}
	}

	client.SetReadDeadline(time.Now().Add(headerTimeout))
	input := bufio.NewReaderSize(client, maxLineBytes)
	req, err := readRequest(input)
	if errors.Is(err, io.EOF) {
		return
	}
	if err != nil {
		log.Warn("invalid_request", "error", err)
		reject(400, "Bad Request")
		return
	}
	version, method = req.version, req.method
	log = log.With("host", req.host, "path", req.path, "method", req.method)
	if req.method == "CONNECT" || len(req.fields.values("Upgrade")) > 0 {
		reject(501, "Not Implemented")
		return
	}
	if retry := p.limiter.allow(ip); retry > 0 {
		reject(429, "Too Many Requests", header{"Retry-After", strconv.Itoa(retry)})
		return
	}
	route := listener.selectRoute(req.host, req.path, req.method)
	if route == nil {
		reject(404, "Not Found")
		return
	}

	expectations := req.fields.values("Expect")
	if len(expectations) > 0 {
		if len(expectations) != 1 || !strings.EqualFold(expectations[0], "100-continue") || req.version != "HTTP/1.1" {
			reject(417, "Expectation Failed")
			return
		}
		req.expectContinue = true
	}

	body, err := readRequestBody(client, input, req)
	if errors.Is(err, errBodyTooLarge) {
		reject(413, "Content Too Large")
		return
	}
	if err != nil {
		log.Warn("request_body_failed", "error", err)
		reject(400, "Bad Request")
		return
	}

	endpoint := p.pools[route.Upstream].selectEndpoint()
	log = log.With("upstream", route.Upstream, "destination", endpoint)
	log.Info("forwarding")
	upstream, err := (&net.Dialer{Timeout: connectTimeout}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		log.Warn("upstream_connect_failed", "error", err)
		reject(502, "Bad Gateway")
		return
	}
	defer upstream.Close()
	stop := context.AfterFunc(ctx, func() { upstream.Close() })
	defer stop()

	if err := sendRequest(streamWriter{upstream}, req, endpoint, ip, id, body); err != nil {
		log.Warn("upstream_write_failed", "error", err)
		reject(502, "Bad Gateway")
		return
	}

	upstream.SetReadDeadline(time.Now().Add(headerTimeout))
	source := &streamReader{conn: upstream}
	reader := bufio.NewReaderSize(source, maxLineBytes)
	res, err := readFinalResponse(reader)
	if err != nil {
		log.Warn("upstream_response_failed", "error", err)
		reject(502, "Bad Gateway")
		return
	}

	source.streaming = true
	status = res.status
	if err := relayResponse(streamWriter{client}, reader, req, res, id); err != nil {
		// Once response headers are sent, repeating the status line would corrupt the stream.
		log.Warn("response_relay_failed", "error", err)
	}
}

func readRequestBody(client net.Conn, input *bufio.Reader, req *request) ([]byte, error) {
	if req.body.length > maxRequestBody {
		return nil, errBodyTooLarge
	}
	if !req.body.chunked && req.body.length <= 0 {
		return nil, nil
	}
	if req.expectContinue {
		if err := writeHead(streamWriter{client}, "HTTP/1.1 100 Continue", nil); err != nil {
			return nil, err
		}
	}
	client.SetReadDeadline(time.Now().Add(ioTimeout))
	if req.body.chunked {
		var buffer bytes.Buffer
		if err := copyChunks(&buffer, input, maxRequestBody); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	}
	body := make([]byte, req.body.length)
	_, err := io.ReadFull(input, body)
	return body, err
}

func sendRequest(writer io.Writer, req *request, endpoint, ip, id string, body []byte) error {
	fields := req.fields.endToEnd("host", "forwarded", "x-forwarded-for", "x-request-id", "expect")
	fields = append(fields, header{"Host", endpoint}, header{"X-Forwarded-For", ip},
		header{"X-Request-ID", id}, header{"Connection", "close"})
	if req.body.chunked || req.body.length >= 0 {
		fields = append(fields, header{"Content-Length", strconv.Itoa(len(body))})
	}
	if err := writeHead(writer, req.method+" "+req.target+" HTTP/1.1", fields); err != nil {
		return err
	}
	if len(body) > 0 {
		_, err := writer.Write(body)
		return err
	}
	return nil
}

func readFinalResponse(reader *bufio.Reader) (*response, error) {
	for range 16 {
		res, err := readResponse(reader)
		if err != nil {
			return nil, err
		}
		if res.status == 101 {
			return nil, fmt.Errorf("upstream protocol switching is unsupported")
		}
		if res.status >= 200 {
			return res, nil
		}
	}
	return nil, fmt.Errorf("too many interim upstream responses")
}

func relayResponse(writer io.Writer, reader *bufio.Reader, req *request, res *response, id string) error {
	bodyless := req.method == "HEAD" || res.status == 204 || res.status == 205 || res.status == 304
	fields := res.fields.endToEnd("x-request-id")
	fields = append(fields, header{"Connection", "close"}, header{"X-Request-ID", id})
	switch {
	case res.status == 205:
		fields = append(fields, header{"Content-Length", "0"})
	case res.status != 204 && res.body.length >= 0:
		fields = append(fields, header{"Content-Length", strconv.FormatInt(res.body.length, 10)})
	case !bodyless && res.body.chunked && req.version == "HTTP/1.1":
		fields = append(fields, header{"Transfer-Encoding", "chunked"})
	}
	if err := writeHead(writer, fmt.Sprintf("%s %d %s", req.version, res.status, res.reason), fields); err != nil || bodyless {
		return err
	}
	switch {
	case res.body.chunked && req.version == "HTTP/1.1":
		if err := copyChunks(chunkWriter{writer}, reader, unknownLength); err != nil {
			return err
		}
		_, err := io.WriteString(writer, "0\r\n\r\n")
		return err
	case res.body.chunked:
		return copyChunks(writer, reader, unknownLength)
	case res.body.length >= 0:
		_, err := io.CopyN(writer, reader, res.body.length)
		return err
	default:
		_, err := io.Copy(writer, reader)
		return err
	}
}

func sendError(writer io.Writer, version, id string, code int, reason string, headOnly bool, extra headers) error {
	body := strconv.Itoa(code) + " " + reason + "\n"
	fields := append(headers{
		{"Connection", "close"}, {"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Length", strconv.Itoa(len(body))}, {"X-Request-ID", id},
	}, extra...)
	if err := writeHead(writer, fmt.Sprintf("%s %d %s", version, code, reason), fields); err != nil {
		return err
	}
	if headOnly {
		return nil
	}
	_, err := io.WriteString(writer, body)
	return err
}
