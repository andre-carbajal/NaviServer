# Security, RBAC, audit logs, and phased roadmap (v3)

## Status and scope

This document specifies **NaviServer v3 Fase 1 (Security, Granular RBAC, 2FA/TOTP, Rate Limiting, Personal API Keys, Session Revocation, and Audit Logs)**, **NaviServer v3 Fase 2 (Cron/Schedules Engine, Online Backups + S3-Compatible Storage Adapter, and Webhooks Dispatcher)**, **NaviServer v3 Fase 4 (User SSH Keys, Embedded SFTP Server, and Pluggable Tunnel Providers)**, and **NaviServer v3 Fase 5 (OpenAPI 3.1 + `/api/docs`, Metrics History, Assisted Egg-to-Recipe Converter, CLI/SDK Parity, i18n `en`/`es`, and Theme Switcher `dark`/`light`/`system`)** — all implemented in v3 — and records the **deferred Fase 3** and future post-v3 backlog.

- **Fase 1** items below describe implemented v3 security capabilities backed by [ADR-005](../02-architecture/adr/005-security-rbac-and-audit.md) and [technical contracts](../02-architecture/contracts.md).
- **Fase 2** items below describe implemented v3 automation, off-host backup, and webhook capabilities backed by [ADR-006](../02-architecture/adr/006-scheduler-webhooks-and-backup-adapters.md), [plugin architecture](../02-architecture/plugins.md), and [technical contracts](../02-architecture/contracts.md).
- **Fase 3** (rootless Podman/Docker container execution and G-03 certification) is **deferred / on hold** by project decision and is **not implemented**.
- **Fase 4** items below describe implemented v3 remote-access and file-transfer capabilities backed by [ADR-007](../02-architecture/adr/007-embedded-sftp-and-tunnel-providers.md) and [technical contracts](../02-architecture/contracts.md).
- **Fase 5** items below describe implemented v3 API documentation, observability, recipe-import, CLI/SDK parity, localization, and theming capabilities backed by [technical contracts](../02-architecture/contracts.md) and [recipe authoring](../02-architecture/recipe-authoring.md).

---

## Fase 1 — Security, RBAC, sessions, API keys, and audit trail

### 1. Granular Role-Based Access Control (RBAC)

Administrators (`role = "admin"`) have full system and server access. Non-admin operators (`role = "user"`) are granted per-server capabilities using 11 granular permission keys instead of the legacy two-flag (`canViewConsole` / `canControlPower`) model.

| Permission key | Category | Grants access to |
|---|---|---|
| `console.read` | Console | View server detail, live stats, console WebSocket output, and server audit logs. |
| `console.write` | Console | Send commands to the server console WebSocket and accept Java EULA. |
| `power.control` | Power | Start, stop, restart, and kill the server process. |
| `files.read` | Files | List directories, inspect file contents, and download files. |
| `files.write` | Files | Edit/save files, create directories, upload files, and delete files. |
| `backups.read` | Backups | List and download server backups. |
| `backups.manage` | Backups | Create, upload, restore (to permitted targets), and delete server backups. |
| `addons.manage` | Add-ons | Search, preview, install, update, toggle, sync, and remove mods/plugins. |
| `settings.edit` | Settings | View/update server settings, version updates, auto-backup configuration, server webhooks, and server audit logs. |
| `schedules.manage` | Automation | Create, edit, delete, manually run, and inspect history for scheduled cron tasks on the server. |
| `links.manage` | Sharing | Create, view, and revoke public status/control links for the server. |

#### UI presets and legacy compatibility

- The user permissions matrix groups keys by category and offers quick presets:
  - **Viewer**: `console.read`, `files.read`, `backups.read`
  - **Operator**: `console.read`, `console.write`, `power.control`, `files.read`, `files.write`, `backups.read`, `backups.manage`, `addons.manage`, `links.manage`
  - **Full Access**: all 11 per-server permissions
- **Backward-compatible migration**: Existing SQLite permission rows are migrated idempotently on startup:
  - `CanViewConsole = true` -> `["console.read", "console.write", "files.read", "files.write", "addons.manage", "links.manage"]`
  - `CanControlPower = true` -> `["power.control", "backups.read", "backups.manage"]`
- API payloads (`GET /users/{id}/permissions`, `PUT /users/permissions`) expose `permissions: string[]` alongside legacy camelCase `canViewConsole` / `canControlPower` flags kept synchronized for `naviserver-cli`, `pkg/sdk`, and older clients.
- Unauthorized requests receive HTTP `403 Forbidden`.

### 2. Two-Factor Authentication (2FA / TOTP)

Users can protect their account with RFC 6238 TOTP (compatible with standard authenticator apps) plus one-time recovery codes.

```mermaid
sequenceDiagram
    actor User
    participant UI as Web UI
    participant API as NaviServer API

    User->>UI: Enter username + password
    UI->>API: POST /auth/login
    alt 2FA disabled (or inline totp_code/recovery_code valid)
        API-->>UI: 200 OK + session cookie (JWT with jti)
    else 2FA enabled and no code supplied
        API-->>UI: 200 OK { requires_2fa: true, challenge_token }
        User->>UI: Enter 6-digit TOTP or recovery code
        UI->>API: POST /auth/2fa/verify { challenge_token, code }
        API-->>UI: 200 OK + session cookie (JWT with jti)
    end
```

- **Enrollment**: `POST /auth/2fa/setup` generates a Base32 secret and `otpauth://` URL. `POST /auth/2fa/enable` verifies the first TOTP code, activates 2FA, and returns 10 one-time recovery codes (displayed once; stored hashed in SQLite).
- **Status**: `GET /auth/2fa/status` reports `{ enabled, recovery_codes_remaining }`.
- **Login**: Supports both two-step challenge (`requires_2fa` + `challenge_token` -> `POST /auth/2fa/verify`) and inline `totp_code` / `recovery_code` on `POST /auth/login` for scripted clients.
- **Disabling**: `POST /auth/2fa/disable` requires both the current account `password` and a valid TOTP or recovery `code`.

### 3. Active Sessions & Immediate Revocation

- Each authenticated login creates a `UserSession` record identified by the JWT's `jti` claim, capturing `user_agent`, `ip_address`, `created_at`, and `last_used_at`.
- Users can inspect their active sessions via `GET /auth/sessions` (with `current: true` marking the active browser session) and immediately revoke any session via `DELETE /auth/sessions/{id}`.
- Revoked `jti` tokens are rejected immediately by auth middleware with `401 Unauthorized`, even before the 7-day JWT expiration window elapses.

### 4. Personal API Keys (`nvs_`)

- Authenticated users can mint scoped personal API keys via `POST /auth/api-keys` with a `name`, `scopes` list, and optional `expires_in_days`.
- Keys use the `nvs_` prefix. The full plaintext `key` is returned **once** in the creation response (`{ api_key, key }`); only the `prefix` and SHA-256 hash are stored in SQLite.
- Clients authenticate using `Authorization: Bearer nvs_<secret>`. Middleware enforces both the key's scopes and the owning user's RBAC permissions, rejects expired keys, and updates `last_used_at`.
- Keys can be listed (`GET /auth/api-keys`) and revoked (`DELETE /auth/api-keys/{id}`) at any time.
- Unlike the daemon's local `X-NaviServer-CLI-Token` (which always maps to an admin identity), personal API keys are user-bound, scoped, expirable, and individually revocable.

### 5. Rate Limiting

- Sensitive public and authentication endpoints are protected by an in-memory per-client rate limiter:
  - `POST /auth/login`
  - `POST /auth/setup`
  - `POST /auth/2fa/verify`
  - Public-link API endpoints (`GET /public-links/{token}` and `POST /public-links/{token}/access`, backing the `/public/:token` frontend route)
- Requests exceeding the configured threshold receive HTTP `429 Too Many Requests` along with a `Retry-After` header indicating how many seconds to wait before retrying.

### 6. Audit / Activity Logs

- Mutating and security-relevant operations are recorded in SQLite via `internal/audit/` (`ActivityLog`) with timestamp, actor identity (`actor_user_id`, `actor_username`, `actor_ip`), `action`, `resource_type`, `resource_id`, optional `server_id`, and JSON `metadata`.
- Recorded event families include:
  - Authentication & security: `login`, `login_failed`, 2FA enable/disable, session revoke, API key create/revoke.
  - Identity & access: user create/delete/password change, permission updates.
  - Server operations: create, start, stop, restart, kill, delete.
  - Content & maintenance: file write/delete, backup create/restore/delete, plugin install/uninstall.
- **Query endpoints**:
  - `GET /audit-logs` — global audit log (admin only), filterable by `limit`, `offset`, `action`, `actor`, and `server_id`.
  - `GET /servers/{id}/audit-logs` — server-scoped audit log (admin or operator with `console.read` or `settings.edit`), filterable by `limit`, `offset`, and `action`.

### Fase 1 functional requirements

| ID | Requirement | Status | Verification |
|---|---|---|---|
| RF-201 | Enforce 11 granular per-server RBAC permissions on HTTP/WS handlers while migrating legacy boolean flags idempotently. | Implemented (v3 Fase 1) | Go RBAC & migration unit/handler tests; Vitest permissions matrix tests |
| RF-202 | Support RFC 6238 TOTP 2FA enrollment, 10 hashed one-time recovery codes, challenge/inline login verification, and password+code disablement. | Implemented (v3 Fase 1) | Go TOTP/2FA handler tests; Vitest 2FA login & security UI tests |
| RF-203 | Enforce in-memory rate limiting on auth and public-link routes, returning `429` with `Retry-After`. | Implemented (v3 Fase 1) | Go rate-limiter middleware tests |
| RF-204 | Track JWT `jti` sessions with immediate revocation and support SHA-256 hashed scoped `nvs_` personal API keys. | Implemented (v3 Fase 1) | Go session revocation & API key scope tests |
| RF-205 | Persist an `ActivityLog` audit trail for mutating/security events with authorized global and per-server query views. | Implemented (v3 Fase 1) | Go audit logger & authorization tests; Vitest audit logs viewer tests |

---

## Fase 2 — Automation, online/S3 backups, and webhooks

### 1. Cron / Schedules Engine

Operators with `schedules.manage` (or `admin`) can define recurring per-server schedules backed by a pure-Go 5-field cron parser (`*`, `*/n`, `a-b`, `a,b`, `a-b/n`, and presets `@hourly`, `@daily`, `@weekly`) and persisted SQLite task chains.

- **Task chaining**: Each `Schedule` owns an ordered list of `ScheduleTask` steps (`sequence_order`):
  - `send_command` — sends a console command (e.g., `say Server restarting in 60s`).
  - `delay` — pauses the chain for the specified number of seconds before running the next task.
  - `create_backup` — triggers a backup (online or offline) with an optional label/name payload.
  - `power_action` — executes `start`, `stop`, or `restart` on the server.
- **Execution controls**:
  - `only_when_online`: skips execution (recording `status: "skipped"`) when the server is stopped.
  - `continue_on_failure`: per-task flag controlling whether a failed step aborts the chain or continues to subsequent tasks.
  - **Manual trigger & history**: `POST /servers/{id}/schedules/{scheduleId}/run` triggers an immediate asynchronous run (`202 Accepted`, `trigger: "manual"`), and `GET /servers/{id}/schedules/{scheduleId}/runs` lists recent `ScheduleRun` records (`running` | `success` | `failed` | `skipped`, `tasks_executed`, `error_message`).
- **RBAC & Audit**: All `/servers/{id}/schedules*` endpoints require `admin` or `schedules.manage` on `{id}` and emit `ActivityLog` entries on create, update, delete, and manual run.

### 2. Online Backups & S3-Compatible Storage Adapter

- **Online (hot) backups**: Manual, auto-backup, and scheduled backups no longer require the server to be stopped (`backups.manage` or `admin`). When a server is running, NaviServer invokes the plugin-SDK `PrepareOnlineBackup` hook (or Minecraft Java fallback `save-off` + `save-all flush`) before archiving and **always** runs `FinalizeOnlineBackup` (or `save-on`) via `defer` — even if archiving fails or is cancelled.
- **Pluggable storage backends (`local` vs `s3`)**:
  - Administrators (`role = "admin"`) configure backup storage via `GET /settings/backup-storage`, `PUT /settings/backup-storage`, and `POST /settings/backup-storage/test` (Settings -> Backup Storage in the Web UI).
  - Supported S3-compatible providers include AWS S3, Cloudflare R2, MinIO, and Backblaze B2 via a pure-Go AWS Signature V4 client (`endpoint`, `region`, `bucket`, `prefix`, `access_key_id`, `secret_access_key`, `use_path_style`).
  - Each `Backup` record stores `storage_backend` (`local` | `s3`, defaulting to `local`) so existing local backups remain accessible alongside S3-hosted backups. Retention pruning, downloads, and deletes operate through the active adapter.
  - **Secret handling**: `GET /settings/backup-storage` returns `has_secret_key: bool` and never exposes `secret_access_key`. Omitting or leaving `secret_access_key` empty on `PUT` preserves the existing stored secret.

### 3. Webhooks Dispatcher & Event Catalog

NaviServer dispatches asynchronous outbound webhook notifications for operational and security events, supporting both **global webhooks** (`admin` only, `/webhooks*`) and **server-scoped webhooks** (`admin` or `settings.edit`, `/servers/{id}/webhooks*`).

- **Formats & signing**:
  - `json`: sends a JSON event payload with `X-NaviServer-Event: <event>` and, when a secret is configured, `X-NaviServer-Signature-256: sha256=<hex>` (HMAC-SHA256 over the raw body).
  - `discord`: formats the event as a rich Discord Embed ready for Discord webhook URLs.
- **Bounded retries & delivery log**: Network errors and `5xx` responses are retried asynchronously up to 3 times with backoff. Every delivery is logged as a `WebhookDelivery` (`status_code`, `success`, `attempts`, `error_message`) inspectable via `/deliveries` and testable on demand via `POST .../test`.
- **Secret handling**: `GET` responses expose `has_secret: bool` and never return the raw `secret`; omitting `secret` on `PUT` preserves the existing value.

#### Supported webhook event catalog

| Event | Trigger | Scope |
|---|---|---|
| `server.started` | Server transitions to running state | Global / Server |
| `server.stopped` | Server stops cleanly | Global / Server |
| `server.crashed` | Supervised server exits unexpectedly | Global / Server |
| `backup.completed` | Manual, auto, or scheduled backup succeeds | Global / Server |
| `backup.failed` | Backup creation or upload fails | Global / Server |
| `schedule.completed` | Scheduled or manual cron chain completes successfully | Global / Server |
| `schedule.failed` | Scheduled or manual cron chain fails | Global / Server |
| `plugin.updated` | Installed plugin package is updated | Global |
| `auth.login_failed` | Failed login attempt recorded | Global |

### Fase 2 functional requirements

| ID | Requirement | Status | Verification |
|---|---|---|---|
| RF-206 | Support per-server 5-field cron schedules with ordered task chains (`send_command`, `power_action`, `create_backup`, `delay`), `only_when_online`, `continue_on_failure`, manual runs, and run history guarded by `schedules.manage`. | Implemented (v3 Fase 2) | Go scheduler/handler tests; Vitest `SchedulesPanel` tests |
| RF-207 | Support online backups on running servers via `PrepareOnlineBackup`/`FinalizeOnlineBackup` quiesce hooks (and Java fallback) with guaranteed `defer` resume on failure/cancel. | Implemented (v3 Fase 2) | Go backup quiesce & failure-resume unit tests |
| RF-208 | Support `local` and pure-Go AWS SigV4 `s3` backup storage adapters with admin configuration, connectivity test, redacted secrets (`has_secret_key`), and per-backup `storage_backend` tracking. | Implemented (v3 Fase 2) | Go `httptest` S3 SigV4 adapter & settings handler tests; Vitest Settings UI tests |
| RF-209 | Dispatch async HMAC-SHA256 (`X-NaviServer-Signature-256`) and Discord Embed webhooks with up to 3 bounded retries, delivery logs, test triggers, and RBAC (`admin` global, `settings.edit` server-scoped). | Implemented (v3 Fase 2) | Go webhook signing/retry/RBAC tests; Vitest `WebhooksPanel` tests |

---

## Fase 4 — User SSH keys, embedded SFTP server, and pluggable tunnel providers

> [!NOTE]
> **Fase 3 (Container Execution — Podman/Docker)** is **deferred / on hold** by project decision. Fase 4 was implemented directly on top of Fase 1 and Fase 2.

### 1. User SSH Keys (`UserSSHKey`)

- Authenticated users can register and manage their own OpenSSH public keys (e.g., `ssh-ed25519`, `ssh-rsa`) for passwordless SFTP authentication via the **Security** page or `/auth/ssh-keys`:
  - `GET /auth/ssh-keys` — lists the current user's keys (`id`, `user_id`, `name`, `public_key`, `fingerprint`, `last_used_at`, `created_at`).
  - `POST /auth/ssh-keys` `{ name, public_key }` — parses and validates the key via `ssh.ParseAuthorizedKey`, computes its SHA-256 `fingerprint`, rejects invalid (`400`) or duplicate (`409`) keys, and returns `201`.
  - `DELETE /auth/ssh-keys/{id}` — deletes a key owned by the authenticated user (ownership isolation prevents deleting another user's key).
- Key creation and deletion are recorded in `ActivityLog` (`ssh_key.create`, `ssh_key.delete`).

### 2. Embedded SFTP Server

- NaviServer embeds a pure-Go SSH/SFTP-only server (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`, disabled by default) persisted with an auto-generated Ed25519 host key at `<configDir>/.naviserver_sftp_host_key` (`0600` permissions).
- **Connection & authentication**:
  - Clients connect using username `<username>.<serverId>` on the configured SFTP port (default `2022`) and authenticate with either their NaviServer account password (bcrypt) or a registered `UserSSHKey` (which updates `last_used_at`).
  - **SFTP-only subsystem**: Interactive shell, `exec`, and TCP port-forwarding (`tcpip-forward`) channels are explicitly rejected.
- **RBAC & strict chroot**:
  - Connecting requires `admin` or `files.read` on `<serverId>`.
  - Write operations (upload/edit, `mkdir`, `rename`, `remove`, `setstat`) require `admin` or `files.write` on `<serverId>`; read-only users receive permission denied.
  - Virtual `/` maps strictly to the server's directory; `filepath.Clean` + `filepath.EvalSymlinks` blocks both `..` path traversal and symlinks pointing outside the server root.
- **Configuration & client info**:
  - Administrators configure SFTP live via `GET /settings/sftp` and `PUT /settings/sftp` (`enabled`, `bind_address`, `port`, live `running` state, and `host_fingerprint`), with optional environment overrides (`NAVISERVER_SFTP_ENABLED`, `NAVISERVER_SFTP_PORT`, `NAVISERVER_SFTP_BIND_ADDRESS`).
  - Authorized operators (`admin` or `files.read`) retrieve ready-to-copy connection details (host, port, `<username>.<serverId>`, `can_write`, `host_fingerprint`) via `GET /servers/{id}/sftp-info` and the File Explorer **SFTP Connection** panel.
- **Audit trail**: SFTP logins, failed logins, file writes/deletes/renames, and SFTP settings updates emit `ActivityLog` entries (`sftp.login`, `sftp.login_failed`, `sftp.file_write`, `sftp.file_delete`, `sftp.file_rename`).

### 3. Pluggable Tunnel Providers (`cloudflared`, `playit`, `frp`)

- Administrators can configure and supervise external tunnel processes through a pluggable `Provider` manager (`internal/tunnel/`) supporting **`cloudflared`** (Cloudflare Tunnel), **`playit`** (Playit.gg), and **`frp`** (`frpc`) without hard-coding a single third-party SaaS.
- **Panel & server tunnels**: A `Tunnel` may target either the NaviServer HTTP panel (`server_id` empty) or a specific game server (`server_id` set), specifying `local_port`, optional `binary_path`, `hostname`, extra `args`, `enabled`, `auto_start`, and write-only `secret`.
- **Supervision, logs & public links**:
  - Managed via `/tunnels*` (`admin` only: CRUD, `/start`, `/stop`, `/logs` returning the bounded 200-line ring buffer) and `GET /servers/{id}/tunnels` (`admin` or `console.read` / `settings.edit`).
  - Parses live `public_address` from provider output (e.g., `https://*.trycloudflare.com`, configured hostname, or Playit.gg address). When a server has a running tunnel with a `public_address`, `GET /public-links/{token}` includes it as optional `tunnel_address`.
  - **Secret handling**: `GET` responses expose `has_secret: bool` and **never** return the raw `secret`; omitting or leaving `secret` empty on `PUT` preserves the stored secret.
  - All tunnel CRUD and start/stop actions are recorded in `ActivityLog`, and running tunnels are stopped cleanly on daemon shutdown.

### Fase 4 functional requirements

| ID | Requirement | Status | Verification |
|---|---|---|---|
| RF-210 | Support per-user OpenSSH public key registration (`GET/POST /auth/ssh-keys`, `DELETE /auth/ssh-keys/{id}`) with `ssh.ParseAuthorizedKey` validation, SHA-256 fingerprint, ownership isolation, `last_used_at` tracking, and audit logging. | Implemented (v3 Fase 4) | Go SSH key CRUD/ownership tests; Vitest `Security.test.tsx` SSH keys tests |
| RF-211 | Provide an embedded SFTP-only server (`<username>.<serverId>`, password & SSH key auth, persisted Ed25519 host key, live `/settings/sftp` & `/servers/{id}/sftp-info`) enforcing `files.read`/`files.write` RBAC, rejecting shell/exec/port-forwarding, and blocking `..` and symlink escapes outside the server directory. | Implemented (v3 Fase 4) | Real loopback Go SSH+SFTP security/RBAC/chroot/symlink tests; Vitest SFTP settings & FileExplorer info tests |
| RF-212 | Supervise pluggable tunnel providers (`cloudflared`, `playit`, `frp`) via `/tunnels*` and `/servers/{id}/tunnels` with bounded 200-line logs, live `public_address` parsing, optional `tunnel_address` on public links, `auto_start`, and write-only secret redaction (`has_secret`). | Implemented (v3 Fase 4) | Go tunnel provider/manager/handler/redaction tests; Vitest `TunnelsPanel.test.tsx` & `PublicServer` tests |

---

## Fase 5 — OpenAPI 3.1, metrics history, Egg-to-recipe converter, CLI/SDK parity, i18n, and themes

### 1. OpenAPI 3.1 Specification & Interactive Reference

- NaviServer embeds a machine-readable **OpenAPI 3.1.0** specification (`api/openapi.yaml`) covering all v3 HTTP modules (Health, Auth/2FA/Sessions/API Keys/SSH Keys, Users/RBAC, Servers & Power/Stats/Stats History, Files & Uploads, Backups & S3 Storage, Addons, Schedules, Webhooks, SFTP, Tunnels, Public Links, Audit Logs, Plugins, Recipes & Egg Importer).
- Exposed directly by the daemon at:
  - `GET /api/openapi.yaml` (`200`, `Content-Type: application/yaml; charset=utf-8`)
  - `GET /api/docs` (`200`, `Content-Type: text/html; charset=utf-8`, self-contained HTML OpenAPI reference page loading `/api/openapi.yaml`)
- Linked from the Web UI (**Settings** / navigation) for administrators and developers.

### 2. Server Metrics History Ring-Buffer

- `Supervisor` maintains a thread-safe in-memory ring-buffer (capacity **120 samples** per server) recording `ServerStatsSample` snapshots (`timestamp`, `cpu_percent`, `memory_bytes`, `disk_bytes`, `players_online`, `players_max`) as stats are collected, and prunes the buffer cleanly when a server is deleted.
- Exposed via `GET /servers/{id}/stats/history` (authenticated user with `admin`, `console.read`, or `power.control`) returning `{ "samples": ServerStatsSample[] }`.
- The Web UI (`useServerStats.ts`) preloads recent history on mount so resource/player charts render immediate context instead of starting empty.

### 3. Assisted Pelican/Pterodactyl Egg-to-Game-Recipe v2 Converter

- Supports converting **Pterodactyl (`PTDL_v1` / `PTDL_v2`) JSON** and **Pelican (`PLCN_v3`) JSON & YAML** Eggs into valid **Game Recipe v2** drafts (`internal/recipes/egg_converter.go`).
- Maps name, author, description, variables (to bounded JSON Schema properties + defaults), startup commands, stop/readiness configuration, and default port.
- **Data-only security boundary**: NaviServer **never** executes or embeds Egg `script_install` shell scripts. Whenever `script_install` or `docker_images` are present in an Egg, they are omitted from execution and surfaced as explicit, actionable entries in `warnings: string[]`.
- Available through:
  - **Admin HTTP API**: `POST /recipes/import-egg` (`admin` only) accepting `{ "content": string, "format"?: "json" | "yaml" }` and returning `{ "recipe": GameRecipe, "warnings": string[], "converted_fields": string[] }`.
  - **Web UI**: Import Pelican/Pterodactyl Egg modal/drawer for admins to paste or upload an Egg file, review converted fields and warnings, and copy/download the Game Recipe v2 JSON draft.
  - **Offline CLI**: `naviserver-cli recipe import-egg <file.json|yaml> [--out <recipe.json>]` and `naviserver-cli recipe validate <file.json>`.

### 4. Go SDK & `naviserver-cli` Parity

- `pkg/sdk` and `naviserver-cli` expose parity commands for v3 modules:
  - `audit list [--server <id>] [--action <action>] [--limit <n>]`
  - `schedule list <server-id>`, `schedule run <server-id> <schedule-id>`, `schedule delete <server-id> <schedule-id>`
  - `webhook list [--server <id>]`, `webhook test <webhook-id>`, `webhook delete <webhook-id>`
  - `tunnel list`, `tunnel start <tunnel-id>`, `tunnel stop <tunnel-id>`
  - `recipe validate <file.json>` and `recipe import-egg <file.json|yaml> [--out <recipe.json>]`

### 5. Web UI Internationalization (`en`/`es`) & Theme Switcher (`dark`/`light`/`system`)

- **i18n (`en` / `es`)**: Strongly-typed `I18nProvider` and `useTranslation()` hook (`web/src/i18n/`) supporting English (`en`) and Spanish (`es`), persisting selection in `localStorage` (`naviserver_locale`), auto-detecting `es*` browser locales, and defaulting cleanly to `en`. Switchable in both the sidebar and **Settings -> Appearance & Preferences**.
- **Theme Switcher (`dark` / `light` / `system`)**: `ThemeProvider` and `useTheme()` (`web/src/context/ThemeContext.tsx`) persisting preference in `naviserver_theme`, applying resolved `data-theme="dark" | "light"` to `document.documentElement`, reacting to `prefers-color-scheme` in `system` mode, and propagating active theme changes into sandboxed plugin iframes (`pluginScreenTheme.ts`).

### Fase 5 functional requirements

| ID | Requirement | Status | Verification |
|---|---|---|---|
| RF-213 | Embed and serve a valid OpenAPI 3.1.0 specification at `GET /api/openapi.yaml` and a self-contained HTML reference at `GET /api/docs`. | Implemented (v3 Fase 5) | Go `openapi_test.go` YAML/3.1.0/path coverage & HTTP endpoint tests |
| RF-214 | Maintain a thread-safe 120-sample metrics history ring-buffer per server exposed at `GET /servers/{id}/stats/history` (`admin`, `console.read`, or `power.control`) and preloaded in the Web UI. | Implemented (v3 Fase 5) | Go ring-buffer & RBAC handler tests; Vitest `useServerStats` preload tests |
| RF-215 | Convert Pelican (`PLCN_v3` JSON/YAML) and Pterodactyl (`PTDL_v1`/`v2` JSON) Eggs into Game Recipe v2 drafts via `POST /recipes/import-egg` (`admin`) and `naviserver-cli recipe import-egg`, never executing `script_install` and always emitting warnings for `script_install`/`docker_images`. | Implemented (v3 Fase 5) | Go Egg converter & handler RBAC tests; Vitest Egg importer UI tests |
| RF-216 | Provide `pkg/sdk` and `naviserver-cli` parity for `audit`, `schedule`, `webhook`, `tunnel`, and offline `recipe validate`/`recipe import-egg` commands. | Implemented (v3 Fase 5) | Go SDK & CLI command tests |
| RF-217 | Provide `en`/`es` Web UI internationalization (`naviserver_locale`) and `dark`/`light`/`system` theme switching (`naviserver_theme`) synchronized to `data-theme` and sandboxed plugin iframes. | Implemented (v3 Fase 5) | Vitest `I18nProvider`, `ThemeContext`, and plugin iframe theme sync tests |

---

## Deferred & Future Backlog

| Phase | Focus | Status | Capabilities / Notes | Primary dependencies |
|---|---|---|---|---|
| **Fase 3** | Container Execution | **Deferred / On Hold** | Rootless Podman/Docker container executor completion and runtime certification (G-03 gate from [game platform](../02-architecture/game-platform.md)). Placed on hold by project decision; not implemented. | G-03 container gate |
| **Post-v3** | Scale & Storage Hardening | **Backlog (Not Implemented)** | S3 multipart uploads for multi-gigabyte archives, automated audit/delivery log retention pruning, remaining CLI CRUD subcommands (`auth api-key`, `auth sessions`, `auth ssh-key`, `settings backup-storage`, `settings sftp`), and envelope encryption / external secret-store integration for secrets at rest in `manager.db`. | Stable v3 HTTP contracts & persistence models |

## Related documentation

- [ADR-005 — Security, RBAC, and audit trail](../02-architecture/adr/005-security-rbac-and-audit.md)
- [ADR-006 — Scheduler, online/S3 backups, and webhooks](../02-architecture/adr/006-scheduler-webhooks-and-backup-adapters.md)
- [ADR-007 — Embedded SFTP server, user SSH keys, and pluggable tunnel providers](../02-architecture/adr/007-embedded-sftp-and-tunnel-providers.md)
- [Technical contracts — Auth, 2FA, Sessions, API Keys, SSH Keys, RBAC, Audit Logs, Schedules, Backups, Webhooks, SFTP, Tunnels](../02-architecture/contracts.md)
- [Plugin architecture — Online backup quiesce hooks](../02-architecture/plugins.md)
- [Functionality baseline](index.md)
- [Development and testing guide](../04-quality-operations/development.md)
- [Configuration guide](../../wiki/configuration.md)
- [CLI reference](../../wiki/cli.md)
