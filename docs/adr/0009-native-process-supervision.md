# ADR-0009: Native process supervision

- Status: Accepted
- Requirements: [REQ-009](../requirements.md#product-requirements)

## Context

The agent must supervise applications without requiring a container runtime.

## Decision

Use native process supervision and OS service integration where appropriate. The
runtime-agnostic lifecycle core remains independent from the host service
manager. The `service` CLI uses the `kardianos/service` adapter to register and
control the current deploy-agent executable on systemd, Windows Service Control
Manager, or launchd. The registered command is setup-scoped and starts
`serve --active`; service registration never changes application release state.

The default installation is a system service and therefore requires the host's
administrator/root permission. `--user` requests a per-user service where the
platform supports it, and `--user-name` makes the requested service account
explicit for managers that support account selection. The service name is
`deploy-agent-<setup-name>`, and its working directory is the directory that
contains the setup file. Host managers own service logs and host-level restart
behavior; deploy-agent owns application readiness, lifecycle transitions,
rollback, and release recovery.

## Consequences

The product depends on platform-specific lifecycle semantics and must handle orphan processes, signal differences, job objects, and service identities.

## Qualification

[QS-001](../qualification.md), [QS-010](../qualification.md), and [QS-011](../qualification.md).

Manual qualification must record the OS version, service manager, identity,
install/start/stop/restart/uninstall results, log location, clean shutdown,
crash recovery, and upgrade behavior on Linux/systemd, Windows/SCM, and
macOS/launchd. Installation failure must leave the active release and its
recovery records unchanged.
