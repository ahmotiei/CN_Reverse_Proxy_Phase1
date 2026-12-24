package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const maxConnectionsPerListener = 128

type handler func(context.Context, net.Conn, *slog.Logger, string, string)

type service struct {
	net.Listener
	handle handler
	kind   string
}

func main() {
	configPath := flag.String("config", "config/proxy.json", "path to proxy configuration")
	logPath := flag.String("log", "logs/proxy.jsonl", "path to JSON Lines log file")
	flag.Parse()

	if err := run(*configPath, *logPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(configPath, logPath string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	defer file.Close()

	log := slog.New(slog.NewJSONHandler(io.MultiWriter(file, os.Stderr), nil))
	p := proxy{
		pools: make(map[string]*roundRobin),
		limiter: &fixedWindow{
			start: time.Now(), window: time.Duration(cfg.RateLimit.WindowSeconds) * time.Second,
			limit: cfg.RateLimit.Requests, counts: make(map[string]int),
		},
	}
	for name, endpoints := range cfg.Upstreams {
		p.pools[name] = &roundRobin{endpoints: endpoints}
	}

	var services []service
	defer func() {
		for _, service := range services {
			service.Close()
		}
	}()
	for _, http := range cfg.HTTP {
		listener, err := net.Listen("tcp", http.Listen)
		if err != nil {
			return fmt.Errorf("HTTP listener %s: %w", http.Listen, err)
		}
		services = append(services, service{listener, func(ctx context.Context, client net.Conn, log *slog.Logger, ip, id string) {
			p.handleHTTP(ctx, client, http, log, ip, id)
		}, "http"})
	}
	for _, tcp := range cfg.TCP {
		listener, err := net.Listen("tcp", tcp.Listen)
		if err != nil {
			return fmt.Errorf("TCP listener %s: %w", tcp.Listen, err)
		}
		services = append(services, service{listener, func(ctx context.Context, client net.Conn, log *slog.Logger, _, _ string) {
			p.handleTCP(ctx, client, tcp.Upstream, log)
		}, "tcp"})
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var running sync.WaitGroup
	failures := make(chan error, len(services))
	for _, service := range services {
		running.Go(func() { service.serve(ctx, log, failures) })
	}
	select {
	case <-ctx.Done():
	case err = <-failures:
	}
	cancel()
	running.Wait()
	return err
}

func (service service) serve(ctx context.Context, log *slog.Logger, failures chan<- error) {
	stop := context.AfterFunc(ctx, func() { service.Close() })
	defer stop()

	log = log.With("protocol", service.kind, "listener", service.Addr().String())
	log.Info("listening")
	slots := make(chan struct{}, maxConnectionsPerListener)
	var active sync.WaitGroup
	defer active.Wait()
	for {
		conn, err := service.Accept()
		if err != nil {
			if ctx.Err() == nil {
				failures <- fmt.Errorf("accept on %s: %w", service.Addr(), err)
			}
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			log.Warn("connection_limit", "client", conn.RemoteAddr().String())
			conn.Close()
			continue
		}
		active.Go(func() {
			defer func() { <-slots }()
			defer conn.Close()
			stop := context.AfterFunc(ctx, func() { conn.Close() })
			defer stop()
			ip, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
			id := rand.Text()
			service.handle(ctx, conn, log.With("request_id", id, "client_ip", ip), ip, id)
		})
	}
}

func (p *proxy) handleTCP(ctx context.Context, client net.Conn, name string, log *slog.Logger) {
	log.Info("received")
	endpoint := p.pools[name].selectEndpoint()
	log = log.With("upstream", name, "destination", endpoint)
	log.Info("forwarding")

	upstream, err := (&net.Dialer{Timeout: connectTimeout}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		log.Warn("upstream_connect_failed", "error", err)
		return
	}
	defer upstream.Close()
	stop := context.AfterFunc(ctx, func() { upstream.Close() })
	defer stop()

	type result struct {
		direction string
		bytes     int64
		err       error
	}
	results := make(chan result, 2)
	relay := func(to, from net.Conn, direction string) {
		n, err := io.Copy(to, from)
		if err == nil {
			err = to.(*net.TCPConn).CloseWrite()
		}
		results <- result{direction, n, err}
	}
	go relay(upstream, client, "client_to_upstream")
	go relay(client, upstream, "upstream_to_client")
	for range 2 {
		result := <-results
		if result.err != nil {
			if !errors.Is(result.err, net.ErrClosed) {
				log.Warn("relay_failed", "direction", result.direction, "error", result.err)
			}
			client.Close()
			upstream.Close()
		}
		log.Info("relay_finished", "direction", result.direction, "bytes", result.bytes, "success", result.err == nil)
	}
}
