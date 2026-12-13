# Proposal — Default Java plugin and existing-server migration

## Why

Java must exercise the same extension contract as external integrations without destroying existing installations. Preserve the current feature set while making Java the default removable plugin.

## What Changes

- Package existing Java loader/runtime/settings/add-on behavior behind the kernel contract.
- Install Java by default on fresh distributions and apply common removal/update rules.
- Add an idempotent association/configuration migration preserving server identity, folders, files and references.
- Preserve existing API/CLI/public-link flows and the separately accepted explicit EULA target.

## Capabilities

### New Capabilities

- `minecraft-java-adapter`: Default removable Java plugin with preserved existing data and behavior.

### Modified Capabilities

None: this repository has no promoted OpenSpec plugin capabilities. Existing behavior remains documented in DocTrail; these new capability deltas do not claim that Java behavior is newly implemented.

## Impact

internal/loader, internal/jvm, internal/runner/strategy, internal/server settings/player/add-on integration, SQLite mapping/startup migrations, release defaults and existing client DTOs. **Compatibility-sensitive:** generic server data must not break existing Java clients. No unrelated TUI removal is included.

## Dependencies and acceptance

Required predecessor acceptance: [plugin-kernel-contract](../2026-12-13-plugin-kernel-contract/proposal.md), [plugin-package-management](../2026-12-13-plugin-package-management/proposal.md), [plugin-web-extensions](../2026-12-13-plugin-web-extensions/proposal.md).

Trace: [canonical requirement register](../../../../docs/01-functional/plugins.md): RF-025; related RF-014, RF-018–RF-021, RF-028 and baseline RF-002–RF-011; RNF-009; RN-007, RN-011. Verification methods: [TC-015–TC-032](../../../../docs/04-quality-operations/plugins.md). Scenario criteria live in this change's specs and predecessor specs, not a second acceptance register.

## Preparation boundary

Owner accepted the target capability, not every recommended technical mechanism. Blocking design decisions are explicit in design.md and the first task group. This change is documentation/specification preparation only: no apply, sync, archive, application implementation, commit, publish or global installation.
