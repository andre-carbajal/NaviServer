# ADR-005 — Granular RBAC, TOTP 2FA, rate limiting, session/API-key auth and audit trail

- **Status:** Accepted for NaviServer v3 Fase 1 implementation.
- **Date:** 2026-12-23.
- **Related:** [security and automation functional spec](../../01-functional/security-and-automation.md), [technical contracts](../contracts.md), [architecture overview](../index.md).

## Context

The v2/early-v3 baseline enforced only two coarse per-server boolean flags (`CanViewConsole` and `CanControlPower`, where console implicitly enabled power, file edits, add-on management, and public links). Authentication relied on stateless 7-day JWT cookies without server-side revocation, a single shared admin-equivalent CLI token (`X-NaviServer-CLI-Token`), no multi-factor authentication, no request rate limiting on credential or public-link endpoints, and no persisted audit trail of operator actions.

As NaviServer v3 expands to support shared small-team administration, programmatic automation, and future Phases 2–5 (schedules, off-host backups, webhooks, SFTP, and remote tunnels), the security boundary needs least-privilege per-server permissions, strong account protection, revocable credentials, brute-force resistance, and accountability — without breaking existing SQLite databases, single-process deployment, or legacy clients.

## Decision drivers

- Preserve NaviServer's single-binary, zero-external-database deployment model (SQLite + local daemon memory).
- Maintain backward compatibility for existing SQLite databases and API consumers still reading `canViewConsole` / `canControlPower` (or snake_case equivalents).
- Avoid heavy third-party cryptographic or rate-limiting dependencies where Go's standard library suffices.
- Enforce every security control at the Go API/WebSocket boundary rather than relying on UI visibility.

## Considered options

1. **External IAM / Redis-backed auth layer (OIDC/Keycloak + Redis rate limiter):** strong enterprise capabilities, but violates the self-hosted single-process footprint and adds operational overhead unsuitable for personal/small-team deployments.
2. **Hard schema break replacing `Permission` booleans with a brand-new RBAC table:** cleaner schema on paper, but risks breaking existing installations, CLI callers, and UI components during upgrade.
3. **In-process SQLite-backed security controls with additive schema migration (selected):** keeps the single-daemon architecture, migrates legacy permissions idempotently, implements RFC 6238 TOTP in pure Go, tracks revocable JWT `jti` sessions and SHA-256 `nvs_` API keys in SQLite, applies in-memory rate limiting, and persists an `ActivityLog` audit trail.

## Decision

Adopt option 3 across five cohesive security pillars for Fase 1:

### 1. Granular server RBAC with backward-compatible SQLite migration

- Define 11 canonical per-server permission keys:
  - `console.read`, `console.write`
  - `power.control`
  - `files.read`, `files.write`
  - `backups.read`, `backups.manage`
  - `addons.manage`
  - `settings.edit`
  - `schedules.manage`
  - `links.manage`
- Store granular permissions alongside legacy `CanViewConsole` and `CanControlPower` on `Permission` records in SQLite, exposing `permissions: string[]` in JSON APIs while keeping the legacy camelCase boolean flags (`canViewConsole` / `canControlPower`) synchronized on write for backward compatibility with `naviserver-cli`, `pkg/sdk`, and existing clients.
- Run an idempotent startup migration in [`internal/storage/gorm.go`](../../../internal/storage/gorm.go) for existing rows that lack populated granular permissions:
  - `CanViewConsole = true` migrates to `["console.read", "console.write", "files.read", "files.write", "addons.manage", "links.manage"]`.
  - `CanControlPower = true` migrates to `["power.control", "backups.read", "backups.manage"]`.
- Enforce granular permission checks directly in HTTP and WebSocket handlers (`server.go`, `files.go`, `backup.go`, `addons.go`, `ws.go`, `links.go`). Administrators (`role == "admin"`) bypass per-server checks.

### 2. Pure-Go TOTP (RFC 6238) and hashed recovery codes

- Implement RFC 6238 TOTP (HMAC-SHA1, 6 digits, 30-second step, ±1 time-step skew tolerance) using Go standard library packages (`crypto/hmac`, `crypto/sha1`, `encoding/base32`) without external TOTP dependencies.
- Persist each user's TOTP secret and 10 one-time recovery codes stored strictly as cryptographic hashes (never plaintext after initial generation). Consuming a recovery code removes/invalidates it atomically so it cannot be replayed.
- When 2FA is enabled on an account, `POST /auth/login` either validates an inline `totp_code`/`recovery_code` or returns HTTP `200` with `{ "requires_2fa": true, "challenge_token": "..." }`, requiring completion via `POST /auth/2fa/verify` before issuing a session JWT. Disabling 2FA requires both the account password and a valid TOTP/recovery code.

### 3. In-memory rate limiting (`429` + `Retry-After`)

- Protect credential and public-token entry points — `POST /auth/login`, `POST /auth/setup`, `POST /auth/2fa/verify`, `GET /public-links/{token}`, and `POST /public-links/{token}/access` (the backend API routes backing `/public/:token`) — with an in-memory per-client token-bucket / sliding-window rate limiter middleware.
- On limit exceeded, respond with HTTP `429 Too Many Requests` and a standard `Retry-After` header (in seconds).
- Keep defaults sensible for interactive LAN/VPN use while exposing configuration/test overrides so automated tests can exercise throttling deterministically without waiting on wall-clock minutes.

### 4. JWT `jti` session revocation and SHA-256 `nvs_` personal API keys

- **Active sessions (`UserSession`):** Every issued login JWT carries a unique `jti` claim persisted in SQLite with `user_agent`, `ip_address`, `created_at`, `last_used_at`, and `revoked_at`. Auth middleware validates the JWT signature and checks that `jti` is not revoked; calling `DELETE /auth/sessions/{id}` revokes the session immediately.
- **Personal API keys (`UserAPIKey`):** Users can create scoped personal API keys prefixed with `nvs_` via `POST /auth/api-keys`. Only the `prefix` and SHA-256 `key_hash` are stored in SQLite; the plaintext `key` is returned once at creation and never retrievable again.
- Auth middleware accepts `Authorization: Bearer nvs_...`, hashes the presented token with SHA-256, verifies existence and optional `expires_at`, updates `last_used_at`, and enforces the key's declared `scopes` on top of the owning user's role and server permissions.
- The local daemon CLI token (`X-NaviServer-CLI-Token`) remains supported for local administrative automation, distinct from user-scoped `nvs_` personal API keys.

### 5. SQLite-backed `ActivityLog` audit trail

- Introduce `internal/audit/` and persist an append-oriented `ActivityLog` model in SQLite (`id`, `timestamp`, `actor_user_id`, `actor_username`, `actor_ip`, `action`, `resource_type`, `resource_id`, `server_id`, `metadata`).
- Record security- and state-mutating operations: authentication (`login`, `login_failed`), 2FA lifecycle (`enable`, `disable`), session and API key creation/revocation, user and permission changes, server lifecycle (`create`, `start`, `stop`, `restart`, `kill`, `delete`), file mutations (`write`, `delete`), backup operations (`create`, `restore`, `delete`), and plugin install/uninstall.
- Expose filterable read endpoints: `GET /audit-logs` (admin only; supports `limit`, `offset`, `action`, `actor`, `server_id`) and `GET /servers/{id}/audit-logs` (admin or user with `console.read` or `settings.edit` on that server).

## Consequences

- **Benefits:** Least-privilege delegation per server, immediate session revocation, safe programmatic access with revocable scoped keys, phishing/brute-force hardening, and an inspectable audit history — all within the existing single-binary SQLite architecture.
- **Costs:** Every authenticated HTTP request performs a lightweight SQLite lookup (or cached check) for `jti` revocation or API key hash verification; in-memory rate-limit counters reset on daemon restart and are not shared across multiple daemon instances; `ActivityLog` rows grow over time and will benefit from retention/pruning policies in future phases.
- **Security boundary note:** Stored TOTP secrets remain local to `manager.db`; protect the app data directory and database backups with filesystem permissions (`0600`/`0700`). Rate limiting by client IP behind a reverse proxy requires careful proxy header handling (`NAVISERVER_TRUST_PROXY`).

## Revisit when

- NaviServer adopts multi-node or distributed daemon deployments requiring shared rate-limit state or external identity federation (OIDC/LDAP).
- Audit log volume requires automated retention pruning, archival export, or SIEM/webhook streaming (planned for Fase 3).
- Secret-at-rest encryption (vault/KMS) is introduced for TOTP secrets, S3 credentials, and recipe/plugin secrets.
