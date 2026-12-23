# Architecture decision records

ADRs record context, decision status, consequences, and links to requirements. Statuses are explicit:

- **Accepted**: a product or architectural principle adopted for the project; implementation details may remain unresolved.
- **Proposed**: a candidate implementation choice requiring validation or later acceptance.
- **Deferred**: intentionally postponed pending evidence or a later phase.
- **Superseded**: replaced by a later ADR; retained for history.

Implementation must read relevant ADRs first. This foundation establishes one ADR per requested decision. Proposed choices must not be silently treated as accepted.

## Index

| ADR | Title | Status |
|---|---|---|
| [0001](0001-pull-based-deployment.md) | Pull-based deployment | Accepted |
| [0002](0002-independent-single-application-setups.md) | Independent single-application setups | Accepted |
| [0003](0003-cross-platform-support.md) | Cross-platform support | Accepted |
| [0004](0004-runtime-provider-architecture.md) | Runtime provider architecture | Accepted |
| [0005](0005-universal-application-manifest.md) | Universal application manifest | Accepted |
| [0006](0006-separation-of-application-and-setup-configuration.md) | Separation of application and setup configuration | Accepted |
| [0007](0007-immutable-releases.md) | Immutable releases | Proposed |
| [0008](0008-persistent-reconciliation-state-machine.md) | Persistent reconciliation state machine | Proposed |
| [0009](0009-native-process-supervision.md) | Native process supervision | Accepted |
| [0010](0010-lifecycle-aware-http-reverse-proxy.md) | Lifecycle-aware HTTP reverse proxy | Proposed |
| [0011](0011-environment-resolution-and-injection.md) | Environment resolution and injection | Accepted |
| [0012](0012-encrypted-local-secret-store.md) | Encrypted local secret store | Accepted |
| [0013](0013-persistent-data-and-deployment-recovery.md) | Persistent data and deployment recovery | Accepted |
| [0014](0014-observability-and-opentelemetry.md) | Observability and OpenTelemetry | Accepted |
| [0015](0015-source-trust-and-execution-security.md) | Source trust and execution security | Accepted |
| [0016](0016-apache-2-0-licensing.md) | Apache-2.0 licensing | Accepted |
| [0017](0017-source-polling-and-artifact-acquisition.md) | Source polling and artifact acquisition | Proposed |
| [0018](0018-release-source-providers.md) | Release source providers | Proposed |
| [0019](0019-bitbucket-source-modes.md) | Bitbucket source modes | Proposed |
| [0020](0020-azure-devops-source-modes.md) | Azure DevOps source modes | Proposed |
| [0021](0021-polling-and-digest-trust.md) | Polling and digest trust | Proposed |
| [0022](0022-update-authorization-and-maintenance-windows.md) | Update authorization and maintenance windows | Accepted |
| [0023](0023-managed-opentelemetry-collector-deployment.md) | Managed OpenTelemetry Collector deployment | Accepted |
| [0024](0024-console-opentelemetry-collector.md) | Console OpenTelemetry Collector for debug evidence | Accepted |
| [0025](0025-local-otlp-endpoint-sinks.md) | Local OTLP endpoint with selectable sinks | Accepted |
| [0026](0026-application-process-resource-metrics.md) | Application process resource metrics | Accepted |
