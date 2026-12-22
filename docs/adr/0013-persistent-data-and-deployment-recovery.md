# ADR-0013: Persistent data and deployment recovery

- Status: Accepted
- Requirements: [REQ-013](../requirements.md#product-requirements)

## Context

Application rollback and data restoration have different safety properties, especially after a release has accepted writes.

## Decision

Use an explicit, setup-local data workflow separate from release rollback. The first supported data kind is SQLite, configured in `setup.toml` with `[data].path` and an optional positive `[data].retain-backups` count (default 3). `deploy-agent data backup` creates a consistent SQLite snapshot under `.deploy-agent/<setup>/data-backups/`, writes metadata, records the operation, and removes only unreferenced backups beyond retention. `deploy-agent data restore --backup PATH --yes` validates SQLite integrity and replaces the configured data file only after explicit confirmation, using a staged file and platform-safe replacement path. Recovery records retain every backup that has been used in a restore workflow.

Application rollback never restores persistent data. Data restore is an independent operator action and must be evaluated against the selected application's schema compatibility. The command does not stop the application; operators must place the service in maintenance or otherwise prevent writes before restoring data.

## Consequences

Recovery requires operator confirmation and compatibility evidence. A failed validation or copy leaves the current data file untouched. The workflow currently covers SQLite only; other engines require a later adapter with equivalent consistency and atomicity guarantees.

## Qualification

[QS-009](../qualification.md) and [QS-017](../qualification.md).
