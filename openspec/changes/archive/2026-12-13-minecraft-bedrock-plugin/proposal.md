# Proposal — First non-Java integration: Minecraft Bedrock

## Why

Bedrock is the first concrete non-Java adapter and the acceptance proof that the plugin contract, UI and shared services are not merely renamed Java abstractions.

## What Changes

- Publish a versioned supported-host Bedrock adapter using the public contract and Go SDK.
- Implement actual artifact/runtime preparation and import, declared settings and native execution/stop plans.
- Use protocol-aware networking and common console/files, CPU/RAM/disk and game-aware backups.
- Declare optional player/add-on/integration capabilities only when implemented and verified.

## Capabilities

### New Capabilities

- `minecraft-bedrock-adapter`: Bedrock provisioning, native execution and shared-service conformance.

### Modified Capabilities

None: this repository has no promoted OpenSpec plugin capabilities. Existing behavior remains documented in DocTrail; these new capability deltas do not claim that Java behavior is newly implemented.

## Impact

An independent Bedrock plugin package and its provider adapters/conformance tests; kernel changes only for proven generic contract gaps. No Terraria/Hytale adapter, game-server redistribution license assumption or speculative platform matrix is included.

## Dependencies and acceptance

Required predecessor acceptance: [plugin-kernel-contract](../2026-12-13-plugin-kernel-contract/proposal.md), [plugin-package-management](../2026-12-13-plugin-package-management/proposal.md), [plugin-web-extensions](../2026-12-13-plugin-web-extensions/proposal.md), [minecraft-java-plugin-migration](../2026-12-13-minecraft-java-plugin-migration/proposal.md).

Trace: [canonical requirement register](../../../../docs/01-functional/plugins.md): RF-026; related RF-012, RF-016–RF-022, RF-027, RF-028; RNF-006, RNF-007; RN-009, RN-010. Verification methods: [TC-015–TC-032](../../../../docs/04-quality-operations/plugins.md). Scenario criteria live in this change's specs and predecessor specs, not a second acceptance register.

## Preparation boundary

Owner accepted the target capability, not every recommended technical mechanism. Blocking design decisions are explicit in design.md and the first task group. This change is documentation/specification preparation only: no apply, sync, archive, application implementation, commit, publish or global installation.
