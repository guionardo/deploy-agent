# Threat model

The deployment source, manifest, release archive, dependencies, and hooks are untrusted executable inputs until authenticated, validated, and policy-approved. The host and application OS identity are also part of the trust model.

| Threat | Treatment | Required control or limitation |
|---|---|---|
| Compromised repository or release | Mitigate | Verify publisher/signature or digest, source policy, and audit identity before execution. |
| Mutable tags or unauthorized source changes | Mitigate | Prefer immutable release identity; tags are references, not proof. |
| Malicious dependencies or hooks | Mitigate/accept | Least privilege, reviewable policy, locked dependencies, timeouts, and explicit hook execution; application code remains a trust boundary. |
| Archive extraction/path traversal | Mitigate | Reject absolute paths, traversal, links and collisions; extract inside a controlled directory. |
| Credential leakage | Mitigate | Secret references, redaction, no secrets in command lines/logs, and least-privilege process environments. |
| Cross-setup access | Mitigate/accepted limitation | Separate paths, locks, credentials, and service identities where possible; shared OS identity is not strong isolation. |
| Process identity/privilege boundary | Mitigate | OS-native service accounts and documented privilege requirements; root/admin operation is not assumed safe. |
| Proxy header spoofing | Mitigate | Trust forwarded headers only from configured proxy peers; sanitize at the boundary. |
| Secret encryption-key compromise | Unresolved | Encryption protects storage compromise only; a compromised host or key can expose secrets. Use platform key protection and recovery procedures. |
| Interrupted deployment | Mitigate | Durable reconciliation record, idempotent phases, candidate isolation, and recovery state. |
| Database corruption/unsafe rollback | Mitigate/accepted limitation | Backup and compatibility gates; never restore a database merely because application rollback is selected. |
| Disk exhaustion | Mitigate | Capacity checks, bounded retention, cleanup policy, and explicit degraded state. |
| Orphaned processes | Mitigate | Process groups/job objects, PID identity checks, startup reconciliation, and service integration. |
| Port conflicts | Mitigate | Reservation, dynamic loopback ports, conflict diagnostics, and no blind replacement. |
| Untrusted local administrative requests | Mitigate | Authenticated local IPC, authorization by setup, replay/concurrency controls, and audit logs. |

The design does not promise isolation from a host administrator, a process with the same OS identity, a malicious application release that is legitimately authorized, or a compromised platform key store. These are explicit residual risks.
