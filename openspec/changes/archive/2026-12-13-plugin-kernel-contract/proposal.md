# Proposal — Plugin kernel contract

## Why

Current loader, launch and status seams assume Minecraft Java. Establish a public extension boundary so independent game adapters can reuse core services and survive plugin failures without game restarts.

## What Changes

- Introduce the microkernel host, language-neutral plugin manifest/protocol and official Go author SDK contract.
- Let plugins prepare/install/import/update games and describe launch/stop/configuration without unconditional Java behavior.
- Keep game process supervision/logs in the core; negotiate capabilities and reconcile plugin context after failure.
- Add adapters for console/files, metrics, backup policy/hooks, optional integrations and provider interaction requirements.

## Capabilities

### New Capabilities

- `plugin-protocol`: Manifest, host negotiation, provisioning plans and failure recovery.
- `server-service-adapters`: Reusable console/files, metrics, backup policy and optional integrations.
- `plugin-author-contract`: Language-neutral public contract and official Go author tooling.

### Modified Capabilities

None: this repository has no promoted OpenSpec plugin capabilities. Existing behavior remains documented in DocTrail; these new capability deltas do not claim that Java behavior is newly implemented.

## Impact

internal/server, internal/loader, internal/runner, internal/jvm, internal/backup, internal/domain, internal/storage, internal/ws and API/SDK boundaries. Proposed public plugin contracts and additive server configuration/association affect dependent changes. Do not replace authentication, persistence or the complete HTTP application.

## Dependencies and acceptance

First stage; resolve the kernel decision gates before implementation.

Trace: [canonical requirement register](../../../../docs/01-functional/plugins.md): RF-012, RF-016, RF-018–RF-021, RF-023, RF-024, RF-027, RF-028; RNF-006–RNF-008; RN-009, RN-010, RN-012. Verification methods: [TC-015–TC-032](../../../../docs/04-quality-operations/plugins.md). Scenario criteria live in this change's specs and predecessor specs, not a second acceptance register.

## Preparation boundary

Owner accepted the target capability, not every recommended technical mechanism. Blocking design decisions are explicit in design.md and the first task group. This change is documentation/specification preparation only: no apply, sync, archive, application implementation, commit, publish or global installation.
