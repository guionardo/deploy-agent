# ADR-0010: Lifecycle-aware HTTP reverse proxy

- Status: Proposed
- Requirements: [REQ-010](../requirements.md#product-requirements)

## Context

Application activation needs health gating, maintenance behavior, and request draining.

## Decision

Propose an integrated lifecycle-aware HTTP proxy using dynamic loopback ports and explicit trusted-proxy/header rules. Caddy and the Go standard library are research references; no implementation is selected here.

While no ready backend is available, or while an application is updating or unhealthy, the proxy returns `503 Service Unavailable`, a short maintenance message, and `Retry-After` without exposing backend details. Transient failures may be retried with bounded exponential backoff and jitter only for safe or explicitly idempotent requests; non-idempotent requests are never retried automatically.

## Consequences

Proxy behavior becomes part of deployment correctness and security. TLS/tunnel ownership remains external unless later decided.

## Qualification

[QS-015](../qualification.md), [QS-016](../qualification.md) and [QS-020](../qualification.md).
