# ADR-0002: Independent single-application setups

- Status: Accepted
- Requirements: [REQ-002](../requirements.md#product-requirements)

## Context

Customers need clear ownership and failure boundaries without a multi-application control plane.

## Decision

One running agent manages one setup for one application. Multiple independent setups may coexist on one host. Strong isolation is not implied when OS identities are shared.

## Consequences

State, locks, credentials, processes, ports, and directories are setup-scoped; host resource contention remains possible.

## Qualification

[QS-004](../qualification.md) and [QS-005](../qualification.md).
