# Plugin platform — architecture and contract boundaries

## Evidence and status

**HISTORICAL OBSERVATION, high confidence:** the preparation checkout `0989123` is Minecraft/Java-specific. This bounded review traced creation, loaders, launch/stop, statistics, backups, models and existing browser/API contracts. It did not run game servers, provider downloads, or application test suites.

| Current seam | Observed coupling | Target treatment |
|---|---|---|
| [Server manager](../../internal/server/manager.go) and [loader contract](../../internal/loader/contract.go) | Loader options include Minecraft/JVM metadata; creation writes EULA and server properties. | Java plugin owns loader/provider/property behavior; generic provisioning delegates installation and import. |
| [Supervisor](../../internal/runner/supervisor.go) and [runner contract](../../internal/runner/strategy/contract.go) | Start ensures Java, rewrites a Minecraft property port, builds a Java command; stop sends `stop`; player queries use Java status. | Core launches a game-specific execution plan; stop/readiness/player behavior comes from the plugin contract. |
| [Domain](../../internal/domain/server.go) and [storage](../../internal/storage/gorm.go) | Server records contain Loader, RAM, JavaVersion and one Port; stats require Minecraft player fields. | Add plugin/type identity and configuration without losing legacy fields; optional capabilities and protocol-aware network declarations. |
| [Backup manager](../../internal/backup/manager.go) | Archive/scheduling/retention are reusable; directory selection and restore-new logic assume Minecraft configuration. | Keep archive engine, add plugin selection/hooks and plugin-aware restore metadata. |
| [Current API contracts](contracts.md) and [server-detail UI](../../web/src/pages/ServerDetail.tsx) | Loader/settings/player/add-on presentation is tied to Minecraft. | Add capabilities/configuration/UI extension contracts while preserving existing access checks and clients. |

**INFERRED:** a microkernel can evolve these seams without replacing SQLite, authentication or the entire HTTP server. It introduces an executable contract, plugin lifecycle and author-facing compatibility burden. Microkernel is an extension pattern, not a requirement to deploy a network of microservices.

## Implementation follow-up

[Implementation evidence](../04-quality-operations/plugin-implementation-evidence.md) records current contracts, source/test verification and unfinished runtime acceptance. The seam table above is the original reconstruction, not a claim that extraction has not begun. The production host uses framed bidirectional JSON-RPC; plugin inventory is transactionally persisted in SQLite, while standalone manager fixtures may use JSON. Server processes remain core-owned. Current protocol/types are defined in the separate [SDK](../../plugin-sdk/README.md); a plugin crash is not a daemon restart.

## C4 system context — accepted target

This context view treats one NaviServer installation as the system. Plugins and game processes inside it are detailed below, not mistaken for independent hosted services.

```mermaid
flowchart LR
  admin([Administrator])
  operator([Scoped operator])
  author([External plugin author])
  system["NaviServer installation
Core, UI and installed game plugins"]
  github["GitHub Releases
Versioned plugin packages"]
  providers["Game and runtime providers
Artifacts and metadata"]
  admin -->|Install, update, remove and provision| system
  operator -->|Permitted server operations| system
  author -->|Publish packages and author documentation| github
  system -->|Package discovery and download| github
  system -->|Plugin-specific downloads and integrations| providers
```

Administrator installation is an execution trust boundary, even though the plugin later has the same host permissions as the daemon.

## Responsibility and ownership — accepted target

| Core | Plugin |
|---|---|
| Users, authentication, permissions and server registry | Game identity, capabilities and optional integrations |
| Plugin inventory, compatibility and lifecycle guards | Runtime/platform requirements and provider behavior |
| Game launch, process handles, stdin/stdout/stderr, state and logs | Execution and stop plans, readiness and game-specific commands |
| File authorization/path boundary and common console transport | Additional console/file semantics without bypassing caller authorization |
| CPU/RAM/disk measurement and common presentation | Player queries, additional typed metrics and units |
| Archive creation, schedule, retention and restore orchestration | Backup include/exclude selection, preparation/completion actions and game-specific restore validation |
| Navigation shell, extension registration and access enforcement | Declarative settings, packaged server tabs and global pages |
| SQLite/application data and migration transactions | Plugin-specific configuration interpretation; no direct ownership of the application DB contract |

The plugin must not be the indispensable parent or owner of a running game process. Its disappearance must not close core-owned pipes or cancel the game context. Reconnected plugins receive existing server identities/context; recovery does not call start/install again. Cache accepted stop instructions in the core so operators retain basic shutdown control while a plugin is unavailable. Dynamic plugin-only actions fail visibly until connection returns; missing metrics are not reported as zero.

### Capability and metric visibility

Dashboard and authenticated plugin server-detail views render only declared additional metric descriptors; an observed zero is distinct from a missing observation, which is shown as unavailable. Player counts appear only when the server type declares player support. Plugin server-detail currently exposes no generic add-on manager; the legacy Java add-on UI remains in its Java-specific view. Public-link summaries expose player counts only when player support is explicitly declared; they do not expose plugin-specific metric observations or add-on controls. Unsupported optional capabilities are omitted rather than represented by unavailable placeholders.

## Contract inventory — target capabilities, not existing wire APIs

The table describes semantic boundaries. Current wire/type names are implemented in the SDK and linked designs; release acceptance still requires the verification evidence below. Historical recommendations are not a substitute for the actual contract.

| Contract | Minimum meaning | Implementation design |
|---|---|---|
| Manifest and package | Stable plugin identity/version, daemon/protocol compatibility, OS/architecture tuples, entrypoint, capabilities, configuration description, UI assets. Reject unsupported hosts before activation. | [Kernel](../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/design.md), [packages](../../openspec/changes/archive/2026-12-13-plugin-package-management/design.md) |
| Handshake and recovery | Negotiate protocol/identity/version, report health, correlate errors and operations, recover server context without replaying game launches. | Kernel design |
| Provisioning | Download/install dependencies and game binaries or import existing files; report progress, cancellation, errors and provider-specific requirements. | Kernel and [Bedrock](../../openspec/changes/archive/2026-12-13-minecraft-bedrock-plugin/design.md) |
| Execution plan | Executable, argv, working directory, environment/runtime requirements, network endpoints with protocol, stop action and readiness information. Core retains supervision. | Kernel design |
| Configuration | Declared settings with types, validation and secrets annotation; plugin performs game-specific validation and file mapping. | [Web](../../openspec/changes/archive/2026-12-13-plugin-web-extensions/design.md) |
| Common service adapters | Console/files, optional metric descriptors, backup selection/hooks and safe restore behavior. | Kernel design |
| Plugin integrations | Discoverable optional methods/events and UI extensions, routed through existing authorization boundaries. | Kernel and web designs |
| Data/API | Installed-plugin inventory and update policy; stable server/plugin/type association and plugin-specific configuration. Admin management APIs plus scoped server operations. | Packages and [Java migration](../../openspec/changes/archive/2026-12-13-minecraft-java-plugin-migration/design.md) |
| Author contract | Official Go SDK, independent protocol documentation, conformance fixtures and package publication guide. | Kernel and packages designs |

Runtime choice stays plugin-specific. Network endpoints cannot assume TCP or one Java port. Docker/external-process adapters must supply a core-owned control model; they are not implemented by these documentation artifacts.

### Persisted server and API mapping

The additive `pluginId` and `typeId` association is the stable server-to-adapter key. Plugin-specific configuration is persisted as JSON with a revision counter, while legacy Java fields remain available for existing callers and migration. Generic server JSON keeps configuration and consent private. Configuration GET/PUT is administrator-only; PUT requires a stopped-server lease, validates the submitted JSON against the installed type schema, preserves omitted secret fields, and compares the submitted revision before calling the plugin. A stale revision returns `409` without overwriting the current value; successful persistence increments the revision. Browser and direct API callers therefore share the same backend validation boundary. `endpoints[]` carries protocol, address and port/range independently (for example, TCP signaling plus UDP gameplay); the legacy scalar `port` is compatibility metadata and is not a substitute for the endpoint list. SQLite round-trip coverage includes the plugin association, configuration, and a UDP range.

#### Plugin route authorization matrix

| Route family | Required caller | Additional boundary |
|---|---|---|
| Plugin inventory/install/update/policy/removal and GitHub credential management | Administrator | Removal/update also enforce association and lifecycle guards; credentials remain core-only and are redacted from inventory. |
| Server-type discovery, plugin contributions, packaged assets, plugin operations and plugin jobs | Authenticated user | Operations are checked against the current contribution, server/type identity, declared method/capability and caller's existing permission; jobs are owner/admin scoped. |
| Plugin server creation, recipe management/terms and per-server configuration | Administrator | Creation and configuration are validated by the core; configuration additionally requires the stopped-server revision lease described above. |
| Console, files, lifecycle and other common server routes | Authenticated user | Existing server-scoped permissions remain in force; trusted plugin code does not inherit the caller's browser privileges or receive long-lived daemon credentials. |

The route middleware matrix and negative API tests cover the admin-only management surfaces; operation handlers apply their separate manifest/contribution and per-server checks. Authentication is not itself authorization, and a plugin UI or backend declaration cannot widen these boundaries.

### Shared console, files and optional integrations — observed implementation

- The common console remains core-owned: authenticated `/ws/servers/{id}/console` connections require that caller's `CanViewConsole` permission for the same server. The supervisor owns stdout/stderr routing and writes console input to the game process stdin; the selected adapter supplies its executable and graceful-stop command in the execution plan. The current contract does not define a separate command-rewrite RPC for controllers that cannot use process stdin.
- Server file routes use the server association and the existing caller permission checks. `internal/server.Manager` opens each managed server directory as an `os.Root`; reads, writes, uploads, renames and removals reject traversal and symlink escapes, directory downloads reject symlinks, and deleting/renaming the server root itself is denied. Go's root-relative API does not prevent crossing bind mounts or device/proc filesystems, so this is not a mount sandbox; nor does it sandbox trusted plugin executables, which retain daemon-level permissions.
- Optional UI operations are looked up from the current plugin manifest and contribution, then checked against server/type ownership, immutable recipe/provider binding where applicable, required capabilities and caller permission. Operation parameters cannot replace the core-selected server context. Core routing is method/manifest driven rather than a switch over game names.

These are implementation observations with focused Linux fixture coverage, not a cross-platform or real-game acceptance claim. See [TC-024/TC-028 evidence](../04-quality-operations/plugins.md) and the [implementation record](../04-quality-operations/plugin-implementation-evidence.md).

## Recovery sequence — accepted behavior, recommended reconciliation

```mermaid
sequenceDiagram
  participant G as Game process
  participant C as Core supervisor
  participant P as Plugin process
  participant U as Operator
  C->>G: Start using execution plan
  P--xC: Plugin exits or connection is lost
  Note over C,G: Core retains game handle, pipes, logs and actual state
  C-->>U: Plugin unavailable; game still running
  C->>P: Restart plugin / negotiate compatible connection
  C->>P: Restore context for existing server IDs
  P-->>C: Confirm context and capabilities
  C-->>U: Plugin functions available again
  Note over C,G: No second game launch
```

The implemented defaults use 10-second handshake, 30-second ordinary-call deadlines and 1-to-30-second reconnect backoff; long operations supply explicit contexts. These are configurable host settings, not a recovery SLO. Plugin availability and game state are separate fields/concepts. During repeated failure, surface actionable errors; basic core control remains. Daemon shutdown currently requests game stop and is not covered by plugin-process survival.

## Decisions, recommendations and blockers

Accepted decisions: [ADR-001](adr/001-microkernel-process-ownership.md), [ADR-002](adr/002-trusted-plugin-boundary.md), [ADR-003](adr/003-versioned-packages-and-lifecycle.md).

| Gate | Selected contract / current status | Remaining evidence or limit |
|---|---|---|
| D-01 Protocol transport and recovery details | **Selected:** bidirectional JSON-RPC 2.0 over Content-Length framed process pipes; correlated requests, progress/cancellation, bounded ordinary calls and reconnect without replay. | Cancellation currently waits up to 30 s for a provider response before flagging reconciliation; the owner approved this 30 s timeout on 2026-10-26. Fixture evidence is Linux-only; Windows/macOS conformance and broader framing/reconnect matrix remain open. |
| D-02 Manifest/config schema and compatibility policy | **Selected:** protocol/schema major 1, typed manifest/configuration, platform tuples, server/type association, capabilities and protocol-aware endpoints. | Compatibility scenarios are fixture-tested; supported-host release activation remains a separate gate. |
| D-03 Package identity and verification | **Selected for current scope:** immutable versioned release asset, SHA-256 companion, staged identity/compatibility checks and rollback; auto-update is opt-in. | Pending/completed activation-journal restart recovery has fixture coverage; OS-kill and power-loss durability are unverified. A checksum is not author identity, and publisher signature authority is not provided. |
| D-04 UI loading and authorization bridge | **Selected:** allowlisted packaged assets in an opaque sandboxed iframe and a manifest-bound authenticated operation bridge; callers still require core authorization. | Full browser/version/availability matrix remains open; trusted backend plugins are not sandboxed. |
| D-05 Backup actions and interrupted preparation | **Resolved (updated in v3 Fase 2):** relative selection, exclusions win, no symlink traversal, core-owned completion/cleanup outcomes, and optional online backup quiesce hooks (`PrepareOnlineBackup` / `FinalizeOnlineBackup`) with guaranteed `defer` resume so running servers never stay stuck in `save-off`. | Full application-data restore and independent real-world post-restore content verification remain open; plugins that do not declare online quiesce hooks fall back to safe core behavior. |
| D-06 Migration and old-client compatibility | **Selected:** additive association/backfill and legacy DTO compatibility, with version-specific data snapshots required for downgrade. | Trigger-injected SQLite backfill rollback/retry and legacy reference/world-file fixtures pass; process-kill/full-data restore rehearsal and complete Java parity remain open. |
| D-07 Bedrock provider/platform facts | **Resolved with bounded scope:** official artifact/version, supported OS baseline, native dependencies, terms, config, NetherNet, stop and world layout are recorded in the [Bedrock author acceptance guide](../../internal/gameplugins/bedrock/acceptance/README.md); only Linux/amd64/Ubuntu 22.04+ is declared. The actual BDS 1.26.52.3 was exercised through the recipe executor on Ubuntu 22.04.5 x86_64; the owner reported joining, changing a block, and confirming persistence after a stop/start. | Recipe-path runtime evidence does not prove the Bedrock plugin package; plugin-package client join/world persistence, install/import and Windows smoke remain open. |
| D-08 Provider consent/credentials | **Selected:** declared terms/consent are explicit and core-owned; secrets remain core-only. There is no universal provider-auth mechanism. | Provider-specific terms/credentials and client acceptance remain per-integration gates. |

These choices supersede the original preparation alternatives above; they do not close the unchecked OpenSpec tasks or client/provider gates by themselves. Refer to the linked design and implementation evidence for exact verification scope.

### Bedrock adapter runtime mapping

On the only currently declared host (Linux/amd64/Ubuntu 22.04+), the Bedrock adapter plans the native `bedrock_server` executable with no Java command or arguments and adds the instance directory to `LD_LIBRARY_PATH`. A Windows executable-name branch exists in source, but Windows is not declared in the manifest until package smoke evidence exists. The stop plan sends `stop` with a 30-second timeout, and readiness matches `Server started`. `transport=nethernet` maps `server-port` to TCP signaling and `server-udp-ports` to UDP gameplay ports/ranges; `transport=raknet` maps IPv4/IPv6 gameplay to UDP `server-port`/`server-portv6`, with LAN visibility opt-in. The adapter declares console, files and backups, but not player or add-on support. These mappings have adapter/runner fixture coverage; the current real BDS acceptance instance was launched through the recipe executor and is not evidence of this plugin package's runtime behavior.

### Core-owned port allocation

The global inclusive port pool is configurable from 1 through 65535. New plugin server types declare `types[].portAllocations`; `null` remains accepted for loading/managing legacy types, while `[]` explicitly means networkless and a networked type without declarations cannot be newly provisioned. The core assigns mapped config keys at create and plugin-configuration save, persists protocol/host/ranges alongside the legacy scalar `Server.port`, reserves stopped as well as running instances, probes OS listeners, and revalidates the provider's execution plan before launch. Matching assignments are reused on edit; an unavailable saved endpoint causes the edit to fail rather than silently moving it. TCP and UDP are distinct port spaces, while overlapping bind hosts/ranges are rejected (wildcards and IPv6 dual-stack are conservative). These values describe local bind endpoints; public/NAT translation is outside this contract.

Java's mapped `port` is an automatically assigned TCP endpoint. NetherNet maps a TCP signaling port and a contiguous UDP gameplay range whose size follows `max-players` (one gameplay port per player slot); RakNet maps separate UDP IPv4 and IPv6 config fields. With Bedrock LAN visibility enabled, UDP 19132 and 19133 are fixed reservations and remain protected even when outside the configurable pool; a conflicting dynamic assignment is moved around them or the allocation fails if no valid range remains. These are not user-selectable external ports. Recipes use the same conflict checks and global pool for declared `portVariable` endpoints, but immutable literal recipe ports remain fixed and are only accepted when conflict-free. Recipe configuration remains immutable after creation.

### Online backup quiesce hooks (`PrepareOnlineBackup` / `FinalizeOnlineBackup`)

Starting in NaviServer v3 Fase 2 (see [ADR-006](adr/006-scheduler-webhooks-and-backup-adapters.md)), backups are no longer restricted exclusively to stopped servers. The plugin SDK (`plugin-sdk/types.go`), plugin host (`internal/plugins/host.go`), and backup integration layer (`internal/backup/plugins.go`) expose two optional lifecycle hooks for live-server consistency:

1. **`PrepareOnlineBackup`**: Called by the core before archiving a running server instance. A plugin uses this hook to pause automatic world writes and flush dirty state to disk (for example, Minecraft Java sends `save-off` followed by `save-all flush` and waits for flush completion).
2. **`FinalizeOnlineBackup`**: Called by the core after archiving finishes to resume normal world writes (for example, Minecraft Java sends `save-on`).

**Core safety invariants:**
- Whenever `PrepareOnlineBackup` is invoked on a running server, the core immediately registers `FinalizeOnlineBackup` in a Go `defer` block. Even if archive creation, S3 upload, or cancellation fails mid-flight, `FinalizeOnlineBackup` is guaranteed to execute so the game server is never left with world saving disabled.
- For legacy or running Minecraft Java instances without an active plugin-supplied hook response, the backup manager provides a built-in console fallback (`save-off` + `save-all flush` before archiving, with `defer` `save-on` afterward).
- Plugins that do not implement online quiesce hooks remain compatible; the core continues to enforce path boundary, exclusion, and symlink safety rules during archiving.

The Bedrock backup policy selects `worlds`, `server.properties`, `allowlist.json`, `permissions.json`, `behavior_packs`, and `resource_packs`; it does not yet claim live consistency hooks or archive the native executable. Adapter/integration fixtures cover selection, failure handling, and restore-existing/new while preserving the target runtime; they do not prove restored-world playability.

## Creation contributions — accepted extension

An executable plugin-owned type can be created only when its manifest declares
exactly one matching `scope: create` UI contribution. A legacy package missing
the contribution can still load and manage existing servers; creation is denied
for that type. NaviServer owns the Dashboard modal
and type selector; after successful type and manifest lookup, that packaged
screen is the sole form. A legacy plugin without a matching screen may still
load and manage its existing servers, but cannot create new servers of that
type; `types[].configuration` is not a UI fallback. Recipe creation retains its
declarative schema flow and existing explicitly bound optional provider
contribution; no recipe provider screen becomes mandatory under this rule. The
plugin schema remains the backend validation contract for every proposed plugin
draft. The create API rejects a plugin type without a matching contribution,
even when called directly. If lookup fails or no contribution exists, creation
is unavailable; if the declared screen fails, retry it and keep creation disabled until it supplies
a fresh valid draft. Creation-scoped option queries require an administrator
and manifest-declared operations, are bound to the manifest type, and have no
existing-server/path/credential/consent context. Creation drafts are untrusted
data, not permission to install. The core retains explicit terms, configuration
validation and identified provisioning jobs.

Every packaged screen—global, server and create—receives NaviServer's native
theme CSS before the plugin document and its styles. It provides the native
color tokens and low-specificity defaults; a plugin stylesheet may override
those visual defaults. Java relies on the injected theme; Bedrock owns its
packaged creation UI and queries current stable provider versions through
`create.options` without Java loader choices or fabricated historical options.
Theme injection does not change the opaque iframe, CSP, sandbox or bridge
permissions. Authenticated HTML is fetched by the parent and rendered in opaque
iframe `srcdoc` with restrictive CSP and a per-contribution MessageChannel; no
schema form is rendered beside a plugin screen or offered when it fails.
The parent resolves and fetches only manifest-declared relative resources from
HTML/CSS and embeds them as data URLs; remote or absolute resources are not
loaded. Recursive CSS imports and `url()` references use the same allowlist,
with a 128-resource/32-MiB per-screen ceiling. The iframe's CSP permits data
URLs only for script, style, image, font and media content and keeps network,
forms, nested frames, objects and same-origin access disabled.
The Java form queries provider metadata through its own adapter, guards against
stale responses and shows loader-dependent version/build selectors. Technical
fields are advanced options; importing an existing directory is not part of the
create-server screen. See the [SDK bridge contract](../../plugin-sdk/README.md).
