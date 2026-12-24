# Plugin platform — requirements, rules and traceability

## Status and acceptance authority

**ACCEPTED TARGET, NOT IMPLEMENTED.** Origin for every new functional requirement: owner decisions in the plugin discussion approved on 2026-10-04. [Context](../00-context/plugins.md) preserves scope, exclusions and pending options. Existing requirements RF-001–RF-011, RNF-001–RNF-005 and rules RN-001–RN-006 remain in [the baseline](index.md); identifiers are continued, never reassigned.

The linked **OpenSpec requirement scenarios are the canonical acceptance criteria** for these target behaviors. This register supplies source, decision status, priority and navigation, not a second copy of the scenarios. Test-case IDs reference [canonical verification](../04-quality-operations/plugins.md); actual executed coverage and remaining acceptance are recorded in [implementation evidence](../04-quality-operations/plugin-implementation-evidence.md). All priorities remain **TBD**, consistent with the baseline: stage order is a dependency sequence, not an invented ranking.

## Functional requirement register

| ID | Required behavior | Origin / decision status | Priority | Acceptance criteria / verification |
|---|---|---|---|---|
| RF-012 | Declared identity and capabilities. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-016, TC-027. |
| RF-016 | Plugin-specific provisioning and import. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-020. |
| RF-018 | Core-owned game lifecycle. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-022, TC-023. |
| RF-027 | Plugin-failure recovery without game restart. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-023. |
| RF-028 | Provider interaction extension. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-032. |
| RF-019 | Reusable console and file services. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/server-service-adapters/spec.md); TC-024. |
| RF-020 | Common and additional metrics. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/server-service-adapters/spec.md); TC-025. |
| RF-021 | Core backups with plugin selection and actions. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/server-service-adapters/spec.md); TC-026. |
| RF-023 | Optional plugin integrations. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/server-service-adapters/spec.md); TC-028. |
| RF-024 | Official Go SDK and language-neutral author contract. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-author-contract/spec.md); TC-029. |
| RF-013 | Install versioned GitHub release packages. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-package-management/specs/plugin-packages/spec.md); TC-015, TC-016. |
| RF-014 | Guard plugin removal. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-package-management/specs/plugin-packages/spec.md); TC-017, TC-019. |
| RF-015 | Stopped-server plugin updates. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-package-management/specs/plugin-packages/spec.md); TC-018, TC-019. |
| RF-017 | Declared game configuration. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-web-extensions/specs/plugin-web-ui/spec.md); TC-021. |
| RF-022 | Capability-driven global and server screens. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-plugin-web-extensions/specs/plugin-web-ui/spec.md); TC-027, TC-025. |
| RF-025 | Default Java plugin and preservation migration. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-minecraft-java-plugin-migration/specs/minecraft-java-adapter/spec.md); TC-030, TC-017, TC-032. |
| RF-026 | First additional Bedrock integration. | Owner, 2026-10-04; ACCEPTED target; implementation under verification. | TBD | [Canonical scenarios](../../openspec/changes/archive/2026-12-13-minecraft-bedrock-plugin/specs/minecraft-bedrock-adapter/spec.md); TC-031, TC-023, TC-026. |

## Non-functional requirement register

Every row is an accepted owner constraint or a quality consequence explicitly tied to it; implementation thresholds remain pending where noted. These are not claims that the current software meets them.

| ID | Quality requirement | Origin / status | Priority and target | Acceptance criteria / verification |
|---|---|---|---|---|
| RNF-006 | **Independent compatibility:** Plugins shall be installable without rebuilding NaviServer and reject incompatible host/protocol combinations. | Owner distribution, multi-language and platform decisions; ACCEPTED target. | TBD; Compatibility is observable; protocol/schema major and compatibility-constraint semantics are selected, while native Windows/macOS conformance and real package-runtime acceptance remain open. | Canonical scenarios: [RF-012](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-016, TC-029. |
| RNF-007 | **Failure containment:** Plugin failure shall preserve original game processes and permit reconnection without duplicate launch. | Owner failure/recovery decision; ACCEPTED target. | TBD; No recovery-time SLO; reconnect uses bounded 1–30 s backoff without replaying mutations; native cross-platform conformance remains open. | Canonical scenarios: [RF-027](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-023. |
| RNF-008 | **Explicit trust and caller protection:** Installation shall disclose daemon-level executable trust; core-facing operations shall preserve user authorization and avoid credential logging. | Owner trusted-code decision plus existing RNF-001 boundary; ACCEPTED target. | TBD; No sandbox guarantee; publisher-authentication/signature authority is not provided (D-03), and the full browser/version/availability matrix remains open (D-04). | Canonical scenarios: [RF-013](../../openspec/changes/archive/2026-12-13-plugin-package-management/specs/plugin-packages/spec.md) and [RF-028](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/specs/plugin-protocol/spec.md); TC-015, TC-024, TC-027, TC-032. |
| RNF-009 | **Preserved migration and safe activation:** Migration shall preserve existing server identity/data; interrupted activation shall not replace a usable plugin with a partial version. | Owner Java preservation/update constraints; ACCEPTED target, safe activation design consequence. | TBD; Supported downgrade window and RPO/RTO are unspecified; downgrade requires a compatible version-specific data snapshot (D-06). | Canonical scenarios: [RF-025](../../openspec/changes/archive/2026-12-13-minecraft-java-plugin-migration/specs/minecraft-java-adapter/spec.md) and [RF-015](../../openspec/changes/archive/2026-12-13-plugin-package-management/specs/plugin-packages/spec.md); TC-018, TC-030. |

## Domain rules

| ID | Accepted invariant | Source | Related requirements | Verification |
|---|---|---|---|---|
| RN-007 | Plugin removal is blocked while any associated server record exists, even if stopped; required bundled plugins (Minecraft Java) cannot be removed at all. | Owner, 2026-10-04 / updated 2026-12-24. | RF-014, RF-025 | TC-017, TC-019 |
| RN-008 | Plugin activation/update waits until all associated servers are stopped; the updater does not stop them automatically. | Owner, 2026-10-04. | RF-015, RF-018 | TC-018, TC-019 |
| RN-009 | Unsupported host installation is rejected; unsupported optional functions are hidden. | Owner, 2026-10-04. | RF-012, RF-013, RF-022, RF-026 | TC-016, TC-027, TC-031 |
| RN-010 | Game state and plugin availability are independent; plugin recovery never duplicates game launch. | Owner, 2026-10-04. | RF-018, RF-027, RNF-007 | TC-022, TC-023 |
| RN-011 | Java is required and installed by default on fresh installations, cannot be removed, and existing Java server data must be preserved. | Owner, 2026-10-04 / updated 2026-12-24. | RF-014, RF-025, RNF-009 | TC-017, TC-030 |
| RN-012 | Plugins run trusted code with daemon permissions; core/API/UI caller authorization remains required. | Owner trust decision and existing authorization boundary. | RF-013, RF-019, RF-023, RNF-008 | TC-015, TC-024, TC-028 |

## User stories

| ID | Actor, need and outcome | Requirements |
|---|---|---|
| HU-011 | As an administrator, I want to install a compatible release from a GitHub URL so I can add a game type without rebuilding NaviServer. | RF-012, RF-013 |
| HU-012 | As an administrator, I want guarded manual/automatic updates and removal so plugin maintenance does not disrupt associated servers. | RF-014, RF-015 |
| HU-013 | As an administrator, I want to create a game server through its supported plugin screen or a declarative recipe so the instance uses the right configuration flow. | RF-016, RF-017, RF-018, RF-028 |
| HU-014 | As an administrator, I want plugin-declared settings so non-Java games do not inherit irrelevant Java configuration. | RF-017 |
| HU-015 | As a permitted operator, I want common console/files/resources and declared extra metrics so I can manage different games consistently. | RF-019, RF-020, RF-027 |
| HU-016 | As a permitted operator, I want reusable backups with game-specific preparation and file selection so archives contain the appropriate data. | RF-021 |
| HU-017 | As an external author, I want an official Go SDK, a language-neutral contract and UI/integration extension points so I can publish an independently installable game adapter. | RF-022, RF-023, RF-024 |
| HU-018 | As an existing Java administrator, I want migration to the default plugin without recreating my servers so identity, configuration and files remain intact. | RF-025 |
| HU-019 | As an administrator, I want a working Bedrock adapter so the platform proves it supports games without Java. | RF-026 |

## Use-case view — accepted target

```mermaid
flowchart LR
  admin([Administrator])
  operator([Scoped operator])
  author([Plugin author])
  subgraph system["NaviServer plugin platform — target"]
    manage([Install, update and remove plugins])
    provision([Install a game])
    configure([Configure declared settings])
    operate([Operate and monitor permitted servers])
    backup([Back up and restore])
    extend([Use global pages and server tabs])
    contract([Implement the public plugin contract])
  end
  admin --> manage
  admin --> provision
  admin --> configure
  operator --> operate
  operator --> backup
  operator --> extend
  author --> contract
```

Scoped operators retain their existing permissions; this diagram does not grant all operators every capability. Author publication is covered by the context view.

## Detailed use cases

### CU-008 — Install a plugin and provision/start a new game

- **Actor/trigger:** administrator submits a GitHub repository URL, selects an eligible release, then creates a server.
- **Preconditions:** administrative authorization; compatible host/package; trust decision and any provider interaction resolved; executable plugin type has a matching creation contribution, or the selected game is a declarative recipe.
- **Flow:** resolve and stage package → validate manifest/compatibility → activate compatible plugin → show its packaged creation screen (or the recipe's declarative schema/explicitly bound provider flow) → validate the draft against the declared schema → install → persist server association → obtain execution plan → core launches and supervises game.
- **Alternatives:** consent pending blocks dependent work; unsupported host or incomplete package cannot activate; a legacy plugin without a matching screen can still manage existing servers but cannot create new servers of that type; failed provisioning cleans only operation-owned staging data and leaves existing servers untouched.
- **Outcome/requirements:** registered plugin and server with core-owned game lifecycle; RF-012, RF-013, RF-016–RF-018, RF-028. Criteria remain in their linked scenarios.

Existing-installation directory import is not exposed through this public creation flow; `provision.import` remains an internal trusted-server contract.

### CU-009 — Update or remove a plugin safely

- **Actor/trigger:** administrator requests maintenance or a configured automatic update becomes eligible.
- **Preconditions:** administrative authorization; plugin inventory/associations available.
- **Flow:** serialize lifecycle decision against start/provision and other stateful operations → inspect actual associated server state → defer active-server updates or reject associated-server removal → stage/validate eligible update → activate and persist result.
- **Alternatives:** no automatic stopping; removal of Java permitted only when unused; concurrent start cannot bypass guard; failed activation keeps/restores the previous package.
- **Requirements:** RF-014, RF-015, RN-007, RN-008, RNF-009.

### CU-010 — Recover a failed plugin without restarting games

- **Actor/trigger:** core detects plugin exit/connection loss.
- **Preconditions:** core already owns game handles and accepted execution/stop descriptions.
- **Flow:** report plugin unavailable separately from game state → retain logs/common controls → attempt compatible plugin recovery → reconcile existing server IDs/context → restore plugin-dependent operations.
- **Alternatives:** repeated failures remain visible; interrupted stateful operations require reconciliation before retry; never issue start as a reconnect shortcut.
- **Requirements:** RF-018, RF-027, RN-010, RNF-007. [Recovery sequence](../02-architecture/plugins.md#recovery-sequence--accepted-behavior-recommended-reconciliation).

### CU-011 — Perform a game-aware common backup

- **Actor/trigger:** permitted operator or existing scheduled backup job.
- **Flow:** resolve plugin file selection/consistency policy → run required preparation → core archives allowed selected data → run completion/cleanup actions → publish archive and consistency outcome → apply retention to successful archives.
- **Alternatives:** preparation/plugin failure, archive failure or resume failure must have distinct observable outcomes; restore validates plugin/type and stopped destination rather than assuming Java.
- **Requirements:** RF-021; TC-026. Core-owned completion and cleanup compensation are selected in D-05; application-data restore and real-world post-restore content verification remain open.

## Primary sequence — accepted target, activation mechanics proposed

```mermaid
sequenceDiagram
  actor A as Administrator
  participant C as NaviServer core
  participant H as GitHub Releases
  participant P as Plugin process
  participant G as Game process
  A->>C: Install repository URL and selected release
  C->>H: Fetch versioned host package
  H-->>C: Release asset and metadata
  C->>C: Check trust, package and compatibility
  alt Unsupported or invalid package
    C-->>A: Reject without activation
  else Compatible package
    C->>P: Start plugin and negotiate contract
    P-->>C: Capabilities and declared settings
    A->>C: Provision new server
    C->>P: Validate settings and prepare game
    P-->>C: Preparation result and execution description
    C->>C: Persist stable server/plugin association
    C->>G: Launch and retain process supervision
    C-->>A: Game state and common services
  end
```

## Source capability traceability

Every row maps a source capability to behavior, design, scenarios and verification. The change links are the implementation task source. Pending choices remain [decision gates](../02-architecture/plugins.md#decisions-recommendations-and-blockers), not silently accepted work.

| Source capability / disposition | Requirements and rules | HU / CU | Design boundary | Verification | OpenSpec change |
|---|---|---|---|---|---|
| Declared host support, identity and hidden capabilities / ACCEPTED | RF-012, RNF-006, RN-009 | HU-011, CU-008 | [Architecture](../02-architecture/plugins.md): Kernel manifest/handshake | TC-016, TC-027 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| GitHub prebuilt packages and trust / ACCEPTED | RF-013, RNF-008, RNF-009, RN-012 | HU-011, CU-008 | [Architecture](../02-architecture/plugins.md): Package activation and admin boundary | TC-015, TC-016 | [plugin-package-management](../../openspec/changes/archive/2026-12-13-plugin-package-management/proposal.md) |
| Delete only after associated records removed / ACCEPTED | RF-014, RN-007, RN-011 | HU-012, CU-009 | [Architecture](../02-architecture/plugins.md): Inventory/lifecycle lock | TC-017, TC-019 | [plugin-package-management](../../openspec/changes/archive/2026-12-13-plugin-package-management/proposal.md) |
| Manual/configurable automatic stopped-only updates / ACCEPTED | RF-015, RN-008, RNF-009 | HU-012, CU-009 | [Architecture](../02-architecture/plugins.md): Atomic activation and update policy | TC-018, TC-019 | [plugin-package-management](../../openspec/changes/archive/2026-12-13-plugin-package-management/proposal.md) |
| Download/install/update, internal import contract and runtime choice / ACCEPTED | RF-016, RF-018 | HU-013, CU-008 | [Architecture](../02-architecture/plugins.md): Provisioning and execution description | TC-020, TC-022 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| Declarative configuration / ACCEPTED | RF-017 | HU-014, CU-008 | [Architecture](../02-architecture/plugins.md): Typed settings/UI/backend validation | TC-021 | [plugin-web-extensions](../../openspec/changes/archive/2026-12-13-plugin-web-extensions/proposal.md) |
| Common console/files with plugin adaptations / ACCEPTED | RF-019, RN-012, RNF-008 | HU-015 | [Architecture](../02-architecture/plugins.md): Shared service adapters | TC-024 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| CPU/RAM/disk and plugin metrics/players / ACCEPTED | RF-020, RN-009 | HU-015 | [Architecture](../02-architecture/plugins.md): Metric descriptors and optional capabilities | TC-025 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| Common archives with selections/pre/post actions / ACCEPTED | RF-021 | HU-016, CU-011 | [Architecture](../02-architecture/plugins.md): Backup policy and restore orchestration | TC-026 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| Global pages/server tabs and optional integrations / ACCEPTED | RF-022, RF-023, RNF-008 | HU-017 | [Architecture](../02-architecture/plugins.md): UI runtime, bridge and operations registry | TC-027, TC-028 | [plugin-web-extensions](../../openspec/changes/archive/2026-12-13-plugin-web-extensions/proposal.md) |
| Official Go and other-language contract / ACCEPTED | RF-024, RNF-006 | HU-017 | [Architecture](../02-architecture/plugins.md): SDK/protocol conformance and publishing | TC-029 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| Default removable Java and existing data preservation / ACCEPTED | RF-025, RNF-009, RN-011 | HU-018 | [Architecture](../02-architecture/plugins.md): Migration/default plugin policy | TC-030, TC-017 | [minecraft-java-plugin-migration](../../openspec/changes/archive/2026-12-13-minecraft-java-plugin-migration/proposal.md) |
| Bedrock first / ACCEPTED | RF-026, RN-009 | HU-019 | [Architecture](../02-architecture/plugins.md): Native adapter and shared-service proof | TC-031 | [minecraft-bedrock-plugin](../../openspec/changes/archive/2026-12-13-minecraft-bedrock-plugin/proposal.md) |
| Game survival/reconnection after plugin failure / ACCEPTED | RF-027, RNF-007, RN-010 | HU-015, CU-010 | [Architecture](../02-architecture/plugins.md): Core supervision/context reconciliation | TC-023 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |
| Consent/auth extension / ACCEPTED; universal flow PENDING | RF-028; baseline RF-011, RN-005 | HU-013, CU-008 | [Architecture](../02-architecture/plugins.md): Provider interaction and secret boundary | TC-032 | [plugin-kernel-contract](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) |

Terraria/Hytale, concrete Docker adapters, sandbox/catalog/signature authority, enable/disable semantics and daemon-restart survival retain their explicit [source dispositions](../00-context/plugins.md#disposition-of-remaining-ideas). They are not dropped or promoted to accepted deliverables. Implemented defaults and protocol/UI/package choices are recorded in implementation evidence and the designs. Real-host verification and downgrade rehearsal remain acceptance gates rather than inferred completion.
