# Security policy

Deploy Agent treats the application manifest, release archive, dependencies, and deployment hooks as executable trust boundaries. Report suspected vulnerabilities privately to the repository maintainers rather than opening a public issue with exploit details.

The agent is intended to run with the least practical OS privilege and one setup per deployed application. Separate directories or encrypted vaults are not considered strong isolation when processes share an OS identity.

Security design and unresolved risks are tracked in [the threat model](docs/threat-model.md). This project does not promise that application code, release sources, deployment hooks, or a compromised host are trustworthy.

Do not commit credentials, private keys, production configuration, or secret-bearing fixtures.
