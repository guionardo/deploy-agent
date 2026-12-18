# ADR-0007: Immutable releases

- Status: Proposed
- Requirements: [REQ-007](../requirements.md#product-requirements)

## Context

Activation must not observe a partially updated tree, and the previous release should remain available during preparation.

## Decision

Propose verified, immutable release directories with a separate activation pointer or equivalent. Exact storage and cleanup semantics are deferred until implementation research.

## Consequences

This simplifies audit and rollback of application code but consumes disk and does not roll back persistent data.

## Qualification

[QS-006](../qualification.md) and [QS-009](../qualification.md).
