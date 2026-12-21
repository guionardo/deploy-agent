# ADR-0017: Source polling and artifact acquisition

- Status: Proposed
- Date: 2026-12-20
- Requirements: [REQ-001](../requirements.md#product-requirements)

## Context

The agent must update a customer host without requiring inbound administrative
access. The current implementation accepts a locally supplied, verified
artifact and can acquire one from a configured outbound source provider during
reconciliation. It does not yet poll a source on a schedule.

The distribution mechanism must remain independent of application language,
runtime provider and hosting platform. It also cannot treat a mutable tag,
filename or successful download as proof that the artifact is authorized.

## Decision

Define acquisition as a separate boundary before preparation and activation.
The first remote-source implementation should use outbound HTTPS and a
provider interface that returns an immutable artifact reference plus the
expected digest. The existing local-artifact path remains supported for
offline operation and recovery.

The acquisition boundary must:

- authenticate the source according to setup-local policy;
- download into a private temporary location with bounded size, timeout and
  retry policy;
- verify the expected digest before moving the artifact into setup-scoped
  staging;
- preserve the previous active release when source access or verification
  fails;
- record source identity, digest, attempt and outcome without logging
  credentials or response bodies;
- make polling idempotent so an unchanged release does not trigger another
  preparation or lifecycle restart.

The provider protocol and common acquisition policy are implemented for the
currently supported adapters. The polling schedule, source discovery policy
and whether signatures are required in addition to a trusted digest remain
proposed. Provider-specific APIs stay behind the source adapter boundary and
are not part of the runtime lifecycle contract.

## Consequences

This boundary permits a later HTTP, object-storage or repository provider
without coupling the reconciler to one distribution service. It adds local
state for polling and download recovery, outbound credential handling and
network failure scenarios. A source outage must leave the active application
untouched, but delayed updates are an expected consequence of the pull model.

## Qualification

Extend [QS-006](../qualification.md) and [QS-007](../qualification.md) with
successful polling, unchanged-source idempotence, digest mismatch, interrupted
download, source timeout, retry exhaustion, offline recovery and credential
redaction on Linux, Windows and macOS.

## References

- [ADR-0001: Pull-based deployment](0001-pull-based-deployment.md)
- [ADR-0015: Source trust and execution security](0015-source-trust-and-execution-security.md)
