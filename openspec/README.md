# Plugin platform preparation — OpenSpec

## Status and sources of truth

These seven **spec-driven changes describe the plugin and recipe platform architecture**. Six completed changes (10 capabilities: `plugin-author-contract`, `plugin-protocol`, `server-service-adapters`, `plugin-packages`, `plugin-web-ui`, `minecraft-java-adapter`, `minecraft-bedrock-adapter`, `game-recipes`, `recipe-execution`, `recipe-extension-composition`) have been synced to `openspec/specs/`, while `openspec/changes/` directories remain in place for DocTrail traceability until final archive. `container-game-execution` (tasks `3.1` / `3.2`) remains in progress pending live `TC-105` container runtime and stopped-rollback acceptance.

- [DocTrail index](../docs/index.md) — existing project documentation, preserved current-state views.
- [Plugin context](../docs/00-context/plugins.md) — owner scope and source dispositions.
- [Requirements and traceability](../docs/01-functional/plugins.md) — canonical IDs, source, priority and acceptance links.
- [Architecture and ADRs](../docs/02-architecture/plugins.md) — boundaries and explicit decision gates.
- [Quality/operations](../docs/04-quality-operations/plugins.md) — planned tests, recovery and author/admin workflows.

OpenSpec scenarios own acceptance criteria; DocTrail owns product context/traceability and ADR rationale. `tasks.md` is the sole implementation checklist, not a second roadmap. Dependencies below are explicit human/agent gates; creating all artifacts does not enforce cross-change execution ordering automatically.

## Dependency sequence

| Change | Required predecessor changes | Deliverable |
|---|---|---|
| [plugin-kernel-contract](changes/plugin-kernel-contract/proposal.md) | None; resolve kernel decision gates first. | Plugin kernel contract. |
| [plugin-package-management](changes/plugin-package-management/proposal.md) | [plugin-kernel-contract](changes/plugin-kernel-contract/proposal.md) | Versioned plugin package management. |
| [plugin-web-extensions](changes/plugin-web-extensions/proposal.md) | [plugin-kernel-contract](changes/plugin-kernel-contract/proposal.md), [plugin-package-management](changes/plugin-package-management/proposal.md) | Plugin-aware web configuration and extensions. |
| [minecraft-java-plugin-migration](changes/minecraft-java-plugin-migration/proposal.md) | [plugin-kernel-contract](changes/plugin-kernel-contract/proposal.md), [plugin-package-management](changes/plugin-package-management/proposal.md), [plugin-web-extensions](changes/plugin-web-extensions/proposal.md) | Default Java plugin and existing-server migration. |
| [minecraft-bedrock-plugin](changes/minecraft-bedrock-plugin/proposal.md) | [plugin-kernel-contract](changes/plugin-kernel-contract/proposal.md), [plugin-package-management](changes/plugin-package-management/proposal.md), [plugin-web-extensions](changes/plugin-web-extensions/proposal.md), [minecraft-java-plugin-migration](changes/minecraft-java-plugin-migration/proposal.md) | First non-Java integration: Minecraft Bedrock. |

Package management and web work use the kernel contract; Java becomes the first production integration, then Bedrock demonstrates it does not assume Java. Dependent work can be explored earlier but must not freeze incompatible public contracts before predecessor acceptance. Terraria/Hytale remain future adapters, not extra active changes.

## Working with the installed CLI

Initialized with OpenSpec **1.14.0**, `spec-driven`, English artifacts and Codex core skills under `.agents/skills/`. The existing executable was used; no global tool upgrade/install was performed.

```bash
rtk proxy openspec list --json
rtk proxy openspec status --change plugin-kernel-contract
rtk proxy openspec validate --all --strict --no-interactive
```

Artifacts being structurally complete means planning files exist, not that the stage is implemented or all design decisions are approved. The owner has authorized local implementation on `feature/game-recipes-platform`; G-01 integration is complete locally, G-02 selected Bedrock for the representative recipe, and G-03 authorizes local rootless-container code/tests only. Recipe task 2.6 is complete on owner-reported client reconnect/world persistence through the recipe executor; this does not establish container TC-105. G-03 runtime support still requires TC-105. Do not run sync/archive to promote target specs as implemented behavior until their tasks and required evidence are complete.

## Provenance

Owner plugin decisions and approved documentation plan: 2026-10-04. Current-source reconnaissance: revision `0989123`, static and feature-bounded. CLI syntax/templates checked against the installed CLI and [official OpenSpec documentation](https://github.com/Fission-AI/OpenSpec/blob/main/docs/existing-projects.md), including [spec-driven concepts](https://github.com/Fission-AI/OpenSpec/blob/main/docs/concepts.md). Current game binaries/providers and custom-screen runtime are not validated by this documentation delivery.


## Recipe-based game architecture — current implementation track

The owner has authorized local implementation on `feature/game-recipes-platform`. The worktree contains a conflict-reconciled no-commit merge of `feat/plugin-platform` to reuse its existing type registry, SDK, adapters and UI bridge; recipe-path client reconnect/world persistence is owner-reported as accepted, while Java/Bedrock plugin-package and container-executor runtime acceptance remain pending. No commit, push, deploy, publish, OpenSpec sync/archive or private remote is authorized by this request.

| Change | Dependency / gate | Scope |
|---|---|---|
| [recipe-based-game-platform](changes/recipe-based-game-platform/proposal.md) | G-01 reconciled locally; G-02 selected Bedrock and its bounded recipe-path client/persistence acceptance is owner-reported complete | Versioned recipe registry, local execution plan, migration and existing UI/CLI integration. |
| [container-game-execution](changes/container-game-execution/proposal.md) | Local code slice and G-03 policy approved; TC-105 remains open and is separate from recipe task 2.6 acceptance | Optional per-game containers; native execution remains available. |
The DocTrail source of truth is [game context](../docs/00-context/game-platform.md), [requirements](../docs/01-functional/game-platform.md), [architecture](../docs/02-architecture/game-platform.md) and [verification](../docs/04-quality-operations/game-platform.md). The two new change directories are the implementation checklists; they do not supersede the five existing plugin changes or their histories.
