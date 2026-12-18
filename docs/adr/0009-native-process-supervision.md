# ADR-0009: Native process supervision

- Status: Accepted
- Requirements: [REQ-009](../requirements.md#product-requirements)

## Context

The agent must supervise applications without requiring a container runtime.

## Decision

Use native process supervision and OS service integration where appropriate. The exact adapter strategy is a proposed implementation detail; process identity and privilege boundaries must remain visible.

## Consequences

The product depends on platform-specific lifecycle semantics and must handle orphan processes, signal differences, job objects, and service identities.

## Qualification

[QS-001](../qualification.md), [QS-010](../qualification.md), and [QS-011](../qualification.md).
