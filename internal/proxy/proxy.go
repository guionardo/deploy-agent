// Package proxy provides a lifecycle-aware reverse proxy boundary.
package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"sync/atomic"
)

// Proxy forwards requests to the active backend and supports atomic switching
// followed by graceful draining.
type Proxy struct {
	backend   atomic.Pointer[httputil.ReverseProxy]
	draining  atomic.Bool
	mu        sync.Mutex
	inflight  sync.WaitGroup
	transport http.RoundTripper
}

// New creates a proxy using transport, or http.DefaultTransport when nil.
func New(transport http.RoundTripper) *Proxy {
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &Proxy{transport: transport}
}

// Switch makes target the backend for newly accepted requests.
func (p *Proxy) Switch(target *url.URL) error {
	if target == nil || target.Scheme == "" || target.Host == "" || target.User != nil {
		return errors.New("invalid proxy backend")
	}
	backend := httputil.NewSingleHostReverseProxy(target)
	backend.Transport = p.transport
	p.backend.Store(backend)
	return nil
}

// ServeHTTP forwards one request or returns a lifecycle status without
// exposing backend details.
func (p *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	p.mu.Lock()
	if p.draining.Load() {
		p.mu.Unlock()
		http.Error(writer, "proxy draining", http.StatusServiceUnavailable)
		return
	}
	backend := p.backend.Load()
	if backend == nil {
		p.mu.Unlock()
		http.Error(writer, "proxy unavailable", http.StatusServiceUnavailable)
		return
	}
	p.inflight.Add(1)
	p.mu.Unlock()
	defer p.inflight.Done()
	backend.ServeHTTP(writer, request)
}

// Drain rejects new requests and waits for accepted requests to finish.
func (p *Proxy) Drain(ctx context.Context) error {
	p.mu.Lock()
	p.draining.Store(true)
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		p.inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
