# ADR-004 — Separate game recipes, panel extensions and execution backends

- Status: **Accepted for local feature-branch implementation only**. The architecture and Bedrock-first slice are accepted; implementation, real-game proof, promotion to `main` and deployment remain separate and unauthorized.
- Date: 2026-10-12.
- Related: [game platform design](../game-platform.md). Numbers 001–003 are reserved for the existing local plugin branch history; this record does not supersede or rewrite them.

## Context

Main has Minecraft/Java-specific managers and a reusable Go daemon/UI/storage. Local `feat/plugin-platform` contains a trusted-process SDK and plugin-owned UI. The owner asks how to adapt the supplied Pterodactyl architecture, including declarative games and optional Wings-like execution.

## Decision drivers

Add simple games without another executable plugin per game; preserve complex provider adapters, data and clients; avoid duplicate extension systems and premature distributed operations; make code execution trust explicit.

## Considered options

1. One binary plugin for every game: reuses the existing platform but makes simple recipes depend on custom code/builds.
2. Replace NaviServer with a Pterodactyl-like multi-service hosting stack: coherent for distributed hosting, but changes current deployment/support obligations and discards existing work.
3. Generic recipe provider over the existing SDK, core-owned local execution first, optional container backend later: selected recommendation.

## Decision

Use option 3 for the local feature branch. Core owns authorization, storage, operations and execution. Recipe data describes installation/config/launch; specialized adapters and panel UI remain optional separate responsibilities. Container execution requires G-03 acceptance. The plugin-platform branch is reused through a conflict-reconciled local no-commit merge; this records the implementation approach, not a completed merge commit or runtime certification.

The already accepted plugin-platform decision (2026-10-04) makes Bedrock the first additional game. This is a concrete adapter and acceptance target, not evidence that its installer or artifacts fit a generic recipe. The official BDS binary is retrieved only from its provider after explicit consent; it is not bundled or mirrored. Current OS/terms evidence is in [game-platform context](../../00-context/game-platform.md).

For local recipe v1, use strict UTF-8 JSON (`schemaVersion: 1`), stable `recipe.<id>` type IDs owned by the built-in `game-recipes` engine, canonical-content SHA-256 and immutable `(id, version)` revisions. The schema allows only declarative artifact download/extraction, bounded relative file output, typed variables and an executable/argv plan; no shell script, arbitrary installer hook, image or credentials. Java and Bedrock retain their existing plugin IDs/types. Plugin SDK protocol/schema majors remain 1; compatibility changes are optional/additive and must preserve existing clients. Current legacy server fields remain supported with no sunset in this change. Recipe secrets are rejected because existing plugin redaction does not encrypt persisted values; credentialed recipes wait for a separate encrypted vault design.

The owner explicitly chose an optional provider binding after the initial recipe-v1 scope was frozen. Preserve v1 exactly and introduce the binding only in recipe v2: the recipe names one provider package/version range and the plugin manifest reciprocally names the recipe type/version range and offered optional capabilities. The core advertises only capability intersection; incompatible or missing providers contribute no UI/capability and do not disable the recipe. Providers may supply bounded addon behavior, metrics and isolated UI, but never the execution plan or game process. Each bridge call revalidates plugin version, contribution identity, server permissions and the instance's immutable recipe pin. This is additive and does not grant an untrusted package access; installed backend plugins remain trusted code.

## Consequences

Benefits: small recipes use one engine, existing Java adapters remain viable, stable execution boundary can host future backends. Costs: public recipe schema/versioning and conformance tests, potential SDK evolution, migration/rollback burden. A recipe/script/image is not inherently safe; process separation is not a sandbox. Remote ownership/fencing and Docker host privileges add operational risk only if those stages are selected.

## Revisit when

The first representative games cannot fit the declarative subset without a scripting language; repeated providers duplicate the same missing operation; supported OS backends cannot enforce a required isolation/resource guarantee; or compatibility review finds the existing SDK unsuitable.
