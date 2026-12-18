# ADR-0014: Observability and OpenTelemetry

- Status: Accepted
- Requirements: [REQ-014](../requirements.md#product-requirements)

## Context

Operators need structured evidence for reconciliation, process, health, and recovery behavior.

## Decision

Emit structured local logs and make OpenTelemetry optional. Signal schemas, exporters, retention, and secret redaction remain implementation work.

## Consequences

Observability must work without a central service and must not make external telemetry a deployment prerequisite.

## Qualification

[QS-018](../qualification.md).
