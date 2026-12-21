# ADR-0018: Release source providers

- Status: Proposed
- Date: 2026-12-20
- Requirements: [REQ-001](../requirements.md#product-requirements)

## Context

The initial distribution workflow is expected to consume releases published by
GitHub. The same deployment contract must remain usable with GitLab, Gitea,
Bitbucket, Azure DevOps and other release providers without coupling the reconciler to one
vendor API.

The current HTTP fetch path already provides bounded download, digest
verification and private staging. Provider-specific discovery must be kept
separate from that common path.

## Decision

Represent release discovery behind a provider boundary. A provider resolves a
release selector and asset policy into a download URL, immutable release
identity and expected SHA-256 digest. The common acquisition layer then
downloads, verifies and stages the artifact.

The implemented adapters cover GitHub Releases, GitLab Releases, Gitea Releases,
Bitbucket downloads and tagged repository artifacts, Azure Repos tagged files,
and Azure Artifacts NuGet packages. GitHub, GitLab and Gitea support an
explicit repository, release selector (`latest` or a tag) and asset name.
Bitbucket and Azure modes require explicit selectors where their source APIs do
not provide a release abstraction. `latest` is a convenience selector, not an
immutable identity; the local digest pin remains required before staging.

The generic HTTP provider remains useful for a directly authorized URL. The
vendor adapters implement the same provider contract rather than adding
vendor-specific branches to the reconciler.

Providers must not log tokens, response bodies or asset contents. A provider
failure must leave the active release untouched. A resolved artifact is still
subject to the common size, timeout, redirect, digest and staging policies.

## Consequences

The reconciler stays vendor-neutral and the common security checks are reused.
Each provider adds API authentication, rate-limit, pagination, release-selector
and API-compatibility concerns. The `latest` selector can change between polls,
so production policy should support pinning a tag or digest when predictable
rollouts are required.

## Qualification

Provider contract tests use local HTTP fixtures. Qualification still needs
public/private provider matrices, missing assets, digest mismatch, API outage,
credential redaction, and cross-platform execution evidence for all adapters.

## References

- [ADR-0001: Pull-based deployment](0001-pull-based-deployment.md)
- [ADR-0017: Source polling and artifact acquisition](0017-source-polling-and-artifact-acquisition.md)
- [GitHub REST API: releases](https://docs.github.com/en/rest/releases/releases)
- [GitHub REST API: release assets](https://docs.github.com/en/rest/releases/assets)
