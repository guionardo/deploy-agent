# Cross-platform qualification runbook

This runbook turns the system-level scenarios in `qualification.md` into
repeatable manual checks. It is a procedure, not evidence of execution. Each
run must record the exact platform, OS version, deploy-agent version, commit,
setup manifest, release identifiers, commands, timestamps, evidence paths, and
outcome.

## Safety and isolation

Run every scenario against a disposable temporary root and a test application.
Never point the runbook at a production setup, production service account,
production port, or production data directory. Before a destructive step,
record the active release and recovery references. After the scenario, remove
only the temporary root and any service registration created by the run.

Use one evidence directory per scenario:

```text
qualification-evidence/<date>/<platform>/<scenario-id>/
  metadata.txt
  commands.txt
  lifecycle-events.jsonl
  service-logs.txt
  process-list.txt
  outcome.md
```

`metadata.txt` must include the OS version, architecture, deploy-agent version,
commit, runtime provider, setup name, and test release IDs. `outcome.md` must
state pass/fail, observed behavior, deviations, and links to the captured
artifacts. Secrets and tokens must never be copied into evidence.

## Platform matrix

Run each applicable scenario on all three first-class platforms and record the
actual host version:

| Platform | Native service manager | Service log source | Process evidence |
|---|---|---|---|
| Linux | systemd | journal for the setup service | `ps` and process-group inspection |
| Windows | Service Control Manager | Event Viewer/service log configured for the run | Task Manager or `Get-Process` |
| macOS | launchd | unified log or launchd job log configured for the run | `ps` and process-tree inspection |

The run is incomplete if a platform cannot be tested. Record `blocked` with the
reason and the missing host evidence instead of treating a local unit test as a
platform result.

## Scenarios

### QF-01 — interrupted staging and preparation

Maps to QS-007 and QS-009.

1. Create a disposable setup with a known active release and a second test
   artifact. Start staging or preparation and terminate the agent during the
   file-copy or preparation phase.
2. Restart the agent and run the normal reconciliation command.
3. Verify that the incomplete tree is not active, the previous active release
   remains runnable, and a subsequent clean attempt can recover.

Evidence: staging directory listing, lifecycle events, active-release marker,
process output, and the recovery result.

### QF-02 — agent crash and host reboot

Maps to QS-008 and QS-011.

1. Install the disposable setup with `deploy-agent service install` and record
   the selected identity and service name.
2. Start the service, verify readiness, then terminate the agent process
   without using the service manager.
3. Confirm service-manager recovery. Reboot the host, wait for the service to
   return, and verify the same healthy release and proxy endpoint.

Evidence: service installation output, service status before/after crash and
reboot, service logs, lifecycle events, readiness response, and process list.

### QF-03 — crashed child and orphan prevention

Maps to QS-010 and QS-011.

1. Use a test application that spawns a child process and exposes a readiness
   endpoint.
2. Kill the child and then the parent at separate points in the run.
3. Verify that the configured restart budget is honored, the proxy reports
   maintenance while the application is not ready, and no process from the
   retired release remains after stop or rollback.

Evidence: process-tree snapshots before/after each kill, restart events,
restart count, proxy responses, and final process list.

### QF-04 — readiness, draining, and rollback

Maps to QS-009 and QS-016.

1. Run release A with a request that remains open and release B with a distinct
   response marker.
2. Reconcile B and observe readiness, proxy switching, and draining of A.
3. Make B fail a readiness or activation gate and repeat the update.
4. Verify that A remains active after the failed attempt and that no request is
   routed to an unready release.

Evidence: request timestamps and markers, readiness probes, lifecycle events,
active-release state, and retained release listing.

### QF-05 — dependency failure and recovery

Maps to QS-020.

1. Configure required and advisory checks for a disposable database, broker or
   TCP endpoint, and filesystem path.
2. Run with all checks healthy, then separately stop or deny each dependency.
3. Verify the required/advisory decision, sanitized outage and recovery events,
   no restart loop caused by a dependency-only outage, and successful recovery
   after the dependency is restored.

Evidence: check configuration, dependency state transitions, redacted event
records, restart count, proxy behavior, and recovery result.

### QF-06 — retained releases and recovery references

Maps to QS-009.

1. Prepare more releases than `update.retain-releases` and mark one release as
   active, one as candidate, and one as referenced by recovery metadata.
2. Run the normal cleanup path.
3. Verify that the active, candidate, and recovery-referenced releases remain,
   while only eligible old releases are removed.

Evidence: release directory listing before/after, retention configuration,
recovery record, and cleanup events.

### QF-07 — service identity and installation failure

Maps to QS-011.

1. Install once as a system service and once as a per-user service where the
   platform supports it; record the effective identity.
2. Attempt to install or start with an invalid working directory, unavailable
   service account, or insufficient permission in the disposable setup.
3. Verify that the failure is visible in the service manager, the application
   release and recovery records are unchanged, and a later corrected install
   can start normally.

Evidence: identity output, service definition, manager logs, setup state before
and after, and corrected retry result.

### QF-08 — SQLite data backup and recovery

Maps to QS-017.

1. Configure `[data]` with a disposable SQLite path and a small
   `retain-backups` value, then create representative data.
2. Run `deploy-agent data backup --setup setup.toml` before a test migration
   or other destructive change. Verify the snapshot, metadata and
   `data_backup` event.
3. Change the disposable database, then run
   `deploy-agent data restore --setup setup.toml --backup PATH` without
   `--yes`; verify that the command refuses to replace the database. Repeat
   with `--yes` while the application is stopped or in maintenance mode.
4. Corrupt a disposable copy and verify that integrity validation fails and
   the current database remains unchanged. Create more backups than the
   retention count and verify that recovery-referenced snapshots remain.

Evidence: setup data configuration, backup and recovery paths, SQLite query
results before and after restore, lifecycle events, and retained snapshot
listing.

### QF-09 — managed OpenTelemetry Collector lifecycle

Maps to QS-022.

1. On a disposable setup, configure `[observability.collector]` with a local
   Collector executable, its trusted SHA-256, a loopback OTLP endpoint and a
   loopback readiness URL. Record the executable path, digest source and
   Collector version in `metadata.txt`.
2. Start the application with endpoint injection enabled. Verify that the
   Collector and application have independent readiness evidence, the
   application receives `OTEL_EXPORTER_OTLP_ENDPOINT`, and lifecycle events
   reach the local Collector without exposing credentials or telemetry bodies.
3. Replace the configured executable with a different file and verify that the
   digest mismatch prevents Collector startup while the application can still
   activate. Restore the trusted executable and repeat the startup check.
4. Stop the Collector or make its readiness endpoint unavailable. Verify the
   bounded restart attempts, `collector_start_failed` or equivalent sanitized
   events, continued application service, and clean shutdown of both processes.

Run this scenario independently on Linux, Windows and macOS. Record the
Collector process identity, endpoint binding, restart count, application
readiness, lifecycle events and final process list. Do not copy Collector
configuration secrets, exporter tokens, request bodies or response payloads
into evidence.

### QF-10 — minimal API end-to-end deployment

Maps to QS-023.

The automated workflow uses the public
[`deploy-agent-example`](https://github.com/guionardo/deploy-agent-example)
FastAPI application. To repeat it locally, create a ZIP containing its
`main.py`, `README.md`, `pyproject.toml`, `uv.lock`, and `deploy-agent.toml`, calculate the
artifact SHA-256, and place that digest in a setup-local `[source]` section.
Run `validate`, `reconcile --artifact`, and `prepare`; select the path printed
by `release list`; then run `serve --release` with `--port 0` and a loopback
proxy listener. Verify `GET /health` is ready, `GET /` returns
`{"message":"Hello World"}`, and the setup-scoped `events.jsonl` contains
`process_active`. Preserve the workflow log, the application's `service.log`,
the response captures, process snapshots, and the lifecycle directory as
evidence. Stop the agent with an interrupt and verify the child process exits.

The first automated qualification is Linux-only. Windows and macOS execution
remain separate platform qualification work and must not be inferred from this
workflow result.

### QF-11 — console OpenTelemetry Collector

Maps to QS-024.

Configure `[observability.console-collector]` with a disposable verified
Collector and a loopback OTLP endpoint whose pipeline uses the console/debug
exporter. Start the application with `inject-endpoint = true` and no external
endpoint; verify that `OTEL_EXPORTER_OTLP_ENDPOINT` resolves to the console
Collector endpoint and that sanitized lifecycle or application telemetry is
visible in the deploy-agent console/log. Repeat with an external endpoint and
verify that the external endpoint remains authoritative for application
injection while lifecycle events are published to both distinct destinations.

Stop the console Collector or make its readiness URL unavailable. Verify the
bounded restart attempts, `console_collector_start_failed` or equivalent
sanitized event, continued application readiness, and clean shutdown. Capture
the Collector console output, deploy-agent log, lifecycle JSONL, process list
and final release state. Confirm that no secret, token, request body or raw
response appears in the evidence.

### QF-12 — application resource metrics

Maps to QS-026.

Enable `[observability.resources]` with the embedded console sink and deploy a
running application through the existing E2E workflow. Exercise a successful
request and an application error, then wait for at least one metrics export.
Verify that the console output contains the application CPU, resident-memory,
and uptime metric names, and retain that filtered output as evidence.

Stop the agent and verify that the application process and metrics sampler exit
cleanly. Confirm that the evidence contains no command line, environment value,
secret, request body, or raw response.

The E2E qualification also terminates the application process once, verifies
that readiness returns, and checks that `deploy_agent.application.restart.count`
is exported with a positive value.

## Completion checklist

- [ ] Every scenario has a metadata file and outcome.
- [ ] Linux, Windows, and macOS results are recorded separately.
- [ ] No production path, credential, or secret value appears in evidence.
- [ ] Active and recovery-referenced releases were verified before cleanup.
- [ ] Failed scenarios include the first failing artifact and a follow-up issue.
- [ ] QF-09 records Collector and application health independently on all supported platforms.
