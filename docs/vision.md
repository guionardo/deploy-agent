# Vision

Deploy Agent is a lightweight, cross-platform, pull-based deployment and application lifecycle agent for self-hosted environments.

> One setup. One agent. One application.

The initial qualification scenario is a Django application using SQLite that is currently hosted externally and must be deployed to a customer's machine without inbound administrative access. The agent retrieves authorized releases, prepares the runtime, executes deployment hooks, supervises the application, exposes HTTP through a reverse proxy, monitors health, and performs safe recovery.

The agent has no mandatory central control plane, container runtime, tunnel provider, or multi-application process. External connectivity, including Cloudflare Tunnel, remains outside its responsibilities.
