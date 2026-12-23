Binary:

- `naviserver-cli`

Global flag:

- `--url` (default: `http://localhost:<configured_port>`)

If you run `naviserver-cli` without subcommands, it shows CLI help.

# Authentication: CLI token vs Personal API keys (`nvs_`)

NaviServer supports two distinct non-browser credential types:

- **Local CLI token (`X-NaviServer-CLI-Token`)**: Auto-generated in `.naviserver_cli_token` (or overridden via `NAVISERVER_CLI_TOKEN`). Used by `naviserver-cli` together with `X-NaviServer-Client: CLI`. It always authenticates as an **administrator** identity and is intended for trusted local host or single-admin scripting.
- **Personal API keys (`nvs_...`)**: Created per user in the Security UI or via `POST /auth/api-keys` and sent as `Authorization: Bearer nvs_<secret>`. Personal API keys are bound to a specific user's granular RBAC permissions, constrained by explicit `scopes`, optionally time-limited (`expires_in_days`), and individually revocable (`DELETE /auth/api-keys/{id}`). Prefer personal API keys for CI/CD, bots, or shared-team automation where least privilege and audit attribution matter.

For direct HTTP automation with a personal API key:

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

## Upcoming CLI commands (planned)

The following CLI subcommands are planned for future v3 releases (Fase 2–5) to achieve full parity with the v3 HTTP API:

- `naviserver-cli auth api-key list|create|revoke` — manage `nvs_` personal API keys and authenticate `naviserver-cli` with `--api-key` / `NAVISERVER_API_KEY`.
- `naviserver-cli auth sessions list|revoke` — inspect and revoke active `jti` sessions.
- `naviserver-cli user permissions set --permissions <comma-separated-keys>` — assign granular RBAC keys directly from the CLI.
- `naviserver-cli audit list [--server <id>] [--action <action>] [--actor <user>]` — query `ActivityLog` entries from the terminal.
- `naviserver-cli schedule ...` — manage Fase 2 cron schedules.
