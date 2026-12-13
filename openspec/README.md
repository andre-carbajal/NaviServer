# Plugin and game platform — OpenSpec

## Status and sources of truth

Six completed spec-driven changes (covering 10 canonical capabilities synced under [`specs/`](specs/)) have been archived under `changes/archive/2026-12-13-*` on branch `v3`. One change remains active pending live runtime acceptance: [`container-game-execution`](changes/container-game-execution/proposal.md) (tasks `3.1` / `3.2` for live `TC-105` container runtime and stopped-rollback acceptance).

- [DocTrail index](../docs/index.md) — project documentation baseline.
- [Plugin context](../docs/00-context/plugins.md) — owner scope and source dispositions.
- [Plugin requirements and traceability](../docs/01-functional/plugins.md) — canonical IDs, source, priority and acceptance links.
- [Plugin architecture and ADRs](../docs/02-architecture/plugins.md) — boundaries and decision gates.
- [Plugin quality and operations](../docs/04-quality-operations/plugins.md) — tests, recovery and author/admin workflows.
- [Game platform docs](../docs/02-architecture/game-platform.md) — recipe and container execution boundaries.

OpenSpec scenarios own acceptance criteria; DocTrail owns product context/traceability and ADR rationale.

## Canonical specs (`specs/`)

- [`plugin-author-contract`](specs/plugin-author-contract/spec.md)
- [`plugin-protocol`](specs/plugin-protocol/spec.md)
- [`server-service-adapters`](specs/server-service-adapters/spec.md)
- [`plugin-packages`](specs/plugin-packages/spec.md)
- [`plugin-web-ui`](specs/plugin-web-ui/spec.md)
- [`minecraft-java-adapter`](specs/minecraft-java-adapter/spec.md)
- [`minecraft-bedrock-adapter`](specs/minecraft-bedrock-adapter/spec.md)
- [`game-recipes`](specs/game-recipes/spec.md)
- [`recipe-execution`](specs/recipe-execution/spec.md)
- [`recipe-extension-composition`](specs/recipe-extension-composition/spec.md)

## Active change

| Change | Gate / status | Scope |
|---|---|---|
| [`container-game-execution`](changes/container-game-execution/proposal.md) | Local code slice and G-03 policy approved; `TC-105` runtime and stopped-rollback gates remain open | Optional per-game rootless containers; native execution remains available. |

## Archived changes (`changes/archive/`)

| Change | Deliverable |
|---|---|
| [`plugin-kernel-contract`](changes/archive/2026-12-13-plugin-kernel-contract/proposal.md) | Plugin kernel contract (`plugin-author-contract`, `plugin-protocol`, `server-service-adapters`). |
| [`plugin-package-management`](changes/archive/2026-12-13-plugin-package-management/proposal.md) | Versioned plugin package management (`plugin-packages`). |
| [`plugin-web-extensions`](changes/archive/2026-12-13-plugin-web-extensions/proposal.md) | Plugin-aware web configuration and extensions (`plugin-web-ui`). |
| [`minecraft-java-plugin-migration`](changes/archive/2026-12-13-minecraft-java-plugin-migration/proposal.md) | Default Java plugin and existing-server migration (`minecraft-java-adapter`). |
| [`minecraft-bedrock-plugin`](changes/archive/2026-12-13-minecraft-bedrock-plugin/proposal.md) | First non-Java integration: Minecraft Bedrock (`minecraft-bedrock-adapter`). |
| [`recipe-based-game-platform`](changes/archive/2026-12-13-recipe-based-game-platform/proposal.md) | Versioned recipe registry, local execution plan, migration and UI/CLI integration (`game-recipes`, `recipe-execution`, `recipe-extension-composition`). |

## Working with the installed CLI

Initialized with `spec-driven` schema, English artifacts and skills under `.agents/skills/` (currently running OpenSpec CLI `2.4.0`).

```bash
openspec list --json
openspec status --change container-game-execution
openspec validate --all --strict --no-interactive
```

Do not run sync/archive on `container-game-execution` until its remaining tasks (`3.1` / `3.2`) and required `TC-105` evidence are complete.
