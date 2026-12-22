# Managed OpenTelemetry Collector deployment model

Status: design accepted; implementation remains a separate issue.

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

The initial supported distribution should be selected by the configured
exporters, not by convenience. `otelcol` is smaller but has a narrower
component set; `otelcol-contrib` has broader third-party coverage and a larger
security and update surface. A custom distribution built with the Collector
builder can reduce that surface later, once the required receivers, processors,
exporters and authenticators are known. The design does not silently choose an
exporter or vendor backend.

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
