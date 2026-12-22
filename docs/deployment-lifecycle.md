# Deployment lifecycle

## Local staging

The first reconciliation step uses the local SHA-256 pin as persistent desired state. Each invocation derives observed state by checking the corresponding file in `.deploy-agent/`. Status is read-only. Both `missing` and `staged` are successful observations. A corrupt file causes an error and requires operator investigation.

Reconciliation takes an exclusive OS lock on `.deploy-agent/staging.lock` for this setup. The OS releases the lock on process exit. Keep the lock file in place. Use a private local filesystem supporting locks and hard links.

Each digest has a versioned checkpoint in `.deploy-agent/<digest>.json`. The agent syncs a temporary file and renames it over the previous checkpoint. Transition logs on stderr carry the digest, attempt ID and phases. Neither checkpoints nor transition logs contain the source path or file contents.

| Last phase | Behavior on the next reconcile |
|---|---|
| `copying` | Discard only this attempt's incomplete temporary copy and retry from the source. |
| `ready` | Recheck the synced copy and publish it by hard link without replacing an existing artifact. A missing copy requires the source again. |
| `staged` | Verify the published bytes. If missing, start a new attempt. |
| `failed` | Retry a failed copy with a new attempt ID. |

An already published artifact takes precedence after successful verification, including after a crash before the final checkpoint or an upgrade from an older cache. A corrupt published artifact, corrupt ready copy or invalid checkpoint stops reconciliation for investigation. Status only checks the published bytes. Old digests and unreferenced temporary files require manual cleanup while the agent is stopped.

This covers process interruption during local staging for REQ-007 and REQ-008. Power-loss durability, full transition history and publisher authentication remain future work. Preparation, activation and setup-scoped retention leave application data untouched.

### Persistent-data recovery

Release rollback and data recovery are separate operations. When `[data]` configures a SQLite file, `deploy-agent data backup` creates a consistent snapshot before an operator performs a destructive migration or other change. Snapshots are stored under the setup's private `.deploy-agent/<setup>/data-backups/` directory and are cleaned according to `data.retain-backups`, except for snapshots referenced by recovery records.

`deploy-agent data restore --backup PATH --yes` validates the snapshot and replaces the configured database from a staged file. The command requires explicit confirmation and does not stop the application; the operator must prevent concurrent writes and verify schema compatibility first. It never changes the active release. Validation or copy failures leave the current database untouched and are recorded as failed data-recovery events.

## Proposed full lifecycle

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle --> Discovering: poll
  Discovering --> Active: healthy and fully up to date
  Discovering --> Active: source offline, healthy, no local changes
  Discovering --> Recovery: current release unhealthy
  Discovering --> Downloading: new authorized digest
  Discovering --> Failed: source offline and no active release
  Discovering --> Reconfiguring: healthy release, local revisions changed
  Reconfiguring --> Active: agent settings applied safely
  Reconfiguring --> Candidate: replacement started on same release
  Reconfiguring --> Failed: invalid settings or unavailable secrets
  Downloading --> Preparing: archive verified
  Preparing --> Candidate: runtime and hooks succeed
  Candidate --> Switching: application and required dependencies ready
  Switching --> Draining: proxy switches traffic
  Draining --> Active: previous process drained if present
  Active --> Discovering: poll or local revision change
  Candidate --> Failed: readiness fails or required check times out
  Preparing --> Failed: error
  Switching --> Recovery: activation error
  Recovery --> Active: safe recovery succeeds
  Recovery --> Maintenance: no safe recovery
  Failed --> Discovering: retry policy
  Failed --> Recovery: previous process unsafe to serve
```

The desired state comes from the authorized source and local configuration. The observed state comes from files, process supervision, health checks, proxy state, and persistent data metadata. The reconciler records phase transitions before and after side effects so an agent crash can resume or enter an explicit recovery state.

A candidate is prepared while the previous release remains active. Activation requires verified source identity, successful preparation, health evidence, and a policy decision about migrations. Maintenance mode and graceful request draining are lifecycle operations, not assumptions that every application can be rolled back safely.

### Proxy availability behavior

When the application is being updated, has not passed readiness, or is temporarily unhealthy, the proxy must not forward new requests to it. It returns `503 Service Unavailable` with a short, user-facing maintenance message and a `Retry-After` header. The response must not expose process, healthcheck, secret or backend details.

The proxy may retry a transient backend failure with bounded exponential backoff and jitter, but only for safe or explicitly idempotent requests such as `GET`, `HEAD` and `OPTIONS`. It must not automatically retry operations that can duplicate side effects, such as `POST`. After the retry budget is exhausted, the proxy returns `503` and records the sanitized failure event.

### Lifecycle events

The agent writes a structured local log entry for every state transition. Each entry includes the setup ID, an opaque operation ID, previous and next states, revision when applicable, and outcome; the legacy `state` field mirrors the next state. It also records significant events within a state, including discovery of a new authorized digest, changes to environment or secret revisions, update attempts, process starts, stops, crashes and restarts, rollback and recovery. Distinguish requests from successful or failed outcomes. Repeated polls of an unchanged digest must not announce another release.

The observability component can publish the same sanitized events as described in [ADR-0014](adr/0014-observability-and-opentelemetry.md). Local logging remains available when export is disabled or unavailable.

### Dependency readiness

Use [optional dependency checks](configuration.md#proposed-dependency-checks) for both new releases and replacement processes after local changes. A failed required check blocks the switch. Keep the previous process serving while healthy and authorized. A warning alone permits activation.

During normal operation, report dependency degradation and recovery separately from process liveness. A database outage alone must not trigger repeated process restarts. Record changes in check status, including recovery, without repeating identical alerts on each poll.

### Discovery and revision checks

Compare the authorized release digest with the digest serving traffic. A tag can move, and a staged artifact alone cannot establish that a release is active. Track the effective [configuration and secret revisions](configuration.md#configuration-model) independently of the digest. Persist only opaque revision identifiers for secrets. Never include their values in logs, diagnostics or recovery records.

- If the active application is unhealthy, enter `Recovery` before applying changes, even when discovery is offline.
- If the source is unavailable, alert and schedule another poll. A healthy process can keep serving while the remote version is unknown. Continue checking local revisions against the last verified active release if local policy still authorizes it. Without an active release, retry discovery without activating unverified content.
- A new authorized digest starts the release flow. Prepare the candidate with the desired local revisions so simultaneous changes require only one switch.
- With the same digest, a healthy process and matching revisions, return directly to `Active`. Skip downloads, hooks, migrations and restarts.

### Local changes on the same release

Enter `Reconfiguring` when either local revision changes. Validate the settings and resolve required secrets before applying changes. An agent-only change such as a polling interval can take effect without restarting the application. For a changed process environment or a rotated injected secret, start a replacement from the same verified release. Skip release downloads, deployment hooks and migrations. Use the usual readiness, switch and drain steps.

Record the revisions as applied only after the change succeeds. On validation, secret resolution or readiness failure, keep the previous applied revisions, report the failed attempt and retry according to policy. Keep the previous process serving only while healthy and authorized. If revocation or another policy prevents continued use, enter recovery or maintenance.
