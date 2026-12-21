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
