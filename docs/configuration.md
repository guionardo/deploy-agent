# Configuration

## Validation scope

`deploy-agent validate` supports the following configuration subset. Both documents require integer `schema-version = 1`. Unknown fields and unsupported versions fail validation. The validator does not execute processes; runtime lifecycle and process supervision are provided by `serve`.

- [Application manifest](../examples/deploy-agent.toml) requires nonblank `application.name`, `runtime.provider` and a string array `process.web.command` starting with an executable name. Optional fields are `runtime.version` (string) and `process.web.health.path` (absolute path without query or fragment). Executable availability is checked during lifecycle reconciliation before a process starts. The implemented runtime boundary currently supports `generic` and `python-uv`; `python-uv` commands must start with `uv`.
- [Local setup](../examples/setup.toml) requires a nonblank `setup.name`. Optional `update.retain-releases` counts previous releases and must be at least one when supplied. Optional `update.policy` accepts `manual` (default), `prompt`, or `automatic`; automatic policy requires an explicit `[update.window]` with an IANA timezone, weekdays, and distinct `HH:MM` start/end values. Overnight windows continue into the following day, while the configured weekday identifies the start of the window. These fields are validated and loaded but do not authorize installation yet. Optional `[data]` configures the first persistent-data recovery path: `kind = "sqlite"`, a relative `path`, and positive `retain-backups` (default 3). Optional `[observability].endpoint` publishes sanitized lifecycle events through OTLP/HTTP; HTTPS is required for remote endpoints, while HTTP is accepted only for loopback. Set `observability.inject-endpoint = true` to inject that endpoint as `OTEL_EXPORTER_OTLP_ENDPOINT` into the application unless the manifest or CLI already supplies the variable. Optional `[observability.collector]` enables the setup-dedicated Collector mode; it requires a command, a 64-character SHA-256 digest, loopback OTLP endpoint and loopback readiness URL. Its process is supervised independently and failures do not block application activation. Optional `[secrets]` selects `file` (default) or `os`; the latter uses the host credential store with its configured service and account. Validation performs no cleanup.

Update policy and maintenance-window fields are specified by [ADR-0022](adr/0022-update-authorization-and-maintenance-windows.md). They are validated and loaded for future authorization enforcement; the shared policy decision returns `manual`, `pending`, `authorized`, or `scheduled`, while discovery remains separate from installation.

The optional `[observability.otlp]` section enables an embedded loopback OTLP/HTTP
endpoint. Use `sinks = ["external"]` with a collector base `endpoint` to
forward logs, metrics, and traces, `sinks = ["console"]` to print a sanitized
representation in the deploy-agent log, or configure both sinks for fan-out.
The legacy `mode = "console"` and `mode = "external"` forms remain supported.
The endpoint uses an OS-assigned port and is injected into the application when
`observability.inject-endpoint = true`. It accepts JSON and protobuf payloads,
limits request size, and is disabled when the section is absent.

The optional `[observability.resources]` section enables process resource
metrics for the active application. It requires `[observability.otlp]` and
publishes CPU percentage, resident memory, memory percentage, uptime, and the
automatic restart count through the same configured sinks. Sampling defaults to
10 seconds; `interval-ms` must be at least 100. Metrics stop when the process
exits or the agent shuts down. Process identifiers are used only as metric
attributes and command lines, environment values, and secrets are never
collected.

The optional `[observability.console-collector]` section enables a second
setup-dedicated Collector for debug and workflow evidence. Its command must be
SHA-256 pinned, its OTLP and readiness URLs must be loopback, and its stdout and
stderr are forwarded to the deploy-agent console. Lifecycle events are sent to
each distinct configured destination. An external `[observability].endpoint`
remains authoritative for application endpoint injection when multiple modes
are configured; the console Collector is the fallback only when no external or
regular managed Collector endpoint exists.

Schema versions describe format compatibility. Each file can change independently without a schema bump. Tracking applied revisions belongs to reconciliation. Parser diagnostics omit input excerpts to avoid disclosing values.

## Local artifact

The optional `[source]` table in `setup.toml` contains `sha256` as a string of 64 hexadecimal digits. With the default `http` provider, it also contains `url`; with `github-release`, `gitlab-release`, or `gitea-release`, it contains `repository`, `release` (`latest` by default), and `asset`. The `bitbucket-download` provider selects an exact repository download with `repository = "workspace/repository"` and `asset` as the filename; it does not infer a release or tag. The `bitbucket-tag` provider selects an explicit tag and downloads one repository artifact through `repository = "workspace/repository"`, `release` as the tag, and an absolute repository path in `asset`. The `azure-git-tag` provider requires `repository = "organization/project/repository"`, an explicit tag in `release`, and an absolute repository path in `asset`. The `azure-artifact` provider currently downloads an explicit NuGet version, using `repository = "organization/project/feed"`, `release` as the package version, and `asset` as the package name. Release providers may set `endpoint` to an HTTPS origin for self-hosted GitLab/Gitea; GitHub, Bitbucket, and Azure use their public service endpoints by default. Private repositories may additionally set a token reference such as `token = "secret:GITHUB_TOKEN"`; the token is resolved from the setup vault and is never read from the TOML file. `reconcile --artifact PATH` stages a local file; when `--artifact` is omitted, `reconcile` resolves the configured provider and uses the same bounded download and digest verification path. Add `--watch --interval 5m` to repeat configured-source reconciliation until interrupted; this only stages the locally pinned digest and never prepares or activates a release. `reconcile --discover` observes and persists a candidate for GitHub, GitLab, or Gitea without downloading, preparing, or activating an artifact. It reports `new`, `changed`, or `unchanged`; provider outages are classified as `unavailable`, and malformed or incomplete responses as `invalid`. Each result is also written to the setup lifecycle `events.jsonl` and published through the configured observability endpoint, without credentials or response bodies. Discovery still validates the setup's local digest pin; it does not replace that operator-controlled trust decision. Providers follow at most one HTTPS redirect to the asset location and remove the token before a cross-host redirect; direct HTTP sources continue to reject redirects. Remote URLs require HTTPS, and the digest must come from an independently trusted channel. A checksum supplied by an untrusted release cannot establish publisher identity. Only the local operator controls this pin.

Use a separate private directory for each setup. Staging commands accept `--setup PATH` and store artifacts beside that file under `.deploy-agent/`. The `--artifact` path is relative to the current working directory unless absolute. `deploy-agent fetch --url URL` downloads one explicit HTTP(S) artifact into a private temporary file and sends it through the same digest verification and staging checkpoint path; remote URLs must use HTTPS, loopback HTTP is allowed, redirects are rejected, and downloads are limited to 512 MiB. It does not poll or discover releases automatically. After staging, `deploy-agent prepare --setup setup.toml` verifies and extracts the archive into a private release directory. Preparation never activates the release. `serve --release` accepts only a prepared directory owned by that setup and containing `deploy-agent.toml`; it runs the release through the readiness and proxy gates and records it as active only after readiness succeeds. `release list` shows the prepared release paths and marks the active one, so an operator can select a retained path for a manual rollback with `serve --release`. `serve --active` resolves that setup-scoped pointer and repeats the readiness check. When `[update].retain-releases` is configured, `prepare` removes only older prepared directories beyond the active release and the configured number of previous releases; cleanup is disabled when the option is absent.

`serve --port 0` selects an available loopback backend port and injects the selected value as `PORT`; use it only with applications that honor that variable. The proxy continues listening on the configured `--listen` address.

## Dependency checks

Checks are opt-in. The portable manifest declares the logical dependency, probe kind and policy; the local setup supplies the target. A release cannot independently select arbitrary hosts or filesystem paths.

The first implementation supports:

| Kind | Evidence collected |
|---|---|
| `tcp` | Opens and closes a TCP connection to the setup target. This covers basic reachability for services; it does not authenticate or perform a protocol handshake. `database` is the explicit kind for engine-aware probes. |
| `filesystem` | Checks existence, read access and/or directory write access. Write access uses an exclusive temporary file and removes only that file. An optional `min-free-bytes` threshold checks available space on the containing volume. |
| `database` | Opens a database/sql connection and executes `PingContext` using the configured engine driver. |

Checks run before a new release is activated, using the agent's effective permissions. A `required` failure blocks activation; `advisory` emits a warning and allows activation. Each check has a bounded `timeout-ms` (default 1000, maximum 60000). Credentials, raw responses and targets are not written to the log.

Database checks require an explicit engine and a setup-local secret reference. The supported engines are `postgres`, `mysql`, `sqlite` and `oracle`; unsupported engines fail validation instead of falling back to TCP. See the [lifecycle rules](deployment-lifecycle.md#dependency-readiness).

## Configuration model

For `runtime.provider = "python-uv"`, a command that does not start with
`uv` is executed as `uv run <command>`. Commands already starting with `uv`
are preserved as declared. The supervised process starts in the directory containing the application
manifest, so provider-native files such as `pyproject.toml` are resolved
relative to the prepared release.

The universal application manifest is `deploy-agent.toml`. It is the canonical, runtime-agnostic description of portable deployment intent: source identity, runtime provider, build/prepare steps, process command, health checks, proxy intent, and migration policy. It must not contain machine-local credentials.

Runtime-native files remain owned by their providers. For the initial Python provider, `pyproject.toml` describes Python project metadata and dependencies and is not the agent's deployment manifest. A future PHP, Ruby, Node.js, or other provider may read its ecosystem's native files without changing the Deploy Agent contract.

The local `setup.toml` describes installation-specific values: setup identity, directories, service integration, source credentials references, port policy, resource limits, secret-store location, and local administrative policy. It is not copied from a release.

The default `file` provider stores the encrypted vault and protected key file
under `.deploy-agent/<setup-name>/`. The `os` provider stores the master key in
the host credential store and fails explicitly when that store is unavailable.
It never falls back silently to a file.

Release retention is also setup-local. For example, `[update].retain-releases = 3` keeps the active release plus up to three previous releases as rollback backups. Cleanup must preserve active, candidate, and recovery-referenced releases, and retention does not include persistent application data.

Persistent data recovery is independent from release rollback. With `[data]` configured, `deploy-agent data backup --setup setup.toml` creates a consistent SQLite snapshot in `.deploy-agent/<setup-name>/data-backups/` and applies `retain-backups`. `deploy-agent data restore --setup setup.toml --backup PATH --yes` checks integrity and replaces the configured database from a staged file. The confirmation flag is mandatory, the application must be placed in maintenance or stopped to prevent writes, and a failed validation or copy leaves the current database unchanged. Backups used by recovery records are retained even when they exceed the normal count.

A complete configuration example keeps portable deployment intent in
`deploy-agent.toml`, setup-local policy in `setup.toml`, and dotenv values in
a separate file:

`deploy-agent.toml`:

```toml
schema-version = 1

[application]
name = "my-app"

[runtime]
provider = "python-uv"
version = "3.13"

[process.web]
command = ["uv", "run", "gunicorn", "app.wsgi"]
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

[dependencies.database]
kind = "database"
engine = "postgres"
policy = "required"
timeout-ms = 2000

[process.web.environment]
PUBLIC_URL = "env:PUBLIC_URL"
API_TOKEN = "secret:API_TOKEN"
PORT = "dotenv:PORT"
HOST = "inherit:HOST"
```

`setup.toml`:

```toml
schema-version = 1

[setup]
name = "my-app"

[secrets]
provider = "file"

[dependencies.database]
connection = "secret:DATABASE_URL"

[data]
kind = "sqlite"
path = "data/app.db"
retain-backups = 3

[observability]
# HTTP is intentionally limited to a collector on this host.
endpoint = "http://127.0.0.1:4318/v1/logs"
# inject endpoint into the application as OTEL_EXPORTER_OTLP_ENDPOINT
# inject-endpoint = true

# Optional embedded OTLP endpoint. Configure one or both sinks.
# [observability.otlp]
# sinks = ["console", "external"]
# max-body-bytes = 1048576
# endpoint = "https://collector.example.test" # required when "external" is selected

# Optional setup-dedicated Collector. The executable must match the digest.
# [observability.collector]
# command = ["otelcol", "--config", "collector.yaml"]
# sha256 = "<64-character-hex-digest>"
# endpoint = "http://127.0.0.1:4318"
# readiness = "http://127.0.0.1:13133/"
# max-restarts = 2
# backoff-ms = 100

# Optional console/debug Collector. Its stdout and stderr are forwarded to the
# deploy-agent console and are suitable for CI evidence.
# [observability.console-collector]
# command = ["otelcol", "--config", "collector-console.yaml"]
# sha256 = "<64-character-hex-digest>"
# endpoint = "http://127.0.0.1:4319"
# readiness = "http://127.0.0.1:13134/"
# max-restarts = 2
# backoff-ms = 100
```

`app.env`:

```dotenv
PORT=8080
```

The resolver only returns names declared in `process.web.environment`. It does
not copy the host environment wholesale, and it never places secret values in
configuration files or diagnostics.

The supervisor passes an explicit allowlist of base variables to the process
environment builder. Resolved values replace matching names and newly declared
names are appended in stable order. Ambient agent variables are never copied
implicitly.

The agent reads `deploy-agent.toml` for deployment behavior, while the selected runtime provider may read `pyproject.toml`, `composer.json`, `package.json`, or another native project file for runtime-specific metadata. These files must not silently override the universal deployment contract; precedence and conflicts must be validated explicitly.

Environment resolution is explicit and ordered: validated setup values, secret references resolved by the secret store, declared dotenv files, then narrowly scoped inherited values. The implementation must define precedence, redaction, encoding, and whether a value is allowed in logs before accepting a manifest.

The implemented manifest references use `[process.web.environment]` entries with `env:NAME`, `secret:NAME`, `dotenv:NAME`, or `inherit:NAME` values. Only declared names are resolved. `inherit:NAME` is the explicit opt-in for a value supplied by the supervisor; the agent does not copy the host environment wholesale.

Declare dotenv files with `process.web.dotenv = ["app.env"]`. Files are resolved relative to the manifest, accept simple `NAME=VALUE` entries (including `export NAME=VALUE`), and do not perform shell expansion.

The encrypted vault uses `gs-secrets v0.6.0` through its Go library. Secret values are never accepted as command-line arguments, and `secret list` returns names only.

Setup-scoped values are managed through the CLI rather than by editing vault files directly. For example, `deploy-agent env list`, `deploy-agent env set NAME VALUE`, and `deploy-agent env unset NAME` manage non-secret environment values. Secret commands such as `deploy-agent secret set NAME` and `deploy-agent secret unset NAME` operate on the encrypted vault; secret input should come from a prompt or standard input, and secret contents must never be printed. Listing secret names or revision metadata may be allowed, but listing secret values is not.

For `update.policy = "prompt"`, an observed candidate can be inspected with `deploy-agent update status`, approved with `deploy-agent update approve`, or rejected with `deploy-agent update reject`. The decision is stored against the candidate's opaque identity and does not install or activate the release.

The interactive `deploy-agent tui` exposes the same candidate status, approval, and rejection actions, and includes the current candidate authorization in its dashboard summary.

The local administration service can be started with `deploy-agent admin serve --setup setup.toml --listen 127.0.0.1:8765 --token-file admin.token`. It accepts only the bearer token from that file and must remain bound to loopback; the token file is operator-managed and must be protected with host permissions. Loopback HTTP is the deliberately portable local transport for Linux, Windows, and macOS; it is not an externally reachable service. `GET /v1/status` reports the candidate authorization and the resulting policy decision (`pending`, `authorized`, `scheduled`, or `rejected`), so a local client can show that an approved update is waiting for its maintenance window.

The optional native host service is managed with `deploy-agent service install --setup setup.toml`, followed by `service start`, `service stop`, `service restart`, or `service uninstall`. Installation registers the current deploy-agent executable to run `serve --active` for that setup; it does not install, replace, or remove an application release. The default is a system service and may require administrator/root privileges. Use `--user` for a per-user service where the platform supports it, or `--user-name ACCOUNT` to select the service account supported by the host manager. Service names are setup-scoped as `deploy-agent-<setup-name>`. systemd, Windows Service Control Manager, and launchd own the service logs and host-level restart behavior; the deploy-agent lifecycle supervisor remains responsible for application readiness, rollback, and release recovery.

Configuration and secret revisions are independent of application release revisions. Rotation must not require a new application release. Configuration changes must be reconciled atomically from the observer's perspective, with the old process retained until the new process passes its lifecycle gates.

When an observability endpoint is configured, the agent continues writing the local JSONL event log first and publishes the same sanitized event asynchronously. The bounded exporter queue and network failures do not block deployment, rollback, readiness, or supervision. Events are flushed when `serve` shuts down; events dropped because the queue is full remain only in the local log.
