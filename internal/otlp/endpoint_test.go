package otlp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("output unavailable")
}

func TestConsoleEndpointAcceptsJSONAndRedactsSensitiveAttributes(t *testing.T) {
	var output strings.Builder
	endpoint, err := Start(Config{Sinks: []string{ModeConsole}, MaxBodyBytes: 1024}, &output)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/logs", strings.NewReader(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"attributes":[{"key":"api.token","value":{"stringValue":"hidden"}}]}]}]}]}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, output.String(), "OTEL_CONSOLE_EXPORT path=/v1/logs")
	require.Contains(t, output.String(), "[REDACTED]")
	require.NotContains(t, output.String(), "hidden")
}

func TestExternalEndpointForwardsBinaryPayload(t *testing.T) {
	var received []byte
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received, _ = io.ReadAll(request.Body)
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(target.Close)

	endpoint, err := Start(Config{Sinks: []string{ModeExternal}, Endpoint: target.URL, MaxBodyBytes: 1024}, io.Discard)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/metrics", strings.NewReader("binary"))
	request.Header.Set("Content-Type", "application/x-protobuf")
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, []byte("binary"), received)
}

func TestFanoutDeliversToConsoleAndExternal(t *testing.T) {
	var received []byte
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received, _ = io.ReadAll(request.Body)
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(target.Close)
	var output strings.Builder
	endpoint, err := Start(Config{Sinks: []string{ModeConsole, ModeExternal}, Endpoint: target.URL, MaxBodyBytes: 1024}, &output)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	body := `{"resourceLogs":[{"scopeLogs":[{"logRecords":[]}]}]}`
	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/logs", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, body, string(received))
	require.Contains(t, output.String(), "OTEL_CONSOLE_EXPORT path=/v1/logs")
}

func TestFanoutExternalFailureStillWritesConsole(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	externalURL := target.URL
	target.Close()
	var output strings.Builder
	endpoint, err := Start(Config{Sinks: []string{ModeConsole, ModeExternal}, Endpoint: externalURL, MaxBodyBytes: 1024}, &output)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/logs", strings.NewReader(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[]}]}]}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusBadGateway, response.Code)
	require.Contains(t, output.String(), "OTEL_CONSOLE_EXPORT path=/v1/logs")
}

func TestFanoutConsoleFailureDoesNotPreventExternal(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(target.Close)
	endpoint, err := Start(Config{Sinks: []string{ModeConsole, ModeExternal}, Endpoint: target.URL, MaxBodyBytes: 1024}, failingWriter{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/logs", strings.NewReader(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[]}]}]}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusAccepted, response.Code)
}

func TestEndpointRejectsOversizedPayload(t *testing.T) {
	endpoint, err := Start(Config{Sinks: []string{ModeConsole}, MaxBodyBytes: 4}, io.Discard)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, endpoint.Close(context.Background())) })

	request := httptest.NewRequest(http.MethodPost, endpoint.URL()+"/v1/logs", strings.NewReader("12345"))
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)

	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
}

func TestEndpointCloseStopsListener(t *testing.T) {
	endpoint, err := Start(Config{Sinks: []string{ModeConsole}, MaxBodyBytes: 1024}, io.Discard)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, endpoint.Close(ctx))
	_, err = http.Get(endpoint.URL() + "/v1/logs")
	require.Error(t, err)
}
