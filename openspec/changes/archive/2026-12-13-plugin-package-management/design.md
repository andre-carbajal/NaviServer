# Design — versioned packages and guarded lifecycle

## Context

Requires accepted [kernel contracts](../2026-12-13-plugin-kernel-contract/design.md). Existing GitHub update checks concern NaviServer releases, not a plugin registry/installer. No plugin inventory or package lifecycle exists. Reuse the admin API/auth boundary and SQLite rather than introduce a new service. See [ADR-003](../../../../docs/02-architecture/adr/003-versioned-packages-and-lifecycle.md).

## Goals / Non-Goals

**Goals:** repository-URL installation of prebuilt versioned packages, persisted inventory/update policy, failure-safe activation, supported-host enforcement and race-safe update/removal.

**Non-goals:** source compilation, marketplace, global CLI install, game binary updates, arbitrary git branch execution or an unapproved signing authority. Separate game version updates from NaviServer-plugin version updates.

## Accepted decisions

Admin installation from GitHub Releases; supported OS/architecture declarations; manual or configurable automatic updates; no activation while any associated server is active; no automatic game stopping; no removal while associated records exist, including Java.

The owner accepted the predecessor's shared public kernel contract on 2026-10-26. Package manifests and adapters use protocol/schema major 1, matching the kernel contract; native Windows/macOS execution remains a separate verification gate in the kernel change. On 2026-10-26, the owner also accepted this package contract: host-versioned ZIP plus SHA-256, validation before activation, retained prior package/data for rollback, deletion guards for associated servers, and manual updates by default with compatible automatic updates only by opt-in. This contract acceptance does not claim published-release or native/runtime acceptance.

## Historical proposed mechanics — approved choices supersede alternatives below

### Inventory and API

Persist plugin identity, installed version, source repository/release identity, compatibility information, activation result and selected update policy. Server associations refer to stable plugin/type identity, not release asset filenames. Add admin-only inventory/install/update/remove/policy operations to the existing API; expose capabilities to eligible server callers separately. Endpoint paths/error envelope and inventory storage schema are D-02/D-03 outputs, not existing routes. Authorization must be backend-enforced.

### Package transaction (D-03)

Resolve a canonical repository URL and explicit release/version; choose a matching OS/architecture artifact, never infer support from daemon platform support. Stage outside the active package directory, validate identity/manifest, archive paths and the chosen integrity policy before execution. Preserve source/license/compatibility information for inspection. Avoid repository builds and install scripts that silently execute before the trust boundary.

Recommend immutable release identity plus asset checksum verification; a checksum shipped by the same author detects corruption but does not establish author trust. Signing/trust-root policy is pending. Define release asset discovery, manifest/layout, redirects/URL validation, extraction/symlink boundaries, size limits, offline/network errors and credentials/rate-limit handling before implementation. Do not claim unsigned packages are secure merely because they come from GitHub.

Activate a fully staged package, complete host handshake and retain the previous version until activation outcome is durable. Failure rolls back usable code/inventory state; do not leave a half-active package. Binary rollback is not a substitute for data/schema rollback after a plugin changes configuration.

Activation writes a durable per-operation journal before creating the data snapshot or moving a candidate package. It captures the previous and candidate inventory records, removal tombstone state and snapshot reference. The previous record remains authoritative until candidate handshake, snapshot archive and inventory persistence succeed; a `complete` journal record is the activation commit point. Startup reconciles journals after loading authoritative SQLite inventory and before exposing plugin hosts: incomplete transactions restore the prior data/inventory, remove only the unreferenced candidate and handshake the previous package; completed transactions retain the new package and finish snapshot cleanup. A mismatch, failed data restore or failed previous-host handshake fails startup rather than guessing. Instance-directory swaps use transaction-scoped staging names so startup can repair interrupted multi-instance rollback/restore without following symlinks. The previous executable remains on disk after success.

### Lifecycle synchronization

One coordinated per-plugin lifecycle boundary covers starts, new associations/imports, removal, activation and stateful adapter work. Update activation requires all associated servers actually stopped and conflicting operations resolved; database/UI status alone is not sufficient. Recheck under that boundary immediately before activation. Removal requires zero associated records, including stopped servers. Serialize provisioning so it cannot add an association to a removed package. Show a deferred update reason, not a success result or forced game shutdown.

Manual and automatic modes share the same guard. Persist administrator policy; recommend opt-in automatic updates, but D-03 must confirm the default and polling/deferred retry behavior. Do not invent a periodic interval or stop window. Daemon restart may be needed; preserve the existing stopped maintenance semantics rather than claiming active games survive a daemon restart.

## Risks / Trade-offs

- Release asset ambiguity/provider outages → deterministic selection and explicit failure without losing current installation.
- Start/update TOCTOU → shared core guard and concurrent tests with real process observations.
- Malicious trusted code → warning and provenance, not false sandbox promises.
- Long provisioning holds a lifecycle lease → defer update/removal visibly; specify cancellation/reconciliation.
- Automatic update may change configuration → explicit compatibility/migration declaration and recoverable activation policy.

## Migration and rollout

Introduce inventory storage/admin operations alongside existing servers; Java initial/default packaging is owned by its change. Test fake packages before real plugin distribution. Persist update policy across restart. Remove staged files after failed transactions only when they are owned by that transaction; never erase associated game files. Define migration/downgrade behavior for inventory and package versions before release.

## Historical preparation gates — superseded where approved below

Kernel D-01/D-02 must be resolved. D-03 covers release/package layout, identity/integrity and trust-root policy, activation rollback, automatic-update default and scheduler settings. D-06 coordinates plugin configuration evolution and supported downgrade window. No automatic updater is implemented by this document.

## Verification

[Canonical package scenarios](specs/plugin-packages/spec.md); TC-015–TC-019, TC-029 and related TC-030. Include start/update, import/remove and stopped-server configuration/backup races; failed download/extraction/handshake; incompatible host/version; authorized and unauthorized callers; intentional unused Java removal.

## Approved implementation decisions — 2026-10-04

The owner accepted the detailed implementation plan: JSON-RPC 2.0 over Content-Length framed process pipes (10s handshake, 30s ordinary call; long jobs use IDs/cancellation), protocol/schema major 1, typed JSON configuration, independent Go SDK, ZIP release packages with checksum and staged rollback, public/private GitHub with core-only credentials, manual updates default and opt-in compatible stable minor/patch (24h configurable checking), iframe allow-scripts without allow-same-origin plus authorized MessageChannel bridge, and additive/idempotent Java migration retaining old DTOs and intentional default removal. These decisions resolve the corresponding earlier PROPOSED gates for implementation; historical alternatives above remain rationale, not competing active choices.

**Superseding backup rule:** ALL types require STOPPED and no live process. Reject active manual requests, defer scheduled requests, never stop/restart a game for backup. Includes/excludes are relative, exclusions win, symlinks are not followed, and an instance lifecycle lease prevents start during backup/restore. Hooks operate on stopped files only. Earlier live save/pause/restart examples are superseded.

Bedrock runtime validation uses an isolated Ubuntu x86_64 container; no Fedora-native claim. Declarative consent is required before actual provider downloads; the owner explicitly accepted the provider terms for the temporary BDS test. The first client attempt failed, but after correcting the allowlist entry the owner confirmed joining, playing and making a block change on the replacement empty world on 2026-10-26. After an explicitly authorized API stop/start returned the instance to `RUNNING` with world files retained, the owner confirmed reconnecting and that the world changes persisted. This is owner-reported recipe-path client/persistence acceptance only; no independent client log or changed-block screenshot was captured, and it does not establish acceptance of the distinct Bedrock plugin package. No remote publication or automatic archival is authorized.

## Observed implementation reconciliation

See [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md) for commands and bounded acceptance. The approved decisions above supersede preparation-only statements, not unperformed verification. Ordinary host timeout/backoff fields are configurable programmatically; an administrator configuration-file surface is not established by those fields. These defaults are implementation choices, not performance or recovery objectives.

Long provisioning operations expose an operation ID with daemon-owned context, progress and owner/admin read/cancel access. Cancellation remains requested/running until the operation resolves; plugin loss is interrupted and mutable requests are not replayed automatically. Shared instance endpoint reservations distinguish TCP from UDP and reject overlapping protocol ranges across plugin identities for the whole game lifetime. Readiness uses a regular expression and cannot replace a pending stop with RUNNING.

Private GitHub credentials remain core-only. Packaged browser resources are manifest allowlisted; the iframe has scripts enabled but no same-origin grant, and authorized operations are server-scoped independently of trusted daemon-code permissions. Defaults and validation are applied before provisioning and returned configuration is validated before persistence; omitted secret fields are preserved under the configuration lease/revision guard.

Supported plugin data downgrade requires an existing version-specific SQLite/files snapshot; absence of the snapshot callback or target data is a rejection, never a binary-only downgrade. An update closes/reaps the old plugin before candidate handshake and revives the previous host after a failed activation when rollback succeeds. Games must already be stopped; maintenance does not stop them automatically.
