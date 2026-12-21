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

Status: External endpoint implemented; managed Collector proposed

Related: [REQ-014](requirements.md), [ADR-0014](adr/0014-observability-and-opentelemetry.md), [OpenTelemetry Collector](https://github.com/open-telemetry/opentelemetry-collector)

### Context

Some applications already emit OpenTelemetry logs, metrics, and traces. They commonly use the standard `OTEL_EXPORTER_OTLP_ENDPOINT` environment variable, or an application-specific equivalent such as `OTEL_COLLECTOR_URL`. Deploy Agent could provide an OpenTelemetry Collector instance that receives application telemetry and exports it to the operator's observability suite. Deploy Agent lifecycle events could use the same telemetry path.

### Responsibility boundary

Deploy Agent would own:

- Collector lifecycle, version pinning, readiness, restart policy, and shutdown.
- Setup-scoped endpoint injection into the application environment.
- Collector configuration references, credentials, and TLS material through the secret store.
- Sanitized lifecycle and deployment events.
- A non-blocking policy when telemetry export is unavailable.

The Collector would own:

- OTLP reception for logs, metrics, and traces.
- Batching, retry, queueing, sampling, and export to the observability suite.
- Signal-specific processing and exporter configuration.

Applications would remain responsible for their own instrumentation and signal semantics. Deploy Agent must not parse application telemetry or require an OpenTelemetry SDK in every runtime provider.

### Deployment models to evaluate

1. External Collector: the setup points at an operator-managed endpoint. This has the smallest agent scope and is the preferred fallback.
2. Host-shared Collector: one Collector serves multiple setups with routing and tenant isolation. This reduces resource use but requires ownership, routing, and upgrade coordination.
3. Setup-dedicated Collector: each setup owns a Collector instance and endpoint. This improves isolation but increases CPU, memory, ports, and upgrade overhead.

The external endpoint model is implemented for sanitized lifecycle logs through
the optional setup-local `[observability].endpoint` setting. A managed Collector
should be added only when its operational benefits justify the additional
process and configuration surface.

The optional `observability.inject-endpoint` setting can pass the configured
endpoint to the application as `OTEL_EXPORTER_OTLP_ENDPOINT`; explicit manifest
or CLI values take precedence. Collector lifecycle management remains separate.

### Open decisions

- Whether the managed mode is host-shared or setup-dedicated.
- Whether to distribute a native Collector binary, use a bundled runtime, or require an external installation.
- Which Collector version and distribution policy are supported.
- Whether the canonical injected variable is `OTEL_EXPORTER_OTLP_ENDPOINT`, with `OTEL_COLLECTOR_URL` as a compatibility alias.
- How endpoint authentication, TLS, tenant routing, and secret rotation are configured.
- Whether agent events use OTLP logs, traces, metrics, or a dedicated event schema.
- Queue and retry bounds when the observability suite is unavailable.
- Whether collector failure can ever block application activation. The default should be no.
- How collector health and application health are reported independently.

### Qualification

Add Linux, Windows, and macOS tests for collector startup, readiness, restart, endpoint injection, shutdown, export failure, secret redaction, and resource limits. Verify that application deployment and rollback continue when telemetry export is unavailable, while local sanitized lifecycle records remain available.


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
