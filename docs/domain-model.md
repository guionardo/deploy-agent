# Domain model

```mermaid
erDiagram
  SETUP ||--|| MANIFEST : has
  SETUP ||--|| SETUP_CONFIG : has
  SETUP ||--|| RECONCILIATION : records
  SETUP ||--o{ RELEASE : owns
  SETUP ||--|| SECRET_STORE : protects
  SETUP ||--o{ HEALTH_OBSERVATION : receives
  RELEASE ||--o| PROCESS_INSTANCE : activates
  SETUP ||--o| PERSISTENT_DATA : uses
```

- **Setup**: one independent application installation and its ownership boundary.
- **Manifest**: portable application intent in `deploy-agent.toml`.
- **Setup configuration**: machine-local choices in `setup.toml`; it is not released with the application.
- **Release**: verified, immutable prepared application tree with source identity and revision.
- **Reconciliation**: durable desired/observed state, phase, attempt, and recovery record.
- **Process instance**: supervised runtime process with identity, ports, environment revision, and lifecycle state.
- **Persistent data**: application-owned data such as SQLite, explicitly separate from release trees.
- **Secret store**: encrypted local values and metadata for key/revision recovery.
- **Health observation**: timestamped readiness/liveness result and evidence.

The model intentionally does not imply that a release rollback restores data. A new release may have accepted writes; data recovery requires its own compatibility and backup decision.
