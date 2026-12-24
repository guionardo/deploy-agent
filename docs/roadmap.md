# Roadmap

1. Research and foundation: complete. Requirements, ADRs, threat model, and qualification plan are maintained in `docs/`.
2. Configuration and manifest validation: implemented. Schema compatibility and broader qualification remain open.
3. Core reconciler: implemented for durable state, immutable releases, configured pinned-source acquisition, verification, retention, and recovery records. Automatic discovery and trust rotation remain open.
4. Generic executable provider and native supervision: implemented. Native OS-service adapters are available; first-class platform qualification remains open.
5. Python/`uv` provider: implemented. Django/SQLite system qualification remains open; `uv` installation is optional future work.
6. Lifecycle-aware proxy, health gates, draining, and dynamic loopback ports: implemented. Broader system qualification remains open.
7. Encrypted secret store, platform protection, recovery, and rotation: implemented in the core path. Rotation and recovery qualification remain open.
8. Observability: local records, optional OTLP/HTTP publication, endpoint injection, an embedded loopback OTLP endpoint with `console` and `external` sinks, application process resource metrics, and the first setup-dedicated Collector lifecycle are implemented. Embedded endpoint qualification is covered by QS-025 and resource metrics qualification by QS-026; cross-platform managed Collector qualification remains open under QS-022. See the [observability Collector backlog](backlog.md#observability-collector-managed-by-deploy-agent).

The roadmap does not commit to a central control plane, tunnel management, container runtime, or multi-application operation.
