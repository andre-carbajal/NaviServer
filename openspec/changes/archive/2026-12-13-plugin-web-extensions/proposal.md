# Proposal — Plugin-aware web configuration and extensions

## Why

The current interface presents Minecraft fields and features. Games with different configuration and capabilities need reusable forms and independent packaged screens without a core frontend rebuild.

## What Changes

- Render plugin-declared configuration and optional metrics; validate configuration on the backend.
- Add admin plugin-management views backed by the preceding inventory/lifecycle APIs.
- Introduce both global pages and per-server tabs with an authorized operation bridge.
- Hide players, mods/add-ons and other unsupported capabilities in dashboard, detail and applicable public views.

## Capabilities

### New Capabilities

- `plugin-web-ui`: Declarative settings, capability-driven UI and packaged global/server screens.

### Modified Capabilities

None: this repository has no promoted OpenSpec plugin capabilities. Existing behavior remains documented in DocTrail; these new capability deltas do not claim that Java behavior is newly implemented.

## Impact

web navigation/routes, create/import/settings UI, dashboard/detail/public presentation and API contracts for capabilities, schemas and extension assets/actions. Existing authentication and scoped server permissions remain the access boundary.

## Dependencies and acceptance

Required predecessor acceptance: [plugin-kernel-contract](../2026-12-13-plugin-kernel-contract/proposal.md), [plugin-package-management](../2026-12-13-plugin-package-management/proposal.md).

Trace: [canonical requirement register](../../../../docs/01-functional/plugins.md): RF-017, RF-022; related RF-012–RF-015, RF-020, RF-023; RNF-008; RN-009, RN-012. Verification methods: [TC-015–TC-032](../../../../docs/04-quality-operations/plugins.md). Scenario criteria live in this change's specs and predecessor specs, not a second acceptance register.

## Implementation and acceptance boundary

The owner-approved implementation decisions and their alternatives are recorded in [design.md](design.md); local implementation on `feature/game-recipes-platform` is authorized. Contract acceptance and fixture/browser verification are distinct from real packaged-plugin/daemon and game-runtime acceptance, which remain open where the evidence says so. No sync, archive, commit, push, deployment, public release or global installation is authorized by this change.
