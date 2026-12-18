# Reusable components and selection notes

This is a shortlist for later evaluation, not an approval to add dependencies.

| Concern | Candidate | Reuse boundary | Decision needed later |
|---|---|---|---|
| TOML | Mature Go TOML parser | Parse and validate manifests/configuration; keep domain validation in Deploy Agent. | Compare license, strictness, and cross-platform behavior. |
| HTTP proxy | Go standard library or Caddy | Prefer standard library if lifecycle requirements fit; otherwise integrate a mature proxy without duplicating it. | Decide header trust, TLS, reload, and graceful drain behavior. |
| Process supervision | OS service APIs; `kardianos/service` as adapter candidate | Translate common lifecycle intents to systemd/launchd/SCM without hiding important platform semantics. | Qualify identity, groups/job objects, restart, and shutdown behavior. |
| Secret storage | Platform key stores; SOPS/OpenBao integration candidates | Keep encryption policy and revision metadata explicit; use reviewed cryptography. | Decide local-only default and optional external integration. |
| Python preparation | `uv` | Provider prepares locked environment and tools. | Pin and verify `uv` policy and artifacts. |
| Python serving | Granian, Waitress, or Uvicorn | Provider/runtime choice based on WSGI/ASGI and platform qualification. | Select default for Django scenario. |

No dependency is selected by this document. License compatibility, maintenance, supply-chain verification, binary distribution, and platform qualification are release-blocking questions for implementation.
