package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	HTTP      []httpListener      `json:"http"`
	TCP       []tcpListener       `json:"tcp"`
	Upstreams map[string][]string `json:"upstreams"`
	RateLimit struct {
		Requests      int `json:"requests"`
		WindowSeconds int `json:"window_seconds"`
	} `json:"rate_limit"`
}

type httpListener struct {
	Listen string        `json:"listen"`
	Hosts  []virtualHost `json:"hosts"`
}

type virtualHost struct {
	Names  []string `json:"names"`
	Routes []route  `json:"routes"`
}

type route struct {
	Prefix   string   `json:"prefix"`
	Methods  []string `json:"methods"`
	Upstream string   `json:"upstream"`
}

type tcpListener struct {
	Listen   string `json:"listen"`
	Upstream string `json:"upstream"`
}

func loadConfig(path string) (*config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var cfg config
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("expected exactly one JSON configuration object")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (cfg *config) validate() error {
	if len(cfg.HTTP)+len(cfg.TCP) == 0 {
		return fmt.Errorf("configure at least one listener")
	}
	if cfg.RateLimit.Requests < 0 || (cfg.RateLimit.Requests > 0 &&
		(cfg.RateLimit.WindowSeconds < 1 || int64(cfg.RateLimit.WindowSeconds) > int64SecondsMax)) {
		return fmt.Errorf("rate_limit needs nonnegative requests and a valid positive window when enabled")
	}

	for name, endpoints := range cfg.Upstreams {
		if name == "" || len(endpoints) == 0 {
			return fmt.Errorf("empty upstream name or endpoints")
		}
		for _, endpoint := range endpoints {
			if err := validateAddress(endpoint, false); err != nil {
				return fmt.Errorf("upstream %q: %w", name, err)
			}
		}
	}

	listens := make(map[string]bool)
	checkListen := func(address string) error {
		if err := validateAddress(address, true); err != nil {
			return err
		}
		if listens[address] {
			return fmt.Errorf("duplicate listener %q", address)
		}
		listens[address] = true
		return nil
	}

	for _, listener := range cfg.HTTP {
		if err := checkListen(listener.Listen); err != nil {
			return err
		}
		if len(listener.Hosts) == 0 {
			return fmt.Errorf("HTTP listener %q needs a virtual host", listener.Listen)
		}
		seen := make(map[string]bool)
		for _, host := range listener.Hosts {
			if len(host.Names) == 0 || len(host.Routes) == 0 {
				return fmt.Errorf("each virtual host needs names and routes")
			}
			for _, name := range host.Names {
				normalized, err := normalizeHost(name)
				if err != nil || seen[normalized] {
					return fmt.Errorf("invalid or duplicate host %q on %s", name, listener.Listen)
				}
				seen[normalized] = true
			}
			for _, route := range host.Routes {
				if !strings.HasPrefix(route.Prefix, "/") ||
					strings.ContainsAny(route.Prefix, "?# \t\r\n") || cfg.Upstreams[route.Upstream] == nil {
					return fmt.Errorf("invalid route %q or unknown upstream %q", route.Prefix, route.Upstream)
				}
				for _, method := range route.Methods {
					if !token(method) {
						return fmt.Errorf("invalid route method %q", method)
					}
				}
			}
		}
	}

	for _, listener := range cfg.TCP {
		if err := checkListen(listener.Listen); err != nil {
			return err
		}
		if cfg.Upstreams[listener.Upstream] == nil {
			return fmt.Errorf("unknown TCP upstream %q", listener.Upstream)
		}
	}
	return nil
}

const int64SecondsMax = (1<<63 - 1) / int64(time.Second)

func validateAddress(address string, allowEmptyHost bool) error {
	host, port, err := net.SplitHostPort(address)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || (!allowEmptyHost && host == "") {
		return fmt.Errorf("invalid host:port %q", address)
	}
	if host != "" && net.ParseIP(host) == nil && !validDNSName(host) {
		return fmt.Errorf("invalid host in %q", address)
	}
	return nil
}

func normalizeHost(authority string) (string, error) {
	host := authority
	if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		host = authority[1 : len(authority)-1]
		if !strings.Contains(host, ":") || net.ParseIP(host) == nil {
			return "", fmt.Errorf("invalid IP host")
		}
	} else if strings.Contains(authority, ":") {
		if err := validateAddress(authority, false); err != nil {
			return "", err
		}
		host, _, _ = net.SplitHostPort(authority)
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), nil
	}
	if !validDNSName(host) {
		return "", fmt.Errorf("invalid host")
	}
	return strings.ToLower(strings.TrimSuffix(host, ".")), nil
}

func validDNSName(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
