# Design — kernel, public contract and shared adapters

## Context

See [proposal](proposal.md) and [observed architecture seams](../../../../docs/02-architecture/plugins.md). Current creation and launch use Minecraft loader options, Java runtime preparation, server.properties rewriting, a hardcoded stop command and Java player queries. Existing supervision/log pipes, HTTP/WS authorization, archive engine and SQLite are reuse candidates; their game-specific branches are not generic contracts yet.

## Goals / Non-Goals

**Goals:** establish an executable language-neutral extension boundary; core-owned game lifecycle; independently failing plugins; shared service adapters; official Go SDK and reproducible conformance fixtures.

**Non-goals:** replace the whole backend, add hosted microservices, build a sandbox, guarantee daemon-restart survival, implement every runtime/container adapter, choose universal provider authentication, or develop Java/Bedrock here.

## Accepted decisions

Use [ADR-001](../../../../docs/02-architecture/adr/001-microkernel-process-ownership.md) and [ADR-002](../../../../docs/02-architecture/adr/002-trusted-plugin-boundary.md). Plugin execution is external and trusted; core owns game process handles, stdout/stderr/stdin, state and logs. The game context must not be cancelled on plugin disconnect. Existing database/API permissions remain core responsibility.

## Historical proposed design — approved choices supersede alternatives below

### Host/protocol boundary (D-01, D-02)

Recommend one supervised process per installed plugin, handling its associated instances through a negotiated local protocol. Prefer dedicated framed JSON messages with request correlation and separate plugin diagnostic output over loading Go shared objects; assess bidirectional JSON-RPC over pipes versus local sockets/gRPC using cross-platform and reconnect fixtures before freezing the wire contract. Do not mix stdout protocol frames with game or plugin diagnostic logs.

Minimum operations: negotiate identity/version/capabilities; validate configuration; prepare/download/install/import/update game artifacts; describe execution and stopping; retrieve optional status/metrics; resolve backup policy and actions; expose optional integration operations; reconcile existing server context. Long operations need correlated progress/result/error/cancellation. Define request deadlines, error categories, framing limits, side-effect reconciliation and version handling at D-01/D-02 before SDK implementation. **Historical proposal note:** when this text was drafted, no timeout had yet been accepted; the current D-01 cancellation-acknowledgement timeout is 30 seconds, approved by the owner on 2026-10-26, distinct from the 30-second ordinary-call deadline.

The manifest needs stable plugin and type identity, version/compatible contract, daemon compatibility, OS/architecture support, entrypoint, capability descriptors, configuration descriptions and optional UI resources. These are semantic requirements, not final field names. Reject identity/protocol mismatch rather than silently falling back to a Java runner. Runtime paths and required dependencies belong to the preparation/execution plan, not a universal JVM constructor.

### Core-owned execution and persistence

Adapt the existing supervisor around a generic execution descriptor: executable and argument vector, working directory, environment, game endpoints/protocols, stop/readiness description. Core launches the game itself, retains its resources and caches accepted basic stop behavior. Additional execution backends require a core-owned controller; letting the plugin independently spawn an indispensable child defeats crash survival.

Persist stable server/plugin/type association and plugin-specific configuration alongside existing generic metadata. Do not let plugins directly mutate the app DB as the supported API. Preserve the legacy Java fields during transition; concrete migration/DTO policy belongs to the Java change. Port checks must use declared endpoint protocol/count and may not rewrite server.properties for every game.

### Recovery and interrupted operations

Track plugin availability separately from persisted/observed game lifecycle. On plugin exit retain game context/pipes, mark plugin actions unavailable, restart/reconnect a compatible plugin and supply current server identities/configuration/runtime observations. The recovery handshake must not invoke install/start. Cache or reconcile operation identity for in-flight changes; do not automatically replay side-effecting calls merely because a connection returned. Failed optional metrics are missing/unavailable, never manufactured zero.

### Shared services (D-05)

Keep common console transport, authorized file access, process resource metrics and archive/schedule/retention infrastructure. Plugins provide command/file adapters, optional metric descriptors/observations, integration operations, and backup include/exclude selections with pre/post actions. Adapter calls cannot bypass caller permission checks. Trusted executable access is broader than the declared API file boundary and must be disclosed, not described as sandboxed.

Recommend declarative core-interpreted backup actions where possible; define selection precedence, symlinks/path scope, action completion, cleanup compensation, cancellation and plugin loss at D-05. Only archive after required consistency preparation succeeds. Report archive and resume/cleanup failures separately. Restore-existing and restore-new require game/type metadata and validation; do not reuse the Java settings-construction path unconditionally.

### SDK boundary

Provide Go interfaces/types over the frozen public protocol, an author example, host-side and plugin-side fixtures and error/recovery documentation. Also run a minimal non-Go protocol fixture to validate language neutrality. Package structure belongs to the management change; do not promise specific package module names before D-02 is settled.

## Risks / Trade-offs

- Process boundary adds negotiation/recovery complexity → thin end-to-end fake-plugin/fake-game fixture before extraction.
- Trusted code can alter files and secrets → clear administrator trust warning and non-secret diagnostics; no isolation claim.
- Holding global locks during plugin I/O could block unrelated instances → use plugin/instance operation boundaries and bounded calls; concrete synchronization is a design gate.
- Current Java-style scalar port/settings can leak into new games → protocol-aware endpoint/configuration tests.
- Cancellation/retry can duplicate side effects → explicit interrupted state and reconcile before retry.

## Migration and rollout

Add the host and generic contracts without immediately deleting current Java paths; wire a controlled fixture adapter first. Once conformance passes, migrate Java under its separate change. Kernel rollback before data migration can retain the original execution path; after generic records are written, follow the migration compatibility policy rather than blindly downgrading. No live schema or source changes occur in this preparation.

## Historical preparation gates — superseded where approved below

D-01 transport/framing/deadlines/retry/correlation; D-02 manifest/config/version schema and API compatibility; D-05 backup action/path/compensation semantics. These materially affect implementation and must be decided, documented and approved before the corresponding task group. Structural OpenSpec readiness does not resolve them. D-08 provider interactions are deferrable only until a provider actually requires them.

## Verification

[plugin-protocol specs](specs/plugin-protocol/spec.md), [service-adapter specs](specs/server-service-adapters/spec.md), [author specs](specs/plugin-author-contract/spec.md); TC-016, TC-020, TC-022–TC-026, TC-028, TC-029, TC-032. Mandatory process test: kill plugin while two distinct games run, preserve original process identities/logs, recover context, then stop a game from cached core instructions. See [canonical verification plan](../../../../docs/04-quality-operations/plugins.md).

## Approved implementation decisions — 2026-10-04

The owner accepted the detailed implementation plan: JSON-RPC 2.0 over Content-Length framed process pipes (10s handshake, 30s ordinary call; long jobs use IDs/cancellation), protocol/schema major 1, typed JSON configuration, independent Go SDK, ZIP release packages with checksum and staged rollback, public/private GitHub with core-only credentials, manual updates default and opt-in compatible stable minor/patch (24h configurable checking), iframe allow-scripts without allow-same-origin plus authorized MessageChannel bridge, and additive/idempotent Java migration retaining old DTOs and intentional default removal. These decisions resolve the corresponding earlier PROPOSED gates for implementation; historical alternatives above remain rationale, not competing active choices.

### D-01 protocol confirmation and fixture

The selected transport is JSON-RPC 2.0 over dedicated, Content-Length-framed plugin stdin/stdout pipes; plugin diagnostics stay on stderr. Request IDs correlate concurrent calls, long operations carry owner-controlled IDs/cancellation, and interrupted stateful calls are reconciled rather than replayed. Local sockets/gRPC and Go shared objects were considered but not selected: the pipe boundary follows the core-owned process lifecycle while preserving a language-neutral contract; the explicit framing and correlation are the trade-off. A portable Go host/plugin process fixture now checks framing, out-of-order response correlation, crash/reconnect and context reconciliation. It passes on the local Linux host and cross-compiles for Windows/amd64 and macOS/arm64. The owner accepted the shared public kernel contract on 2026-10-26, including this transport, the 10-second handshake, 30-second ordinary call and cancellation-acknowledgement defaults, operation IDs/cancellation, Go SDK and versioned ZIP/checksum package with staged rollback. Native Windows/macOS workflow execution remains unverified and task 1.1 stays open for that evidence.

**Superseding backup rule:** ALL types require STOPPED and no live process. Reject active manual requests, defer scheduled requests, never stop/restart a game for backup. Includes/excludes are relative, exclusions win, symlinks are not followed, and an instance lifecycle lease prevents start during backup/restore. Hooks operate on stopped files only. Earlier live save/pause/restart examples are superseded.

Bedrock runtime validation uses an isolated Ubuntu x86_64 container; no Fedora-native claim. Declarative consent is required before actual provider downloads; the owner explicitly accepted the provider terms for the temporary BDS test. The first client attempt failed, but after correcting the allowlist entry the owner confirmed joining, playing and making a block change on the replacement empty world on 2026-10-26. After an explicitly authorized API stop/start returned the instance to `RUNNING` with world files retained, the owner confirmed reconnecting and that the world changes persisted. This is owner-reported recipe-path client/persistence acceptance only; no independent client log or changed-block screenshot was captured, and it does not establish acceptance of the distinct Bedrock plugin package. No remote publication or automatic archival is authorized.

## Observed implementation reconciliation

See [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md) for commands and bounded acceptance. The approved decisions above supersede preparation-only statements, not unperformed verification. Ordinary host timeout/backoff fields are configurable programmatically; an administrator configuration-file surface is not established by those fields. These defaults are implementation choices, not performance or recovery objectives.

Long provisioning operations expose an operation ID with daemon-owned context, progress and owner/admin read/cancel access. Cancellation remains requested/running until the operation resolves; plugin loss is interrupted and mutable requests are not replayed automatically. Shared instance endpoint reservations distinguish TCP from UDP and reject overlapping protocol ranges across plugin identities for the whole game lifetime. Readiness uses a regular expression and cannot replace a pending stop with RUNNING.

Private GitHub credentials remain core-only. Packaged browser resources are manifest allowlisted; the iframe has scripts enabled but no same-origin grant, and authorized operations are server-scoped independently of trusted daemon-code permissions. Defaults and validation are applied before provisioning and returned configuration is validated before persistence; omitted secret fields are preserved under the configuration lease/revision guard.

Supported plugin data downgrade requires an existing version-specific SQLite/files snapshot; absence of the snapshot callback or target data is a rejection, never a binary-only downgrade. An update closes/reaps the old plugin before candidate handshake and revives the previous host after a failed activation when rollback succeeds. Games must already be stopped; maintenance does not stop them automatically.
