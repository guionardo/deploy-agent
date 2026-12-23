package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guionardo/go/processmetrics"
	"github.com/stretchr/testify/require"
)

func TestResourceMetricsFlushesProcessSample(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/metrics" {
			requests.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	metrics, err := NewResourceMetrics(server.URL)
	require.NoError(t, err)
	metrics.Record(context.Background(), processmetrics.Sample{
		PID:           123,
		CPUPercent:    12.5,
		MemoryBytes:   4096,
		MemoryPercent: 1.5,
	}, "demo", time.Second, 2)
	require.NoError(t, metrics.Shutdown(context.Background()))
	require.Positive(t, requests.Load())
}
