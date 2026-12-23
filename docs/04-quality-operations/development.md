# Development guide

## Scope and prerequisites

Source-derived instructions for the current checkout; Linux/Bash commands below. See [verification evidence](index.md#documentation-pass-checks) for what was actually exercised. This guide does not claim a clean-machine install or a live browser smoke test.

- Go **1.26.10**, declared in [`go.mod`](../../go.mod) and the release workflow.
- Node.js **24** matches the release workflow; npm and the checked-in `web/package-lock.json` provide frontend dependencies. The locally inspected runtime is Node 26.10.0, not a test of Node 24 compatibility.
- Native compiler and platform GUI libraries for the server's systray dependency. Linux CI installs `gcc`, `libgtk-3-dev`, and `libayatana-appindicator3-dev` on Ubuntu. These are CI package names, not Fedora/macOS instructions. `--headless` skips the GUI at runtime but does not remove the compiled systray dependency.
- Internet access for initial dependency retrieval and provider-backed creation/downloads. Java is managed through `internal/jvm`; do not assume one system Java version fits every Minecraft version.

## Run backend and frontend separately

Run from the repository root, using two terminals. Set `NAVISERVER_DEV=true` for **both** processes as the owner-requested development convention.

```bash
# Terminal 1: backend
NAVISERVER_DEV=true NAVISERVER_HOST=127.0.0.1 go run ./cmd/server --headless

# Terminal 2: frontend
cd web
npm ci --ignore-scripts
NAVISERVER_DEV=true npm run dev
```

Open the frontend URL printed by Vite (configured port `5173`; use its actual printed URL). Check the backend independently:

```bash
curl --fail http://127.0.0.1:23009/health
# Expected: {"status":"ok"}
```

Use `localhost` consistently for frontend/backend browser access rather than switching between `localhost` and `127.0.0.1` during login. Initialize the first admin through the web setup screen. Development data is separate from production by default: on Linux, `$XDG_CONFIG_HOME/naviserver-dev` or `~/.config/naviserver-dev`. Config/database/server/backup/runtime files and generated secrets are created there. Never point development config paths at production data.

### What the environment variable actually does

Backend [`config.IsDev`](../../internal/config/config.go) accepts `true` or `1`, selects the `naviserver-dev` config directory and default API port **23009**, rather than production **23008**. A previously saved API port or `NAVISERVER_PORT` override takes precedence over the default; inspect the startup address if the browser cannot connect.

Frontend code does **not** read `NAVISERVER_DEV`. [`apiUrls.ts`](../../web/src/utils/apiUrls.ts) uses Vite's `import.meta.env.DEV` to choose port 23009. Passing the variable to both processes is the project convention, not evidence of a frontend feature flag. Vite only exposes `VITE_`-prefixed custom variables by default; see [Vite environment documentation](https://vite.dev/guide/env-and-mode).

API resolution order: nonblank `VITE_API_BASE_URL`, then `VITE_API_PORT` with the browser protocol/hostname, then dev port 23009, otherwise the page origin. WebSocket base uses `VITE_WS_BASE_URL` if supplied; otherwise it converts HTTP/HTTPS to WS/WSS. No Vite API proxy is configured. If overriding ports/hosts, configure matching frontend values:

```bash
# Example frontend override; use only when backend really listens there
NAVISERVER_DEV=true VITE_API_BASE_URL=http://localhost:24000 npm run dev
```

`VITE_*` values are public client configuration: never put secret keys, CLI tokens or provider credentials there. Restart Vite after changing its environment. Backend CORS allows localhost origins and configured origins; CORS is not authentication or a network firewall.

## Tests, builds and debugging

```bash
# Root
NAVISERVER_DEV=true go test -count=1 ./...
go vet ./...
go build -o /tmp/naviserver-cli ./cmd/cli

# web/
NAVISERVER_DEV=true npm run test
npm run lint
npm run check-format
npm run build
```

Tests still create/use their own fixtures as implemented; `NAVISERVER_DEV` is not a universal test sandbox. Use isolated configuration for manual tests. The Go daemon logs startup, background operations and process errors to its terminal; inspect browser Console/Network for HTTP status, cookies and WebSocket failures. The frontend reports an ongoing backend network outage after an 8-second grace period; its ordinary HTTP timeout is 5 seconds, with larger operation-specific timeouts in [`api.ts`](../../web/src/services/api.ts).

### Security test expectations (Fase 1)

When modifying authentication, authorization, sessions, API keys, rate limiting, or audit logging, verify all of the following test suites pass before committing:

- **Granular RBAC & legacy migration (`internal/storage`, `internal/api`)**: confirm all 11 permission keys (`console.read`, `console.write`, `power.control`, `files.read`, `files.write`, `backups.read`, `backups.manage`, `addons.manage`, `settings.edit`, `schedules.manage`, `links.manage`) are enforced (`403 Forbidden` when missing), legacy `canViewConsole` / `canControlPower` flags remain synchronized, and idempotent SQLite migration preserves existing permissions (`CanViewConsole` -> console/files/addons/links; `CanControlPower` -> power/backups) without data loss.
- **2FA / TOTP (`internal/api/handlers`, `web/src`)**: verify RFC 6238 TOTP generation/verification, challenge login (`requires_2fa` + `challenge_token` -> `/auth/2fa/verify`), inline `totp_code`/`recovery_code` login, hashed one-time recovery code consumption (no replay), and password + code validation on disable.
- **Rate limiting (`internal/api`)**: confirm `POST /auth/login`, `POST /auth/setup`, `POST /auth/2fa/verify`, `GET /public-links/{token}`, and `POST /public-links/{token}/access` return `429 Too Many Requests` with a `Retry-After` header once the bucket/window is exhausted, using deterministic test overrides rather than real-time sleeps.
- **Session revocation (`jti`) & Personal API keys (`nvs_`)**: confirm `DELETE /auth/sessions/{id}` immediately causes subsequent requests with that JWT `jti` to fail with `401 Unauthorized`; confirm `nvs_` keys are stored only as SHA-256 hashes, respect `expires_at`, and enforce declared `scopes` on top of user RBAC.
- **Audit trail (`internal/audit`, `internal/api/handlers`)**: confirm mutating and security events persist `ActivityLog` rows with actor/resource metadata, `GET /audit-logs` rejects non-admins (`403`), and `GET /servers/{id}/audit-logs` requires admin or `console.read` / `settings.edit` on that server.
- **Frontend security flows (`web/`)**: run `cd web && npm test && npm run build` to verify Vitest coverage for the 2FA login challenge, Security settings (2FA/sessions/API keys), granular permissions matrix, and Audit Logs viewer.

### Automation, backups, and webhooks test expectations (Fase 2)

When modifying cron schedules, online/S3 backups, plugin backup hooks, or webhooks, verify all of the following test suites pass (`go test -count=1 -race ./internal/scheduler/... ./internal/backup/... ./internal/webhooks/... ./internal/api/... ./internal/storage/... ./internal/domain/... ./plugin-sdk/... ./cmd/plugins/minecraft-java/...`):

- **Cron parser & task chains (`internal/scheduler`, `internal/api/handlers`)**: verify 5-field parsing (`*`, `*/n`, `a-b`, `a,b`, `a-b/n`, `@hourly`, `@daily`, `@weekly`), ordered task chain execution (`send_command`, `power_action`, `create_backup`, `delay`), `continue_on_failure` halt-vs-continue semantics, `only_when_online` skip recording (`status: "skipped"`), manual trigger (`202` + `trigger: "manual"`), RBAC (`schedules.manage` / `admin`), and `ActivityLog` persistence.
- **Online backups & guaranteed `defer` resume (`internal/backup`, `plugin-sdk`, `cmd/plugins/minecraft-java`)**: verify running servers invoke `PrepareOnlineBackup` (or Java fallback `save-off` + `save-all flush`) before archiving and **always** execute `FinalizeOnlineBackup` (or `save-on`) via `defer` even when archiving fails or is cancelled.
- **S3 SigV4 storage adapter (`internal/backup/storage`, `internal/api/handlers`)**: verify upload, download, delete, connectivity test, retention pruning, and path-style vs virtual-hosted-style SigV4 signing against a local `httptest` mock S3 server; confirm `GET /settings/backup-storage` returns `has_secret_key` without leaking `secret_access_key` and `PUT` preserves the existing secret when omitted/empty.
- **Webhooks dispatcher (`internal/webhooks`, `internal/api/handlers`)**: verify HMAC-SHA256 `X-NaviServer-Signature-256` signing and `X-NaviServer-Event` headers on `json` payloads, Discord Embed formatting on `discord` payloads, bounded retries (max 3 attempts with backoff on network/`5xx`, no infinite retry loops), delivery history recording (`WebhookDelivery`), secret redaction/preservation (`has_secret`), and RBAC (`admin` for `/webhooks*`, `settings.edit` or `admin` for `/servers/{id}/webhooks*`).
- **Frontend Fase 2 flows (`web/`)**: run `cd web && npm test && npm run build && npm run lint` to verify Vitest coverage for `SchedulesPanel.tsx`, `WebhooksPanel.tsx`, and S3 Backup Storage settings in `Settings.tsx`.

### SFTP, SSH keys, and tunnel security test expectations (Fase 4)

When modifying user SSH keys, the embedded SFTP server, or pluggable tunnel providers, verify all of the following test suites pass (`go vet ./...` and `go test -count=1 -race ./internal/sftp/... ./internal/tunnel/... ./internal/api/... ./internal/storage/... ./internal/domain/...`):

- **User SSH keys (`internal/storage`, `internal/api/handlers`)**: verify `ssh.ParseAuthorizedKey` validation (rejecting malformed keys with `400` and duplicates with `409`), SHA-256 `fingerprint` computation, strict ownership isolation (a user cannot delete another user's SSH key), `last_used_at` updates on SFTP key login, and `ActivityLog` entries (`ssh_key.create`, `ssh_key.delete`).
- **Embedded SFTP chroot & symlink escape prevention (`internal/sftp`)**: run real loopback SSH+SFTP client tests (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`) confirming that lexical traversal (`../../etc/passwd`) **and** symlinks inside the server directory pointing outside `serverRoot` are blocked via `filepath.Clean` + `filepath.EvalSymlinks`.
- **SFTP RBAC & non-SFTP subsystem rejection (`internal/sftp`)**: confirm read-only users (`files.read` only) can list/read files but are denied on write, mkdir, rename, delete, and setstat; confirm read-write users (`files.write` or `admin`) succeed; confirm users without `files.read` are denied login; confirm interactive `shell`, `exec`, and `tcpip-forward` (port forwarding) requests are rejected while only the `sftp` subsystem is permitted; confirm audit logs (`sftp.login`, `sftp.login_failed`, `sftp.file_write`, `sftp.file_delete`, `sftp.file_rename`) are recorded.
- **Pluggable tunnels lifecycle & secret redaction (`internal/tunnel`, `internal/api/handlers`)**: verify provider command construction (`cloudflared`, `playit`, `frp`), live `public_address` parsing from stdout/stderr, bounded 200-line log ring buffer, start/stop/delete lifecycle with mock command runners, `tunnel_address` inclusion on `GET /public-links/{token}` when a server tunnel is running, RBAC (`admin` on `/tunnels*`, `admin` or `console.read`/`settings.edit` on `/servers/{id}/tunnels`), and secret redaction (`GET` returns `has_secret` only and never leaks raw `secret`; `PUT` preserves existing `secret` when omitted/empty).
- **Frontend Fase 4 flows (`web/`)**: run `cd web && npm test && npm run build && npm run lint` to verify Vitest coverage for SSH keys in `Security.test.tsx`, SFTP settings & File Explorer connection info, `TunnelsPanel.test.tsx`, and `tunnel_address` in `PublicServer.tsx`.

### OpenAPI, metrics history, Egg converter, CLI/SDK, i18n, and theme test expectations (Fase 5)

When modifying the OpenAPI 3.1 specification, metrics history ring-buffer, Egg-to-Recipe converter, Go SDK/CLI parity commands, i18n, or theme switching, verify all of the following test suites pass (`go vet ./...` and `go test -count=1 -race ./internal/recipes/... ./internal/runner/... ./internal/api/... ./pkg/sdk/... ./internal/cli/cmd/...`):

- **OpenAPI 3.1 contract (`internal/api/openapi_test.go`)**: verify `api/openapi.yaml` parses as valid YAML, declares `openapi: "3.1.0"`, covers key Fase 1–5 paths, and is served cleanly at `GET /api/openapi.yaml` (`application/yaml; charset=utf-8`) alongside the self-contained HTML page at `GET /api/docs` (`text/html; charset=utf-8`).
- **Metrics history ring-buffer (`internal/runner`, `internal/api/handlers`)**: verify thread-safe recording up to the 120-sample capacity per server (FIFO eviction), cleanup when a server is deleted, and RBAC enforcement (`admin`, `console.read`, or `power.control`) on `GET /servers/{id}/stats/history` returning `{ "samples": ServerStatsSample[] }`.
- **Egg-to-Recipe converter & data-only warnings (`internal/recipes`, `internal/api/handlers`)**: verify conversion of both Pterodactyl (`PTDL_v1`/`PTDL_v2` JSON) and Pelican (`PLCN_v3` JSON & YAML) Eggs into valid Game Recipe v2 drafts; confirm `script_install` is **never** executed or embedded and that both `script_install` and `docker_images` always produce explicit actionable entries in `warnings`; confirm `POST /recipes/import-egg` requires `admin` (`403` for non-admin, `400` on invalid input).
- **Go SDK & CLI parity (`pkg/sdk`, `internal/cli/cmd`)**: verify SDK methods and `naviserver-cli` subcommands for `audit list`, `schedule list|run|delete`, `webhook list|test|delete`, `tunnel list|start|stop`, and offline `recipe validate` / `recipe import-egg`.
- **Frontend Fase 5 flows (`web/`)**: run `cd web && npm test && npm run build && npm run lint` to verify Vitest coverage for `I18nProvider` (`en` <-> `es` switching, `naviserver_locale` persistence, English default), `ThemeContext` (`dark`/`light`/`system`, `naviserver_theme` persistence, `document.documentElement` `data-theme` updates, and plugin iframe theme sync via `pluginScreenTheme.ts`), `useServerStats` history preload, and the Egg importer UI.

For packaged local output, [`build.sh`](../../build.sh) builds web/server/CLI and places the frontend in `dist/web_dist`. **It deletes `dist` first** and may create native packages; do not use it to diagnose one frontend change. A standalone `npm run build` writes `web/dist`, whereas the daemon locates `web_dist` next to the executable, in macOS Resources, or relative to the working directory. `go run` does not automatically serve `web/dist`; use Vite during development.

## Where to change behavior

| Concern | Starting points | Verification boundary |
|---|---|---|
| Backend composition/config | `cmd/server/main.go`, `internal/config` | Config tests and isolated startup |
| HTTP/auth/permissions | `internal/api/router.go`, middleware, `internal/api/handlers` | Router/security/handler tests; check every caller |
| Server creation/settings | `internal/server`, `internal/loader`, `internal/jvm` | Manager/loader tests and provider smoke |
| Process lifecycle/console | `internal/runner`, `internal/ws` | Supervisor/shutdown tests and actual child process |
| Persistence | `internal/storage`, `internal/domain` | Schema compatibility and full-data restore |
| Backups/uploads/add-ons | `internal/backup` (`internal/backup/storage`), `internal/upload`, `internal/addons` | Unit tests (including online quiesce & S3 `httptest` mocks) plus actual archive/transfer/provider |
| Schedules & webhooks | `internal/scheduler`, `internal/webhooks`, `internal/api/handlers` | Cron/chain, HMAC/Discord, retry, and RBAC unit/handler tests |
| Embedded SFTP & SSH keys | `internal/sftp`, `internal/storage/ssh_keys.go`, `internal/api/handlers/ssh_keys.go` | Loopback SSH+SFTP chroot, symlink escape, RBAC, non-SFTP rejection, and key ownership tests |
| Pluggable tunnel providers | `internal/tunnel`, `internal/storage/tunnels.go`, `internal/api/handlers/tunnels.go` | Provider CLI args, URL parsing, secret redaction, lifecycle, and RBAC tests |
| OpenAPI 3.1 & recipes/Egg converter | `api/openapi.yaml`, `api/embed.go`, `internal/recipes/egg_converter.go`, `internal/api/handlers/recipes.go` | OpenAPI YAML/3.1.0 contract tests, Egg conversion & data-only warning tests, admin RBAC |
| Browser UI (i18n, themes, views) | `web/src/i18n`, `web/src/context/ThemeContext.tsx`, `web/src/theme.css`, `web/src/pages`, components, hooks, services | Component/context Vitest suites, theme iframe sync, build, lint, and browser flow |
| CLI | `cmd/cli`, `internal/cli/cmd`, `pkg/sdk` | Non-interactive SDK/API client and offline recipe validation/conversion tests |

To add a loader, implement [`ServerLoader`](../../internal/loader/contract.go), update the factories and available-loader list in [`factory.go`](../../internal/loader/factory.go), and review runner selection in [`strategy/factory.go`](../../internal/runner/strategy/factory.go), Java resolution and UI loader handling. Preserve metadata/progress contracts and test invalid/provider-failure paths. For a new add-on provider, inspect existing Modrinth/CurseForge adapters and the dispatch in `internal/addons`; update API/UI source choices and preview/install/dependency behavior together. Neither extension is a plugin deployment system.

## Troubleshooting checklist

- **Build fails before startup:** verify Go/Node versions, native compiler and systray libraries; a headless flag cannot solve missing compile-time libraries.
- **Backend unreachable:** read actual startup port, check saved development config and environment overrides, then `/health`; inspect frontend API base separately.
- **Login missing after success:** check hostname consistency, cookie transport, credentials and origin settings; never bypass auth to fix development wiring.
- **UI 404 from daemon:** confirm `web_dist` packaging; use the Vite URL for the two-terminal workflow.
- **Creation/download fails:** distinguish provider connectivity/credentials, managed Java, disk/path permissions and job progress errors.
- **Progress reconnect:** REST state is authoritative; WebSocket history is bounded in memory, not a durable job log.

## Maintenance convention

When changing API fields, roles, progress framing or schema, update [technical contracts](../02-architecture/contracts.md), impacted RF/RN/TC records, and relevant tests. Preserve current behavior versus accepted targets. The web UI and non-interactive CLI remain documented.
