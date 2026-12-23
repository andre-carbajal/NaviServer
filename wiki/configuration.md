NaviServer stores configuration in the user config directory under:

- `naviserver` (normal mode)
- `naviserver-dev` (when `NAVISERVER_DEV=true` or `1`)

Key files:

- `config.json`
- `.naviserver_secret` (auto-generated unless overridden via environment variable)
- `.naviserver_cli_token` (auto-generated local CLI authentication token unless overridden via environment variable)
- `.naviserver_sftp_host_key` (auto-generated Ed25519 SSH host key with `0600` permissions used by the embedded SFTP server)

# `config.json` defaults

```json
{
  "servers_path": "<configDir>/servers",
  "backups_path": "<configDir>/backups",
  "runtimes_path": "<configDir>/runtimes",
  "database_path": "<configDir>/manager.db",
  "api": {
    "host": "0.0.0.0",
    "port": 23008,
    "allowed_origins": [],
    "trust_proxy": false
  }
}
```

If `NAVISERVER_DEV=true` or `1`, default API port becomes `23009`.

# Environment variables

- `NAVISERVER_DEV`: enables dev mode (`true`/`1`).
- `NAVISERVER_SECRET_KEY`: overrides generated JWT secret.
- `NAVISERVER_CLI_TOKEN`: overrides generated CLI authentication token. Remote CLI clients must set this when they
  cannot read the local `.naviserver_cli_token` file.
- `NAVISERVER_HOST`: overrides `api.host`.
- `NAVISERVER_PORT`: overrides `api.port`.
- `NAVISERVER_ALLOWED_ORIGINS`: comma-separated CORS origins.
- `NAVISERVER_CORS_ALLOWED_ORIGINS`: fallback CORS origins variable.
- `NAVISERVER_TRUST_PROXY`: when `true`, trusts `X-Forwarded-Proto` from a reverse proxy when deciding whether auth cookies require `Secure`.
- `NAVISERVER_SFTP_ENABLED`: overrides persisted `sftp_enabled` setting (`true`/`false`; default `false`).
- `NAVISERVER_SFTP_PORT`: overrides persisted `sftp_port` setting (default `2022`).
- `NAVISERVER_SFTP_BIND_ADDRESS`: overrides persisted `sftp_bind_address` setting (default `0.0.0.0`).

`NAVISERVER_TRUST_PROXY` defaults to `false`. Enable it only when NaviServer is behind a reverse proxy that overwrites or removes client-supplied `X-Forwarded-Proto` headers:

```dotenv
NAVISERVER_TRUST_PROXY=true
```

With the setting enabled, an `X-Forwarded-Proto: https` request causes authentication cookies to receive the `Secure` attribute. Direct HTTPS requests receive `Secure` cookies automatically. Direct HTTP remains supported for local deployments; do not enable proxy trust on a server that is reachable directly from untrusted clients.

# CORS origins

NaviServer only allows browser credentials from origins that match one of these rules:

- exact loopback hostnames: `localhost`, `127.0.0.1`, or `::1`;
- exact strings listed in `api.allowed_origins`;
- exact same hostname as the incoming request host.

Lookalike hostnames such as `localhost.example.com` or `127.0.0.1.example.com` are rejected.

# CLI authentication

CLI requests send `X-NaviServer-Client: CLI` and must also include `X-NaviServer-CLI-Token`. The token is generated with
the local configuration in `.naviserver_cli_token` using file mode `0600`. Set `NAVISERVER_CLI_TOKEN` on both the server
and CLI when using the CLI from a separate machine or account that cannot read the generated local token file.

# Security, sessions, API keys, and rate limiting

- **Session tracking (`jti`)**: Each browser login issues an HttpOnly JWT cookie with a 7-day expiry and a unique `jti` stored in SQLite (`UserSession`). Sessions can be inspected (`GET /auth/sessions`) and revoked immediately (`DELETE /auth/sessions/{id}`) without rotating `NAVISERVER_SECRET_KEY`. Rotating `NAVISERVER_SECRET_KEY` invalidates all active browser JWT sessions at once.
- **Personal API keys (`nvs_`)**: User-scoped programmatic credentials are created through the Security UI or `POST /auth/api-keys` and sent via `Authorization: Bearer nvs_...`. Only the SHA-256 hash and key prefix are stored in SQLite; plaintext keys are never persisted on disk or in `config.json`.
- **Two-Factor Authentication (2FA)**: TOTP secrets and hashed recovery codes are stored in `manager.db`. Protect the configuration directory and database backups with restrictive filesystem permissions (`0600`/`0700`).
- **Rate limiting**: Authentication (`POST /auth/login`, `POST /auth/setup`, `POST /auth/2fa/verify`) and public-link API endpoints (`GET /public-links/{token}`, `POST /public-links/{token}/access`) are protected by an in-memory per-client rate limiter that responds with HTTP `429 Too Many Requests` and a `Retry-After` header. Counters live in daemon memory and reset when the daemon restarts. When running behind a reverse proxy, ensure the proxy forwards the real client IP cleanly and only enable `NAVISERVER_TRUST_PROXY=true` on trusted proxies.
- **Audit logs**: Security and mutating actions are persisted in the `ActivityLog` table inside `manager.db` and can be reviewed via the Audit Logs UI or `GET /audit-logs` (admin) / `GET /servers/{id}/audit-logs`.

# Backup storage (Local vs S3-compatible) and online backups

By default, NaviServer stores backup archives on local disk under `backups_path` (`provider: "local"`). Administrators can switch backup storage to any S3-compatible object store (AWS S3, Cloudflare R2, MinIO, Backblaze B2) in **Settings -> Backup Storage** or via `PUT /settings/backup-storage`.

| Field | Description | Example |
|---|---|---|
| `provider` | Storage backend (`local` or `s3`). | `"s3"` |
| `endpoint` | S3-compatible endpoint URL (leave empty or use AWS regional endpoint for AWS S3). | `"https://<accountid>.r2.cloudflarestorage.com"` or `"http://127.0.0.1:9000"` |
| `region` | AWS region or `"auto"` for Cloudflare R2. | `"us-east-1"` / `"auto"` |
| `bucket` | Target bucket name. | `"naviserver-backups"` |
| `prefix` | Optional key prefix inside the bucket. | `"prod/"` |
| `access_key_id` | S3 access key ID. | `"AKIA..."` |
| `secret_access_key` | S3 secret access key (write-only; `GET` returns `has_secret_key: true` and omitting it on `PUT` preserves the stored key). | `"..."` |
| `use_path_style` | Enable path-style URLs (`endpoint/bucket/key`) required by MinIO and some self-hosted S3 gateways. | `true` (MinIO) / `false` (AWS S3) |

- Use **Test Connection** (`POST /settings/backup-storage/test`) after saving to verify SigV4 credentials and bucket access.
- Existing local backups retain `storage_backend: "local"` in SQLite and remain downloadable/restorable alongside new `"s3"` backups.
- **Online backups**: Running servers can be backed up without stopping first. NaviServer coordinates world quiescing via plugin hooks (`PrepareOnlineBackup` / `FinalizeOnlineBackup`) or Minecraft Java console commands (`save-off` + `save-all flush` -> guaranteed `defer` `save-on`).

# Cron schedules and webhooks

- **Schedules**: Per-server schedules are stored in SQLite (`Schedule`, `ScheduleTask`, `ScheduleRun`) and managed via the server **Schedules** tab or `/servers/{id}/schedules*` (requires `schedules.manage` or `admin`). Supported 5-field cron syntax includes `*`, `*/n`, `a-b`, `a,b`, `a-b/n`, and presets `@hourly`, `@daily`, `@weekly`. Schedules execute in-process while the daemon is running; missed runs during daemon downtime are not replayed retroactively.
- **Webhooks**: Global webhooks (`admin` only, `/webhooks*`) and server-scoped webhooks (`settings.edit` or `admin`, `/servers/{id}/webhooks*`) are stored in SQLite (`Webhook`, `WebhookDelivery`).
  - Supported events: `server.started`, `server.stopped`, `server.crashed`, `backup.completed`, `backup.failed`, `schedule.completed`, `schedule.failed`, `plugin.updated`, `auth.login_failed`.
  - `json` webhooks send `X-NaviServer-Event: <event>` and, when a secret is configured, `X-NaviServer-Signature-256: sha256=<hex>` (HMAC-SHA256 over the raw request body). `GET` responses return `has_secret: bool` and never expose the raw secret.
  - `discord` webhooks format events as Discord Embed payloads.
  - Failed deliveries (network errors or `5xx`) are retried asynchronously up to 3 attempts with backoff; inspect delivery logs via `/deliveries` or send a test event via `POST .../test`.

# Embedded SFTP Server and User SSH Keys

NaviServer includes an embedded Go SFTP-only server (disabled by default) so operators can upload modpacks, worlds, and configuration files using standard SFTP clients (OpenSSH `sftp`, FileZilla, WinSCP, Cyberduck) without creating host OS accounts or exposing an interactive SSH shell.

- **Configuration**: Enable and configure `bind_address` (default `0.0.0.0`) and `port` (default `2022`) in **Settings -> Embedded SFTP Server** (`GET/PUT /settings/sftp`) or override at startup using `NAVISERVER_SFTP_ENABLED`, `NAVISERVER_SFTP_BIND_ADDRESS`, and `NAVISERVER_SFTP_PORT`. Updating settings in the UI starts, restarts, or stops the listener cleanly without restarting NaviServer.
- **Host identity**: On first start, NaviServer generates and persists an Ed25519 host key at `<configDir>/.naviserver_sftp_host_key` (`0600`). Compare the SHA-256 `host_fingerprint` shown in Settings or the server's **File Explorer -> SFTP Connection** panel when your SFTP client prompts on first connect.
- **Username & authentication**:
  - Connect using username `<username>.<serverId>` (for example, `admin.srv_12345`) on port `2022`.
  - Authenticate with either your NaviServer account password or a personal OpenSSH public key registered in **Security -> SSH Keys (for SFTP)** (`GET/POST /auth/ssh-keys`, `DELETE /auth/ssh-keys/{id}`).
- **Security & RBAC**:
  - Only the `sftp` subsystem is allowed; interactive shells, `exec`, and port forwarding (`tcpip-forward`) are rejected.
  - Access requires `admin` or `files.read` on the target server; write/upload/mkdir/rename/delete operations require `admin` or `files.write`.
  - Sessions are strictly chrooted to the target server directory (`/` maps to the server root), blocking `..` traversal and symlinks pointing outside the server directory.
  - Logins, failed logins, writes, renames, and deletes are recorded in `ActivityLog`.

# Pluggable Tunnel Providers (`cloudflared`, `playit`, `frp`)

Administrators can configure and supervise outbound tunnels in the **Tunnels** admin page (`/tunnels`, API `/tunnels*`) to expose either the NaviServer web panel (`server_id` empty) or individual game servers (`server_id` set) without opening router ports.

| Provider | Typical use case | Binary expected | Notes |
|---|---|---|---|
| `cloudflared` | HTTPS access to the NaviServer web panel (quick `trycloudflare.com` tunnel or named Cloudflare Tunnel). | `cloudflared` | Supply a Cloudflare Tunnel token in `secret` for named tunnels, or omit for quick tunnels. |
| `playit` | TCP/UDP game server access (Minecraft Java/Bedrock) behind CGNAT. | `playit` | Parses live Playit.gg public address from agent output when available. |
| `frp` | Self-hosted reverse proxy to your own VPS (`frps`). | `frpc` | Configure `local_port`, optional `hostname`, extra `args`, and auth token in `secret`. |

- **Binary resolution**: By default NaviServer looks up the provider binary on `PATH`; set `binary_path` to point to a custom installation path.
- **Supervision & auto-start**: Enable `auto_start` to launch the tunnel automatically when the NaviServer daemon boots. All running tunnels stop cleanly on daemon shutdown. Live stdout/stderr (last 200 lines) is inspectable in the UI or via `GET /tunnels/{id}/logs`.
- **Public links integration**: When a game server has a running tunnel with a detected `public_address`, `GET /public-links/{token}` automatically surfaces it as `tunnel_address` on the public server page.
- **Secret handling**: Tunnel `secret` values are write-only — `GET /tunnels` returns `has_secret: true` and never echoes the raw secret; leaving `secret` blank on `PUT /tunnels/{id}` preserves the existing secret. When tunneling the web panel publicly, enable 2FA on all accounts and set `NAVISERVER_TRUST_PROXY=true` only behind trusted HTTPS termination.

# Web UI Language (i18n) and Theme Settings

Both language and color theme preferences are stored per browser in `localStorage` and can be toggled at any time from the sidebar or **Settings -> Appearance & Preferences**:

- **Language (`EN` / `ES`)**:
  - Supported locales: English (`en`) and Spanish (`es`).
  - Persisted in `localStorage` under `naviserver_locale`. On first visit, NaviServer checks `navigator.language` (selecting `es` when the browser starts with `es`, otherwise defaulting to `en`).
- **Theme (`Dark` / `Light` / `System`)**:
  - Supported modes: `dark` (default), `light`, and `system` (tracks the OS `prefers-color-scheme` media query live).
  - Persisted in `localStorage` under `naviserver_theme`.
  - Applies the resolved `data-theme="dark"` or `data-theme="light"` attribute on `document.documentElement` and automatically synchronizes the active palette into sandboxed plugin screen iframes.

# OpenAPI 3.1 API Reference (`/api/docs`)

NaviServer embeds a machine-readable **OpenAPI 3.1.0** specification covering all v3 HTTP routes:

- **Interactive reference**: `GET /api/docs` (for example, `http://localhost:23008/api/docs`; also linked from **Settings** in the Web UI).
- **Raw YAML specification**: `GET /api/openapi.yaml` (`Content-Type: application/yaml; charset=utf-8`), suitable for Postman, Insomnia, Bruno, or OpenAPI client code generators.
