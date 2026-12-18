# Deployment lifecycle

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
