# Security, RBAC, audit logs, and phased roadmap (v3)

## Status and scope

This document specifies **NaviServer v3 Fase 1 (Security, Granular RBAC, 2FA/TOTP, Rate Limiting, Personal API Keys, Session Revocation, and Audit Logs)** and **NaviServer v3 Fase 2 (Cron/Schedules Engine, Online Backups + S3-Compatible Storage Adapter, and Webhooks Dispatcher)** — both implemented in v3 — and outlines the **planned Fase 3–5 roadmap** for execution/access expansion and ecosystem polish.

- **Fase 1** items below describe implemented v3 security capabilities backed by [ADR-005](../02-architecture/adr/005-security-rbac-and-audit.md) and [technical contracts](../02-architecture/contracts.md).
- **Fase 2** items below describe implemented v3 automation, off-host backup, and webhook capabilities backed by [ADR-006](../02-architecture/adr/006-scheduler-webhooks-and-backup-adapters.md), [plugin architecture](../02-architecture/plugins.md), and [technical contracts](../02-architecture/contracts.md).
- **Fase 3–5** items describe planned architectural direction and are **not yet implemented**; they do not imply runtime availability or delivery dates.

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

## Planned Roadmap — Fases 3 to 5 (PROPOSED)

The following phases build on the Fase 1 (security/RBAC/audit) and Fase 2 (schedules/online+S3 backups/webhooks) foundations. None of Fases 3–5 are implemented yet.

| Phase | Focus | Planned capabilities | Primary dependencies |
|---|---|---|---|
| **Fase 3** | Execution & Access Expansion | Rootless Podman container executor completion and runtime certification (G-03 gate from [game platform](../02-architecture/game-platform.md)), embedded SFTP server bound to `files.read`/`files.write` RBAC and personal credentials, and optional managed tunnels for NAT/remote access without exposing raw LAN ports. | Fase 1 RBAC & API keys, G-03 container gate |
| **Fase 4** | Ecosystem & Polish | Machine-readable OpenAPI 3.x specification generated/verified against `contracts.md`, full UI internationalization (`i18n`), and `naviserver-cli` parity for API keys, sessions, 2FA, audit logs, schedules, and webhooks. | Stable v3 HTTP contracts |
| **Fase 5** | Scale & Hardening | Optional S3 multipart uploads for multi-gigabyte archives, audit/delivery log retention pruning policies, and envelope encryption / external secret-store integration for secrets at rest in `manager.db`. | Fase 1 & Fase 2 persistence models |

## Related documentation

- [ADR-005 — Security, RBAC, and audit trail](../02-architecture/adr/005-security-rbac-and-audit.md)
- [ADR-006 — Scheduler, online/S3 backups, and webhooks](../02-architecture/adr/006-scheduler-webhooks-and-backup-adapters.md)
- [Technical contracts — Auth, 2FA, Sessions, API Keys, RBAC, Audit Logs, Schedules, Backups, Webhooks](../02-architecture/contracts.md)
- [Plugin architecture — Online backup quiesce hooks](../02-architecture/plugins.md)
- [Functionality baseline](index.md)
- [Development and testing guide](../04-quality-operations/development.md)
- [Configuration guide](../../wiki/configuration.md)
- [CLI reference](../../wiki/cli.md)
