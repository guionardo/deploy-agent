package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPublisherSendsEventToOTLPHTTP(t *testing.T) {
	received := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/logs", r.URL.Path)
		require.Equal(t, "POST", r.Method)
		received <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	publisher, err := New(server.URL + "/v1/logs")
	require.NoError(t, err)
	publisher.Publish("process_active", "demo", []byte(`{"type":"process_active"}`))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, publisher.Shutdown(ctx))
	select {
	case <-received:
	case <-ctx.Done():
		t.Fatal("OTLP event was not sent")
	}
}
