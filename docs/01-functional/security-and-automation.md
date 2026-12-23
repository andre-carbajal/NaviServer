# Security, RBAC, audit logs, and phased roadmap (v3)

## Status and scope

This document specifies **NaviServer v3 Fase 1 (Security, Granular RBAC, 2FA/TOTP, Rate Limiting, Personal API Keys, Session Revocation, and Audit Logs)** — implemented in the v3 security milestone — and outlines the **planned Fase 2–5 roadmap** for automation, off-host backups, execution/access expansion, and ecosystem polish.

- **Fase 1** items below describe implemented v3 capabilities backed by [ADR-005](../02-architecture/adr/005-security-rbac-and-audit.md) and [technical contracts](../02-architecture/contracts.md).
- **Fase 2–5** items describe planned architectural direction and are **not yet implemented**; they do not imply runtime availability or delivery dates.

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
| `settings.edit` | Settings | View/update server settings, version updates, auto-backup configuration, and server audit logs. |
| `schedules.manage` | Automation | Manage scheduled tasks for the server (reserved for Fase 2; persisted in Fase 1). |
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

## Planned Roadmap — Fases 2 to 5 (PROPOSED)

The following phases build on the Fase 1 security, RBAC, and audit foundation. None of Fases 2–5 are implemented in Fase 1.

| Phase | Focus | Planned capabilities | Primary dependencies |
|---|---|---|---|
| **Fase 2** | Automation & Schedules | Cron-based per-server schedules (`schedules.manage`), chained tasks (e.g., announce -> stop -> backup -> start), manual trigger, run history, and failure logging into `ActivityLog`. | Fase 1 RBAC (`schedules.manage`), `ActivityLog` |
| **Fase 3** | Online & S3 Backups + Webhooks | Off-host S3-compatible backup storage (S3/R2/MinIO) with retention sync, online/hot backup strategies (world save-off/flush coordination where supported), and outbound webhooks (Discord, generic HTTP) triggered by server/audit/backup events. | Fase 1 `ActivityLog`, encrypted credential storage |
| **Fase 4** | Execution & Access Expansion | Rootless Podman container executor completion and runtime certification (G-03 gate from [game platform](../02-architecture/game-platform.md)), embedded SFTP server bound to `files.read`/`files.write` RBAC and personal credentials, and optional managed tunnels for NAT/remote access without exposing raw LAN ports. | Fase 1 RBAC & API keys, G-03 container gate |
| **Fase 5** | Ecosystem & Polish | Machine-readable OpenAPI 3.x specification generated/verified against `contracts.md`, full UI internationalization (`i18n`), and `naviserver-cli` parity for API keys, sessions, 2FA, audit logs, and schedules. | Stable v3 HTTP contracts |

## Related documentation

- [ADR-005 — Security, RBAC, and audit trail](../02-architecture/adr/005-security-rbac-and-audit.md)
- [Technical contracts — Auth, 2FA, Sessions, API Keys, RBAC, Audit Logs](../02-architecture/contracts.md)
- [Functionality baseline](index.md)
- [Development and security testing guide](../04-quality-operations/development.md)
- [Configuration guide](../../wiki/configuration.md)
- [CLI reference](../../wiki/cli.md)
