# ADR-0004: Runtime provider architecture

- Status: Accepted
- Requirements: [REQ-004](../requirements.md#product-requirements)

## Context

The lifecycle core must not become coupled to Python or any future runtime.

## Decision

The core exposes a generic runtime-provider boundary. Python with `uv` is the first specialized provider; Django with SQLite is the first qualification scenario. Provider interface details remain proposed.

## Consequences

Generic executable support is a useful baseline, and provider-specific behavior stays outside reconciliation and setup policy.

## Qualification

[QS-002](../qualification.md) and [QS-003](../qualification.md).
