# Engineering rules

These rules apply to all future changes to Deploy Agent.

- Read the relevant ADRs before implementation.
- Preserve accepted architectural decisions; record changes in an ADR.
- Do not expand scope without a written justification.
- Use incremental, reviewable pull requests.
- Prefer the Go standard library and mature dependencies.
- Keep runtime-specific behavior outside the core.
- Preserve Linux, Windows, and macOS compatibility.
- Never commit secrets or real credentials.
- Never implement custom cryptographic algorithms; use reviewed libraries and platform facilities.
- Before committing Go changes, when applicable, run formatting, tests, race detection, vet, and vulnerability checks.
- Record limitations and unverified behavior.
- Never merge your own pull request.

This PR establishes documentation only. It does not authorize speculative package scaffolding or functional implementation.
