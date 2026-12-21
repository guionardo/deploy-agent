# ADR-0021: Polling and digest trust

- Status: Proposed
- Date: 2026-12-21
- Requirements: [REQ-001](../requirements.md#product-requirements), [REQ-007](../requirements.md#product-requirements)

## Context

Configured source providers can acquire an artifact during `reconcile`, but
automatic polling is not implemented. Polling a mutable selector such as
`latest` creates a trust problem: discovering a different release is not proof
that the release is authorized for activation. The current setup-local
`source.sha256` is the operator-controlled authorization pin.

## Decision

Future polling must separate discovery from authorization and activation:

- a poll may discover and record a candidate release identity, tag or version,
  and remote metadata without changing the active release;
- a candidate may be acquired only when its digest matches the setup-local
  authorization pin or a later, explicitly accepted trust policy;
- a changed digest, missing digest, mutable-selector response, or unavailable
  source must leave the active release untouched;
- polling must be idempotent for an unchanged authorized digest and must not
  repeatedly download or announce the same candidate;
- no provider response body, token, or untrusted checksum may be used as
  authorization evidence.

The first polling implementation should therefore support the existing local
digest pin and report a mismatched candidate as pending authorization. Automatic
digest rotation, signatures, and publisher-key trust require a separate
decision before they can authorize activation.

## Consequences

Polling can safely observe `latest` without silently deploying it, but a fully
automatic update flow requires an explicit operator-controlled mechanism for
updating the trusted digest or accepting a stronger verification policy. The
agent remains useful with immutable selectors and manually updated pins while
that policy is unresolved.

## Qualification

Test unchanged candidates, changed candidates, missing or conflicting digests,
source outages, interrupted discovery, credential redaction, repeated polling,
and recovery with an active release on Linux, Windows, and macOS. Verify that
no mismatched candidate reaches preparation or activation.

## References

- [ADR-0015: Source trust and execution security](0015-source-trust-and-execution-security.md)
- [ADR-0017: Source polling and artifact acquisition](0017-source-polling-and-artifact-acquisition.md)
- [ADR-0018: Release source providers](0018-release-source-providers.md)
