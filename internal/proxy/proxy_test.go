package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSwitchAndDrain(t *testing.T) {
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body := "backend-a"
		if request.URL.Host == "backend-b" {
			body = "backend-b"
		}
		return response(body), nil
	})
	p := New(transport)
	a, err := url.Parse("http://backend-a")
	require.NoError(t, err)
	require.NoError(t, p.Switch(a))
	require.Equal(t, "backend-a", requestBody(p))
	b, err := url.Parse("http://backend-b")
	require.NoError(t, err)
	require.NoError(t, p.Switch(b))
	require.Equal(t, "backend-b", requestBody(p))

	require.NoError(t, p.Drain(context.Background()))
	require.Equal(t, http.StatusServiceUnavailable, requestStatus(p))
}

func TestDrainWaitsForAcceptedRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		close(started)
		<-release
		return response("done"), nil
	})
	p := New(transport)
	target, err := url.Parse("http://backend")
	require.NoError(t, err)
	require.NoError(t, p.Switch(target))
	go func() {
		p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://proxy", nil))
	}()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, p.Drain(ctx), context.DeadlineExceeded)
	close(release)
	require.NoError(t, p.Drain(context.Background()))
}

func TestDrainPreviousWaitsOnlyForReplacedBackend(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "backend-a" {
			close(started)
			<-release
		}
		return response(request.URL.Host), nil
	})
	p := New(transport)
	a, err := url.Parse("http://backend-a")
	require.NoError(t, err)
	require.NoError(t, p.Switch(a))
	go p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://proxy", nil))
	<-started
	b, err := url.Parse("http://backend-b")
	require.NoError(t, err)
	require.NoError(t, p.Switch(b))
	require.Equal(t, "backend-b", requestBody(p))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, p.DrainPrevious(ctx), context.DeadlineExceeded)
	close(release)
	require.NoError(t, p.DrainPrevious(context.Background()))
}

func response(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func requestBody(p *Proxy) string {
	recorder := httptest.NewRecorder()
	p.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://proxy", nil))
	return recorder.Body.String()
}

func requestStatus(p *Proxy) int {
	recorder := httptest.NewRecorder()
	p.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://proxy", nil))
	return recorder.Code
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
