# ADR-0026: Application process resource metrics

- Status: Accepted
- Date: 2026-12-23

## Context

The agent supervises the application process and already exposes a local OTLP
endpoint with selectable console and external sinks. Operators need basic
resource evidence from the deployed application without installing another
sidecar or collecting sensitive process data.

## Decision

When `[observability.resources].enabled = true`, deploy-agent samples the active
application process through the shared `github.com/guionardo/go/processmetrics`
package and publishes CPU percentage, resident memory, memory percentage,
uptime, and automatic restart count as OTLP metrics through the existing local
endpoint. Sampling defaults to 10 seconds and is configurable with
`interval-ms`, bounded to a minimum of 100 ms. The sampler is disabled unless
explicitly configured with `[observability.otlp]`.

The sampler is tied to the active process and stops when that process exits or
the agent shuts down. It does not collect command lines, environment values,
secret values, or arbitrary host processes.

## Consequences

- Resource metrics use the same sink configuration and fan-out behavior as the
  embedded OTLP endpoint.
- The shared processmetrics implementation remains reusable by other projects.
- Metrics are best-effort telemetry and do not block activation or supervision.
- Cross-platform system qualification remains required for Linux, Windows, and
  macOS.
