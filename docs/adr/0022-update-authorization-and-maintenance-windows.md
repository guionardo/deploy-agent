# ADR-0022: Update authorization and maintenance windows

- Status: Accepted
- Date: 2026-12-22
- Requirements: [REQ-001](../requirements.md#product-requirements), [REQ-017](../requirements.md#product-requirements)

## Context

Configured sources currently reconcile an operator-pinned digest. A future
release discovery flow needs to distinguish observing a remote candidate from
authorizing and activating it. Updates also need to avoid predictable service
interruptions during peak hours.

## Decision

Setup-local update policy has three modes:

- `manual` is the default and preserves current behavior. Discovery may be
  requested, but installation requires an explicit operator command.
- `prompt` records a candidate and waits for an explicit approval through the
  CLI, TUI, or authenticated local administration channel. Approval is bound to
  the candidate digest and does not authorize later candidates.
- `automatic` is an explicit standing authorization for future releases from
  the configured provider, repository, asset, and selector. The artifact must
  still be downloaded, hashed locally, and pass all source, dependency,
  readiness, and activation checks.

The default configuration is therefore:

```toml
[update]
policy = "manual"
```

The operator configuration is not rewritten when a release is approved or
installed. The current authorized digest and discovered candidates belong in
reconciliation state, with enough metadata to recover after an agent restart.
The existing `source.sha256` remains an explicit bootstrap or exact-artifact
pin; it is not silently rotated by the agent.

Automatic and approved prompt-mode installation may be constrained by an
optional maintenance window:

```toml
[update.window]
timezone = "America/Sao_Paulo"
days = ["sunday"]
start = "02:00"
end = "04:00"
```

The window uses an IANA timezone, accepts overnight ranges, and controls the
start of installation rather than its completion. Discovery is allowed outside
the window. An approval outside the window remains scheduled for the next
valid occurrence. A missing window permits manual and prompt-mode updates but
is invalid for automatic mode until an explicit policy defines an unrestricted
window. `update --now` may bypass a window only as an explicit, audited
operator action.

## Safety rules

- Discovery never activates a release.
- A failed download, digest verification, dependency check, readiness check, or
  activation leaves the current healthy release active.
- A candidate is not authorization evidence merely because a mutable provider
  returned it as `latest`.
- Provider responses, tokens, and secret values are never written to logs.
- Prompt mode remains pending on headless systems until an authenticated local
  client or CLI command approves the candidate.
- Every discovery, approval, scheduling, installation, rejection, and failure
  is recorded as a sanitized lifecycle event.

## Consequences

The default remains conservative and compatible with pinned deployments.
Automatic updates become convenient without making mutable release metadata a
cryptographic trust root. A later ADR may add publisher signatures or key
trust, but those mechanisms are not required for the first policy
implementation.

The policy configuration is defined here before implementation. Candidate
storage, provider-neutral discovery, and authenticated approval are separate
follow-up work.

## Qualification

Verify manual, prompt, and automatic modes; headless prompt behavior; changed
and unchanged candidates; approvals bound to one digest; missed and overnight
windows; daylight-saving transitions; explicit overrides; failed health gates;
rollback preservation; sanitized events; and recovery after agent restart on
Linux, Windows, and macOS.

## References

- [ADR-0015: Source trust and execution security](0015-source-trust-and-execution-security.md)
- [ADR-0017: Source polling and artifact acquisition](0017-source-polling-and-artifact-acquisition.md)
- [ADR-0021: Polling and digest trust](0021-polling-and-digest-trust.md)
