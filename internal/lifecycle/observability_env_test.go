package lifecycle

import (
	"testing"

	"github.com/guionardo/deploy-agent/internal/config"
	"github.com/stretchr/testify/require"
)

func TestInjectObservabilityEndpoint(t *testing.T) {
	setup := config.Setup{Observability: config.Observability{
		Endpoint:       "https://collector.example.test/v1/logs",
		InjectEndpoint: true,
	}}
	resolved := map[string]string{}
	injectObservabilityEndpoint(resolved, nil, setup)
	require.Equal(t, setup.Observability.Endpoint, resolved[otelEndpointEnvironment])

	resolved = map[string]string{otelEndpointEnvironment: "https://manifest.example.test"}
	injectObservabilityEndpoint(resolved, nil, setup)
	require.Equal(t, "https://manifest.example.test", resolved[otelEndpointEnvironment])

	resolved = map[string]string{}
	injectObservabilityEndpoint(resolved, []string{otelEndpointEnvironment + "=https://cli.example.test"}, setup)
	require.Empty(t, resolved)
}

func TestExternalObservabilityEndpointRemainsAuthoritative(t *testing.T) {
	setup := config.Setup{Observability: config.Observability{
		Endpoint:       "https://collector.example.test/v1/logs",
		InjectEndpoint: true,
		Collector: &config.CollectorConfig{
			Endpoint: "http://127.0.0.1:4318",
		},
	}}
	resolved := map[string]string{}
	injectObservabilityEndpoint(resolved, nil, setup)
	require.Equal(t, setup.Observability.Endpoint, resolved[otelEndpointEnvironment])
}

func TestInjectObservabilityConsoleCollectorEndpointWhenNoExternalEndpoint(t *testing.T) {
	setup := config.Setup{Observability: config.Observability{
		InjectEndpoint:   true,
		ConsoleCollector: &config.CollectorConfig{Endpoint: "http://127.0.0.1:4319"},
	}}
	resolved := map[string]string{}
	injectObservabilityEndpoint(resolved, nil, setup)
	require.Equal(t, "http://127.0.0.1:4319", resolved[otelEndpointEnvironment])
}

func TestInjectObservabilityLocalEndpoint(t *testing.T) {
	setup := config.Setup{Observability: config.Observability{
		InjectEndpoint: true,
		OTLP:           &config.OTLPConfig{Sinks: []string{"console"}},
	}}
	resolved := map[string]string{}
	injectObservabilityEndpointAt(resolved, nil, setup, "http://127.0.0.1:43210")
	require.Equal(t, "http://127.0.0.1:43210", resolved[otelEndpointEnvironment])
}

func TestCollectorLogsEndpoint(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:4318/v1/logs", collectorLogsEndpoint("http://127.0.0.1:4318"))
	require.Equal(t, "http://127.0.0.1:4318/v1/logs", collectorLogsEndpoint("http://127.0.0.1:4318/v1/logs"))
}
