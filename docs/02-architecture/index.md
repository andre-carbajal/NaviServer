# Architecture

## Status and scope

**Current-state architecture, OBSERVED** from the source at revision `d65df2d`, Docker/build configuration, README, and wiki. Current architecture is not a target redesign; owner-approved behavior and implementation gaps are explicitly separated below. The product owner confirmed the target is personal and small self-hosted use; no multi-node or high-availability requirement was stated. No ADR history was found in the inspected repository.

## C4 system context — current implementation

The system boundary is one NaviServer installation. The browser bundle is served by its daemon; the non-interactive CLI is a separate client using that same daemon. Local persistence and child Minecraft processes belong to the installation and are intentionally described in prose rather than shown as third-party systems in this context view.

```mermaid
flowchart LR
    admin([Administrator])
    operator([Scoped server operator])
    terminal([CLI operator])
    visitor([Public-link visitor])

    subgraph naviserver["NaviServer installation — current state"]
        daemon["NaviServer daemon\nGo API + WebSocket + served React UI"]
    end

    games["Minecraft loader and metadata providers\nMojang, PaperMC, Fabric, Forge, NeoForge"]
    java["Eclipse Adoptium\nManaged Java runtime downloads"]
    addons["Modrinth and CurseForge\nAdd-on search and downloads"]
    github["GitHub Releases API\nUpdate checks"]

    admin -->|Browser HTTP/WS| daemon
    operator -->|Browser HTTP/WS| daemon
    terminal -->|CLI HTTP/WS| daemon
    visitor -->|Public token: status and current actions| daemon
    daemon -->|Metadata and artifacts| games
    daemon -->|Runtime artifacts| java
    daemon -->|Search and add-on files| addons
    daemon -->|Version metadata| github
```

The diagram describes integration purposes, not provider availability guarantees. Public links are bearer-token access. Direct HTTP is supported for local use. The owner confirmed deployment on trusted networks (LAN or VPN); public bearer links do not imply direct Internet exposure.

## Architecture summary

**INFERRED, high confidence:** NaviServer is a single-process Go modular monolith with capability-oriented packages and a layered request/manager/storage shape. It is not currently strict Clean/Hexagonal architecture: managers and handlers use the concrete `*storage.GormStore`; repository interfaces exist in `internal/domain/repository.go` but are not wired as production dependencies in the inspected flow. There is no evidence of independently deployed backend microservices.

### Major building blocks

| Building block | Responsibility | State/ownership | Evidence |
|---|---|---|---|
| `cmd/server` | Composition root, desktop tray/headless modes, configuration, manager wiring, HTTP start and shutdown. | Owns service lifecycle. | [`main.go`](../../cmd/server/main.go) |
| `internal/api` and handlers | `net/http.ServeMux`, authentication/authorization, REST endpoints, WebSocket upgrades, CORS, and static SPA fallback. | Request boundary; delegates to managers/storage. | [`router.go`](../../internal/api/router.go), [`middleware.go`](../../internal/api/middleware.go) |
| `web` | React/TypeScript/Vite browser interface for dashboard, server details, backups, settings, users, and public links. | Static build output served by daemon; not a separate deployed frontend service. | [`App.tsx`](../../web/src/App.tsx), [`web/package.json`](../../web/package.json) |
| `internal/server`, `internal/loader`, `internal/jvm` | Server-instance creation/settings/files, loader selection/install, Java version selection and download. | Server directories plus persisted instance metadata. | `internal/server`, `internal/loader`, `internal/jvm` |
| `internal/runner` and `internal/ws` | Spawn/control child Minecraft processes, collect output/stats, relay console/progress, coordinate graceful shutdown. | Child processes and in-memory supervisor/hub state. | [`supervisor.go`](../../internal/runner/supervisor.go), `internal/ws` |
| `internal/backup`, `internal/addons`, `internal/upload` | Backup/retention/restore (local & S3-compatible adapters, online quiesce hooks), Modrinth/CurseForge integration, chunked upload lifecycle. | Local archive/server files or configured S3 bucket; upload/progress state managed by daemon. | `internal/backup`, `internal/addons`, `internal/upload` |
| `internal/scheduler`, `internal/webhooks` | Pure-Go 5-field cron scheduler with chained server tasks and async HMAC-SHA256 / Discord webhook event dispatcher. | SQLite schedule/run/webhook/delivery records plus in-memory worker goroutines. | `internal/scheduler`, `internal/webhooks` |
| `internal/sftp` | Embedded Go SSH/SFTP-only subsystem (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`) with `<username>.<serverId>` password/SSH-key auth, Fase 1 RBAC (`files.read`/`files.write`), and symlink-aware chroot. | Persisted Ed25519 host key (`.naviserver_sftp_host_key`), SQLite `UserSSHKey` & SFTP settings, and live TCP listener. | `internal/sftp` |
| `internal/tunnel` | Supervised pluggable tunnel provider manager (`cloudflared`, `playit`, `frp`) for panel and game-server remote access. | SQLite `Tunnel` configs, supervised child processes, live `public_address`, and bounded 200-line log ring buffers. | `internal/tunnel` |
| `internal/storage` | GORM-backed SQLite connection, schema auto-migration, application records/settings. | Database file under configured path. | [`gorm.go`](../../internal/storage/gorm.go) |
| `cmd/cli`, `internal/cli`, `pkg/sdk` | Cobra CLI using the daemon's HTTP/WebSocket API. | Client-only; does not own the database. | `cmd/cli`, `internal/cli`, `pkg/sdk` |

The loader factory selects installer implementations; the runner strategy selects launch commands. These are local extension points, not separate services.

## Data and state ownership

| Data/state | Current owner and location | Notes |
|---|---|---|
| Server records, settings, users, permissions, public-link records, backup metadata | SQLite via `internal/storage.GormStore`; default file `manager.db` under the app config directory. | GORM `AutoMigrate` runs at store initialization. |
| Minecraft instance files, server properties, icons, add-ons | Per-instance directories under configured `servers_path`. | Creation allocates a port and creates the local directory before saving instance metadata. |
| Backup archives | Configured `backups_path`. | The in-product backup feature concerns Minecraft instances; protect the whole app data root separately. |
| Managed Java runtimes | Configured `runtimes_path`. | Downloaded when required by a server operation. |
| Active child-process handles, WebSocket subscribers, upload jobs/progress | Daemon memory and local temporary files where needed. | No replicated job/process state was found. On startup the supervisor reconciles persisted status rather than restoring child processes. |
| Configuration and secrets | `config.json`, generated secret/token/SFTP-host-key files (`.naviserver_secret`, `.naviserver_cli_token`, `.naviserver_sftp_host_key`) or environment overrides; tunnel/S3/webhook secrets in `manager.db`. | See [configuration guide](../../wiki/configuration.md). |

## Trust and integration boundaries

- Web authentication uses JWT-backed cookies (`jti`-tracked in `UserSession` for immediate revocation); the API also accepts scoped `nvs_` personal API keys (`Authorization: Bearer nvs_...`) and the local CLI token (`X-NaviServer-CLI-Token`). Middleware maps the CLI token to an administrator identity. Passwords are stored as bcrypt hashes; optional RFC 6238 TOTP 2FA protects accounts with 10 hashed one-time recovery codes. See [ADR-005](adr/005-security-rbac-and-audit.md).
- HTTP administrator-only routes and handler-specific granular RBAC permission checks (11 per-server keys with backward-compatible legacy flag sync) are enforced at the API and WebSocket boundaries; UI visibility is not the security boundary. Authentication and public-link endpoints are protected by in-memory rate limiting (`429 Too Many Requests` + `Retry-After`), and mutating/security operations are recorded in SQLite `ActivityLog`. Provisioning-job HTTP reads/cancellation are owner/admin scoped; see [contracts](contracts.md#websocket-contract) and the [recipe architecture](game-platform.md).
- `NAVISERVER_TRUST_PROXY` controls whether `X-Forwarded-Proto` affects secure-cookie handling; it defaults off. The app's HTTP server does not itself configure a TLS listener.
- A public link is a bearer capability. Owner-approved policy is disabled by default, explicitly enabled by the server administrator, then status and start/stop access for anyone holding the token. Current creation uses `action=control`; link handlers permit `CanViewConsole`, matching the owner-confirmed enabling role (admin or scoped console user).
- Core server creation, Java management, add-on discovery/download, and update checks depend on external HTTP providers. Provider failure can block the related operation; no offline catalog/service mode was found.
- Uploaded/downloaded server data is written to local paths owned by NaviServer; backup archives support either local disk (`backups_path`, default) or S3-compatible object storage (AWS S3, Cloudflare R2, MinIO, Backblaze B2) configured by administrators via `/settings/backup-storage`. Outbound event webhooks dispatch asynchronously to configured HTTP/Discord endpoints with optional HMAC-SHA256 signatures (`X-NaviServer-Signature-256`). See [ADR-006](adr/006-scheduler-webhooks-and-backup-adapters.md).
- When enabled by an administrator, the embedded SFTP server (`internal/sftp`) listens on its configured port (default `2022`), authenticates `<username>.<serverId>` via password or registered OpenSSH `UserSSHKey`, rejects shell/exec/port-forwarding channels (SFTP subsystem only), enforces `files.read`/`files.write` RBAC and strict symlink-aware chroot to the target server directory, and logs operations to `ActivityLog`. Optional pluggable tunnels (`internal/tunnel`: `cloudflared`, `playit`, `frp`) supervise external tunnel binaries for NAT traversal without hard-coding a single SaaS, keeping tunnel secrets write-only (`has_secret`). See [ADR-007](adr/007-embedded-sftp-and-tunnel-providers.md).

## Runtime and deployment shape

Native desktop and headless modes run the Go daemon; the daemon can open the browser UI in desktop mode. The Docker image runs headless, uses a non-root user, sets `/data` as its home/config root, serves HTTP on port `23008`, and declares a persistent `/data` volume and health check. Minecraft ports are separate and must also be published by the operator. Native installers and Docker Compose procedures remain canonical in the [installation guide](../../wiki/installation.md).

The observed shape is one daemon with local SQLite/files and locally supervised game processes. No clustering, replicated database, failover, or horizontal scaling mechanism was found. This is an implementation observation, not an approved product ceiling.

## Decisions, risks, and revisit triggers

No ADRs were found. Owner-approved policies and source observations are distinguished below; documentation approval does not imply code implementation:

| Topic | Current fact / risk | Revisit when |
|---|---|---|
| Persistence and recovery | SQLite plus local files; container data is on `/data`. A backup of Minecraft instances is not a full backup of DB/config/secrets. No RPO/RTO is documented. | User needs quantified restore guarantees, off-host copies, or storage migration. |
| Public access | Owner-approved: disabled by default, explicit activation grants bearer status/start/stop access. Verify enable/revoke enforcement. | Public sharing is exposed beyond a trusted community or capability separation is requested. |
| Permission boundary | Owner confirms console permission includes start/stop; current code also permits restart/kill. | A use case requires read-only console/files access or least-privilege separation. |
| EULA workflow | Java creation still writes `eula=false`. Common legacy/plugin start and restart checks fail closed; authenticated acceptance records a receipt only for stopped Java servers. Browser prompt and CLI/public-link refusal have fixture coverage (RF-011). | Real Java-runtime and rendered browser acceptance remain pending; retain explicit acceptance and do not infer consent from CLI/admin credentials. |
| Scale and availability | Product target is small self-hosted use; no limits, SLO, or HA objectives are stated. | Measured concurrency, availability, or recovery needs exceed the single-host process model. |
| Testability boundary | Core managers depend on concrete GORM storage despite repository interfaces. | Tests or alternate persistence adapters become a current need; do not refactor solely to match a pattern. |

## Evidence limits

This page was prepared from a static source/documentation review at `d65df2d`. External providers, installed native packages, live deployments, actual release artifacts, restore behavior on a real installation, and test results were not exercised. The repository contains [`repository.go`](../../internal/domain/repository.go), but finding interfaces is not evidence that all dependencies are abstracted.


## Detailed maintainer references

- [HTTP, WebSocket, DTO and persistence contracts](contracts.md) — registered routes, wire formats, role boundaries and source-level mismatches.
- [Development guide](../04-quality-operations/development.md) — two-process dev mode, data isolation, builds and extension points.

The non-interactive CLI remains a separate supported administration path alongside the browser UI. WebSocket authorization is now scoped for server consoles and owner-scoped progress in the recipe feature branch. See the contract reference before making broader security claims.

## Proposed recipe-based game architecture

See [game platform](game-platform.md) for the 2026-10-12 proposal and [recipe authoring](recipe-authoring.md) for the locally implemented schema, provider binding, trust boundary and compatibility limits. These do not replace the current-state baseline or claim real-game acceptance.

## Plugin platform and architecture decision records

- [ADR-001 — Microkernel with core-owned game processes](adr/001-microkernel-process-ownership.md)
- [ADR-002 — Trusted plugin boundary](adr/002-trusted-plugin-boundary.md)
- [ADR-003 — Versioned packages and lifecycle](adr/003-versioned-packages-and-lifecycle.md)
- [ADR-004 — Separate game recipes, panel extensions and execution backends](adr/004-separate-recipes-extensions-and-execution.md)
- [ADR-005 — Granular RBAC, TOTP 2FA, rate limiting, session/API-key auth and audit trail](adr/005-security-rbac-and-audit.md)
- [ADR-006 — Pure-Go cron scheduler, online backup quiesce hooks, S3 storage adapter, and async webhooks dispatcher](adr/006-scheduler-webhooks-and-backup-adapters.md)
- [ADR-007 — Embedded Go SFTP-only server, user SSH keys, and pluggable tunnel providers](adr/007-embedded-sftp-and-tunnel-providers.md)

See [plugin architecture](plugins.md) and [technical contracts](contracts.md); plugin ADRs 001–003 remain distinct from game-platform ADR-004, security/RBAC ADR-005, automation/backups/webhooks ADR-006, and SFTP/tunnels ADR-007.
