# Managed OpenTelemetry Collector deployment model

Status: lifecycle implemented; qualification artifacts pinned to `otelcol` v0.167.0.

## Recommendation

Keep an externally managed Collector as the default and fallback. Add an
opt-in setup-dedicated Collector mode for installations that need local
telemetry reception and cannot operate a separate observability service.

Do not make a host-shared Collector the first managed mode. It is efficient for
many applications, but it turns Deploy Agent into a multi-tenant Collector
orchestrator: routing, tenant isolation, shared upgrades, port ownership and
failure domains all become agent responsibilities. That is outside the
single-application setup boundary.

The first managed implementation should run one pinned native Collector
distribution per setup. The agent owns the child process, loopback endpoint,
readiness, bounded restart policy and shutdown. The application and the agent
send telemetry to the same local Collector, while the Collector owns signal
processing and export to the operator's observability suite.

## Comparison

| Model | Operational cost | Isolation | Portability | Recommendation |
|---|---|---|---|---|
| External Collector | Lowest; no child process or package lifecycle | Owned externally | Highest; works with any endpoint | Default and fallback |
| Host-shared Collector | Low per application, high coordination cost | Requires routing and tenant controls | Depends on host installation | Later, only with explicit multi-setup support |
| Setup-dedicated Collector | One process, config and resource budget per setup | Strongest practical boundary for one setup | Native binaries are available for supported OS/architectures | First managed mode |

Collector failure must be non-blocking by default. Local lifecycle JSONL remains
the durable evidence, application startup and release rollback continue, and
the proxy does not report the Collector as application readiness. A strict
telemetry policy may be a future opt-in, but it is not part of the first mode.

## Distribution and artifact policy

Use an official native distribution rather than bundling a Go runtime, Docker,
or a platform package manager into Deploy Agent. The official release project
publishes binaries and OS packages for multiple operating systems and
architectures. A setup must pin the exact Collector version, platform asset and
SHA-256 digest; download and verification reuse the existing release trust
boundary. The agent must never execute an unverified Collector artifact.

The first qualification uses the official core `otelcol` distribution at
`v0.167.0`. The minimum configuration needs the OTLP receiver, health check,
and debug exporter, so the core distribution is sufficient and avoids the
broader component and update surface of `otelcol-contrib`. A custom
distribution may be evaluated later once the required components are known.
The selected release is published by the
[official Collector releases repository](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.167.0).

The qualification pins these native assets and their SHA-256 digests:

| Platform | Asset | SHA-256 |
|---|---|---|
| Linux amd64 | `otelcol_0.167.0_linux_amd64.tar.gz` | `e8a6ff7207221f7db70772c3eb9fdacee8d90153c8809fb34cfc2bf3037b02b2` |
| Windows amd64 | `otelcol_0.167.0_windows_amd64.tar.gz` | `c6fc1269c202c9a9135912fba44e97433adc634a627eeeb9717e4b6043588b40` |
| macOS amd64 | `otelcol_0.167.0_darwin_amd64.tar.gz` | `ec5111d435d523905863ab0a399dac36e852bb290967d508103ccda69110c44f` |
| macOS arm64 | `otelcol_0.167.0_darwin_arm64.tar.gz` | `ba39677e0979803ea29252961bc8ba502031aa84c9efa3b568eb8b62dffc0e40` |

Downloads use the release URL pattern
`https://github.com/open-telemetry/opentelemetry-collector-releases/releases/download/v0.167.0/<asset>`.
The archive digest is checked before extraction and the extracted executable
digest is checked again by the deploy-agent Collector supervisor.

## Configuration and security boundary

The setup configuration should eventually select managed mode, the pinned
artifact, a setup-local Collector configuration template, the loopback bind
address, resource limits and restart policy. The Collector configuration is
not an application manifest and is not merged with `pyproject.toml` or another
runtime-native file.

The agent supplies only setup-scoped values to the Collector. Exporter
credentials and TLS material come from the setup secret store and are rendered
into a protected runtime configuration or supplied through the Collector's
supported environment/config providers. They must not appear in lifecycle
events, command arguments, process titles or diagnostics. The OTLP receiver
binds to loopback by default; exposing it to a LAN or WAN requires a separate,
explicit proxy and authentication decision.

The canonical injected application variable remains
`OTEL_EXPORTER_OTLP_ENDPOINT`. `OTEL_COLLECTOR_URL` may be supported as a
compatibility alias, but it must not create a second endpoint authority. An
explicit application or manifest value retains precedence over agent injection.

## Ownership and lifecycle

The application owns instrumentation and signal semantics. The Collector owns
OTLP reception, batching, retry, queueing, sampling and export. Deploy Agent
owns only the process boundary and setup integration:

1. verify the pinned Collector artifact and protected configuration;
2. start it on a setup-local loopback endpoint;
3. require only Collector process/readiness evidence for telemetry status;
4. inject the endpoint into the application when configured;
5. restart it with bounded backoff after unexpected exit;
6. stop it during setup shutdown and record sanitized lifecycle events.

Collector health and application health remain independent. Collector export
outages are observable warnings, not release activation failures, unless a
future explicit policy changes that default.

## Deferred decisions

- the minimum supported Collector distribution and component allowlist;
- the exact setup configuration shape and config templating mechanism;
- resource-limit fields and platform-specific enforcement;
- the readiness probe and local endpoint allocation strategy;
- exporter-specific authentication and TLS rotation;
- host-shared mode and multi-setup routing;
- custom distribution builds and their reproducible build pipeline.

These decisions belong to the implementation issue and must not be inferred by
the first managed-mode prototype.

## Sources

- [OpenTelemetry Collector distributions](https://opentelemetry.io/docs/collector/distributions/)
- [Collector configuration](https://opentelemetry.io/docs/collector/configuration/)
- [Collector binary installation](https://opentelemetry.io/docs/collector/install/binary/)
- [Official Collector releases](https://github.com/open-telemetry/opentelemetry-collector-releases)
