// Package otlp provides the optional local OTLP/HTTP ingestion endpoint.
package otlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	collectorlogs "go.opentelemetry.io/proto/slim/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/slim/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/slim/otlp/collector/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	ModeConsole  = "console"
	ModeExternal = "external"
)

type Config struct {
	Sinks        []string
	Endpoint     string
	MaxBodyBytes int
}

type Endpoint struct {
	server      *http.Server
	listener    net.Listener
	console     bool
	external    bool
	externalURL string
	maxBody     int64
	client      *http.Client
	output      io.Writer
	outputMu    sync.Mutex
}

func Start(config Config, output io.Writer) (*Endpoint, error) {
	if len(config.Sinks) == 0 {
		return nil, errors.New("otlp: at least one sink is required")
	}
	seen := make(map[string]struct{}, len(config.Sinks))
	console := false
	external := false
	for _, sink := range config.Sinks {
		if sink != ModeConsole && sink != ModeExternal {
			return nil, errors.New("otlp: unsupported sink")
		}
		if _, exists := seen[sink]; exists {
			return nil, errors.New("otlp: duplicate sink")
		}
		seen[sink] = struct{}{}
		console = console || sink == ModeConsole
		external = external || sink == ModeExternal
	}
	if external && strings.TrimSpace(config.Endpoint) == "" {
		return nil, errors.New("otlp: external mode requires an endpoint")
	}
	if !external && strings.TrimSpace(config.Endpoint) != "" {
		return nil, errors.New("otlp: endpoint requires the external sink")
	}
	if config.MaxBodyBytes < 1 {
		return nil, errors.New("otlp: max body size must be positive")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("otlp: listen: %w", err)
	}
	endpoint := &Endpoint{
		console:     console,
		external:    external,
		externalURL: strings.TrimRight(config.Endpoint, "/"),
		maxBody:     int64(config.MaxBodyBytes),
		client:      &http.Client{Timeout: 2 * time.Second},
		output:      output,
		listener:    listener,
	}
	endpoint.server = &http.Server{
		Handler:           endpoint,
		ReadHeaderTimeout: 2 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() { _ = endpoint.server.Serve(listener) }()
	return endpoint, nil
}

func (e *Endpoint) URL() string {
	if e == nil || e.listener == nil {
		return ""
	}
	return "http://" + e.listener.Addr().String()
}

func (e *Endpoint) Close(ctx context.Context) error {
	if e == nil || e.server == nil {
		return nil
	}
	return e.server.Shutdown(ctx)
}

func (e *Endpoint) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost || !validSignalPath(request.URL.Path) {
		writer.WriteHeader(http.StatusNotFound)
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, e.maxBody)
	body, err := io.ReadAll(request.Body)
	if err != nil {
		writer.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if e.console {
		value, err := decode(request.URL.Path, request.Header.Get("Content-Type"), body)
		if err == nil {
			e.outputMu.Lock()
			if e.output != nil {
				_, _ = fmt.Fprintf(e.output, "OTEL_CONSOLE_EXPORT path=%s payload=%s\n", request.URL.Path, value)
			}
			e.outputMu.Unlock()
		} else if !e.external {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	if e.external {
		e.forward(writer, request, body)
		return
	}
	writer.WriteHeader(http.StatusOK)
}

func (e *Endpoint) forward(writer http.ResponseWriter, request *http.Request, body []byte) {
	target := e.externalURL + request.URL.Path
	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		writer.WriteHeader(http.StatusBadGateway)
		return
	}
	forward, err := http.NewRequestWithContext(request.Context(), http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		writer.WriteHeader(http.StatusBadGateway)
		return
	}
	forward.Header.Set("Content-Type", request.Header.Get("Content-Type"))
	response, err := e.client.Do(forward)
	if err != nil {
		writer.WriteHeader(http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	writer.WriteHeader(response.StatusCode)
}

func decode(path, contentType string, body []byte) ([]byte, error) {
	var message proto.Message
	switch path {
	case "/v1/logs":
		message = &collectorlogs.ExportLogsServiceRequest{}
	case "/v1/metrics":
		message = &collectormetrics.ExportMetricsServiceRequest{}
	case "/v1/traces":
		message = &collectortrace.ExportTraceServiceRequest{}
	default:
		return nil, errors.New("otlp: unsupported signal")
	}
	if strings.Contains(strings.ToLower(contentType), "json") {
		if err := protojson.Unmarshal(body, message); err != nil {
			return nil, err
		}
	} else if err := proto.Unmarshal(body, message); err != nil {
		return nil, err
	}
	encoded, err := protojson.Marshal(message)
	if err != nil {
		return nil, err
	}
	return redact(encoded)
}

func redact(value []byte) ([]byte, error) {
	var decoded any
	if err := json.Unmarshal(value, &decoded); err != nil {
		return nil, err
	}
	redactValue(decoded, false)
	return json.Marshal(decoded)
}

func redactValue(value any, sensitive bool) {
	switch current := value.(type) {
	case map[string]any:
		attributeKey := ""
		if raw, ok := current["key"].(string); ok {
			attributeKey = raw
		}
		for key, item := range current {
			currentSensitive := sensitive || sensitiveName(key) || (key == "value" && sensitiveName(attributeKey))
			if currentSensitive {
				current[key] = "[REDACTED]"
				continue
			}
			redactValue(item, currentSensitive)
		}
	case []any:
		for _, item := range current {
			redactValue(item, sensitive)
		}
	}
}

func sensitiveName(value string) bool {
	value = strings.ToLower(value)
	for _, word := range []string{"secret", "token", "password", "authorization", "api-key", "apikey"} {
		if strings.Contains(value, word) {
			return true
		}
	}
	return false
}

func validSignalPath(path string) bool {
	return path == "/v1/logs" || path == "/v1/metrics" || path == "/v1/traces"
}
