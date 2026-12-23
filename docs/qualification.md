# Qualification strategy

These are future scenarios, not completed tests. A result must identify platform, version, inputs, evidence, and outcome.

The execution procedure for the system-level scenarios is maintained in the
[cross-platform qualification runbook](qualification-runbook.md). The runbook
is intentionally separate from automated tests because crash, reboot, service
identity, and host-manager behavior require disposable hosts and operator
evidence.

| ID | Scenario | Level | Requirements |
|---|---|---|---|
| QS-001 | Install, start, upgrade, and recover on Linux, Windows, and macOS. | System/manual | REQ-003, REQ-009 |
| QS-002 | Run a generic executable through a provider contract. | Integration | REQ-004, REQ-005 |
| QS-003 | Prepare Python with `uv`, inject environment, and run Django. | System | REQ-004, REQ-011 |
| QS-004 | Run two independent setups on one host. | System | REQ-002, REQ-006 |
| QS-005 | Install the same repository twice with separate state and secrets. | System | REQ-002 |
| QS-006 | Pull and verify a configured release source with no inbound administrative access; cover each supported provider and local-artifact fallback. | Integration/system | REQ-001, REQ-007 |
| QS-007 | Handle provider outages, network unavailability, failed downloads, digest mismatches and recovery. | Integration | REQ-001, REQ-008 |
| QS-008 | Resume after agent crash and host reboot. | System | REQ-008, REQ-009 |
| QS-009 | Handle failed dependency preparation, migration, health check, and activation; retain bounded rollback releases without deleting active or recovery-referenced data. | System/manual | REQ-007, REQ-008, REQ-013 |
| QS-010 | Restart a crashed process and avoid orphan processes. | Integration/system | REQ-009 |
| QS-011 | Detect service and process identity failures. | System/manual | REQ-009 |
| QS-012 | Manage environment values and secrets through setup-scoped CLI commands, reject secret-value disclosure, and resolve configuration, dotenv, and secret revisions safely. | Integration | REQ-006, REQ-011, REQ-012 |
| QS-013 | Rotate, back up, restore, and recover secrets. | System/manual | REQ-012 |
| QS-014 | Serialize concurrent administrative operations and reject unauthorized IPC. | Integration/system | REQ-015 |
| QS-015 | Allocate explicit and dynamic loopback ports, inject the selected `PORT`, and report conflicts. | Integration | REQ-010 |
| QS-016 | Drain HTTP requests while switching healthy releases. | System/manual | REQ-010 |
| QS-017 | Back up and recover SQLite while distinguishing app rollback from data recovery. | System/manual | REQ-013 |
| QS-018 | Verify correlated local lifecycle records with export disabled, enabled and offline. Check redaction, failed and successful operations, endpoint injection precedence, and no duplicate events when a configured source is reconciled repeatedly. | Integration | REQ-014 |
| QS-019 | Verify Apache-2.0 notices and dependency attribution. | Manual | REQ-016 |
| QS-020 | Exercise disabled, required and advisory checks on deployment and reconfiguration. Simulate database and broker timeouts, missing paths, denied reads or writes and low disk space. Verify switch decisions, safe probe cleanup, redacted outage and recovery events and no restart loop. | Integration/system | REQ-010, REQ-014 |
| QS-021 | Verify manual, prompt and automatic update policies, candidate approval binding, headless prompt behavior, maintenance windows, explicit overrides, failed gates, rollback preservation and recovery after restart. | Integration/system | REQ-001, REQ-007, REQ-017 |
| QS-022 | Qualify the setup-dedicated OpenTelemetry Collector: artifact digest verification, loopback readiness, bounded restart, shutdown, endpoint injection, redaction and non-blocking failure on Linux, Windows and macOS. | System/manual | REQ-014 |
| QS-023 | Build and deploy the public FastAPI example, verify the `{"message":"Hello World"}` response through the lifecycle-aware proxy, verify readiness on `/health`, and retain lifecycle evidence. | Integration | REQ-001, REQ-004, REQ-010, REQ-014 |
| QS-024 | Qualify the optional console OpenTelemetry Collector: startup, console output, external endpoint precedence, endpoint injection fallback, redaction, non-blocking failure, bounded restart and shutdown. | Integration/system | REQ-014 |
| QS-025 | Qualify the embedded loopback OTLP endpoint in console, external, and fan-out modes: dynamic port injection, JSON and protobuf ingestion, redaction, bounded requests, forwarding, sink failure isolation, and clean shutdown. | Integration | REQ-014 |
| QS-026 | Qualify optional application process resource metrics: CPU, resident memory, uptime, restart count, OTLP sink delivery, process-exit shutdown, and absence of command-line, environment, or secret values on Linux, Windows, and macOS. | Integration/system | REQ-014 |

Unit tests should cover parsing, validation, state transitions, path safety, policy decisions, and redaction. Integration tests should cover providers, process supervision, IPC, proxy behavior, and secret-store adapters. System tests should use real OS service/process behavior on all three platforms. Manual qualification covers recovery, privilege boundaries, migrations, and operator-visible evidence.
