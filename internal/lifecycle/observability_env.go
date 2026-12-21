package lifecycle

import (
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

const otelEndpointEnvironment = "OTEL_EXPORTER_OTLP_ENDPOINT"

func injectObservabilityEndpoint(resolved map[string]string, baseEnv []string, setup config.Setup) {
	if !setup.Observability.InjectEndpoint || setup.Observability.Endpoint == "" {
		return
	}
	if _, declared := resolved[otelEndpointEnvironment]; declared {
		return
	}
	for _, entry := range baseEnv {
		name, _, ok := strings.Cut(entry, "=")
		if ok && name == otelEndpointEnvironment {
			return
		}
	}
	resolved[otelEndpointEnvironment] = setup.Observability.Endpoint
}
