# ADR-0005: Universal application manifest

- Status: Accepted
- Requirements: [REQ-005](../requirements.md#product-requirements)

## Context

Portable application intent must be distinct from machine-local setup details and from runtime-native project metadata.

## Decision

The universal application manifest is `deploy-agent.toml`. It is the canonical, runtime-agnostic contract for deployment behavior. Its schema and compatibility policy are future work; it must not require a specific runtime for the core.

Runtime-native files such as Python's `pyproject.toml`, PHP's `composer.json`, or Node.js's `package.json` remain provider-owned inputs for dependency and ecosystem metadata. They do not replace or silently override `deploy-agent.toml`. Machine-local installation values remain in `setup.toml`.

## Consequences

Manifest changes affect release compatibility and trust boundaries; strict validation is required before execution. Providers may interpret native project files, but the core remains independent of their languages and conventions.

## Qualification

[QS-002](../qualification.md) and [QS-003](../qualification.md).
