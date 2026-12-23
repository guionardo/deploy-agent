# Deploy Agent

One setup. One agent. One application.

Deploy Agent is a cross-platform, pull-based deployment and application lifecycle agent under development. The CLI validates configuration, acquires and stages operator-authorized artifacts, manages setup-scoped environment values and secrets, and runs prepared releases through a lifecycle-aware proxy. Local artifacts remain supported for offline operation; configured source providers can acquire artifacts during `reconcile`.

## Validate a setup

With Go 1.27.5 or later, run this from the repository root.

```sh
go run ./cmd/deploy-agent validate --manifest examples/deploy-agent.toml --setup examples/setup.toml
```

By default, `validate` reads `deploy-agent.toml` and `setup.toml` from the working directory. Invalid input returns a nonzero exit status. See the [supported fields](docs/configuration.md#validation-scope).

For a guided deployment from a new setup through updates, rollback, SQLite
recovery and observability, see the [user deployment guide](docs/user-deployment-guide.md).

The smallest automated deployment example is the public
[deploy-agent-e2e fixture](https://github.com/guionardo/deploy-agent-e2e). It
serves `HELLO OK` from `/`, exposes `/health`, and is exercised by the
end-to-end qualification workflow.

## Create a setup interactively

On a local terminal, the setup wizard creates both configuration files and
validates them before publishing:

```sh
deploy-agent setup
```

Use `--manifest` and `--setup` to choose different output paths. The wizard
does not install or activate an application, does not overwrite existing
files, and asks only for secret references; secret values remain managed by
the setup secret commands. It can also add application environment references
such as `PUBLIC_URL=env:PUBLIC_URL` and `API_TOKEN=secret:API_TOKEN`.
Before writing, it presents a review summary and requires confirmation.

For a simple interactive status view, run:

```sh
deploy-agent tui --setup setup.toml
```

The status view is read-only and reports the configured source, staged
releases, and active release without starting or changing the application. The
same menu can list, set, and remove environment values and secret names; secret
values are entered masked and are never listed. It can also reconcile the
configured pinned source without activating the application.

## Stage a local artifact

In a dedicated setup directory, add a trusted [SHA-256 pin](docs/configuration.md#local-artifact) to `setup.toml`. With the CLI built and on your PATH, run the following commands.

```sh
deploy-agent status
deploy-agent reconcile --artifact release.zip
deploy-agent fetch --url https://releases.example.test/editora.zip --setup setup.toml
deploy-agent prepare
deploy-agent serve --release .deploy-agent/<setup-name>/releases/<digest> --setup setup.toml --port 9000
deploy-agent release list --setup setup.toml
deploy-agent status
```

The expected transition on a fresh setup is from `missing` to `staged`. Use `reconcile --artifact` for an already downloaded artifact, `fetch` for an explicit HTTP(S) download, or configure a supported source provider and omit `--artifact`; all paths require the trusted local SHA-256 pin and use the same staging verification path. `prepare` then extracts the verified artifact without switching the active application. `serve --release` runs a prepared release through the existing readiness and proxy gates. After interruption, repeat the same staging command. The agent checks the stored bytes before resuming. A release that passes readiness is recorded as active, so it can later be served with `deploy-agent serve --active --setup setup.toml --port 9000`; readiness is checked again on startup. See [staging recovery](docs/deployment-lifecycle.md#local-staging).

## Run the supervised application and proxy

The lifecycle-aware proxy can be run independently:

```sh
deploy-agent proxy --manifest deploy-agent.toml --listen 127.0.0.1:8080 --backend http://127.0.0.1:9000
```

For applications that honor the conventional `PORT` variable, `--port` can replace `--backend`:

The proxy and the backend derived from `--port` bind to `127.0.0.1` by default. LAN/WAN exposure is intentionally delegated to an external reverse proxy in this version. This keeps the service local to the host. To expose it on a LAN or WAN interface, set `--listen` explicitly and provide the required TLS, authentication and authorization controls; changing the bind address alone is not a security boundary.

```sh
deploy-agent serve --manifest deploy-agent.toml --setup setup.toml --port 9000
```

Use `--port 0` to select an available loopback backend port automatically for
applications that honor the injected `PORT` variable. The application must
bind that port promptly; the agent still exposes the proxy on the configured
`--listen` address.

It loads the bounded retry policy from the manifest, supervises the application
process, checks readiness before switching traffic, returns a safe `503`
maintenance response when unavailable, and drains accepted requests on
interruption. Lifecycle transitions are written to the setup-scoped JSONL log;
an optional `[observability].endpoint` publishes the same sanitized events over
OTLP/HTTP without making deployment dependent on the collector.

## Manage setup values

Environment values are stored in a private setup-local TOML file. Secret values
are stored in an encrypted `gs-secrets v0.6.0` vault. Secret values are read
from standard input or a masked prompt and are never listed or printed.

```sh
deploy-agent env set PUBLIC_URL https://example.test
deploy-agent env list
printf '%s' "$API_TOKEN" | deploy-agent secret set API_TOKEN
deploy-agent secret list
deploy-agent secret unset API_TOKEN
```

The optional `[secrets]` section in `setup.toml` selects the provider. The
default is the private file provider. Set `provider = "os"` to use the host
credential store with the configured `service` and `account`; provider errors
are explicit and never fall back silently.

Read the [project vision](docs/vision.md), [requirements](docs/requirements.md), and [architecture](docs/architecture.md) first. Contributors should read [AGENTS.md](AGENTS.md) and the relevant [ADRs](docs/adr/README.md) before implementation work.

The foundation also includes the [domain model](docs/domain-model.md), [deployment lifecycle](docs/deployment-lifecycle.md), [configuration](docs/configuration.md), [threat model](docs/threat-model.md), [qualification strategy](docs/qualification.md), [roadmap](docs/roadmap.md), and [existing-solutions research](docs/research/existing-solutions.md).


## Run with lifecycle reconciliation

Use `serve` to start the application through the reconciler and proxy. The backend URL is also used as the readiness URL in this initial integration:

```sh
deploy-agent serve --manifest deploy-agent.toml --setup setup.toml --listen 127.0.0.1:8080 --backend http://127.0.0.1:9000
```
