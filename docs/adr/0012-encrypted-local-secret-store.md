# ADR-0012: Encrypted local secret store

- Status: Accepted
- Requirements: [REQ-012](../requirements.md#product-requirements)

## Context

The standalone agent needs local secrets without requiring a central service.

## Decision

Provide an encrypted local secret store using reviewed cryptography, proposed AES-256-GCM envelope encryption, and platform-specific key protection. Portable encrypted recovery is a goal; key compromise is not solved by encryption at rest.

## Consequences

Recovery procedures and platform key stores become operational dependencies; no custom cryptography is permitted.

## Qualification

[QS-013](../qualification.md).
