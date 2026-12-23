# ADR-0024: Console OpenTelemetry Collector for debug evidence

- Status: Accepted
- Date: 2026-12-23
- Requirements: [REQ-014](../requirements.md#product-requirements)

## Context

The external OTLP endpoint remains the production publication path, and the
setup-dedicated Collector can receive application telemetry. Debugging a
deployment or auditing a CI workflow also benefits from a local Collector that
prints sanitized OTLP events to the agent's console.

## Decision

Add an optional setup-dedicated `console-collector` alongside the existing
Collector configuration. It uses the same verified native-process lifecycle,
loopback endpoint, readiness probe, bounded restart policy and SHA-256 trust
boundary, but its stdout and stderr are forwarded to the deploy-agent process.

The external endpoint remains authoritative for application endpoint injection
when both modes are configured. If no external or regular managed Collector is
configured, `console-collector.endpoint` may be injected when
`inject-endpoint = true`. Lifecycle events are published to every configured
destination, with duplicate endpoints collapsed.

Collector failures remain non-blocking. Local JSONL lifecycle records are the
durable evidence; console output is diagnostic and must not contain secrets,
tokens, request bodies or raw responses.

## Configuration

```toml
[observability]
endpoint = "https://otel.example.test"
inject-endpoint = true

[observability.console-collector]
command = ["otelcol", "--config", "collector-console.yaml"]
sha256 = "<64-character-hex-digest>"
endpoint = "http://127.0.0.1:4319"
readiness = "http://127.0.0.1:13134/"
max-restarts = 2
backoff-ms = 100
```

The Collector configuration remains operator-managed and must use a console or
debug exporter. Deploy Agent does not generate or merge Collector
configuration.

## Consequences

This adds a second optional child process and consumes local resources when
enabled, but gives operators and CI a directly inspectable telemetry stream.
The regular external and managed Collector modes remain unchanged and can be
used without console output.

## Qualification

[QS-024](../qualification.md) covers startup, console output, endpoint
precedence, redaction, non-blocking failure and shutdown evidence.
