# Architecture baseline

This is a proposed implementation baseline, not a completed system. Accepted product principles are separated from proposed implementation choices in the ADRs.

```mermaid
flowchart LR
  Source[Authorized release source] --> Pull[Pull and verify]
  Pull --> Prepare[Prepare immutable release]
  Prepare --> Reconcile[Persistent reconciler]
  Reconcile --> Runtime[Runtime provider]
  Runtime --> Supervisor[Native supervisor]
  Supervisor --> App[Application process]
  Proxy[Lifecycle-aware proxy] --> App
  Reconcile --> Proxy
  Config[Manifest + setup config + secrets] --> Reconcile
  Health[Health and telemetry] --> Reconcile
```

Each setup owns its manifest, local configuration, state, release directories, process lock, secret store, logs, and persistent data references. The core coordinates desired and observed state; runtime providers prepare and start a specific runtime. Python with `uv` is the first specialized provider, and Django with SQLite is the initial qualification scenario.

Implemented in the current foundation are setup-scoped encrypted secrets, environment reference resolution, an allowlisted process-environment builder, and a cross-platform process boundary with HTTP readiness polling. Remaining choices include immutable release directories, a persistent reconciliation state machine, dynamic loopback ports, maintenance mode, graceful draining, explicit recovery policies, local IPC, OS-native service integration, setup-specific locks, and independent configuration/secret revisions; these remain proposals until implemented and validated.

Security boundaries are the source and release verification boundary, archive extraction boundary, hook/dependency execution boundary, setup boundary, OS identity boundary, secret-key boundary, and local-administration boundary. Independent directories or encrypted vaults do not provide strong isolation when processes share an OS identity.
