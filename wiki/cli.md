Binary:

- `naviserver-cli`

Global flag:

- `--url` (default: `http://localhost:<configured_port>`)

If you run `naviserver-cli` without subcommands, it shows CLI help.

# Authentication: CLI token vs Personal API keys (`nvs_`)

NaviServer supports two distinct non-browser credential types:

- **Local CLI token (`X-NaviServer-CLI-Token`)**: Auto-generated in `.naviserver_cli_token` (or overridden via `NAVISERVER_CLI_TOKEN`). Used by `naviserver-cli` together with `X-NaviServer-Client: CLI`. It always authenticates as an **administrator** identity and is intended for trusted local host or single-admin scripting.
- **Personal API keys (`nvs_...`)**: Created per user in the Security UI or via `POST /auth/api-keys` and sent as `Authorization: Bearer nvs_<secret>`. Personal API keys are bound to a specific user's granular RBAC permissions, constrained by explicit `scopes`, optionally time-limited (`expires_in_days`), and individually revocable (`DELETE /auth/api-keys/{id}`). Prefer personal API keys for CI/CD, bots, or shared-team automation where least privilege and audit attribution matter.

For direct HTTP automation with a personal API key, you can inspect all available routes and schemas in the embedded OpenAPI 3.1 reference at `http://localhost:23008/api/docs` (or download the raw YAML from `http://localhost:23008/api/openapi.yaml`):

```bash
curl -H "Authorization: Bearer nvs_<your-key>" http://localhost:23008/servers
```

# Server commands

```bash
naviserver-cli server
naviserver-cli server list
naviserver-cli server create --name <name> [--loader <loader>] [--version <version>] [--ram <mb>]
naviserver-cli server create --name <name> --async
naviserver-cli server start <id>
naviserver-cli server stop <id>
naviserver-cli server delete <id>
```

`server create` runs in synchronous mode by default: it waits for completion using the progress WebSocket.
Use `--async` to return immediately after the create request is accepted.

# Backup commands

```bash
naviserver-cli backup
naviserver-cli backup create <serverId> [name]
naviserver-cli backup list [serverId]
naviserver-cli backup delete <name>
```

`naviserver-cli backup create` works for both stopped and running servers (online backups automatically quiesce world saves and resume via `defer`). Backups are written to the active storage backend (`local` or `s3`) configured in Settings.

Restore backup to an existing server:

```bash
naviserver-cli backup restore <name> --target <serverId>
```

Restore backup to a new server:

```bash
naviserver-cli backup restore <name> --new --name <newName> --loader <loader> --version <version> --ram <mb>
```

Restore defaults:

- `--version 1.20.1`
- `--loader vanilla`
- `--ram 2048`

## Misc commands

```bash
naviserver-cli loaders
naviserver-cli update
naviserver-cli restart
```

## Settings commands

```bash
naviserver-cli settings
naviserver-cli settings port-range get
naviserver-cli settings port-range set --start <port> --end <port>
naviserver-cli settings public-ip get
naviserver-cli settings public-ip set --value <ip-or-host>
naviserver-cli settings interfaces list
naviserver-cli settings log-buffer get
naviserver-cli settings log-buffer set --lines <n>
```

## User commands

```bash
naviserver-cli user
naviserver-cli user list
naviserver-cli user create --username <name> --password <pass>
naviserver-cli user delete <user-id>
naviserver-cli user password set <user-id> --password <pass>
naviserver-cli user permissions get <user-id>
naviserver-cli user permissions set <user-id> --server <server-id> --power <true|false> --console <true|false>
```

> Note: Legacy `--power` / `--console` flags remain supported for backward compatibility and sync with granular RBAC permissions on the server.

## Audit log commands

```bash
naviserver-cli audit list [--server <id>] [--action <action>] [--limit <n>]
```

Lists global `ActivityLog` entries (or filters by `--server <id>` for server-scoped audit logs, `--action`, and `--limit`).

## Schedule commands

```bash
naviserver-cli schedule list <server-id>
naviserver-cli schedule run <server-id> <schedule-id>
naviserver-cli schedule delete <server-id> <schedule-id>
```

Lists cron schedules for a server, triggers an immediate manual run (`202 Accepted`), or deletes a schedule.

## Webhook commands

```bash
naviserver-cli webhook list [--server <id>]
naviserver-cli webhook test <webhook-id>
naviserver-cli webhook delete <webhook-id>
```

Lists global webhooks (or server-scoped webhooks with `--server <id>`), dispatches a test delivery, or deletes a webhook.

## Tunnel commands

```bash
naviserver-cli tunnel list
naviserver-cli tunnel start <tunnel-id>
naviserver-cli tunnel stop <tunnel-id>
```

Lists configured pluggable tunnels (`cloudflared`, `playit`, `frp`) with runtime status and `public_address`, or starts/stops a tunnel subprocess.

## Recipe & Egg converter commands (offline)

```bash
naviserver-cli recipe validate <file.json>
naviserver-cli recipe import-egg <file.json|yaml> [--out <recipe.json>]
```

- `recipe validate <file.json>` validates a Game Recipe v1/v2 JSON file locally against NaviServer's strict schema rules without needing a running daemon.
- `recipe import-egg <file.json|yaml> [--out <recipe.json>]` converts a **Pelican (`PLCN_v3` JSON/YAML)** or **Pterodactyl (`PTDL_v1`/`PTDL_v2` JSON)** Egg into a Game Recipe v2 draft offline, printing converted fields, warnings, and the generated JSON (or writing it to `--out`).
- **Security note**: `recipe import-egg` is strictly data-only — Egg `script_install` shell scripts are **never** executed or embedded, and any `script_install` or `docker_images` fields are reported as explicit warnings for manual review before importing via `POST /recipes`.

## Connecting with OpenSSH `sftp` (Embedded SFTP Server)

When the embedded SFTP server is enabled (default port `2022`), connect to a specific server using `<username>.<serverId>` as the SFTP username:

```bash
# Password authentication (or default ~/.ssh/id_ed25519 key if registered in Security -> SSH Keys)
sftp -P 2022 <username>.<serverId>@<host>

# Explicit SSH private key
sftp -P 2022 -i ~/.ssh/id_ed25519 <username>.<serverId>@<host>
```

- Only the `sftp` subsystem is permitted (`ssh <username>.<serverId>@<host>` interactive shells and `-L`/`-R` port forwarding are rejected).
- Access is chrooted to the target server directory and governed by your `files.read` (read-only) and `files.write` (read/write) permissions.
- Verify the host key fingerprint against the SHA-256 `host_fingerprint` shown in **File Explorer -> SFTP Connection** or returned by `GET /servers/{id}/sftp-info`.

## Automating Additional v3 Endpoints via API

For operations not yet exposed as dedicated `naviserver-cli` flags (such as creating schedules/webhooks/tunnels, managing SSH keys, or updating S3/SFTP settings), all v3 endpoints are documented at `GET /api/docs` (`/api/openapi.yaml`) and are directly scriptable with `curl` using either a scoped personal API key (`Authorization: Bearer nvs_...`) or the admin CLI token (`X-NaviServer-Client: CLI` + `X-NaviServer-CLI-Token`).

### Schedules (`schedules.manage` or `admin`)

```bash
# List schedules for a server
curl -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/schedules

# Trigger a schedule manually (returns 202 Accepted)
curl -X POST -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/schedules/<scheduleId>/run

# Inspect recent runs
curl -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/schedules/<scheduleId>/runs
```

### Backup storage (`admin` only)

```bash
# Inspect current backup storage settings (secret_access_key is never returned; only has_secret_key)
curl -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/settings/backup-storage

# Test configured S3/local storage connectivity
curl -X POST -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/settings/backup-storage/test
```

### Webhooks (`admin` for `/webhooks*`; `settings.edit` or `admin` for `/servers/{id}/webhooks*`)

```bash
# List global webhooks
curl -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/webhooks

# Send a test delivery to a server webhook
curl -X POST -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/webhooks/<webhookId>/test

# Inspect delivery history
curl -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/webhooks/<webhookId>/deliveries
```

### User SSH Keys & SFTP (`GET/POST /auth/ssh-keys`, `/settings/sftp`, `/servers/{id}/sftp-info`)

```bash
# Register your local Ed25519 public key for SFTP
curl -X POST -H "Authorization: Bearer nvs_<your-key>" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"laptop\",\"public_key\":\"$(cat ~/.ssh/id_ed25519.pub)\"}" \
  http://localhost:23008/auth/ssh-keys

# List your registered SSH keys
curl -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/auth/ssh-keys

# Fetch SFTP connection details for a server (requires files.read or admin)
curl -H "Authorization: Bearer nvs_<your-key>" \
  http://localhost:23008/servers/<serverId>/sftp-info

# Enable embedded SFTP on port 2022 (admin only)
curl -X PUT -H "Authorization: Bearer nvs_<admin-key>" \
  -H "Content-Type: application/json" \
  -d '{"enabled":true,"bind_address":"0.0.0.0","port":2022}' \
  http://localhost:23008/settings/sftp
```

### Pluggable Tunnels (`admin` for `/tunnels*`; `console.read` / `settings.edit` or `admin` for `/servers/{id}/tunnels`)

```bash
# List all configured tunnels and live runtime status
curl -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/tunnels

# Start or stop a tunnel
curl -X POST -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/tunnels/<tunnelId>/start

curl -X POST -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/tunnels/<tunnelId>/stop

# Inspect last 200 log lines of a tunnel
curl -H "Authorization: Bearer nvs_<admin-key>" \
  http://localhost:23008/tunnels/<tunnelId>/logs
```

## Upcoming CLI commands (planned)

The following additional CLI subcommands are planned for future releases:

- `naviserver-cli auth api-key list|create|revoke` — manage `nvs_` personal API keys and authenticate `naviserver-cli` with `--api-key` / `NAVISERVER_API_KEY`.
- `naviserver-cli auth sessions list|revoke` — inspect and revoke active `jti` sessions.
- `naviserver-cli auth ssh-key list|add|delete` — manage personal OpenSSH public keys for SFTP.
- `naviserver-cli user permissions set --permissions <comma-separated-keys>` — assign granular RBAC keys directly from the CLI.
- `naviserver-cli schedule create|runs` — create cron schedules and inspect run history from the CLI.
- `naviserver-cli settings backup-storage get|set|test` — configure and test S3/local backup storage from the CLI.
- `naviserver-cli settings sftp get|set` — configure and toggle the embedded SFTP server from the CLI.
- `naviserver-cli webhook create|deliveries` — create webhooks and inspect delivery logs from the CLI.
- `naviserver-cli tunnel create|logs|delete` — create/delete tunnels and stream recent tunnel logs from the CLI.
