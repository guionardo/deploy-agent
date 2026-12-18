# Deployment lifecycle

## Local staging

The first reconciliation step uses the local SHA-256 pin as persistent desired state. Each invocation derives observed state by checking the corresponding file in `.deploy-agent/`. Status is read-only. Both `missing` and `staged` are successful observations. A corrupt file causes an error and requires operator investigation.

Reconciliation copies a regular local file to a unique temporary file, verifies its digest, syncs and closes it, then publishes by hard link without replacing an existing artifact. This requires a filesystem supporting hard links. A retry verifies the published file even if the original source disappeared. Interrupted copies are ignored and retried from scratch. Orphaned temporary files and old digests may consume space until manually cleaned up with the agent stopped.

This step covers part of REQ-007 and REQ-008. Extraction, publisher authentication, activation, the durable phase journal and automated retention remain future work. Staging leaves application data untouched.

## Proposed full lifecycle

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle --> Discovering: poll
  Discovering --> Downloading: authorized release found
  Downloading --> Preparing: archive verified
  Preparing --> Candidate: runtime and hooks succeed
  Candidate --> Switching: health gate passes
  Switching --> Draining: proxy switches traffic
  Draining --> Active: old process drained
  Active --> Discovering: next poll
  Preparing --> Failed: error
  Switching --> Recovery: activation error
  Recovery --> Active: safe recovery succeeds
  Recovery --> Maintenance: no safe recovery
  Failed --> Discovering: retry policy
```

The desired state comes from the authorized source and local configuration. The observed state comes from files, process supervision, health checks, proxy state, and persistent data metadata. The reconciler records phase transitions before and after side effects so an agent crash can resume or enter an explicit recovery state.

A candidate is prepared while the previous release remains active. Activation requires verified source identity, successful preparation, health evidence, and a policy decision about migrations. Maintenance mode and graceful request draining are lifecycle operations, not assumptions that every application can be rolled back safely.
