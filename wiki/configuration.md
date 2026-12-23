NaviServer stores configuration in the user config directory under:

- `naviserver` (normal mode)
- `naviserver-dev` (when `NAVISERVER_DEV=true` or `1`)

Key files:

- `config.json`
- `.naviserver_secret` (auto-generated unless overridden via environment variable)
- `.naviserver_cli_token` (auto-generated local CLI authentication token unless overridden via environment variable)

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
