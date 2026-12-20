# ADR-0010: Lifecycle-aware HTTP reverse proxy

- Status: Proposed
- Requirements: [REQ-010](../requirements.md#product-requirements)

## Context

Application activation needs health gating, maintenance behavior, and request draining.

## Decision

Propose an integrated lifecycle-aware HTTP proxy using dynamic loopback ports and explicit trusted-proxy/header rules. Caddy and the Go standard library are research references; no implementation is selected here.

While no ready backend is available, or while an application is updating or unhealthy, the proxy returns `503 Service Unavailable`, a short maintenance message, and `Retry-After` without exposing backend details. Transient failures may be retried with bounded exponential backoff and jitter only for safe or explicitly idempotent requests; non-idempotent requests are never retried automatically.

## Consequences

Proxy behavior becomes part of deployment correctness and security. TLS/tunnel ownership remains external in this version. LAN/WAN exposure is expected to use a separately managed reverse proxy; direct public exposure by `deploy-agent` is out of scope until a future version explicitly defines its TLS and authentication contract. The serving command binds to `127.0.0.1` by default, and `--port` derives the application backend from the same loopback address. LAN/WAN exposure requires an explicit listen address plus separately configured TLS, authentication and authorization; a non-loopback bind alone does not provide those controls.

## Qualification

[QS-015](../qualification.md), [QS-016](../qualification.md) and [QS-020](../qualification.md).
