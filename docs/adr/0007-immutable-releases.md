# ADR-0007: Immutable releases

- Status: Proposed
- Requirements: [REQ-007](../requirements.md#product-requirements)

## Context

Activation must not observe a partially updated tree, and the previous release should remain available during preparation and rollback. Keeping every historical release indefinitely would cause unbounded storage growth.

## Decision

Propose verified, immutable release directories with a separate activation pointer or equivalent. Completed releases are persisted as local rollback backups. The setup configuration defines the maximum number of previous releases to retain, for example `[update].retain-releases = 3`.

Cleanup may remove only releases that are not active, not the current candidate, not referenced by an in-progress or recovery operation, and outside the configured retention window. The active release and retained previous releases must remain available until a successful cleanup decision is recorded. Cleanup is bounded and observable; it must not silently delete the only recoverable release.

The exact storage layout, cleanup transaction semantics, and behavior when disk capacity is insufficient are deferred until implementation research.

## Consequences

This simplifies audit and rollback of application code but consumes bounded disk space. Retention is a safety-versus-storage tradeoff: a lower value reduces disk usage but leaves fewer application rollback options. Release retention does not roll back persistent data, and cleanup must never be treated as database recovery.

## Qualification

[QS-006](../qualification.md) and [QS-009](../qualification.md).
