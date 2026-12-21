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

The first providers to qualify are GitHub Releases, GitLab Releases, and Gitea Releases. They support an explicit
repository, release selector (`latest` or a tag) and asset name. `latest` is a
convenience selector, not an immutable identity; the resolved release ID, tag
and asset digest must be recorded before staging.

The generic HTTP provider remains useful for a directly authorized URL. GitLab,
Gitea, Bitbucket and Azure DevOps should implement the same provider contract rather than
adding vendor-specific branches to the reconciler.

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

Add provider contract tests with a local HTTP fixture and qualify GitHub, GitLab, and Gitea
discovery for public and private repositories, latest and tag selectors,
missing assets, prerelease/draft rejection, digest mismatch, API outage and
credential redaction. The same contract should be reused for Gitea,
Bitbucket and Azure DevOps adapters.

## References

- [ADR-0001: Pull-based deployment](0001-pull-based-deployment.md)
- [ADR-0017: Source polling and artifact acquisition](0017-source-polling-and-artifact-acquisition.md)
- [GitHub REST API: releases](https://docs.github.com/en/rest/releases/releases)
- [GitHub REST API: release assets](https://docs.github.com/en/rest/releases/assets)
