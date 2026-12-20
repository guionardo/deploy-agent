# Reusable components and selection notes

These choices guide the first implementation PR. They do not add dependencies to this documentation-only foundation PR; each dependency must still be pinned, reviewed, and included in the dependency/license inventory when implementation starts.

| Concern | Candidate | Reuse boundary | Decision |
|---|---|---|---|
| CLI | `github.com/spf13/cobra` | Define command parsing and help/usage at the CLI boundary; keep domain operations in application packages. | Use Cobra for the Deploy Agent CLI. |
| Unit tests | `github.com/stretchr/testify` | Use assertions and requirements where they improve test clarity; keep production code independent of Testify. | Use Testify for unit tests. |
| Go utilities | `github.com/guionardo/go` | Reuse utilities when their existing API and behavior fit; do not duplicate helpers or create a mandatory dependency for trivial code. | Evaluate and reuse selectively. |
| TOML | [go-toml/v2](https://github.com/pelletier/go-toml) | Decode into separate structs with unknown-field rejection. | Use the pure Go decoder for v1 and keep semantic checks in Deploy Agent. |
| HTTP proxy | Go standard library or Caddy | Prefer standard library if lifecycle requirements fit; otherwise integrate a mature proxy without duplicating it. | Decide header trust, TLS, reload, and graceful drain behavior. |
| Process supervision | OS service APIs; `kardianos/service` as adapter candidate | Translate common lifecycle intents to systemd/launchd/SCM without hiding important platform semantics. | Qualify identity, groups/job objects, restart, and shutdown behavior. |
| Secret storage | [`gs-secrets`](https://github.com/guionardo/gs-secrets), platform key stores, SOPS/OpenBao integration candidates | `gs-secrets` provides a local encrypted file vault with AES-256-GCM, atomic writes, inter-process locking, Unix permissions, and Windows DACL support; use its Go library rather than its CLI for agent integration. Issue #1 was implemented and merged in [PR #2](https://github.com/guionardo/gs-secrets/pull/2), adding pluggable providers, OS credential stores, explicit recovery/import/export, and provider-aware rotation. The upstream implementation is now published as `v0.6.0`; integration should pin `github.com/guionardo/gs-secrets v0.6.0` and qualify the release rather than depending on an unreleased commit. | Qualify and reuse `gs-secrets` through `pkg/secrets`: select a setup-scoped vault path and explicit provider/account, never expose secret values in logs or process arguments, and keep recovery keys under separate protection. The file provider remains a documented fallback with weaker at-rest isolation than OS stores; migration cleanup and raw recovery-key protection remain operational responsibilities. |
| Python preparation | `uv` | Provider prepares locked environment and tools. | Pin and verify `uv` policy and artifacts. |
| Python serving | Granian, Waitress, or Uvicorn | Provider/runtime choice based on WSGI/ASGI and platform qualification. | Select default for Django scenario. |

## CLI dependency inventory

[go.mod](../../go.mod) pins versions and [go.sum](../../go.sum) records checksums. Review license and platform changes on upgrades and include applicable notices when distributing binaries.

| Scope | Modules | Licenses |
|---|---|---|
| CLI | Cobra, pflag, mousetrap (Windows) | Apache-2.0, BSD-3-Clause, Apache-2.0 respectively |
| Configuration | go-toml/v2 | MIT |
| Setup lock | golang.org/x/sys (Unix flock and Windows LockFileEx) | BSD-3-Clause |
| CI only | [GoHawk v0.8.1](https://github.com/kojah/gohawk/tree/v0.8.1) via versioned go install | MIT |
| Tests | Testify, go.yaml.in/yaml/v3 | MIT, MIT and Apache-2.0 respectively |
