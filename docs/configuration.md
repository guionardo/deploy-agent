# Configuration

The universal application manifest is `deploy-agent.toml`. It describes portable application intent: source identity, runtime provider, build/prepare steps, process command, health checks, proxy intent, and migration policy. It must not contain machine-local credentials.

The local `setup.toml` describes installation-specific values: setup identity, directories, service integration, source credentials references, port policy, resource limits, secret-store location, and local administrative policy. It is not copied from a release.

Environment resolution is explicit and ordered: validated setup values, secret references resolved by the secret store, declared dotenv files, then narrowly scoped inherited values. The implementation must define precedence, redaction, encoding, and whether a value is allowed in logs before accepting a manifest.

Configuration and secret revisions are independent of application release revisions. Rotation must not require a new application release. Configuration changes must be reconciled atomically from the observer's perspective, with the old process retained until the new process passes its lifecycle gates.
