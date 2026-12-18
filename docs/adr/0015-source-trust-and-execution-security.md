# ADR-0015: Source trust and execution security

- Status: Accepted
- Requirements: [REQ-001](../requirements.md#product-requirements), [REQ-015](../requirements.md#product-requirements)

## Context

Repositories, tags, dependencies, manifests, archives, hooks, and local administrative requests can cause code execution or state changes.

## Decision

Treat each as a trust boundary. Require source identity and integrity policy, safe archive extraction, explicit hook policy, least privilege, authenticated local IPC, concurrency controls, audit evidence, and no blind trust in mutable tags.

## Consequences

Usability and offline operation may be constrained; a legitimately authorized malicious release remains an application trust risk.

## Qualification

[QS-006](../qualification.md), [QS-014](../qualification.md), and the [threat model](../threat-model.md).
