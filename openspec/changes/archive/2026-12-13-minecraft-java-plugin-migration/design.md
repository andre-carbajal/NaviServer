# Design — default Java adapter and preserved installations

**Current-state note (2026-11-02):** TUI rows below document the pre-v3 consent caller matrix. The interactive CLI TUI and its fixture package were removed in v3; browser consent and non-interactive CLI refusal remain the current paths.

## Context

Requires accepted [kernel](../2026-12-13-plugin-kernel-contract/design.md), [management](../2026-12-13-plugin-package-management/design.md) and [web](../2026-12-13-plugin-web-extensions/design.md) contracts. The current Server/domain/storage schema has Loader, JavaVersion, RAM, CustomArgs, FolderName and Port. Java loader/JVM/status/add-on behavior is spread across creation/settings/supervisor and UI. There is no existing plugin migration.

The owner accepted the shared kernel and package-management contracts on 2026-10-26; the web-extension change is complete. Their native/runtime evidence gates remain separate from contract acceptance and Java parity.

## Goals / Non-Goals

**Goals:** Java becomes a first-class default plugin; preserve existing behavior/data; demonstrate the generic host before Bedrock; permit unused Java removal.

**Non-goals:** recreate game installations, move folders, change IDs, remove features or TUI, silently accept EULA, guarantee safe downgrade to every old NaviServer version or retain two permanent Java execution implementations.

## Accepted decisions

Fresh installs include Java; existing Java servers migrate automatically without recreation/file moves. Java obeys removal/update guards. Preserve baseline accepted EULA behavior RF-011; extracting it into a plugin does not bypass consent or change which starters may accept it.

## Recommended implementation boundary

Move current Vanilla/Paper/Fabric/Forge/NeoForge provider behavior, runtime requirement logic, property/config mapping, Java execution/stop/readiness, player queries and add-on integration into a packaged adapter. Core owns generic supervision, common file/console/archive services and permissions. Reuse existing provider/loader code and tests initially behind the adapter; avoid rewriting providers simply to match a diagram.

**Reviewed Java seams (2026-10-26):** Provider metadata/version options flow through `loader.ServerLoader`; `TestProviderMetadataAndVersionsUseExistingLoaderContract` substitutes each of the five loader IDs, and `TestExecutionPlanMapsAllJavaLoaders` verifies adapter launch plans. Focused loader tests cover Paper, NeoForge, Fabric, Forge, installer commands and HTTP cancellation (`internal/loader/*_test.go`); `TestFabricProviderMetadataUsesItsVersionEndpoints` and `TestForgeProviderMetadataUsesOfficialPromotionsAndMavenMetadata` exercise provider metadata paths with local HTTP fixtures, while `TestForgeLoadUsesCanonicalMavenVersionForFullAndShortSelections` and `TestForgeLoadRejectsUnadvertisedLoaderVersion` verify canonical selection and fail-closed validation. `TestPluginSupervisorConcurrentStartsOnlyLaunchOnce` and `TestPluginSupervisorTwoGamesSurviveCrashAndReconcile` cover generic process ownership; Java settings/add-on/status/backup/restore seams are covered by `internal/gameplugins/java/adapter_test.go`, `internal/server/plugins_integration_test.go`, `internal/server/settings_online_mode_test.go` and existing `internal/addons` tests. The later bounded live provider installation/start/stop and representative add-on file-lifecycle results are recorded in [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md#fabric-forge-and-neoforge-runtime-acceptance-2026-10-26). Marketplace add-on installation/update, authenticated client, full UI and native cross-platform runtime parity remain unverified under task 4.4 and the platform CI gate.

Use the same public protocol/manifest/package path as external plugins. Fresh-distribution provisioning places the default version in inventory; distinguish first-install bootstrap from every startup. Persist intentional removal so restarting an empty installation does not silently reinstall an administrator-removed plugin. Selected default policy: package upgrades do not override the persisted removal tombstone; only an explicit administrator installation reinstalls Java.

## Migration data and API (D-06)

**Selected compatibility policy:** add server/plugin/type/configuration fields and backfill them idempotently from current Java fields; retain legacy columns and DTO fields throughout this migration and do not remove or rename an existing field. There is no time-based DTO sunset: any future removal or semantic change requires a separately versioned breaking-change decision and old/new contract fixtures. New fields are additive; the Go SDK compatibility test decodes a legacy payload and a new recipe payload. This does not prove every external strict decoder ignores unknown JSON fields.

Preserve server ID, folder name/path/files, creation metadata, loader and version, Java selection, RAM/custom args/ports, backup schedule, permission rows, public-link tokens and backup references. Do not infer a new folder name from a display name during this migration. GORM `AutoMigrate` adds the columns; the Java association backfill updates unassociated server rows in one SQLite transaction. It does not move or rewrite game files. A repeat is idempotent; an interrupted in-transaction batch rolls back as a whole and startup can safely rerun the backfill.

The migration boundary is the application release code: there is no separate per-row migration-version marker. `AutoMigrate` plus the idempotent association backfill is the versioned migration for this change; partial column addition is completed by a later `AutoMigrate`, and partial row association is rolled back by the transaction before retry.

Run record association under the explicit transactional backfill; repeated/resumed execution must neither duplicate servers nor overwrite established assignments. Association may be recorded even if the Java package is unavailable: mark the plugin operation unavailable and fail closed rather than falling back to the legacy Java runner or recreating server files.

Generic add-ons and player features are capabilities, not required fields for all types. Keep existing Java API/CLI/public-link outcomes and server permissions through adapter delegation. Verify restore-existing and restore-new paths with plugin identity.

**Interruption example:** if an injected SQLite trigger fails while associating the second legacy row, the transaction leaves both rows unassociated and their configurations unchanged; after removing the injected failure, rerunning the migration associates both rows, and another repeat changes nothing. This is covered by `TestJavaAssociationMigrationRollsBackInterruptedBatchAndCanResume`; it is not a process-kill rehearsal.

**Downgrade example:** before distributing a binary/schema change, snapshot the complete NaviServer data set as a consistent unit: SQLite DB, configuration, generated secrets, plugin/recipe state, server files, runtime cache and required backups. Resolve the actual `database_path`, `servers_path`, `backups_path` and `runtimes_path` from configuration rather than assuming their defaults; also include the config-root `plugins/` and `recipes/` state. Stop NaviServer and quiesce writes before taking a filesystem copy (or use a consistent SQLite backup method if it cannot be stopped). If rolling back after migration, restore the matching snapshot to the configured paths before starting the prior binary. Do not run an older binary against only the migrated DB or restore a DB without its matching files/configuration. If the version-matched snapshot is absent or inconsistent, reject downgrade rather than claim a binary-only rollback. Plugin package data downgrade is separate and requires the existing version-specific SQLite/files snapshot; the package manager rejects a missing target snapshot.

**Snapshot restore rehearsal, 2026-10-25:** `cmd/server/full_snapshot_rollback_test.go` builds an isolated pre-migration SQLite/data-root fixture containing configuration, generated-secret placeholders, plugin and recipe state, a server world/runtime, backups and runtime cache. It closes SQLite, copies the complete tree, applies the current association migration and adds a row, overwrites each data-root fixture, then restores the tree. A whole-tree SHA-256 match and a query through the pre-migration server model confirm the fixture is restored as a consistent prior-schema set. This exercises the documented copy/restore path without touching user data. It is not a launch of the prior NaviServer binary or a live production restore, and there is no automatic application-level snapshot command; those remain the rollback limitations.

## Risks / Trade-offs

- A successful SQL migration can still lose file/settings semantics → before/after DB/files fixtures and loader-specific runtime smoke.
- Additive DTOs reduce initial breakage but add temporary mapping code → document compatibility window and later removal trigger.
- Default installation confused with auto-reinstallation → explicit first-install/removal marker and restart tests.
- Binary rollback after schema migration is unsafe → full app-data snapshot, supported downgrade policy, no unconditional rollback claim.

## Migration and rollout

1. Establish fixture host/package/UI acceptance in predecessor changes.
2. Build Java adapter with current provider tests and common-contract conformance.
3. Snapshot app DB/config/secrets and server files; run migration on isolated copies.
4. Prove repeated/interrupted migration and client/loader parity before release.
5. Retire the old production launch path only after the plugin path is verified; avoid duplicate runners owning one game.

Rollback uses the agreed D-06 compatibility window or consistent full data restore. Files are not moved; old DB restoration must match retained files/configuration. No rollback is executed by this preparation.

## Historical preparation gates — superseded where approved below

D-06 additive schema/backfill, migration interruption, legacy API window, downgrade policy and default-plugin packaging/removal persistence; predecessor D-01–D-05 contracts. RF-011 is an existing accepted implementation gap: preserve it in the target and expose tests rather than claim it is already enforced. Provider-specific D-08 applies where required.

## Verification

[Canonical Java scenarios](specs/minecraft-java-adapter/spec.md); TC-030 plus TC-017, TC-023, TC-024–TC-026 and TC-032. Check all supported loader families, runtime selection, custom arguments, settings/version updates, players/add-ons, backups/restore and web/CLI/public-link permissions. Record what was actually run; green fake-adapter conformance alone is not Java parity evidence.

## Approved implementation decisions — 2026-10-04

The owner accepted the detailed implementation plan: JSON-RPC 2.0 over Content-Length framed process pipes (10s handshake, 30s ordinary call; long jobs use IDs/cancellation), protocol/schema major 1, typed JSON configuration, independent Go SDK, ZIP release packages with checksum and staged rollback, public/private GitHub with core-only credentials, manual updates default and opt-in compatible stable minor/patch (24h configurable checking), iframe allow-scripts without allow-same-origin plus authorized MessageChannel bridge, and additive/idempotent Java migration retaining old DTOs and intentional default removal. These decisions resolve the corresponding earlier PROPOSED gates for implementation; historical alternatives above remain rationale, not competing active choices.

**Superseding backup rule:** ALL types require STOPPED and no live process. Reject active manual requests, defer scheduled requests, never stop/restart a game for backup. Includes/excludes are relative, exclusions win, symlinks are not followed, and an instance lifecycle lease prevents start during backup/restore. Hooks operate on stopped files only. Earlier live save/pause/restart examples are superseded.

Bedrock runtime validation uses an isolated Ubuntu x86_64 container; no Fedora-native claim. Declarative consent is required before actual provider downloads; the owner explicitly accepted the provider terms for the temporary BDS test. The first client attempt failed, but after correcting the allowlist entry the owner confirmed joining, playing and making a block change on the replacement empty world on 2026-10-26. After an explicitly authorized API stop/start returned the instance to `RUNNING` with world files retained, the owner confirmed reconnecting and that the world changes persisted. This is owner-reported recipe-path client/persistence acceptance only; no independent client log or changed-block screenshot was captured, and it does not establish acceptance of the distinct Bedrock plugin package. No remote publication or automatic archival is authorized.

## Observed implementation reconciliation

See [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md) for commands and bounded acceptance. The approved decisions above supersede preparation-only statements, not unperformed verification. Ordinary host timeout/backoff fields are configurable programmatically; an administrator configuration-file surface is not established by those fields. These defaults are implementation choices, not performance or recovery objectives.

## Java provider and capability mapping (source and fixture review, 2026-10-25)

| Adapter operation | Reused implementation | Preserved mapping and boundary |
|---|---|---|
| `provider.loaders`, `provider.versions`, `provider.metadata`, and `create.options` | `internal/loader` factory and `ServerLoader` contract | Exposes the existing `vanilla`, `paper`, `fabric`, `forge`, and `neoforge` providers. Context, Minecraft version, snapshot/unstable flags, build, loader and installer selections flow through `LoaderOptions`; provider behavior remains in the existing loader implementations. |
| `provision.install` and `provision.update` | `jvm.ResolveJavaVersion`, `jvm.Manager.EnsureJava`, and `loader.GetLoaderContext(...).Load` | Uses the configured Java version when present, otherwise resolves the minimum from the Minecraft version; prepares the runtime, then delegates install/update to the selected loader in an owned staging directory. Provider and installer requests carry the operation context. |
| `execution.plan` | `internal/runner/strategy` | Vanilla/Paper/Fabric launch `server.jar`; Forge/NeoForge use the platform-specific args file under `libraries` and optional `user_jvm_args.txt`. The adapter returns executable/argv, working directory, TCP game port, cached `stop` command and readiness pattern; the core retains process handles and lifecycle ownership. |
| `configuration.*` and `settings.*` | Java schema plus `internal/server` adapter settings/property mapping | Preserves loader, version, RAM, Java selection, custom args, and Minecraft properties; the adapter rejects settings mutation while running, while the core continues to enforce caller authorization and server lifecycle leases. |
| `metrics` and `players` | `go-mcstatus` Java status query on the configured port | Maps online/max counts and sampled names/UUIDs to SDK `Metrics`; the capability is declared for Java only. No player or add-on capability is implied for other game types. |
| `addons.*` | Existing `internal/addons` manager | Reuses provider discovery/install/update and file mappings; stateful mutations are rejected while the instance is running. The common API/host layer remains responsible for caller and server-scoped authorization. |
| `backup.policy` and `restore.prepare` | Common core backup manager plus Java restore preparation | Selects instance files while excluding logs, crash reports and NaviServer metadata. Restore requires STOPPED, validates archived Java runtime/configuration and applies the target port without replacing the archived runtime. The core owns archive execution, permissions and destination file operations. |

Verification on Linux/amd64: focused race tests across `internal/gameplugins/java`, loaders/JVM/runner, add-ons, server settings, backup/restore, storage, plugins, API handlers and `cmd/server` passed; `go vet` passed for those affected packages, and nested `plugin-sdk` race tests/vet passed. Fixtures verify provider options across all five loader IDs, loader-specific execution plans, Java status player/metric decoding, backup selection, add-on stopped-state behavior, and actual-adapter restore-existing/new flows. The packaged Java startup fixture builds the executable and completes the host handshake. The subsequent [bounded runtime evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md#fabric-forge-and-neoforge-runtime-acceptance-2026-10-26) verifies representative Linux/amd64 runtime, process-recovery, backup/restore and add-on-file lifecycle for all five Java loader families; marketplace install/update, authenticated client, full rendered-UI parity and native Windows/macOS runtime remain unverified under task 4.4 and the platform CI gate.

## RF-011/RN-005 — Java EULA consent and start-caller matrix (fixture evidence, 2026-10-26)

Java creation/import/restore continue to create or preserve `eula=false`; provider-download terms are not first-start consent. The shared supervisor now treats missing, malformed and false EULA state as unaccepted for legacy and configured Java-plugin servers. Restart checks before sending a stop command. `POST /servers/{id}/eula` is authenticated and accepts only `{"accepted":true}` from an administrator or server-console user while the instance is stopped; it writes the active EULA directives without replacing comments/other properties and records the authenticated actor and UTC time in `Server.Consent`. Power-only users, unauthenticated clients and bearer-link visitors cannot accept. The current receipt version label is `current`; no historical terms-revision selector is specified.

| Start caller | Implemented behavior and fixture evidence | Remaining boundary |
|---|---|---|
| Authenticated browser: Dashboard, Java detail and plugin detail | `useServerLifecycle` handles the `409 java_eula_required` response for start/restart, presents the linked EULA confirmation, writes acceptance only after confirmation, retries the same operation, and does nothing on decline. `web/src/hooks/useServerLifecycle.test.tsx` covers start, decline and restart retry. | Rendered-browser and real Java-runtime acceptance remain under task 4.4. A caller without console permission can start where granted, but cannot accept; the API denies that acceptance. |
| Authenticated API start/restart and consent | Start/restart retain the existing power-or-console action permission. The router-protected consent route returns 401 without authentication, permits a console user, and denies a power-only user; handler tests verify actor attribution. Pending consent returns 409 with `java_eula_required`. | Tests exercise the real in-process router/middleware and handlers, not a deployed daemon. |
| Public-link start/control | Both action types route through the same core gate, return 409 while consent is pending, leave `eula.txt` unchanged and do not launch. A bearer link never accepts terms. | Covered by handler fixtures, not a client-visible public-link deployment. |
| CLI `server start` | The SDK/CLI start route receives a clear 409 refusal and does not mutate the file or launch; CLI credentials do not count as consent. | Noninteractive CLI intentionally has no acceptance action. |
| TUI dashboard start (historical) | Before its v3 removal, the TUI showed the EULA URL and explicit yes/no choice; accept called consent before start, decline cancelled without either request. | The CLI TUI and its fixture package are no longer shipped. |
| Core `Supervisor.StartServer` and `RestartServer` | Tests cover legacy Java start, configured-plugin Java start before execution-plan dispatch, and restart refusal before a stop write/status transition. Java adapter also rejects false/missing EULA during plan preparation. | No real Java game process/client was launched for this consent matrix. |

`internal/server/eula_test.go` covers missing/false/malformed parsing, file-preserving acceptance, and receipt attribution. Existing create/import/restore fixtures preserve unaccepted state; provider-download consent remains separate. `internal/api/eula_route_test.go`, `internal/api/handlers/server_eula_test.go`, and `internal/runner/eula_test.go` exercise current backend paths. The deleted `internal/cli/ui/server_dashboard_eula_test.go` was a pre-v3 TUI fixture and is historical evidence only; frontend lifecycle tests cover the browser path. The Linux/amd64 aggregate race suite and frontend tests/lint/build passed on 2026-10-26. This closes the source/fixture scope of task 4.3; a bounded Vanilla runtime smoke is recorded under 4.2, while rendered UI and broader Java parity remain open under 4.4.

Long provisioning operations expose an operation ID with daemon-owned context, progress and owner/admin read/cancel access. Cancellation remains requested/running until the operation resolves; plugin loss is interrupted and mutable requests are not replayed automatically. Shared instance endpoint reservations distinguish TCP from UDP and reject overlapping protocol ranges across plugin identities for the whole game lifetime. Readiness uses a regular expression and cannot replace a pending stop with RUNNING.

Private GitHub credentials remain core-only. Packaged browser resources are manifest allowlisted; the iframe has scripts enabled but no same-origin grant, and authorized operations are server-scoped independently of trusted daemon-code permissions. Defaults and validation are applied before provisioning and returned configuration is validated before persistence; omitted secret fields are preserved under the configuration lease/revision guard.

Supported plugin data downgrade requires an existing version-specific SQLite/files snapshot; absence of the snapshot callback or target data is a rejection, never a binary-only downgrade. An update closes/reaps the old plugin before candidate handshake and revives the previous host after a failed activation when rollback succeeds. Games must already be stopped; maintenance does not stop them automatically.

## Generic-host Java start cutover (source and fixture evidence, 2026-10-25)

Production startup wires the same plugin manager into the server manager and the core supervisor, registers the packaged Java adapter when present, then migrates legacy Java associations before accepting requests. Java creation uses plugin provisioning whenever that platform is configured. The supervisor routes associated records through the adapter's `execution.plan` and owns the returned process handle, console streams, readiness transition, stop command and reap. When a plugin platform is configured, an unassociated record fails closed instead of entering the legacy direct-JVM launch branch; the legacy branch remains only when the plugin platform is not configured.

`TestPluginStartupDefaultPackageHandshakeAndRemovalPersistence` builds and handshakes the actual packaged adapter, then exercises a Java start through that host using a synthetic Java executable. It verifies readiness, rejects a duplicate start, observes exactly one game launch, and stops/reaps that process through the core supervisor. `TestConfiguredPluginSupervisorRejectsUnassociatedServer` verifies the configured host does not fall back for an unassociated record; `TestPluginSupervisorConcurrentStartsOnlyLaunchOnce` verifies eight concurrent starts produce one launch plan. These are Linux shell/runtime fixtures, not a real Java game or client acceptance run; that remains open under task 4.2.

## Java caller and restore compatibility evidence (source and fixtures, 2026-10-25)

The existing CLI start contract remains `POST /servers/{id}/start` through `pkg/sdk.Client.StartServer`; the CLI compatibility fixture checks that route and the established client/token headers. The authenticated handler still delegates to the core supervisor after permission checks, while public start links use the same supervisor without introducing another process owner. Handler fixtures confirm both callers receive an error when `minecraft-java` is unavailable and the existing world file is unchanged. These handler tests call the handlers directly with an administrator context; they do not replace full router/authentication, interactive CLI, or consent-flow acceptance (task 4.3 remains open).

Restore fixtures invoke the actual Java adapter's backup/restore hooks for existing and new destinations, retaining the existing target port while applying archived Java configuration and allocating a new destination port. A preparation failure representing an unavailable adapter preserves existing world bytes and creates neither a new server record nor destination files. Missing-adapter paths therefore reject before publishing/restoring files; no server is silently recreated. The coverage is isolated and synthetic, not a prior-binary or live production downgrade rehearsal.

## Predecessor contract review and Java test seams (2026-10-25)

The Java work reuses these reviewed seams: `internal/loader` provider IDs/options and metadata; `internal/jvm` Java selection/installation; `internal/runner/strategy` launch argument generation; `internal/server` settings/property mapping; `internal/addons` add-on management; and the generic `internal/runner.Supervisor` for process/lifecycle ownership. Focused adapter, loader/JVM/runner, settings/add-on, startup and fixture suites passed as recorded above and in [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md).

**Predecessor gate status (2026-10-26):** The owner explicitly accepted the shared kernel contract, including the 30-second cancellation-acknowledgement timeout, and separately accepted the package-management contract; the web-extension change is complete. This satisfies the Java dependency-review gate in task 1.1. Native Windows/macOS execution and real Java loader/game/UI acceptance remain separate evidence gates. Local fixtures and contract approval do not count as runtime acceptance.
