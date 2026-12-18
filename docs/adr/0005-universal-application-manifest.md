# ADR-0005: Universal application manifest

- Status: Accepted
- Requirements: [REQ-005](../requirements.md#product-requirements)

## Context

Portable application intent must be distinct from machine-local setup details.

## Decision

The universal application manifest is `deploy-agent.toml`. Its schema and compatibility policy are future work; it must not require a specific runtime for the core.

## Consequences

Manifest changes affect release compatibility and trust boundaries; strict validation is required before execution.

## Qualification

[QS-002](../qualification.md) and [QS-003](../qualification.md).
