# ADR-0006: Separation of application and setup configuration

- Status: Accepted
- Requirements: [REQ-006](../requirements.md#product-requirements)

## Context

Release content is portable; paths, credentials, service identity, and host policy are not.

## Decision

Application intent lives in `deploy-agent.toml`; local setup configuration lives in `setup.toml`. Their revisions and permissions are independent.

## Consequences

Releases can be reused across hosts, while setup secrets and operational policy remain local.

## Qualification

[QS-004](../qualification.md) and [QS-012](../qualification.md).
