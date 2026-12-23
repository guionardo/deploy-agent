package lifecycle

import (
	"strings"

	"github.com/guionardo/deploy-agent/internal/config"
)

const otelEndpointEnvironment = "OTEL_EXPORTER_OTLP_ENDPOINT"

func injectObservabilityEndpoint(resolved map[string]string, baseEnv []string, setup config.Setup) {
	injectObservabilityEndpointAt(resolved, baseEnv, setup, "")
}

func injectObservabilityEndpointAt(resolved map[string]string, baseEnv []string, setup config.Setup, localEndpoint string) {
	if !setup.Observability.InjectEndpoint {
		return
	}
	endpoint := localEndpoint
	if endpoint == "" {
		endpoint = setup.Observability.Endpoint
	}
	if endpoint == "" && setup.Observability.Collector != nil {
		endpoint = setup.Observability.Collector.Endpoint
	}
	if endpoint == "" && setup.Observability.ConsoleCollector != nil {
		endpoint = setup.Observability.ConsoleCollector.Endpoint
	}
	if endpoint == "" {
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
	resolved[otelEndpointEnvironment] = endpoint
}
