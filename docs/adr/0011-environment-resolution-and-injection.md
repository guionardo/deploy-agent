# ADR-0011: Environment resolution and injection

- Status: Accepted
- Requirements: [REQ-011](../requirements.md#product-requirements)

## Context

Applications need setup values, secrets, and dotenv files without leaking them or coupling them to a release.

## Decision

The agent resolves declared environment sources and injects them into the supervised process. Precedence, redaction, and inheritance rules must be explicit and validated before implementation.

## Consequences

Environment revisions can trigger a process replacement independently of application releases.

## Qualification

[QS-003](../qualification.md) and [QS-012](../qualification.md).
