# Roadmap

1. Research and foundation: complete. Requirements, ADRs, threat model, and qualification plan are maintained in `docs/`.
2. Configuration and manifest validation: implemented. Schema compatibility and broader qualification remain open.
3. Core reconciler: implemented for durable state, immutable releases, configured pinned-source acquisition, verification, retention, and recovery records. Automatic discovery and trust rotation remain open.
4. Generic executable provider and native supervision: implemented. Native OS-service adapters are available; first-class platform qualification remains open.
5. Python/`uv` provider: implemented. Django/SQLite system qualification remains open; `uv` installation is optional future work.
6. Lifecycle-aware proxy, health gates, draining, and dynamic loopback ports: implemented. Broader system qualification remains open.
7. Encrypted secret store, platform protection, recovery, and rotation: implemented in the core path. Rotation and recovery qualification remain open.
8. Observability: local records, optional OTLP/HTTP publication, and endpoint injection are implemented. The managed Collector model is accepted in [ADR-0023](adr/0023-managed-opentelemetry-collector-deployment.md); lifecycle, packaging, OS-service integration, and qualification remain open. See the [observability Collector backlog](backlog.md#observability-collector-managed-by-deploy-agent).

The roadmap does not commit to a central control plane, tunnel management, container runtime, or multi-application operation.
