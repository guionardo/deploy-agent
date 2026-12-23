# ADR-0025: Local OTLP endpoint with selectable sinks

## Status

Accepted

## Context

Applications should publish OpenTelemetry data to a deploy-agent-owned local
endpoint instead of depending directly on the host's observability topology.

## Decision

Deploy Agent provides an optional loopback-only OTLP/HTTP endpoint, bound to an
OS-assigned port and tied to the `serve` lifecycle. When enabled, the selected
local endpoint is injected as `OTEL_EXPORTER_OTLP_ENDPOINT` unless the
application or CLI already supplied that variable.

The endpoint has an explicit sink list. The legacy single-sink `mode` field is
normalized to a one-item list for compatibility:

- `sinks = ["external"]` forwards OTLP/HTTP logs, metrics, and traces to the configured
  collector base URL;
- `sinks = ["console"]` decodes supported OTLP/HTTP JSON and protobuf payloads and writes a
  redacted representation to the deploy-agent log.
- `sinks = ["console", "external"]` performs both actions for the same request.

The endpoint is disabled by default. It accepts loopback traffic only, applies
a bounded request size, does not log request headers or downstream response
bodies, and shuts down with the agent. External delivery is authoritative for
the HTTP response in fan-out mode; console output is best effort.

The managed external Collector lifecycle remains available for deployments that
need Collector pipelines, processors, or exporters beyond embedded forwarding.
