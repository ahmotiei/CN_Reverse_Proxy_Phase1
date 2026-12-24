package main

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type roundRobin struct {
	endpoints []string
	next      atomic.Uint64
}

func (pool *roundRobin) selectEndpoint() string {
	index := pool.next.Add(1) - 1
	return pool.endpoints[index%uint64(len(pool.endpoints))]
}

func (listener httpListener) selectRoute(host, path, method string) *route {
	for _, virtual := range listener.Hosts {
		if !slices.ContainsFunc(virtual.Names, func(name string) bool {
			normalized, _ := normalizeHost(name)
			return normalized == host
		}) {
			continue
		}
		var best *route
		for i := range virtual.Routes {
			candidate := &virtual.Routes[i]
			if !matchesPrefix(path, candidate.Prefix) ||
				(len(candidate.Methods) > 0 && !slices.Contains(candidate.Methods, method)) {
				continue
			}
			if best == nil || len(candidate.Prefix) > len(best.Prefix) ||
				(candidate.Prefix == best.Prefix && len(candidate.Methods) > 0 && len(best.Methods) == 0) {
				best = candidate
			}
		}
		return best
	}
	return nil
}

func matchesPrefix(path, prefix string) bool {
	if path == prefix {
		return true
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return strings.HasPrefix(path, prefix)
}

type fixedWindow struct {
	mu     sync.Mutex
	start  time.Time
	index  time.Duration
	window time.Duration
	limit  int
	counts map[string]int
}

// A zero return permits the request. Otherwise the value is Retry-After in seconds.
func (limiter *fixedWindow) allow(ip string) int {
	if limiter.limit == 0 {
		return 0
	}

	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	elapsed := time.Since(limiter.start)
	index := elapsed / limiter.window
	if index != limiter.index {
		clear(limiter.counts)
		limiter.index = index
	}
	if limiter.counts[ip] >= limiter.limit {
		remaining := limiter.window - elapsed%limiter.window
		return int(1 + (remaining-1)/time.Second)
	}
	limiter.counts[ip]++
	return 0
}
