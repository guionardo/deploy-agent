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
	backend   atomic.Pointer[proxyBackend]
	previous  atomic.Pointer[proxyBackend]
	draining  atomic.Bool
	mu        sync.Mutex
	transport http.RoundTripper
}

type proxyBackend struct {
	proxy    *httputil.ReverseProxy
	inflight sync.WaitGroup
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
	next := &proxyBackend{proxy: backend}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.draining.Load() {
		return errors.New("proxy is draining")
	}
	if previous := p.backend.Load(); previous != nil {
		p.previous.Store(previous)
	}
	p.backend.Store(next)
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
	backend.inflight.Add(1)
	p.mu.Unlock()
	defer backend.inflight.Done()
	backend.proxy.ServeHTTP(writer, request)
}

// DrainPrevious waits for requests accepted by the backend replaced by the
// most recent Switch call.
func (p *Proxy) DrainPrevious(ctx context.Context) error {
	previous := p.previous.Load()
	if previous == nil {
		return nil
	}
	if err := waitBackend(ctx, &previous.inflight); err != nil {
		return err
	}
	p.previous.CompareAndSwap(previous, nil)
	return nil
}

// Drain rejects new requests and waits for accepted requests to finish.
func (p *Proxy) Drain(ctx context.Context) error {
	p.mu.Lock()
	p.draining.Store(true)
	p.mu.Unlock()
	if err := p.DrainPrevious(ctx); err != nil {
		return err
	}
	backend := p.backend.Load()
	if backend == nil {
		return nil
	}
	return waitBackend(ctx, &backend.inflight)
}

func waitBackend(ctx context.Context, inflight *sync.WaitGroup) error {
	done := make(chan struct{})
	go func() {
		inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
