# ADR-0020: Azure DevOps source modes

- Status: Proposed
- Date: 2026-12-21
- Requirements: [REQ-001](../requirements.md#product-requirements)

## Context

Azure DevOps uses “Releases” for release-pipeline executions and environments.
That API describes deployment orchestration, approvals, and environments; it
is not a generic application release-asset catalog. Downloadable content is
provided through Azure Repos Git items/blobs or Azure Artifacts package feeds.

## Decision

Do not add an `azure-release` provider that treats a pipeline release as an
application archive. The first implemented Azure mode is `azure-git-tag`;
`azure-artifact` now supports explicit NuGet package versions. Future support
may expose additional explicit source modes:

1. `azure-git-tag`: acquire a file from an explicit
   Azure Repos tag and verify it with the setup-local SHA-256 pin.
2. `azure-artifact`: resolve an exact NuGet package feed, package name, and
   version, then download that package through the Azure Artifacts API. Other
   package types remain future work.

The `latest` selector is not allowed until a deterministic version policy is
defined for the selected repository or feed. Pipeline release IDs may be
recorded as deployment metadata later, but they do not identify the bytes to
stage.

Both modes must reuse vault token references, bounded downloads, redirect
credential stripping, digest verification, and setup-scoped staging.

## Consequences

Azure DevOps support remains explicit about whether the source is Git or a
package feed. The agent does not accidentally couple application deployment to
Azure pipeline environments, approvals, or deployment state.

## Qualification

Add contract tests for Azure Repos tags, package feed versions, private-project
authentication, exact version selection, missing artifacts, digest mismatch,
pagination, and API outage. Document the supported package types and whether
Azure DevOps Server is a separate adapter from Azure DevOps Services.

## References

- [ADR-0018: Release source providers](0018-release-source-providers.md)
- [Azure DevOps Releases API](https://learn.microsoft.com/en-us/rest/api/azure/devops/release/releases)
- [Azure DevOps Git Items API](https://learn.microsoft.com/en-us/rest/api/azure/devops/git/items/get)
- [Azure Artifacts package APIs](https://learn.microsoft.com/en-us/rest/api/azure/devops/artifactspackagetypes/nuget)
