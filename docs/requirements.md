# Requirements

Requirement IDs are stable. A requirement is not a claim that implementation or qualification already exists.

## Product requirements

| ID | Requirement | Qualification | ADRs |
|---|---|---|---|
| REQ-001 | Pull authorized application releases without inbound administrative access. | QS-006, QS-007 | [ADR-0001](adr/0001-pull-based-deployment.md), [ADR-0015](adr/0015-source-trust-and-execution-security.md) |
| REQ-002 | Support one independent setup per deployed application and multiple setups on one host. | QS-004, QS-005 | [ADR-0002](adr/0002-independent-single-application-setups.md) |
| REQ-003 | Treat Linux, Windows, and macOS as first-class platforms. | QS-001 | [ADR-0003](adr/0003-cross-platform-support.md) |
| REQ-004 | Keep the core runtime-agnostic and support runtime providers. | QS-002, QS-003 | [ADR-0004](adr/0004-runtime-provider-architecture.md) |
| REQ-005 | Define a universal `deploy-agent.toml` application manifest. | QS-002, QS-003 | [ADR-0005](adr/0005-universal-application-manifest.md) |
| REQ-006 | Separate application manifest from local `setup.toml` configuration. | QS-004, QS-012 | [ADR-0006](adr/0006-separation-of-application-and-setup-configuration.md) |
| REQ-007 | Prepare and activate releases without making partial release trees active. | QS-006, QS-009 | [ADR-0007](adr/0007-immutable-releases.md) |
| REQ-008 | Persist reconciliation state and recover from interrupted operations. | QS-008, QS-009 | [ADR-0008](adr/0008-persistent-reconciliation-state-machine.md) |
| REQ-009 | Supervise application processes natively on all first-class platforms. | QS-010, QS-011 | [ADR-0009](adr/0009-native-process-supervision.md) |
| REQ-010 | Provide lifecycle-aware HTTP proxying, application health checks, optional dependency checks, and request draining. | QS-015, QS-016, QS-020 | [ADR-0010](adr/0010-lifecycle-aware-http-reverse-proxy.md) |
| REQ-011 | Resolve and inject environment variables and dotenv files safely. | QS-003, QS-012 | [ADR-0011](adr/0011-environment-resolution-and-injection.md) |
| REQ-012 | Store local secrets encrypted and support rotation and recovery. | QS-013 | [ADR-0012](adr/0012-encrypted-local-secret-store.md) |
| REQ-013 | Separate application rollback from persistent-data recovery. | QS-009, QS-017 | [ADR-0013](adr/0013-persistent-data-and-deployment-recovery.md) |
| REQ-014 | Log lifecycle transitions and outcomes locally and support optional event publication through observability, including OpenTelemetry. | QS-018, QS-020 | [ADR-0014](adr/0014-observability-and-opentelemetry.md) |
| REQ-015 | Authenticate and authorize local administrative requests. | QS-014 | [ADR-0015](adr/0015-source-trust-and-execution-security.md) |
| REQ-016 | Distribute the project under Apache-2.0. | QS-019 | [ADR-0016](adr/0016-apache-2-0-licensing.md) |
| REQ-017 | Authorize release updates through explicit policy and optional maintenance windows without activating an unapproved candidate. | QS-021 | [ADR-0022](adr/0022-update-authorization-and-maintenance-windows.md) |

## Non-goals for this PR

No functional Go implementation, runtime installation, production deployment, custom cryptography, central management server, tunnel management, multi-application agent, speculative package scaffolding, or unnecessary dependency is included.
