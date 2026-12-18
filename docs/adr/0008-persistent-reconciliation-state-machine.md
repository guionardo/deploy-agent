# ADR-0008: Persistent reconciliation state machine

- Status: Proposed
- Requirements: [REQ-008](../requirements.md#product-requirements)

## Context

Pull deployment and host crashes require durable knowledge of desired, observed, and in-progress state.

## Decision

Propose a persistent, idempotent reconciler with explicit phases, attempts, evidence, and recovery states. [Local staging](../deployment-lifecycle.md#local-staging) uses a versioned JSON checkpoint per digest and an exclusive setup lock. Storage and transaction boundaries for activation remain open.

## Consequences

Crash recovery becomes inspectable, but migrations and state compatibility become part of the product.

## Qualification

[QS-007](../qualification.md), [QS-008](../qualification.md), and [QS-009](../qualification.md).
