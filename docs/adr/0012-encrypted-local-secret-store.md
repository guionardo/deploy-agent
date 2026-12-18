# ADR-0012: Encrypted local secret store

- Status: Accepted
- Requirements: [REQ-012](../requirements.md#product-requirements)

## Context

The standalone agent needs local secrets without requiring a central service.

## Decision

Provide an encrypted local secret store using reviewed cryptography, proposed AES-256-GCM envelope encryption, and platform-specific key protection. Portable encrypted recovery is a goal; key compromise is not solved by encryption at rest.

When implementation begins, re-evaluate [`gs-secrets` issue #1](https://github.com/guionardo/gs-secrets/issues/1) and the current upstream implementation. Reuse the library if it satisfies the required key protection, recovery/migration, rotation, multiplatform, setup-scoping, and secret-handling guarantees. If it does not, prefer contributing the missing capability upstream before creating a separate implementation, provided that this does not compromise the project's delivery or security requirements.

## Consequences

Recovery procedures and platform key stores become operational dependencies; no custom cryptography is permitted. The final dependency choice must be backed by qualification evidence and a license/supply-chain review.

## Qualification

[QS-013](../qualification.md).
