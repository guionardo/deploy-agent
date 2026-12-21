# ADR-0019: Bitbucket source modes

- Status: Proposed
- Date: 2026-12-21
- Requirements: [REQ-001](../requirements.md#product-requirements)

## Context

Bitbucket Cloud does not expose a release resource equivalent to GitHub,
GitLab, or Gitea. Its official APIs expose repository tags and repository
downloads as separate resources. A repository download is not intrinsically
bound to a tag or release, so treating it as `latest` would silently create a
different trust and rollout model.

## Decision

Do not add a `bitbucket-release` provider that pretends Bitbucket has releases.
Bitbucket support exposes explicit source modes with one
of these semantics:

1. `bitbucket-download`: select an exact repository download filename and verify
   it with the setup-local SHA-256 pin. The download is not claimed to be a
   release or tag.
2. `bitbucket-tag`: select an explicit tag and acquire one repository artifact
   at an absolute path through the Bitbucket source API. `latest` is not
   allowed unless a deterministic tag ordering policy is explicitly defined.

Both modes must use the same vault token references, bounded acquisition,
redirect policy, and staging path as the existing release providers.

## Consequences

Bitbucket users get an honest source identity instead of a misleading release
abstraction. The configuration has one additional mode decision, but the agent
does not infer version semantics from an unversioned downloads collection.

## Qualification

Add contract tests for private and public repositories, exact filename/tag
selection, pagination, missing downloads, authentication redaction, digest
mismatch, and API outage. Document whether Bitbucket Cloud and Bitbucket Data
Center are separate adapters; their APIs and authentication models differ.

## References

- [ADR-0018: Release source providers](0018-release-source-providers.md)
- [Bitbucket Cloud refs API](https://developer.atlassian.com/cloud/bitbucket/rest/api-group-refs/)
- [Bitbucket Cloud repository API](https://developer.atlassian.com/cloud/bitbucket/rest/api-group-repositories/)
