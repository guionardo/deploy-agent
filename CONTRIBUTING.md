# Contributing

Deploy Agent is built in small, reviewable increments. Start with the [vision](docs/vision.md), [requirements](docs/requirements.md), [architecture](docs/architecture.md), and relevant [ADRs](docs/adr/README.md).

## Change expectations

Keep runtime-specific code behind the runtime-provider boundary, preserve all three first-class platforms, and explain material architectural changes in an ADR. Do not add a dependency when the standard library or an existing mature dependency is sufficient.

Documentation changes should link requirements to qualification scenarios and ADRs where relevant. Mark research conclusions and behavior as verified or unverified; do not claim tests have passed when they have only been specified.

## Before opening a pull request

Run `go run github.com/kojah/gohawk@v0.8.1 ./...` from the module root to reproduce the [GoHawk](https://gohawk.dev/) checks for resource lifetimes and concurrency. CI caches the analyzer binary by OS, architecture, Go version and GoHawk version. Keep the version in sync with `GOHAWK_VERSION` in the Go workflow. Update the Go version in `go.mod` when adopting toolchain patches.

Run the checks appropriate to the change. For Go changes, run formatting, tests, race detection, `go vet`, and vulnerability checks. For documentation changes, run `git diff --check` and validate Markdown, links, and Mermaid where tools are available. Include limitations and unverified behavior in the PR description.
