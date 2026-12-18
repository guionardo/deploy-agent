# Deploy Agent

One setup. One agent. One application.

Deploy Agent is a cross-platform, pull-based deployment and application lifecycle agent under development. The first CLI command validates configuration locally. It never starts a process, downloads a release, or reads a secret store.

## Validate a setup

With Go 1.27 or later, run this from the repository root.

```sh
go run ./cmd/deploy-agent validate --manifest examples/deploy-agent.toml --setup examples/setup.toml
```

By default, `validate` reads `deploy-agent.toml` and `setup.toml` from the working directory. Invalid input returns a nonzero exit status. See the [supported fields](docs/configuration.md#validation-scope).

Read the [project vision](docs/vision.md), [requirements](docs/requirements.md), and [architecture](docs/architecture.md) first. Contributors should read [AGENTS.md](AGENTS.md) and the relevant [ADRs](docs/adr/README.md) before implementation work.

The foundation also includes the [domain model](docs/domain-model.md), [deployment lifecycle](docs/deployment-lifecycle.md), [configuration](docs/configuration.md), [threat model](docs/threat-model.md), [qualification strategy](docs/qualification.md), [roadmap](docs/roadmap.md), and [existing-solutions research](docs/research/existing-solutions.md).
