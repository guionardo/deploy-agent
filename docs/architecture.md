# Architecture baseline

This document describes the current implementation baseline. Accepted product
principles remain separated from proposed implementation choices in the ADRs.

For task-oriented setup and operating procedures, see the [user deployment
guide](user-deployment-guide.md).

For task-oriented setup and operating procedures, see the [user deployment
guide](user-deployment-guide.md).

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

Each setup owns its manifest, local configuration, state, release directories,
secret store, logs, and persistent data references. The core coordinates
desired and observed state; runtime providers prepare and start a specific
runtime. Python with `uv` is the first specialized provider, and Django with
SQLite is the initial qualification scenario.

The implemented foundation includes:

- universal `deploy-agent.toml` and setup-local `setup.toml` validation;
- generic and `python-uv` runtime command boundaries;
- verified local artifact staging, immutable prepared releases, active-release
  selection, bounded retention and rollback paths;
- setup-scoped environment management and encrypted secrets through
  `gs-secrets v0.6.0`;
- explicit environment resolution with redaction and an allowlisted process
  environment;
- native process supervision, readiness polling and a lifecycle-aware local
  HTTP proxy with draining and bounded retries;
- TCP, filesystem and engine-aware PostgreSQL, MySQL, SQLite and Oracle
  dependency checks;
- durable lifecycle state and sanitized JSONL events, with optional
  asynchronous OTLP/HTTP publication and opt-in application endpoint injection.

The remaining work is qualification and operational expansion: automatic source
polling, local administrative IPC and authorization,
OS-native service integration, complete crash/reboot recovery qualification,
persistent-data recovery workflows, managed Collector lifecycle and optional
`uv` installation. Configured source
acquisition during reconciliation is implemented; these remaining items are
not implied by it.

Security boundaries are the source and release verification boundary, archive extraction boundary, hook/dependency execution boundary, setup boundary, OS identity boundary, secret-key boundary, and local-administration boundary. Independent directories or encrypted vaults do not provide strong isolation when processes share an OS identity.
