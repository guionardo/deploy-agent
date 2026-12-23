# ADR-0023: Managed OpenTelemetry Collector deployment

- Status: Accepted
- Date: 2026-12-22
- Requirements: [REQ-014](../requirements.md#product-requirements)

## Context

Deploy Agent already publishes sanitized lifecycle logs to an optional OTLP/HTTP
endpoint and can inject that endpoint into an application. Some applications
also emit logs, metrics and traces and would benefit from a local Collector,
but Collector lifecycle management introduces another process, artifact,
configuration, credential and failure boundary.

## Decision

The external Collector remains the default and fallback. The first managed mode
will be setup-dedicated: one pinned, verified native Collector distribution per
setup, bound to loopback and supervised by Deploy Agent. Host-shared Collector
management is deferred until the product explicitly supports multi-setup
routing and tenant isolation.

Deploy Agent owns the managed process lifecycle, endpoint injection, resource
and restart policy, and sanitized lifecycle events. The Collector owns OTLP
reception, batching, retry, queueing, sampling and export. Applications own
instrumentation and signal semantics. Collector failure is non-blocking by
default: local lifecycle records remain durable and deployment, rollback and
application readiness do not depend on remote telemetry export.

The managed artifact must be a native official distribution with an exact
version, platform asset and SHA-256 digest. The implementation must not bundle
a runtime or execute an unverified artifact. Exporter credentials and TLS
material remain in the setup secret store; the receiver binds to loopback by
default. The canonical injected application variable is
`OTEL_EXPORTER_OTLP_ENDPOINT`; `OTEL_COLLECTOR_URL` can be a compatibility alias
without becoming a second source of truth.

The detailed comparison and deferred implementation decisions are maintained in
the [managed Collector design](../research/otel-collector-managed.md).

## Consequences

Setup-dedicated mode has higher per-application CPU, memory, storage and update
cost than a host-shared Collector, but keeps the existing one-application setup
boundary and avoids introducing cross-setup routing and isolation controls.
Native artifacts preserve portability across the supported operating systems,
while exact digest pinning adds an explicit update step. The external mode
continues to cover installations that do not want those costs.

This ADR does not define the complete Collector lifecycle implementation. The
implementation is a separate change with qualification for artifact verification, startup,
readiness, restart, shutdown, endpoint injection, secret redaction, resource
limits and telemetry outage behavior on Linux, Windows and macOS.

## Qualification

[QS-018](../qualification.md) and [QS-022](../qualification.md).
