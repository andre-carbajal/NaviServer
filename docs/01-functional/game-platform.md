# Recipe-based game platform — requirements and behavior

## Status and vocabulary

All new requirements below remain **PROPOSED target behavior**; specification and implementation preparation are on local branch `feature/game-recipes-platform`, but recipe-engine behavior has not yet been accepted into `main`. Source `S1`: owner-supplied Pterodactyl summary and adaptation request, 2026-10-12. Source `S2`: local `feat/plugin-platform` at `185feff25c2d`, now merged into the feature worktree for reuse; its separate OpenSpec tasks remain incomplete. The first non-Java type is owner-accepted as Bedrock (2026-10-04); current provider constraints and terms are recorded in [context](../00-context/game-platform.md). Priority: P0 = first usable/safe local slice; P1 = subsequent hardening/composition; P2 = gated topology expansion. Priority is proposed, not a delivery promise.

- **Recipe**: immutable, versioned game installation/configuration/execution data. It is not a running plugin. Installer scripts and downloaded artifacts still execute trusted code.
- **Provider adapter**: trusted process implementing game-specific behavior that the generic recipe engine cannot express; the existing plugin SDK is the candidate contract.
- **Panel extension**: UI/integration contribution, possibly from the same package as a provider, but not required for every recipe.
- **Executor**: core-owned local-process/container backend.
- **Game addon**: mod/plugin loaded by the game, unrelated to panel privileges.
- **Revision pin**: recipe ID, version and content digest persisted with a server; update does not mutate old instances automatically.

## Functional register

Acceptance scenarios live in the linked OpenSpec files; TC cases define verification. This register is the canonical identifier/source/disposition/priority mapping, not a second implementation checklist.

| ID | Observable requirement | Source; status | Priority | Acceptance and verification |
|---|---|---|---|---|
| RF-100 | Import, validate and pin versioned game recipes without a game-specific core code change. | S1; PROPOSED | P0 | [Recipe scenarios](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/specs/game-recipes/spec.md); TC-100 |
| RF-101 | Provision and supervise a validated execution plan independent of Java, including endpoints, readiness and graceful stop. | S1/S2; PROPOSED | P0 | [Execution scenarios](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/specs/recipe-execution/spec.md); TC-101 |
| RF-102 | Compose optional provider/UI extensions with recipes while preserving common services and game-native addon separation. | S1/S2; PROPOSED | P1 | [Composition scenarios](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/specs/recipe-extension-composition/spec.md); TC-102 |
| RF-103 | Preserve existing Java instances and supported Web/CLI/API flows during migration. | S1/S2; PROPOSED | P0 | [Preservation scenarios](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/specs/recipe-execution/spec.md); TC-103 |
| RF-104 | Apply recipe changes explicitly to stopped instances, with preflight, operation identity and recoverable staging. | S1/S2; PROPOSED | P1 | [Revision scenarios](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/specs/game-recipes/spec.md); TC-104 |
| RF-105 | Run a game in an individually managed container, with verified limits, endpoint mappings and persistent files. | S1; PROPOSED; G-03 code-only approved, runtime gate open | P2 | [Container scenarios](../../openspec/changes/container-game-execution/specs/container-executor/spec.md); TC-105; candidate preflight tuple is rootless Podman Linux/amd64 >=5.8.9, not yet runtime-certified |

## Non-functional register

| ID | Quality scenario / target | Source; status | Priority | Verification |
|---|---|---|---|---|
| RNF-100 | For denied or forged requests, reject cross-server/job access; never expose secrets in logs/UI; describe backend code as trusted, not sandboxed. | S1/S2; PROPOSED | P0 | TC-102, TC-107; all entry points including WS and extension bridge |
| RNF-101 | Inject a plugin failure, duplicate request or migration/activation failure: no duplicate process, silent instance deletion or replacement of usable data. Latency/RPO/RTO TBD. | S2; PROPOSED | P0 | TC-103, TC-104, TC-108 |
| RNF-102 | Reject unsupported OS/arch/backend before installing; explicitly report unenforceable hard limits rather than claiming isolation. A code-level candidate tuple does not become supported until effective limits and game behavior are accepted. | S1/S2; PROPOSED | P2 | TC-100, TC-105 |

## Domain rules

| ID | Rule | Source; status | Applies to |
|---|---|---|---|
| RN-100 | The execution owner is the local core, never the provider process or browser. Only the local executor may launch that instance. | S2; PROPOSED | RF-101 |
| RN-101 | Updating a catalog recipe does not update an existing instance's pinned revision. No in-use revision may be removed. | S1; PROPOSED | RF-100, RF-104 |
| RN-102 | Creation, downloads requiring consent, and first start must not silently accept provider terms. Preserve the existing accepted EULA target RF-011. | S2/existing baseline; PROPOSED generalization | RF-101, RF-103 |
| RN-103 | Tags/features filter presentation, but authorization comes from core permissions and declared extension operations. | S1/S2; PROPOSED | RF-102, RNF-100 |
| RN-104 | Backup, restore, instance migration and revision activation require STOPPED plus no live executor handle; schedulers defer, never stop games implicitly. | S2; PROPOSED preservation | RF-103, RF-104, RF-105 |

## User stories

| ID | Story | Requirements |
|---|---|---|
| HU-100 | As an admin, I want to import a recipe and create its game without rebuilding the daemon. | RF-100, RF-101 |
| HU-101 | As an operator, I want common console/files/backups and only compatible optional screens. | RF-102, RNF-100 |
| HU-102 | As an existing Java admin, I want migration and revision changes without losing my world or identifiers. | RF-103, RF-104 |
| HU-103 | As a community author, I want a declarative recipe for simple games and an SDK escape hatch for complex providers. | RF-100, RF-102 |
| HU-104 | As an admin who chooses container hosting, I want verifiable limits and persistent world data. | RF-105, RNF-102 |

## Use-case view — proposed

```mermaid
flowchart LR
  admin([Administrator]) --> import[Import and validate recipe]
  admin --> create[Create or migrate game instance]
  operator([Scoped operator]) --> manage[Console, files, metrics, stopped backups]
  author([Recipe or extension author]) --> publish[Prepare versioned package]
  admin --> revision[Review and apply stopped revision update]
  admin --> topology[Choose container hosting - gated]
  create --> consent[Resolve explicit terms and credentials]
```

## CU-100 — create a game from a recipe

Actor: administrator. Trigger: select a recipe from the existing Dashboard creation modal or compatible CLI/API. Preconditions: validated compatible revision; owner decisions for the involved backend resolved; admin authorized; required provider consent/credentials obtained separately.

1. Core returns recipe schema, capabilities and optional compatible custom form.
2. Core validates submitted draft, selected backend, revision digest and endpoint allocation; it creates an identified provisioning operation.
3. Recipe engine or provider prepares only the owned staging directory, reporting progress and cancellation.
4. Core commits a stopped server record and its pinned configuration only after provisioning succeeds. Starting is a separate authorized action and rechecks terms/state.
5. Executor launches one game, tracks readiness, logs and actual exit independently from provider availability.

Alternatives: incompatible host/schema fails before execution; port conflict revalidates the complete endpoint set; provider timeout/cancel rolls back owned staging and releases reservations; provider terms missing blocks the relevant action; repeated identical request returns the same operation, whereas changed payload with the same ID is rejected. No server/world from an existing directory is deleted during cleanup. See RF-100, RF-101, RF-104 and RN-102.

## Primary sequence — proposed local walking skeleton

```mermaid
sequenceDiagram
  actor A as Administrator
  participant W as Existing UI or CLI
  participant C as Core API and operation coordinator
  participant R as Recipe provider or game adapter
  participant E as Core executor
  participant G as Game
  A->>W: Choose pinned recipe and configuration
  W->>C: Authorized provision request + operation ID
  C->>C: Validate permission, schema, terms, endpoints
  C->>R: Prepare owned staging workspace
  R-->>C: Artifacts and normalized plan or error
  C->>C: Persist stopped instance and pinned revision
  A->>W: Start
  W->>C: Authorized start request
  C->>C: Recheck instance state and required consent
  C->>E: Launch validated plan once
  E->>G: Spawn and own handles
  G-->>E: Output or exit
  E-->>C: Readiness, logs and lifecycle state
  C-->>W: Scoped updates
```

## Traceability

| Source capability | Requirement/rules | Story/case | Design boundary | Verification | OpenSpec |
|---|---|---|---|---|---|
| Eggs/catalog/config/install | RF-100, RF-104, RN-101 | HU-100, HU-103, CU-100 | Recipe registry/provider | TC-100, TC-104 | recipe-based-game-platform |
| Generic runtime/network/readiness/stop | RF-101, RN-100, RN-102 | HU-100, CU-100 | Plan/executor | TC-101, TC-108 | recipe-based-game-platform |
| Screens/SDK/tags/mod separation | RF-102, RN-103, RNF-100 | HU-101, HU-103 | Existing plugin seam/bridge | TC-102, TC-107 | recipe-based-game-platform |
| Preserve old servers and services | RF-103, RN-104, RNF-101 | HU-102 | Additive data/legacy API/backup | TC-103, TC-108 | recipe-based-game-platform |
| Per-game container | RF-105, RNF-102 | HU-104 | Container executor | TC-105 | container-game-execution, G-03 |

[Architecture](../02-architecture/game-platform.md) defines contracts; [quality cases](../04-quality-operations/game-platform.md) define the checks. Dispositions for unmapped upstream features are retained in [context](../00-context/game-platform.md), not silently committed.
