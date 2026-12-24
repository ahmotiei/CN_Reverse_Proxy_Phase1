package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

const (
	maxHeadBytes   = 64 << 10
	maxLineBytes   = 16 << 10
	maxRequestBody = 8 << 20
	unknownLength  = -1
)

var errBodyTooLarge = errors.New("request body too large")

type header struct {
	name  string
	value string
}

type headers []header

func (fields headers) values(name string) []string {
	var values []string
	for _, field := range fields {
		if strings.EqualFold(name, field.name) {
			values = append(values, field.value)
		}
	}
	return values
}

func (fields headers) endToEnd(extra ...string) headers {
	omit := map[string]bool{
		"connection": true, "proxy-connection": true, "keep-alive": true,
		"te": true, "trailer": true, "transfer-encoding": true, "upgrade": true,
		"proxy-authenticate": true, "proxy-authorization": true,
		"content-length": true,
	}
	for _, value := range fields.values("Connection") {
		for option := range strings.SplitSeq(value, ",") {
			omit[strings.ToLower(strings.TrimSpace(option))] = true
		}
	}
	for _, name := range extra {
		omit[name] = true
	}
	var result headers
	for _, field := range fields {
		if !omit[strings.ToLower(field.name)] {
			result = append(result, field)
		}
	}
	return result
}

func token(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' ||
			c >= 'a' && c <= 'z' || strings.ContainsRune("!#$%&'*+-.^`_|~", c)) {
			return false
		}
	}
	return true
}

func fieldValue(s string) bool {
	for i := 0; i < len(s); i++ {
		if (s[i] < ' ' && s[i] != '\t') || s[i] == 127 {
			return false
		}
	}
	return true
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadSlice('\n')
	if err == io.EOF && len(line) > 0 {
		return "", io.ErrUnexpectedEOF
	}
	if err != nil {
		return "", err
	}
	if len(line) > maxLineBytes || len(line) < 2 || line[len(line)-2] != '\r' {
		return "", fmt.Errorf("invalid HTTP line")
	}
	return string(line[:len(line)-2]), nil
}

func readHeaders(reader *bufio.Reader, remaining int) (headers, error) {
	var fields headers
	for {
		line, err := readLine(reader)
		if err != nil {
			return nil, err
		}
		remaining -= len(line) + 2
		if remaining < 0 {
			return nil, fmt.Errorf("HTTP header section exceeds limit")
		}
		if line == "" {
			return fields, nil
		}
		name, value, found := strings.Cut(line, ":")
		if !found || !token(name) || !fieldValue(value) {
			return nil, fmt.Errorf("invalid HTTP header")
		}
		fields = append(fields, header{name, strings.Trim(value, " \t")})
	}
}

type framing struct {
	length  int64 // -1 when Content-Length is absent
	chunked bool
}

func bodyFraming(fields headers) (framing, error) {
	lengths := fields.values("Content-Length")
	encodings := fields.values("Transfer-Encoding")
	body := framing{length: unknownLength}
	if len(encodings) != 0 {
		if len(lengths) != 0 || len(encodings) != 1 || !strings.EqualFold(encodings[0], "chunked") {
			return body, fmt.Errorf("unsupported or ambiguous Transfer-Encoding")
		}
		body.chunked = true
	}
	if len(lengths) > 1 {
		return body, fmt.Errorf("multiple Content-Length fields")
	}
	if len(lengths) == 1 {
		for _, digit := range lengths[0] {
			if digit < '0' || digit > '9' {
				return body, fmt.Errorf("invalid Content-Length")
			}
		}
		length, err := strconv.ParseInt(lengths[0], 10, 64)
		if err != nil {
			return body, fmt.Errorf("invalid Content-Length")
		}
		body.length = length
	}
	return body, nil
}

type request struct {
	method, target, version string
	host, path              string
	fields                  headers
	body                    framing
	expectContinue          bool
}

func readRequest(reader *bufio.Reader) (*request, error) {
	start, err := readLine(reader)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(start, " ")
	if len(parts) != 3 || !token(parts[0]) || !strings.HasPrefix(parts[1], "/") ||
		strings.Contains(parts[1], "#") || (parts[2] != "HTTP/1.0" && parts[2] != "HTTP/1.1") {
		return nil, fmt.Errorf("expected a valid HTTP/1.x origin-form request line")
	}
	if _, err := url.ParseRequestURI(parts[1]); err != nil {
		return nil, fmt.Errorf("invalid request target")
	}

	fields, err := readHeaders(reader, maxHeadBytes-len(start)-2)
	if err == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, err
	}
	hosts := fields.values("Host")
	if len(hosts) != 1 {
		return nil, fmt.Errorf("expected one Host header")
	}
	host, err := normalizeHost(hosts[0])
	if err != nil {
		return nil, err
	}
	body, err := bodyFraming(fields)
	if err != nil || (body.chunked && parts[2] == "HTTP/1.0") {
		return nil, fmt.Errorf("invalid request body framing")
	}
	path, _, _ := strings.Cut(parts[1], "?")
	return &request{
		method: parts[0], target: parts[1], version: parts[2],
		host: host, path: path, fields: fields, body: body,
	}, nil
}

type response struct {
	status int
	reason string
	fields headers
	body   framing
}

func readResponse(reader *bufio.Reader) (*response, error) {
	start, err := readLine(reader)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(start, " ", 3)
	if len(parts) < 2 || (parts[0] != "HTTP/1.0" && parts[0] != "HTTP/1.1") || len(parts[1]) != 3 {
		return nil, fmt.Errorf("invalid upstream status line")
	}
	status, err := strconv.Atoi(parts[1])
	if err != nil || status < 100 || status > 599 {
		return nil, fmt.Errorf("invalid upstream status code")
	}
	var reason string
	if len(parts) == 3 {
		reason = parts[2]
		if !fieldValue(reason) {
			return nil, fmt.Errorf("invalid upstream reason phrase")
		}
	}
	fields, err := readHeaders(reader, maxHeadBytes-len(start)-2)
	if err != nil {
		return nil, err
	}
	body, err := bodyFraming(fields)
	if err != nil || (body.chunked && parts[0] == "HTTP/1.0") {
		return nil, fmt.Errorf("invalid upstream body framing")
	}
	return &response{status, reason, fields, body}, nil
}

func writeHead(writer io.Writer, start string, fields headers) error {
	var text strings.Builder
	text.WriteString(start)
	text.WriteString("\r\n")
	for _, field := range fields {
		text.WriteString(field.name)
		text.WriteString(": ")
		text.WriteString(field.value)
		text.WriteString("\r\n")
	}
	text.WriteString("\r\n")
	_, err := io.WriteString(writer, text.String())
	return err
}

func copyChunks(writer io.Writer, reader *bufio.Reader, limit int64) error {
	for {
		line, err := readLine(reader)
		if err != nil {
			return err
		}
		size, _, _ := strings.Cut(line, ";")
		length, err := strconv.ParseUint(strings.TrimRight(size, " \t"), 16, 63)
		if err != nil {
			return fmt.Errorf("invalid chunk size")
		}
		if length == 0 {
			_, err := readHeaders(reader, maxHeadBytes)
			return err
		}
		if limit >= 0 {
			if int64(length) > limit {
				return errBodyTooLarge
			}
			limit -= int64(length)
		}
		if _, err := io.CopyN(writer, reader, int64(length)); err != nil {
			return err
		}
		var crlf [2]byte
		if _, err := io.ReadFull(reader, crlf[:]); err != nil {
			return err
		}
		if crlf != [2]byte{'\r', '\n'} {
			return fmt.Errorf("missing chunk terminator")
		}
	}
}

// chunkWriter reframes payload bytes for the downstream connection.
type chunkWriter struct{ io.Writer }

func (writer chunkWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if _, err := fmt.Fprintf(writer.Writer, "%x\r\n", len(data)); err != nil {
		return 0, err
	}
	n, err := writer.Writer.Write(data)
	if err != nil {
		return n, err
	}
	_, err = io.WriteString(writer.Writer, "\r\n")
	return n, err
}
