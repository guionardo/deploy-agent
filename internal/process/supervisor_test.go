package process

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProcessHelper(t *testing.T) {
	if os.Getenv("DEPLOY_AGENT_PROCESS_HELPER") != "1" {
		return
	}
	for {
		time.Sleep(time.Second)
	}
}

func TestStartAndStop(t *testing.T) {
	executable, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)
	instance, err := Start(Spec{
		Command:     []string{executable, "-test.run=TestProcessHelper"},
		Environment: []string{"DEPLOY_AGENT_PROCESS_HELPER=1"},
	})
	require.NoError(t, err)
	require.Positive(t, instance.PID())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, instance.Stop(ctx))
	require.Error(t, instance.Wait())
}

func TestStartRejectsNUL(t *testing.T) {
	_, err := Start(Spec{Command: []string{"app\x00name"}})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "app")
}

func TestWaitReady(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	require.NoError(t, WaitReady(context.Background(), "http://example.test/health", client, time.Millisecond))
}

func TestWaitReadyTimesOutWithoutResponseBody(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("unavailable")
	})}
	err := WaitReady(ctx, "http://example.test/health", client, time.Millisecond)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "127.0.0.1")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
