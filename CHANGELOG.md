# Changelog

## Unreleased

- Resume interrupted staging from verified copies and serialize writers per setup. Require Go 1.27.5 or later.

- Added read-only `status` and idempotent `reconcile --artifact` for locally pinned artifacts.

- Established the Deploy Agent product vision, requirements, architectural baseline, ADR set, research plan, threat model, and qualification strategy.
- Added offline validation of the initial v1 manifest and setup fields with `deploy-agent validate`.
