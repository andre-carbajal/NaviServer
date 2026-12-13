# Recipe-based game platform

## Why

Main couples game creation and execution to Minecraft Java. The existing local plugin branch provides an extension substrate, but simple games should not require a custom binary plugin. Separate recipes from optional providers/UI and core-owned execution without rewriting the application.

## What Changes

- Audit/reconcile `feat/plugin-platform` before reusing its type registry, SDK, Java/Bedrock adapters, package lifecycle and UI bridge.
- Add a built-in generic recipe provider, immutable revisions and explicit instance pins.
- Normalize local execution, provisioning operations, capabilities and legacy migration.
- Reuse existing Web/CLI/services rather than duplicating a dashboard or plugin host.

## Capabilities

### New Capabilities

- `game-recipes`: validated imports, revision pinning and guarded activation (RF-100, RF-104).
- `recipe-execution`: recipe-backed local supervision and preservation (RF-101, RF-103).
- `recipe-extension-composition`: optional provider/UI binding and trust boundaries (RF-102, RNF-100).

### Modified Capabilities

None in the promoted OpenSpec root. Existing plugin specs remain owned by their original changes; the local integration does not synchronize or complete them.

## Impact

[Canonical requirements](../../../../docs/01-functional/game-platform.md), [design](../../../../docs/02-architecture/game-platform.md), [verification](../../../../docs/04-quality-operations/game-platform.md). Touches creation/runner/backup/domain/storage/API/WS, existing UI and CLI/SDK DTOs, packaging and tests. Reuse current dependencies; no new runtime dependency is selected.

Dependencies: G-01 audit and local plugin-platform integration strategy are complete for `feature/game-recipes-platform`; G-02 is resolved by the existing owner acceptance of Bedrock as the first additional type (2026-10-04). This does not authorize downloading/running the BDS artifact without explicit provider consent. The owner authorized local implementation on this new branch only. No commit, push, deployment, publication, sync/archive, live game-data change or private remote is authorized. Non-goals: mandatory Docker, native React module loading, universal Egg importer, marketplace, arbitrary scripting language, new games beyond the approved representative slice or automatic live updates. ADR-004 records a proposed target and the local branch strategy, not production acceptance.
