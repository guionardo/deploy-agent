# Reusable components and selection notes

These choices guide the first implementation PR. They do not add dependencies to this documentation-only foundation PR; each dependency must still be pinned, reviewed, and included in the dependency/license inventory when implementation starts.

| Concern | Candidate | Reuse boundary | Decision |
|---|---|---|---|
| CLI | `github.com/spf13/cobra` | Define command parsing and help/usage at the CLI boundary; keep domain operations in application packages. | Use Cobra for the Deploy Agent CLI. |
| Unit tests | `github.com/stretchr/testify` | Use assertions and requirements where they improve test clarity; keep production code independent of Testify. | Use Testify for unit tests. |
| Go utilities | `github.com/guionardo/go` | Reuse utilities when their existing API and behavior fit; do not duplicate helpers or create a mandatory dependency for trivial code. | Evaluate and reuse selectively. |
| TOML | Mature Go TOML parser | Parse and validate manifests/configuration; keep domain validation in Deploy Agent. | Compare license, strictness, and cross-platform behavior. |
| HTTP proxy | Go standard library or Caddy | Prefer standard library if lifecycle requirements fit; otherwise integrate a mature proxy without duplicating it. | Decide header trust, TLS, reload, and graceful drain behavior. |
| Process supervision | OS service APIs; `kardianos/service` as adapter candidate | Translate common lifecycle intents to systemd/launchd/SCM without hiding important platform semantics. | Qualify identity, groups/job objects, restart, and shutdown behavior. |
| Secret storage | [`gs-secrets`](https://github.com/guionardo/gs-secrets), platform key stores, SOPS/OpenBao integration candidates | `gs-secrets` provides a local encrypted file vault with AES-256-GCM, atomic writes, inter-process locking, Unix permissions, and Windows DACL support; use its Go library rather than its CLI for agent integration. | Re-evaluate [gs-secrets issue #1](https://github.com/guionardo/gs-secrets/issues/1) when secret-store implementation begins. Reuse it if key protection, recovery/migration, rotation, multiplatform behavior, setup scoping, and dependency/license review meet the requirements; otherwise contribute or implement the missing boundary. |
| Python preparation | `uv` | Provider prepares locked environment and tools. | Pin and verify `uv` policy and artifacts. |
| Python serving | Granian, Waitress, or Uvicorn | Provider/runtime choice based on WSGI/ASGI and platform qualification. | Select default for Django scenario. |

Dependency selection remains subject to license compatibility, maintenance, supply-chain verification, binary distribution, and platform qualification. The first implementation PR must add the dependency inventory and pin versions or otherwise document the update policy.
