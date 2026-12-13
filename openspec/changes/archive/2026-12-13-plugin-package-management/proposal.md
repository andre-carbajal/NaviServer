# Proposal — Versioned plugin package management

## Why

A public author ecosystem needs installation from prebuilt releases without recompilation and lifecycle guards that cannot be bypassed by active or concurrently starting games.

## What Changes

- Add administrator installation/inventory APIs and versioned host-compatible GitHub Releases package selection.
- Stage/validate/activate packages with explicit trusted-code information and recoverable failure outcomes.
- Block removal with any associated server record, including Java.
- Add persisted manual/configurable automatic update policies; defer activation until all associated servers are stopped.

## Capabilities

### New Capabilities

- `plugin-packages`: GitHub release installation, compatibility and guarded update/removal.

### Modified Capabilities

None: this repository has no promoted OpenSpec plugin capabilities. Existing behavior remains documented in DocTrail; these new capability deltas do not claim that Java behavior is newly implemented.

## Impact

Plugin host/inventory storage, admin API, package downloader/installer, startup wiring and release author documentation. Management UI belongs to plugin-web-extensions. Synchronization must cover game starts, provisioning and stateful operations.

## Dependencies and acceptance

Required predecessor acceptance: [plugin-kernel-contract](../2026-12-13-plugin-kernel-contract/proposal.md).

Trace: [canonical requirement register](../../../../docs/01-functional/plugins.md): RF-013–RF-015; RNF-006, RNF-008, RNF-009; RN-007, RN-008, RN-009, RN-011, RN-012. Verification methods: [TC-015–TC-032](../../../../docs/04-quality-operations/plugins.md). Scenario criteria live in this change's specs and predecessor specs, not a second acceptance register.

## Preparation boundary

Owner accepted the target capability, not every recommended technical mechanism. Blocking design decisions are explicit in design.md and the first task group. This change is documentation/specification preparation only: no apply, sync, archive, application implementation, commit, publish or global installation.
