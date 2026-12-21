# Roadmap

1. Research and foundation: this PR; requirements, ADRs, threat model, and qualification plan.
2. Configuration and manifest validation: define schemas, revisions, redaction, and compatibility rules.
3. Core reconciler: durable state machine, release storage, configured source acquisition, verification, and recovery records. Automatic source polling and broader qualification remain open.
4. Generic executable provider and native supervision: qualify all first-class platforms.
5. Python/`uv` provider and Django/SQLite qualification.
6. Lifecycle-aware proxy, health gates, draining, and dynamic loopback ports.
7. Encrypted secret store, platform protection, recovery and rotation.
8. Observability, packaging, OS service integration, and qualification hardening. See the [observability Collector backlog](backlog.md#observability-collector-managed-by-deploy-agent).

The roadmap does not commit to a central control plane, tunnel management, container runtime, or multi-application operation.
