# ADR-0003: Cross-platform support

- Status: Accepted
- Requirements: [REQ-003](../requirements.md#product-requirements)

## Context

Linux, Windows, and macOS are customer environments, not later ports.

## Decision

All three platforms are first-class. Platform adapters may use native service, process, filesystem, and key-protection facilities.

## Consequences

Portability is a design constraint and qualification matrix, not just a build target.

## Qualification

[QS-001](../qualification.md).
