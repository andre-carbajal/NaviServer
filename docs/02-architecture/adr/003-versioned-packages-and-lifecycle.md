# ADR-003 — Distribute versioned packages and guard plugin lifecycle

- **Status:** Accepted (target; not implemented).
- **Date:** 2026-10-04.
- **Source:** Owner-confirmed distribution, updates, removal and Java default policy.

## Context and decision drivers

Administrators need third-party integrations without compiling NaviServer. Updating/removing a dependency must not disrupt associated servers or lose their data.

## Considered options

1. Recompile plugins from repository source at installation: toolchain/dependency burden; not selected.
2. Marketplace/catalog: optional future distribution, not committed.
3. Versioned GitHub Releases packages selected for supported hosts: accepted approach.

## Decision

Install prebuilt versioned packages from a GitHub repository URL. Declare compatibility and platform support; reject unsupported installation. Offer manual/configurable automatic updates, but wait until all associated servers are stopped without stopping them automatically. Block removal while associated server records exist. Minecraft Java is installed by default and obeys the same removal rule.

## Consequences

Authors maintain release artifacts, manifests and compatibility documentation. Lifecycle checks must share synchronization with start/provision/update paths, not merely inspect stale statuses. Transactional activation/rollback and package verification mechanisms need concrete design before coding. A daemon restart may be necessary; operators must understand its existing shutdown behavior. No signature authority or default automatic-update mode is accepted yet.

## Revisit when

GitHub distribution becomes insufficient, an accepted trust authority is introduced, or safe package upgrades require migration incompatible with the agreed stopped-server gate.

## Related

[Package-management change](../../../openspec/changes/archive/2026-12-13-plugin-package-management/design.md), [requirements](../../01-functional/plugins.md), [ADR-001](001-microkernel-process-ownership.md).
