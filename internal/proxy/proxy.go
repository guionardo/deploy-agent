// Package proxy provides a lifecycle-aware reverse proxy boundary.
package proxy

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// Proxy forwards requests to the active backend and supports atomic switching
// followed by graceful draining.
type Proxy struct {
	backend   atomic.Pointer[proxyBackend]
	previous  atomic.Pointer[proxyBackend]
	draining  atomic.Bool
	mu        sync.Mutex
	transport http.RoundTripper
	retry     RetryPolicy
}

type proxyBackend struct {
	proxy    *httputil.ReverseProxy
	inflight sync.WaitGroup
}

// RetryPolicy bounds retries made by the proxy for safe requests.
type RetryPolicy struct {
	MaxAttempts int
	Backoff     time.Duration
	MaxBackoff  time.Duration
}

// New creates a proxy using transport, or http.DefaultTransport when nil.
func New(transport http.RoundTripper) *Proxy {
	return NewWithRetry(transport, RetryPolicy{MaxAttempts: 2, Backoff: 50 * time.Millisecond, MaxBackoff: 500 * time.Millisecond})
}

// NewWithRetry creates a proxy with an explicit bounded retry policy.
func NewWithRetry(transport http.RoundTripper, retry RetryPolicy) *Proxy {
	if transport == nil {
		transport = http.DefaultTransport
	}
	if retry.MaxAttempts < 1 {
		retry.MaxAttempts = 1
	}
	if retry.Backoff < 0 {
		retry.Backoff = 0
	}
	if retry.MaxBackoff < retry.Backoff {
		retry.MaxBackoff = retry.Backoff
	}
	return &Proxy{transport: transport, retry: retry}
}

// Switch makes target the backend for newly accepted requests.
func (p *Proxy) Switch(target *url.URL) error {
	if target == nil || target.Scheme == "" || target.Host == "" || target.User != nil {
		return errors.New("invalid proxy backend")
	}
	backend := httputil.NewSingleHostReverseProxy(target)
	backend.Transport = retryTransport{next: p.transport, policy: p.retry}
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
		maintenanceResponse(writer, "The service is restarting. Please try again shortly.")
		return
	}
	backend := p.backend.Load()
	if backend == nil {
		p.mu.Unlock()
		maintenanceResponse(writer, "The service is temporarily unavailable. Please try again shortly.")
		return
	}
	backend.inflight.Add(1)
	p.mu.Unlock()
	defer backend.inflight.Done()
	backend.proxy.ServeHTTP(writer, request)
}

func maintenanceResponse(writer http.ResponseWriter, message string) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.Header().Set("Retry-After", "1")
	writer.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(writer, message+"\n")
}

type retryTransport struct {
	next   http.RoundTripper
	policy RetryPolicy
}

func (t retryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if !retryableMethod(request.Method) || (request.Body != nil && request.GetBody == nil) {
		return t.next.RoundTrip(request)
	}
	for attempt := 0; attempt < t.policy.MaxAttempts; attempt++ {
		current := request
		if attempt > 0 && request.GetBody != nil {
			body, err := request.GetBody()
			if err != nil {
				return nil, err
			}
			current = request.Clone(request.Context())
			current.Body = body
		}
		response, err := t.next.RoundTrip(current)
		if !retryableResponse(response, err) || attempt+1 == t.policy.MaxAttempts {
			return response, err
		}
		if response != nil {
			_ = response.Body.Close()
		}
		if err := retryWait(request.Context(), t.policy, attempt); err != nil {
			return nil, err
		}
	}
	return nil, request.Context().Err()
}

func retryableMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func retryableResponse(response *http.Response, err error) bool {
	if err != nil {
		return true
	}
	return response != nil && (response.StatusCode == http.StatusBadGateway || response.StatusCode == http.StatusServiceUnavailable || response.StatusCode == http.StatusGatewayTimeout)
}

func retryWait(ctx context.Context, policy RetryPolicy, attempt int) error {
	delay := policy.Backoff
	for i := 0; i < attempt; i++ {
		if delay >= policy.MaxBackoff {
			delay = policy.MaxBackoff
			break
		}
		delay *= 2
	}
	if delay > 0 {
		delay += time.Duration(rand.Int63n(int64(delay)/4 + 1))
		if delay > policy.MaxBackoff {
			delay = policy.MaxBackoff
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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
