# ADR-0013: Persistent data and deployment recovery

- Status: Proposed
- Requirements: [REQ-013](../requirements.md#product-requirements)

## Context

Application rollback and data restoration have different safety properties, especially after a release has accepted writes.

## Decision

Propose explicit recovery policies that separate application rollback from persistent-data recovery. SQLite-consistent backups may precede destructive migrations; restoring data is never assumed safe after new writes.

## Consequences

Recovery may require maintenance mode, operator confirmation, compatibility evidence, and a separate data workflow.

## Qualification

[QS-009](../qualification.md) and [QS-017](../qualification.md).
