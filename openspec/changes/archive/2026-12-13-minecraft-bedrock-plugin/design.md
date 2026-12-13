# Design — Bedrock as non-Java acceptance proof

## Context

Requires [kernel](../2026-12-13-plugin-kernel-contract/design.md), [packages](../2026-12-13-plugin-package-management/design.md), [web](../2026-12-13-plugin-web-extensions/design.md) and Java common-path acceptance. Bedrock binaries/providers, supported hosts and runtime behavior have not been exercised in this preparation. Do not infer native architecture support from NaviServer's release matrix.

## Goals / Non-Goals

**Goals:** one independently installable Bedrock adapter proving native/non-Java execution, declared settings/networking and reusable console/files/metrics/backups; real supported-host acceptance and crash recovery.

**Non-goals:** Terraria/Hytale, universal authentication, speculative player/mod capability, bundling proprietary artifacts without verified permission, Docker/emulation support merely to claim more platforms or a Bedrock-specific fork of the core.

## Accepted decisions

Bedrock is the first additional type. The plugin decides execution/runtime/platform needs; the core keeps supervision. Install and import are both required. Bedrock owns its packaged creation screen and admin-scoped `create.options` provider lookup; this metadata query returns the current compatible stable BDS version without downloading the artifact or changing consent. Optional player/add-on UI appears only when implemented and declared. Common backups use plugin selection and before/after actions.

## Provider and platform gate (D-07)

Before writing a downloader or declaring support, verify authoritative current provider documentation for artifact source, supported OS/architecture, native dependencies, license/download/redistribution requirements, config fields, network protocols/endpoints, console/stop behavior and world consistency. Record source URLs, inspected versions and exact tested host combinations in plugin author documentation. Prefer obtaining provider artifacts at installation rather than assuming redistribution rights. Account/consent needs use D-08; unresolved requirements block installation, not silently accept terms.

The current kernel checks a Java-style port and prepares Java. The adapter must not traverse that mandatory JVM path. Endpoint declarations include actual protocol/count; the core validates them generically. Do not put presumed default ports or unverified architecture lists into the manifest.

## Adapter boundary

Publish a prebuilt Go adapter package conforming to the frozen kernel/SDK/package contract. The package supplies the integration, not necessarily the game binary. It resolves verified provider versions/artifacts, validates import directories without replacing worlds/configuration, declares settings/validation and prepares any native runtime dependencies.

Return executable/argv/working-directory/environment/stop/readiness plans for core-owned launch. Map game-specific console behavior through common transport. Common process statistics require no Java status query. Additional metrics/players are optional and must be independently verified, not fabricated from absent Java fields. Hide unsupported game add-ons.

For backups, declare the actual game data selection and tested consistency preparation/completion actions. If safe online consistency cannot be demonstrated, declare a stopped-server requirement rather than inventing save/pause commands. Use core archive/schedule/retention/restore services and metadata. Import/restore-new must preserve game/type identity and source data.

## Risks / Trade-offs

- Provider URLs/platforms/licenses can change → authoritative inspection and explicit supported-host evidence before manifest publication.
- First native game exposes Java leakage → no-Java environment fixture and real core launch trace.
- World archive looks valid but is inconsistent → restore/playability check, not just zip validation.
- Optional player APIs are unverified → omit until capability implementation/evidence exists.
- Core changes for convenience create game switches → add only justified generic contract amendments, update predecessor specs and rerun Java conformance.

## Rollout and rollback

Build provider-free contract fixtures, then install the actual game on a verified supported host through GitHub package installation. Test fresh provisioning and import, settings, endpoint availability, start/stop/console, resource metrics, backup/restore, and plugin-kill recovery with original game process identity. Publish support only for verified combinations. Failed preparation cleans only owned staging, not imported game data. Unused adapter can be removed under common guards; plugin downgrade follows package/config policy, not blind file replacement.

## Historical preparation gates — superseded where approved below

D-07 provider/platform/stop/backup facts and D-08 required interactions; kernel/package/UI/backup contracts D-01–D-05. No concrete platform availability claim is made here. Real-server acceptance is mandatory before considering this change complete.

## Verification

[Canonical Bedrock scenarios](specs/minecraft-bedrock-adapter/spec.md); TC-031 and common TC-016, TC-020–TC-027, TC-032. Use a host where Java is absent to prove it is not needed, record real binary/version/host/provider outcomes and visually confirm UI omissions and core services. No provider download or game runtime test has been run in this documentation delivery.

## Approved implementation decisions — 2026-10-04

The owner accepted the detailed implementation plan: JSON-RPC 2.0 over Content-Length framed process pipes (10s handshake, 30s ordinary call; long jobs use IDs/cancellation), protocol/schema major 1, typed JSON configuration, independent Go SDK, ZIP release packages with checksum and staged rollback, public/private GitHub with core-only credentials, manual updates default and opt-in compatible stable minor/patch (24h configurable checking), iframe allow-scripts without allow-same-origin plus authorized MessageChannel bridge, and additive/idempotent Java migration retaining old DTOs and intentional default removal. These decisions resolve the corresponding earlier PROPOSED gates for implementation; historical alternatives above remain rationale, not competing active choices.

**Superseding backup rule:** ALL types require STOPPED and no live process. Reject active manual requests, defer scheduled requests, never stop/restart a game for backup. Includes/excludes are relative, exclusions win, symlinks are not followed, and an instance lifecycle lease prevents start during backup/restore. Hooks operate on stopped files only. Earlier live save/pause/restart examples are superseded.

Bedrock runtime validation uses an isolated Ubuntu x86_64 container; no Fedora-native claim. Declarative consent is required before actual provider downloads; the owner explicitly accepted the provider terms for the temporary BDS test. The first client attempt failed, but after correcting the allowlist entry the owner confirmed joining, playing and making a block change on the replacement empty world on 2026-10-26. After an explicitly authorized API stop/start returned the instance to `RUNNING` with world files retained, the owner confirmed reconnecting and that the world changes persisted. This is owner-reported recipe-path client/persistence acceptance only; no independent client log or changed-block screenshot was captured, and it does not establish acceptance of the distinct Bedrock plugin package. No remote publication or automatic archival is authorized.

## Observed implementation reconciliation

See [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md) for commands and bounded acceptance. The approved decisions above supersede preparation-only statements, not unperformed verification. Ordinary host timeout/backoff fields are configurable programmatically; an administrator configuration-file surface is not established by those fields. These defaults are implementation choices, not performance or recovery objectives.

Long provisioning operations expose an operation ID with daemon-owned context, progress and owner/admin read/cancel access. Cancellation remains requested/running until the operation resolves; plugin loss is interrupted and mutable requests are not replayed automatically. Shared instance endpoint reservations distinguish TCP from UDP and reject overlapping protocol ranges across plugin identities for the whole game lifetime. Readiness uses a regular expression and cannot replace a pending stop with RUNNING.

Private GitHub credentials remain core-only. Packaged browser resources are manifest allowlisted; the iframe has scripts enabled but no same-origin grant, and authorized operations are server-scoped independently of trusted daemon-code permissions. Defaults and validation are applied before provisioning and returned configuration is validated before persistence; omitted secret fields are preserved under the configuration lease/revision guard.

Supported plugin data downgrade requires an existing version-specific SQLite/files snapshot; absence of the snapshot callback or target data is a rejection, never a binary-only downgrade. An update closes/reaps the old plugin before candidate handshake and revives the previous host after a failed activation when rollback succeeds. Games must already be stopped; maintenance does not stop them automatically.
