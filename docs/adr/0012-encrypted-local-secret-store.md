# ADR-0012: Encrypted local secret store

- Status: Accepted
- Requirements: [REQ-012](../requirements.md#product-requirements)

## Context

The standalone agent needs local secrets without requiring a central service.

## Decision

Provide an encrypted local secret store using reviewed cryptography, proposed AES-256-GCM envelope encryption, and platform-specific key protection. Portable encrypted recovery is a goal; key compromise is not solved by encryption at rest.

The required capability was implemented upstream in [`gs-secrets` PR #2](https://github.com/guionardo/gs-secrets/pull/2), which closes [issue #1](https://github.com/guionardo/gs-secrets/issues/1). The upstream release containing these changes is now published as [`v0.6.0`](https://github.com/guionardo/gs-secrets/releases/tag/v0.6.0); Deploy Agent will qualify and reuse its `pkg/secrets` library with the dependency pinned to `v0.6.0`. The OS provider supports macOS Keychain, Windows Credential Manager, and Linux/BSD Secret Service, with explicit failure and no silent fallback; the file provider remains available for compatibility and recovery. The integration must use a setup-scoped vault and explicit provider/account, keep secret values out of logs and process arguments, and document separate protection for raw recovery exports. Provider and dependency behavior remain subject to the qualification and supply-chain checks in QS-013.

## Consequences

Recovery procedures and platform key stores become operational dependencies; no custom cryptography is permitted. The final dependency choice must be backed by qualification evidence and a license/supply-chain review.

## Qualification

[QS-013](../qualification.md).
