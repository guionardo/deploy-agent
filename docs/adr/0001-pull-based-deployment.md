# ADR-0001: Pull-based deployment

- Status: Accepted
- Requirements: [REQ-001](../requirements.md#product-requirements)

## Context

Customer hosts must not require inbound administrative access.

## Decision

The agent polls an authorized release source and reconciles locally. No central control plane is mandatory. The source protocol, polling schedule, and verification details remain implementation questions.

## Consequences

Outbound connectivity and local recovery are primary concerns; updates are not instantaneous and source availability matters.

## Qualification

[QS-006](../qualification.md) and [QS-007](../qualification.md).
