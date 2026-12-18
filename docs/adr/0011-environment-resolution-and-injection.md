# ADR-0011: Environment resolution and injection

- Status: Accepted
- Requirements: [REQ-011](../requirements.md#product-requirements)

## Context

Applications need setup values, secrets, and dotenv files without leaking them or coupling them to a release. Operators also need a controlled interface to manage those values without editing storage files directly.

## Decision

The agent resolves declared environment sources and injects them into the supervised process. Precedence, redaction, and inheritance rules must be explicit and validated before implementation.

The CLI is the operational interface for setup-scoped values. It must support operations equivalent to:

- `deploy-agent env list`
- `deploy-agent env set NAME VALUE`
- `deploy-agent env unset NAME`
- `deploy-agent secret set NAME`
- `deploy-agent secret unset NAME`

Environment values are stored in the setup's non-secret configuration store. Secret values are stored in the encrypted secret vault. Secret input should be accepted through an interactive prompt or standard input rather than requiring a command-line argument, to avoid shell-history and process-list exposure.

Environment values may be listed and managed according to the local administrative policy. Secret contents must never be displayed by the CLI, logs, diagnostics, or list commands; secret operations may expose only names, revision metadata, and success/failure status. Authorization, setup scoping, redaction, audit evidence, and concurrent-operation handling are required.

## Consequences

Environment revisions can trigger a process replacement independently of application releases. The CLI becomes part of the local administrative boundary, and secret rotation/removal must be reconciled without exposing the previous value.

## Qualification

[QS-003](../qualification.md) and [QS-012](../qualification.md).
