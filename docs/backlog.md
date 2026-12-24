# Backlog

This backlog captures ideas that require design and qualification before implementation.

## Remote release source and polling

Status: Pinned polling implemented; automatic discovery proposed

Related: [REQ-001](requirements.md), [ADR-0001](adr/0001-pull-based-deployment.md), [ADR-0017](adr/0017-source-polling-and-artifact-acquisition.md)

Polling must follow the trust boundary in [ADR-0021](adr/0021-polling-and-digest-trust.md): discovery is not authorization, and a changed remote digest cannot be activated until an explicit trust policy accepts it.

The agent now supports outbound source providers that acquire an explicitly
selected artifact during `reconcile`, download it into private staging, verify
its digest, and leave the active release untouched when the source is
unavailable or the artifact is invalid. `reconcile --watch` can repeat this
operation for the locally authorized digest. Automatic discovery and trust
rotation for a changed remote release remain future work.

The provider protocol is defined in [ADR-0018](adr/0018-release-source-providers.md).
The implemented adapters are GitHub Releases, GitLab Releases, Gitea Releases,
Bitbucket downloads and tagged repository artifacts, Azure Repos tagged files,
Azure Artifacts NuGet packages, and direct HTTP. The implementation keeps
acquisition separate from preparation and activation, retains the offline
local-artifact path, and avoids restarting an unchanged release.

Bitbucket requires a separate source-mode decision because Bitbucket Cloud
provides repository downloads and tags rather than a release resource. See
[ADR-0019](adr/0019-bitbucket-source-modes.md); do not map an unversioned
download collection to the `latest` release selector.

Azure DevOps also requires a separate source-mode decision: pipeline Releases
describe deployment executions, while Azure Repos and Azure Artifacts provide
the bytes to acquire. See [ADR-0020](adr/0020-azure-devops-source-modes.md).

## Observability Collector managed by Deploy Agent

Status: Embedded local endpoint, process resource metrics, and first managed lifecycle implemented; `otelcol` v0.167.0 qualification artifacts pinned

Related: [REQ-014](requirements.md), [ADR-0014](adr/0014-observability-and-opentelemetry.md), [ADR-0023](adr/0023-managed-opentelemetry-collector-deployment.md), [ADR-0025](adr/0025-local-otlp-endpoint-sinks.md), [OpenTelemetry Collector](https://github.com/open-telemetry/opentelemetry-collector)

### Context

Some applications already emit OpenTelemetry logs, metrics, and traces. They commonly use the standard `OTEL_EXPORTER_OTLP_ENDPOINT` environment variable, or an application-specific equivalent such as `OTEL_COLLECTOR_URL`. Deploy Agent could provide an OpenTelemetry Collector instance that receives application telemetry and exports it to the operator's observability suite. Deploy Agent lifecycle events could use the same telemetry path.

### Responsibility boundary

Deploy Agent would own:

- Collector lifecycle, version pinning, readiness, restart policy, and shutdown.
- Setup-scoped endpoint injection into the application environment.
- The optional embedded loopback OTLP endpoint, including external forwarding
  and redacted console output modes.
- Collector configuration references, credentials, and TLS material through the secret store.
- Sanitized lifecycle and deployment events.
- A non-blocking policy when telemetry export is unavailable.

The Collector would own:

- OTLP reception and processing pipelines for logs, metrics, and traces beyond
  the embedded endpoint's bounded forwarding or debug output.
- Batching, retry, queueing, sampling, and export to the observability suite.
- Signal-specific processing and exporter configuration.

Applications remain responsible for their own instrumentation and signal
semantics. The embedded console sink parses OTLP payloads only to produce
bounded, redacted debug output; it is not a general telemetry processor and
does not require an OpenTelemetry SDK in every runtime provider.

### Deployment models to evaluate

1. External Collector: the setup points at an operator-managed endpoint. This has the smallest agent scope and is the preferred fallback.
2. Host-shared Collector: one Collector serves multiple setups with routing and tenant isolation. This reduces resource use but requires ownership, routing, and upgrade coordination.
3. Setup-dedicated Collector: each setup owns a Collector instance and endpoint. This improves isolation but increases CPU, memory, ports, and upgrade overhead.

The embedded endpoint model is implemented for application telemetry through
`[observability.otlp]`: `console` prints sanitized OTLP output to the agent log,
`external` forwards to a configured Collector, and both sinks can be selected
for fan-out. The external endpoint
model is also implemented for sanitized lifecycle logs through
the optional setup-local `[observability].endpoint` setting. A managed Collector
should be added only when its operational benefits justify the additional
process and configuration surface. The accepted recommendation is documented
in [ADR-0023](adr/0023-managed-opentelemetry-collector-deployment.md): use an
external Collector by default and make setup-dedicated native Collector
management the first managed mode. Host-shared management remains deferred.
The embedded endpoint is qualified by QS-025 and application process resource
metrics by QS-026. The managed Collector lifecycle is covered by QS-022. The
first qualification uses the official core `otelcol` v0.167.0 assets and
pinned digests documented in the [managed Collector design](research/otel-collector-managed.md);
exporter-specific configuration, resource limits and TLS/secret rotation remain
separate work.

The optional `observability.inject-endpoint` setting can pass the selected local
or configured endpoint to the application as `OTEL_EXPORTER_OTLP_ENDPOINT`;
explicit manifest or CLI values take precedence. Collector lifecycle management
remains separate.

### Implementation decisions still open

- The minimum supported Collector distribution and component allowlist.
- Resource-limit fields and platform-specific enforcement.
- How endpoint authentication, TLS, tenant routing, and secret rotation are configured.
- Whether agent events use OTLP logs, traces, metrics, or a dedicated event schema.
- Queue and retry bounds when the observability suite is unavailable.
- The custom distribution build and reproducibility policy, if needed.

The host-shared model, strict telemetry gating, and a bundled runtime are
deferred by ADR-0023 rather than being implementation requirements.

### Qualification

QS-025 covers the embedded endpoint's dynamic loopback port, JSON/protobuf
ingestion, console redaction, external forwarding, bounded requests, and clean
shutdown. QS-026 covers application CPU, resident memory, uptime, and restart
metrics in the automated Linux E2E workflow. Add Linux, Windows, and macOS tests
for the managed Collector's
startup, readiness, restart, endpoint injection, shutdown, export failure,
secret redaction, and resource limits under QS-022. Verify that application
deployment and rollback continue when telemetry export is unavailable, while
local sanitized lifecycle records remain available.


## Optional `uv` installation

Status: Proposed

The Python/`uv` provider currently requires `uv` to be installed by the operator and validates its availability before starting. A future workflow improvement may offer opt-in installation or provisioning.

### Open decisions

- Whether installation is agent-managed, setup-managed, or delegated to the operator.
- How to pin and verify the `uv` version and distribution integrity.
- Which installation strategy is supported on Linux, Windows, and macOS.
- Whether network access, proxy configuration, and offline installation are supported.
- How upgrades, rollback, permissions, and uninstall behavior are handled.
- Whether failure blocks deployment or leaves the existing release active.

## Fast Go CI tooling with VXC

Status: Proposed

The project can evaluate [VXC](https://vxc.versatile.sh/) as an optimized Go
linting and test-selection tool. The current workflow does not run
`golangci-lint`, so `vxlint` should be treated as a quality and feedback
improvement rather than an immediate replacement for an existing slow step.

### Adoption constraints

- Keep `go vet`, `go test -race ./...`, and the Windows job as authoritative
  checks.
- Pilot `vxlint` on Linux first, with macOS evaluation only if the runner and
  release support are stable; VXC currently has no Windows release.
- Consider `vxtest` only as an optional fast PR feedback path while it remains
  in preview; it must not replace the full test matrix.
- Pin the tool or official Action to an immutable version and preserve
  checksum verification.

### Qualification

Compare findings against the repository's existing checks, measure cold and
warm CI durations on all supported runners, verify cache behavior, and confirm
that a deliberately introduced lint or test failure is still reported before
making VXC a required gate.
