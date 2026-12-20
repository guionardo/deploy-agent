# ADR-0014: Observability and OpenTelemetry

- Status: Accepted
- Requirements: [REQ-014](../requirements.md#product-requirements)

## Context

Operators need structured evidence for reconciliation, process, health, and recovery behavior.

## Decision

Emit structured local logs and make OpenTelemetry optional. Signal schemas, exporters, retention, and secret redaction remain implementation work.

### Proposed event contract

Record [lifecycle events](../deployment-lifecycle.md#lifecycle-events) locally before optional publication. Include a UTC timestamp, event type, setup ID, operation ID, outcome and sanitized reason. Include previous and next states, release digest and opaque revision IDs when applicable. Correlate related events across discovery, activation and recovery using the operation ID.

Exclude environment values, secrets, raw command arguments and probe payloads from both destinations. Bound export queues and retries. Export failure must neither block deployment nor suppress local records.

The first publication path is an optional OTLP/HTTP logs endpoint configured in
setup-local `setup.toml` as `[observability].endpoint`. Remote endpoints must use
HTTPS; plain HTTP is limited to loopback collectors. The exporter uses a bounded
asynchronous queue, so the local JSONL log remains the durable evidence when the
collector is unavailable or the queue is full. Authentication headers and
agent-managed Collector lifecycle are intentionally deferred until endpoint
qualification is complete.

## Consequences

Observability must work without a central service and must not make external telemetry a deployment prerequisite.

## Qualification

[QS-018](../qualification.md).
