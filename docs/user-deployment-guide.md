# Deploy Agent user guide

This guide is the task-oriented path for installing one application on one
machine. It complements the [configuration reference](configuration.md), which
lists every supported field, and the [deployment lifecycle](deployment-lifecycle.md),
which explains the state machine in detail.

The examples use a Python application served by `uv`, but the manifest is
runtime-agnostic. Replace the runtime command with the command required by your
application provider.

## The mental model

Deploy Agent keeps portable application intent separate from machine-local
installation choices:

```mermaid
flowchart LR
  Operator[Operator] --> Manifest[deploy-agent.toml\nportable application intent]
  Operator --> Setup[setup.toml\nlocal policy and references]
  Setup --> Vault[Environment values\nand encrypted secrets]
  Source[Release source\nor local artifact] --> Verify[Acquire and verify\ntrusted SHA-256]
  Manifest --> Verify
  Verify --> Prepare[Prepare immutable release]
  Prepare --> Agent[Deploy Agent\nreconciler and supervisor]
  Setup --> Agent
  Vault --> Agent
  Agent --> Proxy[Loopback lifecycle proxy]
  Agent --> App[Application process]
  Proxy --> App
  Agent --> Events[Local lifecycle log]
  Agent -. optional OTLP .-> Collector[External or setup-dedicated Collector]
  App -. optional OTLP .-> Collector
```

The release tree is immutable and setup-scoped. `pyproject.toml`,
`composer.json`, `package.json` and similar files remain owned by their runtime;
they do not replace `deploy-agent.toml`.

## 1. Create the deployment directory

Create a private directory for this installation. The agent keeps state beside
`setup.toml`; do not share one setup file between unrelated applications.

```text
my-app-deployment/
  deploy-agent.toml   # portable deployment intent
  setup.toml          # machine-local choices
  app.env             # optional non-secret dotenv values
  release.zip         # optional local artifact
```

The agent creates a private `.deploy-agent/` directory for staged artifacts,
prepared releases, lifecycle events, secret metadata and recovery records.

## 2. Describe the application

Start with a minimal universal manifest. The command must expose the health
path before the agent switches traffic to the process.

```toml
schema-version = 1

[application]
name = "my-app"

[runtime]
provider = "python-uv"
version = "3.13"

[process.web]
command = ["uv", "run", "gunicorn", "my_app.wsgi"]
dotenv = ["app.env"]

[process.web.health]
path = "/health"

[process.web.proxy.retry]
max-attempts = 2
backoff-ms = 50
max-backoff-ms = 500

[process.web.restart]
max-attempts = 2
backoff-ms = 100

[process.web.environment]
PUBLIC_URL = "env:PUBLIC_URL"
DATABASE_URL = "secret:DATABASE_URL"
PORT = "dotenv:PORT"
```

For a generic executable, use `runtime.provider = "generic"` and the command
appropriate for the application. Runtime-native project metadata is read from
the prepared release directory by the selected provider.

## 3. Define the local setup

The setup identifies this installation and stores local policy. It does not
contain secret values.

```toml
schema-version = 1

[setup]
name = "my-app"

[secrets]
provider = "file"

[update]
retain-releases = 3
policy = "manual"

[dependencies.database]
connection = "secret:DATABASE_URL"

[source]
# SHA-256 of release.zip, obtained through an independent trusted channel.
sha256 = "<64-character-hex-digest>"
```

The default update policy is `manual`. A configured source can be discovered,
but an unapproved candidate must not be activated. The optional `prompt` and
`automatic` modes and maintenance windows are described in
[ADR-0022](adr/0022-update-authorization-and-maintenance-windows.md).

Validate both documents before staging anything:

```sh
deploy-agent validate \
  --manifest deploy-agent.toml \
  --setup setup.toml
```

For a local artifact, calculate its SHA-256 before filling `source.sha256`:
`sha256sum release.zip` on Linux, `shasum -a 256 release.zip` on macOS, or
`Get-FileHash release.zip -Algorithm SHA256` in PowerShell. The value must come
from a trusted channel; calculating it locally verifies bytes, but does not
establish who published them.

## 4. Add environment values and secrets

Environment values are visible to setup operators and can be listed. Secret
values go only to the encrypted vault and are never printed or listed.

```sh
deploy-agent env set PUBLIC_URL https://app.example.test
deploy-agent env list
printf '%s' "$DATABASE_URL" | deploy-agent secret set DATABASE_URL
deploy-agent secret list
```

The application receives only names explicitly declared under
`process.web.environment`. The agent does not copy the host environment
wholesale.

## 5. Deploy a local artifact

This is the simplest offline-friendly flow:

```mermaid
flowchart LR
  Zip[release.zip] --> Reconcile[reconcile --artifact]
  Reconcile --> Staged[Verified staged artifact]
  Staged --> Prepare[prepare]
  Prepare --> Ready[Prepared immutable release]
  Ready --> Serve[serve --release]
  Serve --> Health{Health succeeds?}
  Health -- no --> Previous[Keep previous release or return 503]
  Health -- yes --> Active[Proxy switches traffic\nand records active release]
```

Run:

```sh
deploy-agent reconcile --setup setup.toml --artifact release.zip
deploy-agent prepare --setup setup.toml
deploy-agent release list --setup setup.toml
```

Select the prepared directory printed by `release list` and start it through
the local proxy:

```sh
deploy-agent serve \
  --manifest deploy-agent.toml \
  --setup setup.toml \
  --release .deploy-agent/my-app/releases/<digest> \
  --listen 127.0.0.1:8080 \
  --port 9000
```

`--port` starts the application on a dynamically selected backend port when
set to `0`; the selected value is injected as `PORT`. The proxy remains on the
configured listen address. By default both boundaries are loopback-only.

## 6. Acquire from a release provider

When the artifact is published by GitHub, GitLab, Gitea, Bitbucket or Azure,
put the provider details and an independently trusted digest in `setup.toml`:

```toml
[source]
provider = "github-release"
repository = "owner/my-app"
release = "latest"
asset = "my-app.zip"
sha256 = "<64-character-hex-digest>"
# token = "secret:GITHUB_TOKEN"  # only for a private repository
```

The provider selector locates the artifact; the local digest remains the trust
decision. Acquire and prepare it with:

```sh
deploy-agent reconcile --setup setup.toml
deploy-agent prepare --setup setup.toml
```

For observation without downloading or activating, use:

```sh
deploy-agent reconcile --setup setup.toml --discover
deploy-agent update status --setup setup.toml
```

Discovery reports `new`, `changed`, `unchanged`, `unavailable` or `invalid`
and records a sanitized event. It never activates a release by itself.

## 7. Update and rollback

An update keeps the current healthy release serving while the candidate is
downloaded, verified, prepared and checked:

```mermaid
sequenceDiagram
  participant S as Release source
  participant D as Deploy Agent
  participant A as Active release A
  participant C as Candidate B
  participant P as Proxy

  D->>S: Discover candidate
  S-->>D: Version and artifact metadata
  D->>D: Verify digest and prepare B
  D->>C: Start B and run readiness/dependencies
  C-->>D: Ready or failed
  alt B is ready
    D->>P: Switch traffic to B
    P->>A: Drain old requests
    D->>A: Stop A
  else B fails a gate
    D->>A: Keep A active
    D->>P: Continue serving A or return safe 503
  end
```

With `policy = "prompt"`, approve or reject only the observed candidate:

```sh
deploy-agent update approve --setup setup.toml
deploy-agent update reject --setup setup.toml
```

These commands record an authorization decision; they do not replace the
readiness and dependency gates.

To inspect rollback options:

```sh
deploy-agent release list --setup setup.toml
```

Serve a retained prepared release explicitly with `--release`. Application
rollback does not restore persistent data. If the application has accepted
writes, evaluate data compatibility separately before restoring a backup.

## 8. Recover SQLite data

Configure persistent data separately from release retention:

```toml
[data]
kind = "sqlite"
path = "data/app.db"
retain-backups = 3
```

Before a destructive migration or other data change:

```sh
deploy-agent data backup --setup setup.toml
```

Place the application in maintenance or stop it before restoring, verify schema
compatibility, then use explicit confirmation:

```sh
deploy-agent data restore \
  --setup setup.toml \
  --backup .deploy-agent/my-app/data-backups/<timestamp>.sqlite \
  --yes
```

The agent checks SQLite integrity and stages the replacement before publishing
it. A failed validation or copy leaves the current database untouched. Backups
referenced by recovery records are retained beyond the normal count.

## 9. Add observability

Without extra configuration, lifecycle events are written to the setup-scoped
`events.jsonl`. To publish them to an operator-managed Collector:

```toml
[observability]
endpoint = "https://collector.example.test/v1/logs"
inject-endpoint = true
```

For a setup-dedicated local Collector, use the opt-in configuration with the
verified executable digest:

```toml
[observability]
inject-endpoint = true

[observability.collector]
command = ["otelcol", "--config", "collector.yaml"]
sha256 = "<64-character-hex-digest>"
endpoint = "http://127.0.0.1:4318"
readiness = "http://127.0.0.1:13133/"
max-restarts = 2
backoff-ms = 100
```

Collector health is independent from application health. A Collector outage
must not block application activation, and local sanitized lifecycle records
remain the durable evidence. See the [Collector design](research/otel-collector-managed.md)
and [qualification runbook](qualification-runbook.md#qf-09--managed-opentelemetry-collector-lifecycle).

## 10. What happens when something fails?

```mermaid
flowchart TD
  Change[Requested deployment or configuration change] --> Verify{Trust and validation pass?}
  Verify -- no --> Safe[Reject change\nkeep current state]
  Verify -- yes --> Start[Start candidate and dependencies]
  Start --> Ready{Application ready?}
  Ready -- yes --> Switch[Switch proxy and drain previous process]
  Ready -- no --> Recover[Record failure\nkeep previous release if healthy]
  Switch --> Active[Active]
  Active --> Crash{Process or dependency failure?}
  Crash -- no --> Active
  Crash -- yes --> Retry[Bounded restart/reconcile]
  Retry --> Ready
  Recover --> Maintenance[Safe 503 or operator maintenance]
```

The proxy returns a short maintenance response with `503 Service Unavailable`
when no ready backend is available. It does not expose secrets, backend URLs,
health response bodies or process details. Automatic retries are limited to
safe methods such as `GET`, `HEAD` and `OPTIONS`.

## Operational checklist

Before calling an installation ready, verify:

- `deploy-agent validate` passes for both files;
- source identity and SHA-256 came from an independent trusted channel;
- the application health endpoint is available through the prepared release;
- required dependency checks pass;
- secrets are present by name, without putting values in files or arguments;
- the proxy and application bind only where intended;
- a retained release and, for SQLite, a tested data backup exist;
- lifecycle events are locally available and observability export is optional;
- the procedure has been qualified on the target operating system.

For field-level details, see [configuration](configuration.md). For the
security assumptions, see the [threat model](threat-model.md).
