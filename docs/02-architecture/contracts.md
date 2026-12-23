# Technical contracts — current implementation

Extracted from router, handlers, domain/storage models, client calls and WebSocket code; updated through v3 Fase 5. A machine-readable OpenAPI 3.1.0 specification is also embedded in the daemon at `GET /api/openapi.yaml` with an interactive reference page at `GET /api/docs`.

## Transport and authentication

- Routes have no `/api` prefix or version prefix. Default production HTTP port is 23008; development default is 23009. See the [development guide](../04-quality-operations/development.md).
- Browser authentication: cookie `token`, HttpOnly, SameSite=Lax, path `/`, with a 7-day login expiry and a unique `jti` claim persisted in SQLite (`UserSession`) for immediate session revocation. Secure follows TLS/trusted forwarded HTTPS; direct HTTP is supported for the intended trusted LAN/VPN scope. Login returns `{ "token": "", "user": ... }` when authentication completes, or `{ "requires_2fa": true, "challenge_token": "..." }` when 2FA verification is required.
- Middleware checks CLI headers first (`X-NaviServer-Client: CLI` plus `X-NaviServer-CLI-Token`), then cookie, `Authorization: Bearer ...` (both session JWTs and `nvs_` personal API keys), then query `token`. Valid CLI credentials map to admin. Personal API keys (`nvs_...`) are verified via SHA-256 hash lookup and enforce declared `scopes` on top of user RBAC. Revoked JWT `jti` sessions are rejected immediately with `401`. Never put bearer tokens in examples/logs or assume query credentials are safe from URL logging.
- In the route table, **Authenticated** means middleware protection, not guaranteed server-level authorization. Admin bypasses per-server permission checks; non-admin requires the relevant granular server permission key (`console.read`, `console.write`, `power.control`, `files.read`, `files.write`, `backups.read`, `backups.manage`, `addons.manage`, `settings.edit`, `schedules.manage`, `links.manage`), with legacy `canViewConsole` / `canControlPower` flags kept synchronized for backward compatibility.
- Rate limiting: `POST /auth/login`, `POST /auth/setup`, `POST /auth/2fa/verify`, `GET /public-links/{token}`, and `POST /public-links/{token}/access` are protected by an in-memory per-client rate limiter returning `429 Too Many Requests` with a `Retry-After` header.
- JSON is common, not universal: file bodies are plain text; downloads/icons are binary; old uploads are multipart and chunk uploads are raw bytes. Many failures use `http.Error` plain text. Some success handlers do not explicitly set JSON Content-Type. Do not assume a uniform envelope or always parse JSON.
- Common statuses: 400 malformed input, 401 invalid/missing/revoked auth, 403 insufficient permission/scope, 404 missing resource, 409 lifecycle/upload conflicts, 429 rate limit exceeded (`Retry-After`), 500 manager/provider/storage failures. These are not uniformly mapped; inspect the referenced handler for exact branches.

## Complete registered method/path inventory

Generated from [`router.go`](../../internal/api/router.go). SPA fallback `/` is not a JSON API. `GET /servers/{id}` serves the SPA for `Accept: text/html`; API clients should request JSON. `/health` only confirms the HTTP handler is responsive, not Minecraft/provider/recovery health.

| Method/path | Route authentication | Handler/source |
|---|---|---|
| `GET /health` | Public | Inline health response |
| `GET /api/openapi.yaml` | Public | Embedded OpenAPI 3.1.0 YAML specification (`api/openapi.yaml`, `application/yaml; charset=utf-8`) |
| `GET /api/docs` | Public | Self-contained HTML OpenAPI reference page loading `/api/openapi.yaml` (`text/html; charset=utf-8`) |
| `POST /auth/login` | Public (rate-limited) | [`HandleLogin`](../../internal/api/handlers/auth.go) |
| `POST /auth/logout` | Public | [`HandleLogout`](../../internal/api/handlers/auth.go) |
| `POST /auth/setup` | Public (rate-limited) | [`HandleSetup`](../../internal/api/handlers/auth.go) |
| `GET /auth/setup` | Public | [`HandleCheckSetup`](../../internal/api/handlers/auth.go) |
| `POST /auth/2fa/verify` | Public (rate-limited) | 2FA login challenge completion (`auth.go` / `totp.go`) |
| `GET /auth/2fa/status` | Authenticated | 2FA status and remaining recovery codes count |
| `POST /auth/2fa/setup` | Authenticated | Generate TOTP secret and `otpauth_url` |
| `POST /auth/2fa/enable` | Authenticated | Verify TOTP code, activate 2FA, return 10 one-time recovery codes |
| `POST /auth/2fa/disable` | Authenticated | Verify password + TOTP/recovery code and disable 2FA |
| `GET /auth/sessions` | Authenticated | List caller's active `UserSession` entries |
| `DELETE /auth/sessions/{id}` | Authenticated | Immediately revoke a `UserSession` (`jti`) |
| `GET /auth/api-keys` | Authenticated | List caller's personal API keys (metadata + prefix only) |
| `POST /auth/api-keys` | Authenticated | Create scoped `nvs_` personal API key (plaintext returned once) |
| `DELETE /auth/api-keys/{id}` | Authenticated | Revoke personal API key |
| `GET /auth/ssh-keys` | Authenticated | List caller's registered OpenSSH public keys (`{ "ssh_keys": UserSSHKey[] }`) |
| `POST /auth/ssh-keys` | Authenticated | Validate and register an OpenSSH public key (`201` `{ "ssh_key": UserSSHKey }`) |
| `DELETE /auth/ssh-keys/{id}` | Authenticated | Delete caller's OpenSSH public key (`{ "deleted": true }`) |
| `GET /audit-logs` | Admin | Query global `ActivityLog` entries (`limit`, `offset`, `action`, `actor`, `server_id`) |
| `GET /servers/{id}/audit-logs` | Authenticated (`console.read` or `settings.edit`, or Admin) | Query server-scoped `ActivityLog` entries (`limit`, `offset`, `action`) |
| `POST /public-links/{token}/access` | Public (rate-limited) | [`HandleAccessPublicLink`](../../internal/api/handlers/links.go) |
| `GET /public-links/{token}` | Public (rate-limited) | [`HandleGetPublicServerInfo`](../../internal/api/handlers/links.go) |
| `DELETE /public-links/{token}` | Authenticated | [`HandleDeletePublicLink`](../../internal/api/handlers/links.go) |
| `GET /auth/me` | Authenticated | [`HandleMe`](../../internal/api/handlers/auth.go) |
| `POST /uploads` | Authenticated | [`HandleCreate`](../../internal/api/handlers/uploads.go) |
| `GET /uploads/{id}` | Authenticated | [`HandleGet`](../../internal/api/handlers/uploads.go) |
| `PUT /uploads/{id}/chunk` | Authenticated | [`HandleChunk`](../../internal/api/handlers/uploads.go) |
| `POST /uploads/{id}/complete` | Authenticated | [`HandleComplete`](../../internal/api/handlers/uploads.go) |
| `DELETE /uploads/{id}` | Authenticated | [`HandleDelete`](../../internal/api/handlers/uploads.go) |
| `GET /loaders` | Authenticated | [`HandleGetLoaders`](../../internal/api/handlers/loaders.go) |
| `GET /loaders/{name}/versions` | Authenticated | [`HandleGetLoaderVersions`](../../internal/api/handlers/loaders.go) |
| `GET /loaders/{name}/metadata` | Authenticated | [`HandleGetLoaderMetadata`](../../internal/api/handlers/loaders.go) |
| `GET /servers` | Authenticated | [`HandleListServers`](../../internal/api/handlers/server.go) |
| `GET /servers-stats` | Authenticated | [`HandleGetAllServerStats`](../../internal/api/handlers/server.go) |
| `POST /servers` | Admin | [`HandleCreateServer`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}` | Authenticated for JSON; public SPA shell | Router wrapper → authenticated HandleGetServer for JSON |
| `GET /servers/{id}/stats` | Authenticated | [`HandleGetServerStats`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}/stats/history` | Authenticated (`console.read` or `power.control`, or Admin) | Recent server metrics ring-buffer (`{ "samples": ServerStatsSample[] }`) |
| `GET /servers/{id}/settings` | Admin | [`HandleGetServerSettings`](../../internal/api/handlers/server.go) |
| `PUT /servers/{id}/settings` | Admin | [`HandleUpdateServerSettings`](../../internal/api/handlers/server.go) |
| `PUT /servers/{id}/auto-backup` | Admin | [`HandleUpdateServerAutoBackup`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}/version-options` | Admin | [`HandleGetVersionOptions`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/version-update` | Admin | [`HandleUpdateServerVersion`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}/icon` | Public | [`HandleGetServerIcon`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/icon` | Admin | [`HandleUploadServerIcon`](../../internal/api/handlers/server.go) |
| `PUT /servers/{id}` | Admin | [`HandleUpdateServer`](../../internal/api/handlers/server.go) |
| `DELETE /servers/{id}` | Admin | [`HandleDeleteServer`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}/files` | Authenticated | [`HandleListFiles`](../../internal/api/handlers/files.go) |
| `GET /servers/{id}/files/content` | Authenticated | [`HandleGetFileContent`](../../internal/api/handlers/files.go) |
| `PUT /servers/{id}/files/content` | Authenticated | [`HandleSaveFileContent`](../../internal/api/handlers/files.go) |
| `POST /servers/{id}/files/directory` | Authenticated | [`HandleCreateDirectory`](../../internal/api/handlers/files.go) |
| `DELETE /servers/{id}/files` | Authenticated | [`HandleDeleteFile`](../../internal/api/handlers/files.go) |
| `GET /servers/{id}/files/download` | Authenticated | [`HandleDownloadFile`](../../internal/api/handlers/files.go) |
| `POST /servers/{id}/files/upload` | Authenticated | [`HandleUploadFile`](../../internal/api/handlers/files.go) |
| `GET /servers/{id}/addons` | Authenticated | [`HandleListAddons`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/sync` | Authenticated | [`HandleSyncAddons`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/search` | Authenticated | [`HandleSearchAddons`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/versions` | Authenticated | [`HandleAddonVersions`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/install-preview` | Authenticated | [`HandleInstallPreview`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/install` | Authenticated | [`HandleInstallAddon`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/update-all` | Authenticated | [`HandleUpdateAllAddons`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/{addonId}/update` | Authenticated | [`HandleUpdateAddon`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/addons/{addonId}/disabled` | Authenticated | [`HandleSetAddonDisabled`](../../internal/api/handlers/addons.go) |
| `DELETE /servers/{id}/addons/{addonId}` | Authenticated | [`HandleDeleteAddon`](../../internal/api/handlers/addons.go) |
| `POST /servers/{id}/start` | Authenticated | [`HandleStartServer`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/eula` | Authenticated; admin or server console permission | [`HandleAcceptJavaEULA`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/stop` | Authenticated | [`HandleStopServer`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/restart` | Authenticated | [`HandleRestartServer`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/kill` | Authenticated | [`HandleKillServer`](../../internal/api/handlers/server.go) |
| `POST /servers/{id}/backup` | Authenticated | [`HandleBackupServer`](../../internal/api/handlers/server.go) |
| `GET /servers/{id}/backups` | Authenticated | [`HandleListBackupsByServer`](../../internal/api/handlers/backup.go) |
| `GET /backups` | Authenticated | [`HandleListAllBackups`](../../internal/api/handlers/backup.go) |
| `POST /backups/upload` | Authenticated | [`HandleUploadBackup`](../../internal/api/handlers/backup.go) |
| `PUT /backups/{name}` | Admin | [`HandleUpdateBackup`](../../internal/api/handlers/backup.go) |
| `DELETE /backups/{name}` | Authenticated | [`HandleDeleteBackup`](../../internal/api/handlers/backup.go) |
| `GET /backups/{name}/download` | Authenticated | [`HandleDownloadBackup`](../../internal/api/handlers/backup.go) |
| `DELETE /backups/progress/{id}` | Authenticated | [`HandleCancelBackup`](../../internal/api/handlers/backup.go) |
| `POST /backups/{name}/restore` | Authenticated | [`HandleRestoreBackup`](../../internal/api/handlers/backup.go) |
| `GET /settings/port-range` | Admin | [`HandleGetPortRange`](../../internal/api/handlers/settings.go) |
| `PUT /settings/port-range` | Admin | [`HandleSetPortRange`](../../internal/api/handlers/settings.go) |
| `GET /settings/log-buffer-size` | Admin | [`HandleGetLogBufferSize`](../../internal/api/handlers/settings.go) |
| `PUT /settings/log-buffer-size` | Admin | [`HandleSetLogBufferSize`](../../internal/api/handlers/settings.go) |
| `GET /settings/public-ip` | Authenticated | [`HandleGetPublicIP`](../../internal/api/handlers/settings.go) |
| `PUT /settings/public-ip` | Admin | [`HandleSetPublicIP`](../../internal/api/handlers/settings.go) |
| `GET /settings/backup-storage` | Admin | Backup storage configuration (`provider`, S3 settings, `has_secret_key` only; never returns raw `secret_access_key`) |
| `PUT /settings/backup-storage` | Admin | Update backup storage configuration (preserves stored `secret_access_key` when omitted/empty) |
| `POST /settings/backup-storage/test` | Admin | Test configured backup storage adapter connectivity (`{ "ok", "message" }`) |
| `GET /settings/sftp` | Admin | Embedded SFTP server config & live status (`enabled`, `bind_address`, `port`, `running`, `host_fingerprint`) |
| `PUT /settings/sftp` | Admin | Update embedded SFTP config and start/restart/stop SFTP listener live |
| `GET /servers/{id}/sftp-info` | Authenticated (`files.read` or Admin) | Per-server SFTP connection info (`enabled`, `host`, `port`, `username`, `can_write`, `host_fingerprint`) |
| `GET /tunnels` | Admin | List all configured tunnels with runtime state (`{ "tunnels": TunnelView[] }`) |
| `POST /tunnels` | Admin | Create tunnel configuration (`201` `{ "tunnel": TunnelView }`) |
| `PUT /tunnels/{id}` | Admin | Update tunnel configuration (preserves stored `secret` when omitted/empty; `{ "tunnel": TunnelView }`) |
| `DELETE /tunnels/{id}` | Admin | Stop tunnel if running and delete configuration (`{ "deleted": true }`) |
| `POST /tunnels/{id}/start` | Admin | Start supervised tunnel subprocess (`{ "tunnel": TunnelView }`) |
| `POST /tunnels/{id}/stop` | Admin | Stop supervised tunnel subprocess (`{ "tunnel": TunnelView }`) |
| `GET /tunnels/{id}/logs` | Admin | Fetch bounded tunnel process log ring buffer (last 200 lines; `{ "logs": string[] }`) |
| `GET /servers/{id}/tunnels` | Authenticated (`console.read` or `settings.edit`, or Admin) | List tunnels associated with server `{id}` (`{ "tunnels": TunnelView[] }`) |
| `GET /servers/{id}/schedules` | Authenticated (`schedules.manage` or Admin) | List server schedules (`{ "schedules": Schedule[] }`) |
| `POST /servers/{id}/schedules` | Authenticated (`schedules.manage` or Admin) | Create server schedule (`201` `{ "schedule": Schedule }`) |
| `PUT /servers/{id}/schedules/{scheduleId}` | Authenticated (`schedules.manage` or Admin) | Update server schedule (`{ "schedule": Schedule }`) |
| `DELETE /servers/{id}/schedules/{scheduleId}` | Authenticated (`schedules.manage` or Admin) | Delete server schedule (`{ "deleted": true }`) |
| `POST /servers/{id}/schedules/{scheduleId}/run` | Authenticated (`schedules.manage` or Admin) | Trigger immediate manual schedule run (`202` `{ "run": ScheduleRun }`) |
| `GET /servers/{id}/schedules/{scheduleId}/runs` | Authenticated (`schedules.manage` or Admin) | List recent schedule execution runs (`{ "runs": ScheduleRun[] }`) |
| `GET /webhooks` | Admin | List global webhooks (`{ "webhooks": Webhook[] }`) |
| `POST /webhooks` | Admin | Create global webhook (`201` `{ "webhook": Webhook }`) |
| `PUT /webhooks/{id}` | Admin | Update global webhook (`{ "webhook": Webhook }`) |
| `DELETE /webhooks/{id}` | Admin | Delete global webhook (`{ "deleted": true }`) |
| `POST /webhooks/{id}/test` | Admin | Send test event to global webhook (`{ "delivery": WebhookDelivery }`) |
| `GET /webhooks/{id}/deliveries` | Admin | List recent delivery attempts for global webhook (`{ "deliveries": WebhookDelivery[] }`) |
| `GET /servers/{id}/webhooks` | Authenticated (`settings.edit` or Admin) | List server-scoped webhooks (`{ "webhooks": Webhook[] }`) |
| `POST /servers/{id}/webhooks` | Authenticated (`settings.edit` or Admin) | Create server-scoped webhook (`201` `{ "webhook": Webhook }`) |
| `PUT /servers/{id}/webhooks/{webhookId}` | Authenticated (`settings.edit` or Admin) | Update server-scoped webhook (`{ "webhook": Webhook }`) |
| `DELETE /servers/{id}/webhooks/{webhookId}` | Authenticated (`settings.edit` or Admin) | Delete server-scoped webhook (`{ "deleted": true }`) |
| `POST /servers/{id}/webhooks/{webhookId}/test` | Authenticated (`settings.edit` or Admin) | Send test event to server-scoped webhook (`{ "delivery": WebhookDelivery }`) |
| `GET /servers/{id}/webhooks/{webhookId}/deliveries` | Authenticated (`settings.edit` or Admin) | List recent delivery attempts for server-scoped webhook (`{ "deliveries": WebhookDelivery[] }`) |
| `GET /plugins/{id}/configuration` | Admin | Plugin-wide configuration declared by the manifest; secret values are redacted |
| `PUT /plugins/{id}/configuration` | Admin | Revision-checked plugin-wide configuration update; omitted/redacted secret values are preserved |
| `POST /recipes/import-egg` | Admin | Assisted Pelican (`PLCN_v3` JSON/YAML) & Pterodactyl (`PTDL_v1`/`v2` JSON) Egg -> Game Recipe v2 draft converter (`{ "recipe", "warnings", "converted_fields" }`) |
| `GET /system/interfaces` | Admin | [`HandleGetNetworkInterfaces`](../../internal/api/handlers/system.go) |
| `GET /system/resources` | Admin | [`HandleGetSystemResources`](../../internal/api/handlers/system.go) |
| `POST /system/restart` | Admin | [`HandleRestartDaemon`](../../internal/api/handlers/system.go) |
| `GET /updates` | Admin | [`HandleCheckUpdates`](../../internal/api/handlers/system.go) |
| `GET /version` | Authenticated | [`HandleGetVersion`](../../internal/api/handlers/system.go) |
| `GET /ws/servers/{id}/console` | Authenticated | [`HandleWebSocket`](../../internal/api/handlers/ws.go) |
| `GET /ws/progress/{id}` | Authenticated | [`HandleWebSocket`](../../internal/api/handlers/ws.go) |
| `GET /users` | Admin | [`HandleListUsers`](../../internal/api/handlers/users.go) |
| `POST /users` | Admin | [`HandleCreateUser`](../../internal/api/handlers/users.go) |
| `PUT /users/permissions` | Admin | [`HandleUpdatePermissions`](../../internal/api/handlers/users.go) |
| `PUT /users/{id}/permissions` | Admin | [`HandleUpdatePermissions`](../../internal/api/handlers/users.go) |
| `GET /users/{id}/permissions` | Admin | [`HandleGetPermissions`](../../internal/api/handlers/users.go) |
| `DELETE /users/{id}` | Admin | [`HandleDeleteUser`](../../internal/api/handlers/users.go) |
| `PUT /users/{id}/password` | Authenticated | [`HandleUpdatePassword`](../../internal/api/handlers/users.go) |
| `POST /public-links` | Authenticated | [`HandleCreatePublicLink`](../../internal/api/handlers/links.go) |
| `GET /servers/{id}/public-link` | Authenticated | [`HandleGetPublicLink`](../../internal/api/handlers/links.go) |

The route table covers 138 registered method/path pairs (86 baseline routes, 13 Fase 1 security/RBAC/audit routes, 21 Fase 2 schedule/backup-storage/webhook routes, 14 Fase 4 SSH-key/SFTP/tunnel routes, and 4 Fase 5 OpenAPI/metrics-history/Egg-importer routes). The SPA fallback is separate. CORS middleware responds to OPTIONS with 200, advertises GET/POST/PUT/OPTIONS/DELETE, credentials and Content-Type/Content-Range/Authorization/X-Requested-With headers; it does not itself grant authorization.

## Inputs declared by handlers

This extraction lists JSON-tagged request fields, query keys and multipart form keys. Go pointer fields distinguish omitted values where the handler uses them; plain fields do not imply validation/requiredness. Named domain/add-on/settings payloads and nested validation remain defined in linked source. No global pagination, idempotency key or error schema is asserted.

| Handler | Declared body/query/form input | Source |
|---|---|---|
| `AddonsHandler.HandleAddonVersions` | body: `addons.VersionsRequest` | [addons.go](../../internal/api/handlers/addons.go) |
| `AddonsHandler.HandleInstallAddon` | body: `addons.InstallRequest` | [addons.go](../../internal/api/handlers/addons.go) |
| `AddonsHandler.HandleInstallPreview` | body: `addons.InstallPreviewRequest` | [addons.go](../../internal/api/handlers/addons.go) |
| `AddonsHandler.HandleSearchAddons` | body: `addons.SearchRequest` | [addons.go](../../internal/api/handlers/addons.go) |
| `AuthHandler.HandleLogin` | body: `LoginRequest`; `username`: string; `password`: string; `totp_code` (optional): string; `recovery_code` (optional): string | [auth.go](../../internal/api/handlers/auth.go) |
| `AuthHandler.Handle2FAVerify` | body: `challenge_token`: string; `code`: string (6-digit TOTP or recovery code) | [auth.go](../../internal/api/handlers/auth.go) |
| `AuthHandler.Handle2FAEnable` | body: `code`: string | [auth.go](../../internal/api/handlers/auth.go) |
| `AuthHandler.Handle2FADisable` | body: `password`: string; `code`: string | [auth.go](../../internal/api/handlers/auth.go) |
| `AuthHandler.HandleCreateAPIKey` | body: `name`: string; `scopes`: `string[]`; `expires_in_days` (optional): int | [auth.go](../../internal/api/handlers/auth.go) |
| `AuditHandler.HandleListAuditLogs` | query `limit`, `offset`, `action`, `actor`, `server_id` | `internal/api/handlers/` |
| `AuditHandler.HandleListServerAuditLogs` | query `limit`, `offset`, `action` | `internal/api/handlers/` |
| `AuthHandler.HandleSetup` | body: `RegisterRequest`; `username`: string; `password`: string | [auth.go](../../internal/api/handlers/auth.go) |
| `BackupHandler.HandleRestoreBackup` | `targetServerId`: string; `newServerName`: string; `newServerRam`: int; `newServerLoader`: string; `newServerVersion`: string | [backup.go](../../internal/api/handlers/backup.go) |
| `BackupHandler.HandleUpdateBackup` | `serverId`: string | [backup.go](../../internal/api/handlers/backup.go) |
| `BackupHandler.HandleUploadBackup` | form `backup`; form `serverId` | [backup.go](../../internal/api/handlers/backup.go) |
| `FilesHandler.HandleCreateDirectory` | `path`: string | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleDeleteFile` | query `path` | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleDownloadFile` | query `path` | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleGetFileContent` | query `path` | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleListFiles` | query `path` | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleSaveFileContent` | query `path` | [files.go](../../internal/api/handlers/files.go) |
| `FilesHandler.HandleUploadFile` | query `path`; query `relative_path`; form `file` | [files.go](../../internal/api/handlers/files.go) |
| `LinksHandler.HandleAccessPublicLink` | `action`: string | [links.go](../../internal/api/handlers/links.go) |
| `LinksHandler.HandleCreatePublicLink` | `serverId`: string | [links.go](../../internal/api/handlers/links.go) |
| `LoadersHandler.HandleGetLoaderMetadata` | query `includeSnapshots`; query `includeUnstable`; query `mcVersion`; query `buildVersion`; query `loaderVersion`; query `installerVersion` | [loaders.go](../../internal/api/handlers/loaders.go) |
| `LoadersHandler.HandleGetLoaderVersions` | query `includeSnapshots`; query `includeUnstable`; query `mcVersion` | [loaders.go](../../internal/api/handlers/loaders.go) |
| `ServerHandler.HandleBackupServer` | `name` (omitempty): string; `requestId`: string | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleCreateServer` | `name`: string; `version`: string; `loader`: string; `loaderOptions`: loader.LoaderOptions; `ram`: int; `requestId`: string | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleAcceptJavaEULA` | `accepted`: bool (must be `true`) | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleUpdateServer` | `name`: *string; `ram`: *int; `customArgs`: *string | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleUpdateServerAutoBackup` | `enabled`: bool; `intervalValue`: int; `intervalUnit`: string; `maxBackups`: int | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleUpdateServerSettings` | body: `server.ServerSettings` | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleUpdateServerVersion` | `version`: string; `includeDependencies` (omitempty): *bool | [server.go](../../internal/api/handlers/server.go) |
| `ServerHandler.HandleUploadServerIcon` | form `icon` | [server.go](../../internal/api/handlers/server.go) |
| `SettingsHandler.HandleSetCurseForgeKey` | `apiKey`: string | [settings.go](../../internal/api/handlers/settings.go) |
| `SettingsHandler.HandleSetLogBufferSize` | `log_buffer_size`: int | [settings.go](../../internal/api/handlers/settings.go) |
| `SettingsHandler.HandleSetPortRange` | `start`: int; `end`: int | [settings.go](../../internal/api/handlers/settings.go) |
| `SettingsHandler.HandleSetPublicIP` | `public_ip`: string | [settings.go](../../internal/api/handlers/settings.go) |
| `SettingsHandler.HandleUpdateBackupStorage` | `provider`: string (`local`\|`s3`); `endpoint`: string; `region`: string; `bucket`: string; `prefix`: string; `access_key_id`: string; `secret_access_key` (optional): string; `use_path_style`: bool | `internal/api/handlers/` |
| `SSHKeysHandler.HandleCreateSSHKey` | `name`: string; `public_key`: string (OpenSSH authorized key format) | `internal/api/handlers/ssh_keys.go` |
| `SettingsHandler.HandleUpdateSFTP` | `enabled`: bool; `bind_address`: string; `port`: int | `internal/api/handlers/` |
| `TunnelsHandler.HandleCreateTunnel` / `HandleUpdateTunnel` | `name`: string; `provider`: string (`cloudflared`\|`playit`\|`frp`); `server_id` (optional): string; `binary_path` (optional): string; `local_port`: int; `hostname` (optional): string; `args` (optional): `string[]`; `enabled`: bool; `auto_start`: bool; `secret` (optional): string | `internal/api/handlers/tunnels.go` |
| `RecipesHandler.HandleImportEgg` | `content`: string; `format` (optional): string (`json`\|`yaml`) | `internal/api/handlers/recipes.go` |
| `SchedulesHandler.HandleCreateSchedule` / `HandleUpdateSchedule` | `name`: string; `cron_expression`: string; `enabled`: bool; `only_when_online`: bool; `tasks`: `ScheduleTask[]` (`sequence_order`, `action`, `payload`, `continue_on_failure`) | `internal/api/handlers/` |
| `WebhooksHandler.HandleCreateWebhook` / `HandleUpdateWebhook` | `name`: string; `url`: string; `format`: string (`json`\|`discord`); `events`: `string[]`; `enabled`: bool; `secret` (optional): string | `internal/api/handlers/` |
| `UploadHandler.HandleCreate` | body: `createUploadRequest`; `clientId`: string; `kind`: upload.Kind; `serverId`: string; `directoryPath`: string; `relativePath`: string; `filename`: string; `contentType`: string; `totalBytes`: int64 | [uploads.go](../../internal/api/handlers/uploads.go) |
| `UsersHandler.HandleCreateUser` | body: `RegisterRequest`; `username`: string; `password`: string | [users.go](../../internal/api/handlers/users.go) |
| `UsersHandler.HandleUpdatePassword` | `password`: string | [users.go](../../internal/api/handlers/users.go) |

## Critical request/response flows

### Fase 1 security, 2FA, sessions, API keys, RBAC, and audit logs

- **2FA / TOTP flow**:
  - `GET /auth/2fa/status` -> `200` `{ "enabled": bool, "recovery_codes_remaining": int }`.
  - `POST /auth/2fa/setup` -> `200` `{ "secret": "<base32>", "otpauth_url": "otpauth://totp/..." }`.
  - `POST /auth/2fa/enable` `{ "code": "123456" }` -> `200` `{ "recovery_codes": ["...", ...] }` (10 one-time codes shown once; stored hashed).
  - `POST /auth/2fa/disable` `{ "password": "...", "code": "..." }` -> `200` `{ "disabled": true }`.
  - `POST /auth/login`: when 2FA is enabled and neither `totp_code` nor `recovery_code` is supplied, returns `200` `{ "requires_2fa": true, "challenge_token": "..." }`. Clients complete login via `POST /auth/2fa/verify` `{ "challenge_token": "...", "code": "..." }`, which sets the session JWT cookie (`jti` persisted in `UserSession`) and returns the login payload.
- **Active sessions (`jti` revocation)**:
  - `GET /auth/sessions` -> `200` array of `{ "id", "user_agent", "ip_address", "created_at", "last_used_at", "current" }`.
  - `DELETE /auth/sessions/{id}` -> revokes the session immediately; subsequent requests carrying that JWT `jti` fail with `401`.
- **Personal API keys (`nvs_`)**:
  - `GET /auth/api-keys` -> `200` array of `{ "id", "name", "prefix", "scopes", "expires_at", "last_used_at", "created_at" }` (hash and plaintext are never returned).
  - `POST /auth/api-keys` `{ "name": "...", "scopes": [...], "expires_in_days": 30 }` -> returns `{ "api_key": { ... }, "key": "nvs_..." }` with plaintext `key` exposed once.
  - `DELETE /auth/api-keys/{id}` -> revokes the key.
  - Requests using `Authorization: Bearer nvs_...` are authorized against both the key's `scopes` and the owning user's RBAC permissions; insufficient scope or permission returns `403`.
- **Granular RBAC**:
  - `GET /users/{id}/permissions`, `PUT /users/permissions`, and `PUT /users/{id}/permissions` expose `permissions: string[]` using the 11 canonical keys (`console.read`, `console.write`, `power.control`, `files.read`, `files.write`, `backups.read`, `backups.manage`, `addons.manage`, `settings.edit`, `schedules.manage`, `links.manage`) while keeping legacy `canViewConsole` / `canControlPower` synchronized.
- **Rate limiting**:
  - `POST /auth/login`, `POST /auth/setup`, `POST /auth/2fa/verify`, `GET /public-links/{token}`, and `POST /public-links/{token}/access` return `429 Too Many Requests` with `Retry-After` (seconds) when the in-memory limit is exceeded.
- **Audit / Activity logs**:
  - `GET /audit-logs?limit=&offset=&action=&actor=&server_id=` (admin only; non-admin receives `403`) returns `{ "logs": ActivityLog[], "total": int, "limit": int, "offset": int }`.
  - `GET /servers/{id}/audit-logs?limit=&offset=&action=` (admin or user with `console.read` / `settings.edit` on `{id}`) returns `{ "logs": ActivityLog[], "total": int, "limit": int, "offset": int }`.

### Fase 2 schedules, online/S3 backups, and webhooks

- **Schedules / Cron (`/servers/{id}/schedules*`, requires `schedules.manage` or `admin`)**:
  - `GET /servers/{id}/schedules` -> `200` `{ "schedules": Schedule[] }`.
  - `POST /servers/{id}/schedules` -> `201` `{ "schedule": Schedule }`. Accepts 5-field cron expressions (`*`, `*/n`, `a-b`, `a,b`, `a-b/n`, `@hourly`, `@daily`, `@weekly`) and ordered `tasks` (`send_command`, `power_action`, `create_backup`, `delay`).
  - `PUT /servers/{id}/schedules/{scheduleId}` -> `200` `{ "schedule": Schedule }`.
  - `DELETE /servers/{id}/schedules/{scheduleId}` -> `200` `{ "deleted": true }`.
  - `POST /servers/{id}/schedules/{scheduleId}/run` -> `202` `{ "run": ScheduleRun }` (`trigger: "manual"`).
  - `GET /servers/{id}/schedules/{scheduleId}/runs` -> `200` `{ "runs": ScheduleRun[] }`.
  - All schedule CRUD and manual-run operations emit `ActivityLog` entries.
- **Online backups & S3-compatible storage (`/settings/backup-storage*`, `admin` only)**:
  - Running servers can now be backed up via `POST /servers/{id}/backup`, auto-backup, and `create_backup` schedule tasks (`backups.manage` or `admin`). The core invokes plugin `PrepareOnlineBackup` (or Java console `save-off` + `save-all flush`) before archiving and **always** runs `FinalizeOnlineBackup` (or `save-on`) in a `defer` block even on error or cancellation.
  - `GET /settings/backup-storage` -> `200` `{ "provider": "local"|"s3", "endpoint": "...", "region": "...", "bucket": "...", "prefix": "...", "access_key_id": "...", "has_secret_key": bool, "use_path_style": bool }`. Raw `secret_access_key` is **never** returned.
  - `PUT /settings/backup-storage` -> `200` updated `BackupStorageConfig` (same redacted shape). Omitting or sending an empty `secret_access_key` preserves the previously saved secret.
  - `POST /settings/backup-storage/test` -> `200` `{ "ok": bool, "message": string }`.
  - `Backup` records carry `storage_backend` (`"local"` | `"s3"`, default `"local"`).
- **Webhooks (`/webhooks*` admin only; `/servers/{id}/webhooks*` `settings.edit` or `admin`)**:
  - `GET /webhooks` / `GET /servers/{id}/webhooks` -> `200` `{ "webhooks": Webhook[] }`.
  - `POST /webhooks` / `POST /servers/{id}/webhooks` -> `201` `{ "webhook": Webhook }`.
  - `PUT /webhooks/{id}` / `PUT /servers/{id}/webhooks/{webhookId}` -> `200` `{ "webhook": Webhook }` (omitting or sending an empty `secret` preserves the existing secret).
  - `DELETE /webhooks/{id}` / `DELETE /servers/{id}/webhooks/{webhookId}` -> `200` `{ "deleted": true }`.
  - `POST /webhooks/{id}/test` / `POST /servers/{id}/webhooks/{webhookId}/test` -> `200` `{ "delivery": WebhookDelivery }`.
  - `GET /webhooks/{id}/deliveries` / `GET /servers/{id}/webhooks/{webhookId}/deliveries` -> `200` `{ "deliveries": WebhookDelivery[] }`.
  - Raw `secret` is **never** returned in `GET` responses (`has_secret: bool` only).
  - Supported events: `server.started`, `server.stopped`, `server.crashed`, `backup.completed`, `backup.failed`, `schedule.completed`, `schedule.failed`, `plugin.updated`, `auth.login_failed`.
  - Delivery semantics: async worker pool with up to 3 bounded retries with backoff on network/`5xx` failures; `json` format sends `X-NaviServer-Event: <event>` and `X-NaviServer-Signature-256: sha256=<hex>` (HMAC-SHA256 when a secret is set); `discord` format sends Discord Embed JSON.

### Fase 4 user SSH keys, embedded SFTP server, and pluggable tunnel providers

- **User SSH Keys (`/auth/ssh-keys*`, authenticated user manages own keys)**:
  - `GET /auth/ssh-keys` -> `200` `{ "ssh_keys": UserSSHKey[] }`.
  - `POST /auth/ssh-keys` `{ "name": "...", "public_key": "ssh-ed25519 ..." }` -> validates via `ssh.ParseAuthorizedKey`, computes SHA-256 `fingerprint` (`ssh.FingerprintSHA256`), rejects malformed keys (`400`) or duplicate keys (`409`), and returns `201` `{ "ssh_key": UserSSHKey }`.
  - `DELETE /auth/ssh-keys/{id}` -> `200` `{ "deleted": true }`. Ownership isolation prevents a user from deleting another user's key.
  - Emits `ActivityLog` entries (`ssh_key.create`, `ssh_key.delete`).
- **Embedded SFTP Server (`/settings/sftp`, `/servers/{id}/sftp-info`)**:
  - `GET /settings/sftp` (`admin`) -> `200` `{ "enabled": bool, "bind_address": string, "port": int, "running": bool, "host_fingerprint": string }`.
  - `PUT /settings/sftp` (`admin`) `{ "enabled": bool, "bind_address": string, "port": int }` -> persists settings in SQLite (`sftp_enabled`, `sftp_bind_address`, `sftp_port`), cleanly starts/restarts/stops the embedded SFTP listener, records an audit event, and returns `200` with the updated status JSON.
  - `GET /servers/{id}/sftp-info` (authenticated, `admin` or `files.read` on `{id}`) -> `200` `{ "enabled": bool, "host": string, "port": int, "username": "<currentUser>.<serverId>", "can_write": bool, "host_fingerprint": string }`.
  - **SFTP wire protocol (`internal/sftp/`)**:
    - Persists an auto-generated Ed25519 host key at `<configDir>/.naviserver_sftp_host_key` (`0600`).
    - Authenticates `<username>.<serverId>` via bcrypt password or registered `UserSSHKey` (updating `last_used_at`).
    - Accepts ONLY the `sftp` subsystem (rejects `shell`, `exec`, and `tcpip-forward` channels).
    - Enforces Fase 1 RBAC (`admin` or `files.read` to connect; `admin` or `files.write` for writes/mkdir/rename/remove/setstat) and strict symlink-aware chroot (`filepath.Clean` + `filepath.EvalSymlinks`) confining every path strictly inside the server directory.
    - Records audit logs (`sftp.login`, `sftp.login_failed`, `sftp.file_write`, `sftp.file_delete`, `sftp.file_rename`).
- **Pluggable Tunnel Providers (`/tunnels*` `admin`; `/servers/{id}/tunnels` `admin` or `console.read` / `settings.edit`)**:
  - `GET /tunnels` -> `200` `{ "tunnels": TunnelView[] }`.
  - `POST /tunnels` -> `201` `{ "tunnel": TunnelView }`. Supported `provider` values: `"cloudflared"`, `"playit"`, `"frp"`. Empty `server_id` targets the NaviServer HTTP panel; non-empty `server_id` targets a game server.
  - `PUT /tunnels/{id}` -> `200` `{ "tunnel": TunnelView }` (omitting or sending an empty `secret` preserves the stored secret).
  - `DELETE /tunnels/{id}` -> stops tunnel if running, deletes record, returns `200` `{ "deleted": true }`.
  - `POST /tunnels/{id}/start` -> `200` `{ "tunnel": TunnelView }`.
  - `POST /tunnels/{id}/stop` -> `200` `{ "tunnel": TunnelView }`.
  - `GET /tunnels/{id}/logs` -> `200` `{ "logs": string[] }` (bounded in-memory ring buffer, last 200 lines).
  - `GET /servers/{id}/tunnels` -> `200` `{ "tunnels": TunnelView[] }`.
  - Raw `secret` is **never** returned in `GET` responses (`has_secret: bool` only). All tunnel CRUD and start/stop actions emit `ActivityLog` entries.

### Fase 5 OpenAPI 3.1, metrics history, and assisted Egg-to-recipe converter

- **OpenAPI 3.1 Specification & Interactive Docs**:
  - `GET /api/openapi.yaml` (public) -> `200` (`Content-Type: application/yaml; charset=utf-8`), serving the embedded `api/openapi.yaml` (`openapi: "3.1.0"`) documenting all v3 HTTP modules.
  - `GET /api/docs` (public) -> `200` (`Content-Type: text/html; charset=utf-8`), serving a self-contained HTML OpenAPI reference page that loads `/api/openapi.yaml`.
- **Server Metrics History (`/servers/{id}/stats/history`)**:
  - Requires an authenticated caller with `admin`, `console.read`, or `power.control` on `{id}` (returns `403` otherwise).
  - Returns `200` `{ "samples": ServerStatsSample[] }`, where each `ServerStatsSample` contains:
    - `timestamp` (RFC3339 string)
    - `cpu_percent` (`float64`)
    - `memory_bytes` (`uint64`)
    - `disk_bytes` (`uint64`)
    - `players_online` (`int`)
    - `players_max` (`int`)
  - Backed by a thread-safe in-memory ring-buffer (capacity 120 samples per server) in `Supervisor`, populated during stats collection and pruned cleanly when a server is deleted.
- **Assisted Egg-to-Game-Recipe v2 Converter (`POST /recipes/import-egg`, `admin` only)**:
  - Accepts `{ "content": "<raw JSON or YAML Egg>", "format": "json" | "yaml" }` (`format` is optional and auto-detected when omitted).
  - Supports Pterodactyl (`PTDL_v1` / `PTDL_v2` JSON) and Pelican (`PLCN_v3` JSON & YAML) Eggs.
  - Returns `200` `{ "recipe": GameRecipe, "warnings": string[], "converted_fields": string[] }` (`400` on malformed or unsupported Egg input; `403` for non-admin callers).
  - **Data-only security invariant**: `script_install` is **never** executed or embedded in the generated `GameRecipe` draft; whenever `script_install` or `docker_images` are present in the input Egg, they are omitted from execution and reported as explicit actionable entries in `warnings`. Importing the resulting draft into the recipe catalog remains a separate admin step (`POST /recipes`) after filling in a pinned HTTPS artifact and SHA-256 digest.

### Provisioning and lifecycle

`POST /servers` (admin) accepts `name`, `loader`, `version`, `ram`, `requestId`, and `loaderOptions`. It returns **202** `{ "status": "creating", "id": "<requestId>" }`, not a completed Server. Subscribe to `/ws/progress/{requestId}` before submitting; omitted IDs use the shared `progress` hub. `loaderOptions.mcVersion` falls back to `version`. Completion/error is asynchronous. The frontend `createServer` generic currently names `Server`, despite this different handler response; consumers should follow the handler wire contract.

`GET /servers` returns an array of domain Server records filtered for non-admin users; a nil Go slice can serialize as `null`, so clients must not assume an empty result is always `[]`. `/servers/{id}/stats` returns ServerStats; `/servers-stats` aggregates stats. Start/stop/restart/kill enforce `CanControlPower || CanViewConsole` in their HTTP handlers. Java creation writes `eula=false`; common supervision blocks Java start and preflights restart before stopping. The browser offers explicit consent, while public-link and noninteractive CLI paths refuse without accepting.

### Public links

`POST /public-links` accepts `{ "serverId": "..." }` and returns PublicLink; an existing server link is returned rather than creating another. Admin or a user with that server's console permission may create/read/revoke it. No record means disabled; get returns 404. Deletion returns 204. New links use `action: "control"`.

`GET /public-links/{token}` returns `name`, `version`, `loader`, `status`, `id`, `port`, `onlinePlayers`, `maxPlayers`, and optional `tunnel_address` (populated when the server has a running tunnel with a live `public_address`). `POST /public-links/{token}/access` accepts `{ "action": "start" }` or `stop`, and returns `{ "status": "executed" }`; unsupported action is 400, invalid token 404. The handler also supports stored `start`-only links although creation uses `control`. Its "expired link" text is not proof of a time-based expiry field.

### Backup restore

`POST /backups/{name}/restore` accepts `targetServerId` for an existing instance, or `newServerName`, `newServerRam`, `newServerLoader`, `newServerVersion` for a new one. Success is 200 `{ "status": "restored" }`. Non-admin needs power permission on the backup's associated server and the target; creation of a new instance from backup requires admin. This policy is narrower than saying every console user may restore everywhere.

### Files and uploads

File operations use server-relative `path`; listing defaults to `/`, content read/write requires a path. Content GET returns plain text and PUT takes raw text, not a JSON `{content}` wrapper. Directory creation takes `{path}`; downloads return bytes. The server manager handles filesystem boundary checks.

`POST /uploads` accepts `clientId`, `kind`, `serverId`, `directoryPath`, `relativePath`, `filename`, `contentType`, `totalBytes`; returns **201** Upload View. Kinds are `server-file`, `backup`, `server-icon`. File targets require console permission, backup targets with a server require power, icons require admin. Subsequent get/chunk/complete/cancel use the creating user's identity.

`PUT /uploads/{id}/chunk` takes octet-stream bytes and `Content-Range: bytes START-END/TOTAL`, inclusive END; max chunk is **5 MiB**. Success returns 200 View; completion returns 202 View while processing; cancel returns 204. Use receivedBytes/status to reconcile retry rather than guessing progress. Status values: pending, uploading, ready, processing, completed, error, cancelled. Sessions are daemon-memory state, not durable resumable transfers across restart.

### Add-ons and settings

Add-on handlers accept provider source/project/version/file selections and optional dependency inclusion; response DTOs are in [`internal/addons/manager.go`](../../internal/addons/manager.go) and [`web/src/types/index.ts`](../../web/src/types/index.ts). Files, add-ons and link management use console permission where implemented; backup/lifecycle rules differ. Settings routes that require admin are marked in the inventory. Per-server settings contract is in [`internal/server/settings.go`](../../internal/server/settings.go); do not infer JSON schema from the Server list DTO.

## WebSocket contract

Both paths are authenticated HTTP upgrades: `/ws/servers/{id}/console` and `/ws/progress/{id}`. Console hubs remain keyed by server ID and the handler checks `CanViewConsole` before subscribing. Progress hubs are keyed by authenticated owner plus request ID; server creation, backup and upload producers use that same namespace, so sharing or guessing an ID does not expose another user's events. Plugin provisioning jobs use the separate owner/admin-scoped HTTP job API.

- Console outbound: text log lines; inbound: raw command bytes forwarded via hub Commands to the process supervisor. It is not a JSON command envelope.
- Provisioning outbound: JSON `ProgressEvent` with `serverId`, `message`, `progress`, `currentBytes`, `totalBytes`. Success uses progress 100 and message `Server created successfully`; failure uses serverId `error`, message prefixed `Error:`, progress 0. These are current producer conventions, not a typed universal event discriminator.
- Upload progress broadcasts the Upload View on the upload owner's request-scoped progress hub. Other jobs can have their own progress conventions; consumers must use the corresponding producer contract.
- **Framing:** writePump may combine multiple messages into one text frame with newline separators. A frame is not guaranteed to contain exactly one JSON object. Existing browser progress handlers call JSON.parse(event.data); this is a source-level mismatch to verify, not a runtime-tested failure.
- Bounded in-memory history is replayed on connection. No cursor, persistent replay or automatic reconnection guarantee is defined. Slow clients can be disconnected; fetch REST state after interruption. Inbound limit 512 bytes; ping interval 54 seconds, pong deadline 60 seconds, write deadline 10 seconds.
- **Authorization:** Console subscription requires scoped console permission, progress subscription resolves to the authenticated user's hub, and a public-link bearer token is not accepted as private API/WS authentication. `CheckOrigin` currently returns true, so origin policy remains a separate security review item. These checks have local negative tests; file access and deployment behavior are not thereby verified.

Sources: [`ws.go`](../../internal/api/handlers/ws.go), [`hub.go`](../../internal/ws/hub.go), [`client.go`](../../internal/ws/client.go), [`hub_manager.go`](../../internal/ws/hub_manager.go).

## Additional named request and response DTOs

Settings and add-on structures below are extracted from the producer declarations. Requiredness and allowed combinations come from handler/manager validation, not merely Go field types.

### ServerSettings (server)

Source: [settings.go](../../internal/server/settings.go).

```go
type ServerSettings struct {
	Name                string `json:"name"`
	RAM                 int    `json:"ram"`
	CustomArgs          string `json:"customArgs"`
	Loader              string `json:"loader"`
	Version             string `json:"version"`
	JavaVersion         int    `json:"javaVersion"`
	RequiredJavaVersion int    `json:"requiredJavaVersion"`
	Gamemode            string `json:"gamemode"`
	Difficulty          string `json:"difficulty"`
	MOTD                string `json:"motd"`
	OnlineMode          bool   `json:"onlineMode"`
	SpawnProtection     int    `json:"spawnProtection"`
	PvP                 bool   `json:"pvp"`
	AllowFlight         bool   `json:"allowFlight"`
	EnableCommandBlock  bool   `json:"enableCommandBlock"`
	Hardcore            bool   `json:"hardcore"`
	MaxPlayers          int    `json:"maxPlayers"`
	ViewDistance        int    `json:"viewDistance"`
	SimulationDistance  int    `json:"simulationDistance"`
}
```

### SearchRequest (addons)

Source: [manager.go](../../internal/addons/manager.go).

```go
type SearchRequest struct {
	Query  string `json:"query"`
	Source string `json:"source"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}
```

### VersionsRequest (addons)

Source: [manager.go](../../internal/addons/manager.go).

```go
type VersionsRequest struct {
	Source    AddonSource `json:"source"`
	ProjectID string      `json:"projectId"`
}
```

### VersionsResponse (addons)

Source: [manager.go](../../internal/addons/manager.go).

```go
type VersionsResponse struct {
	Versions []AddonVersion `json:"versions"`
}
```

### SearchResponse (addons)

Source: [manager.go](../../internal/addons/manager.go).

```go
type SearchResponse struct {
	Items      []SearchResult `json:"items"`
	HasMore    bool           `json:"hasMore"`
	NextOffset int            `json:"nextOffset"`
}
```

### InstallRequest (addons)

Source: [manager.go](../../internal/addons/manager.go).

```go
type InstallRequest struct {
	Source              AddonSource `json:"source"`
	ProjectID           string      `json:"projectId"`
	VersionID           string      `json:"versionId,omitempty"`
	FileID              int64       `json:"fileId,omitempty"`
	IncludeDependencies bool        `json:"includeDependencies"`
}
```

### InstallPreviewRequest (addons)

Source: [install_preview.go](../../internal/addons/install_preview.go).

```go
type InstallPreviewRequest struct {
	Source    AddonSource `json:"source"`
	ProjectID string      `json:"projectId"`
	VersionID string      `json:"versionId,omitempty"`
	FileID    int64       `json:"fileId,omitempty"`
}
```

### InstallPreviewResponse (addons)

Source: [install_preview.go](../../internal/addons/install_preview.go).

```go
type InstallPreviewResponse struct {
	Dependencies []InstallPreviewDependency `json:"dependencies"`
}
```

### View (upload)

Source: [manager.go](../../internal/upload/manager.go).

```go
type View struct {
	ID            string `json:"id"`
	ClientID      string `json:"clientId"`
	Kind          Kind   `json:"kind"`
	ServerID      string `json:"serverId,omitempty"`
	Filename      string `json:"filename"`
	Status        Status `json:"status"`
	ReceivedBytes int64  `json:"receivedBytes"`
	TotalBytes    int64  `json:"totalBytes"`
	Progress      int    `json:"progress"`
	Message       string `json:"message,omitempty"`
	Error         string `json:"error,omitempty"`
}
```

## Serialized domain DTOs

Exact field names/types copied from the current Go declarations; `json:"-"` fields are not serialized. JSON tags mix camelCase and snake_case intentionally as currently implemented. Go zero values are not evidence of accepted quality targets.

### Server

Source: [server.go](../../internal/domain/server.go).

```go
type Server struct {
	ID                      string      `json:"id"`
	Name                    string      `json:"name"`
	FolderName              string      `json:"folderName"`
	Version                 string      `json:"version"`
	Loader                  string      `json:"loader"`
	Port                    int         `json:"port"`
	RAM                     int         `json:"ram"`
	Status                  string      `json:"status"`
	CustomArgs              string      `json:"customArgs"`
	JavaVersion             int         `json:"-"`
	CreatedAt               time.Time   `json:"created_at"`
	AutoBackupEnabled       bool        `json:"autoBackupEnabled"`
	AutoBackupIntervalValue int         `json:"autoBackupIntervalValue"`
	AutoBackupIntervalUnit  string      `json:"autoBackupIntervalUnit"`
	AutoBackupMaxBackups    int         `json:"autoBackupMaxBackups"`
	AutoBackupLastRunAt     *time.Time  `json:"autoBackupLastRunAt,omitempty"`
	Permissions             *Permission `json:"permissions,omitempty"`
}
```

### BackupInfo

Source: [server.go](../../internal/domain/server.go).

```go
type BackupInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}
```

### ProgressEvent

Source: [server.go](../../internal/domain/server.go).

```go
type ProgressEvent struct {
	ServerID     string  `json:"serverId"`
	Message      string  `json:"message"`
	Progress     float64 `json:"progress"`
	CurrentBytes int64   `json:"currentBytes"`
	TotalBytes   int64   `json:"totalBytes"`
}
```

### ServerStats

Source: [server.go](../../internal/domain/server.go).

```go
type ServerStats struct {
	CPU           float64  `json:"cpu"`
	RAM           uint64   `json:"ram"`
	Disk          int64    `json:"disk"`
	OnlinePlayers int      `json:"onlinePlayers"`
	MaxPlayers    int      `json:"maxPlayers"`
	UptimeSeconds int64    `json:"uptimeSeconds"`
	Players       []Player `json:"players"`
}
```

### Player

Source: [server.go](../../internal/domain/server.go).

```go
type Player struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}
```

### User

Source: [user.go](../../internal/domain/user.go).

```go
type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Password    string `json:"-"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
}
```

### Permission

Source: [user.go](../../internal/domain/user.go).

```go
type Permission struct {
	UserID          string   `json:"userId"`
	ServerID        string   `json:"serverId"`
	CanViewConsole  bool     `json:"canViewConsole"`
	CanControlPower bool     `json:"canControlPower"`
	Permissions     []string `json:"permissions"`
}
```

### UserSession

Source: [user.go](../../internal/domain/user.go).

```go
type UserSession struct {
	ID         string     `json:"id"`
	UserAgent  string     `json:"user_agent"`
	IPAddress  string     `json:"ip_address"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt time.Time  `json:"last_used_at"`
	Current    bool       `json:"current,omitempty"`
}
```

### UserAPIKey

Source: [user.go](../../internal/domain/user.go).

```go
type UserAPIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}
```

### ActivityLog

Source: `internal/audit/`.

```go
type ActivityLog struct {
	ID            string         `json:"id"`
	Timestamp     time.Time      `json:"timestamp"`
	ActorUserID   string         `json:"actor_user_id"`
	ActorUsername string         `json:"actor_username"`
	ActorIP       string         `json:"actor_ip"`
	Action        string         `json:"action"`
	ResourceType  string         `json:"resource_type"`
	ResourceID    string         `json:"resource_id"`
	ServerID      string         `json:"server_id,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}
```

### PublicLink

Source: [user.go](../../internal/domain/user.go).

```go
type PublicLink struct {
	Token    string `json:"token"`
	ServerID string `json:"serverId"`
	Action   string `json:"action"`
}
```

### Backup

Source: [backup.go](../../internal/domain/backup.go).

```go
type Backup struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	FileName       string    `json:"fileName"`
	ServerID       string    `json:"serverId"`
	ServerName     string    `json:"serverName"`
	Size           int64     `json:"size"`
	StorageBackend string    `json:"storage_backend"` // "local" | "s3" (default "local")
	CreatedAt      time.Time `json:"createdAt"`
	CreatedBy      string    `json:"createdBy"`
}
```

### BackupStorageConfig

Source: `internal/backup/storage/` and `internal/api/handlers/`.

```go
type BackupStorageConfig struct {
	Provider     string `json:"provider"`       // "local" | "s3"
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	AccessKeyID  string `json:"access_key_id"`
	HasSecretKey bool   `json:"has_secret_key"` // secret_access_key accepted on PUT, never returned on GET
	UsePathStyle bool   `json:"use_path_style"`
}
```

### Schedule

Source: `internal/domain/schedule.go`.

```go
type Schedule struct {
	ID             string         `json:"id"`
	ServerID       string         `json:"server_id"`
	Name           string         `json:"name"`
	CronExpression string         `json:"cron_expression"`
	Enabled        bool           `json:"enabled"`
	OnlyWhenOnline bool           `json:"only_when_online"`
	LastRunAt      *time.Time     `json:"last_run_at,omitempty"`
	NextRunAt      *time.Time     `json:"next_run_at,omitempty"`
	LastStatus     string         `json:"last_status"` // "idle" | "running" | "success" | "failed"
	Tasks          []ScheduleTask `json:"tasks"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}
```

### ScheduleTask

Source: `internal/domain/schedule.go`.

```go
type ScheduleTask struct {
	ID                string `json:"id"`
	ScheduleID        string `json:"schedule_id"`
	SequenceOrder     int    `json:"sequence_order"`
	Action            string `json:"action"` // "send_command" | "power_action" | "create_backup" | "delay"
	Payload           string `json:"payload"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}
```

### ScheduleRun

Source: `internal/domain/schedule.go`.

```go
type ScheduleRun struct {
	ID            string     `json:"id"`
	ScheduleID    string     `json:"schedule_id"`
	ServerID      string     `json:"server_id"`
	Status        string     `json:"status"`  // "running" | "success" | "failed" | "skipped"
	Trigger       string     `json:"trigger"` // "cron" | "manual"
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	ErrorMessage  string     `json:"error_message,omitempty"`
	TasksExecuted int        `json:"tasks_executed"`
}
```

### Webhook

Source: `internal/domain/webhook.go`.

```go
type Webhook struct {
	ID        string    `json:"id"`
	ServerID  *string   `json:"server_id,omitempty"` // nil for global admin webhooks
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Format    string    `json:"format"` // "json" | "discord"
	Events    []string  `json:"events"`
	Enabled   bool      `json:"enabled"`
	HasSecret bool      `json:"has_secret"` // raw secret accepted on POST/PUT, never returned on GET
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
```

### WebhookDelivery

Source: `internal/domain/webhook.go`.

```go
type WebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	Event        string    `json:"event"`
	StatusCode   int       `json:"status_code"`
	Success      bool      `json:"success"`
	Attempts     int       `json:"attempts"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
```

### UserSSHKey

Source: `internal/domain/user.go`.

```go
type UserSSHKey struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	PublicKey   string     `json:"public_key"`
	Fingerprint string     `json:"fingerprint"` // SHA-256 via ssh.FingerprintSHA256
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}
```

### SFTPStatus & SFTPInfo

Source: `internal/sftp/` and `internal/api/handlers/`.

```go
// GET /settings/sftp & PUT /settings/sftp response
type SFTPStatus struct {
	Enabled         bool   `json:"enabled"`
	BindAddress     string `json:"bind_address"`
	Port            int    `json:"port"`
	Running         bool   `json:"running"`
	HostFingerprint string `json:"host_fingerprint"`
}

// GET /servers/{id}/sftp-info response
type SFTPInfo struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"` // "<currentUser>.<serverId>"
	CanWrite        bool   `json:"can_write"`
	HostFingerprint string `json:"host_fingerprint"`
}
```

### Tunnel / TunnelView

Source: `internal/domain/tunnel.go` and `internal/tunnel/`.

```go
type TunnelView struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Provider      string     `json:"provider"`              // "cloudflared" | "playit" | "frp"
	ServerID      string     `json:"server_id,omitempty"`   // empty = panel HTTP tunnel
	BinaryPath    string     `json:"binary_path,omitempty"`
	LocalPort     int        `json:"local_port"`
	Hostname      string     `json:"hostname,omitempty"`
	Args          []string   `json:"args,omitempty"`
	Enabled       bool       `json:"enabled"`
	AutoStart     bool       `json:"auto_start"`
	HasSecret     bool       `json:"has_secret"` // raw secret accepted on POST/PUT, never returned on GET
	Status        string     `json:"status"`     // "stopped" | "starting" | "running" | "error"
	PublicAddress string     `json:"public_address,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}
```

### LoaderOptions

Source: [contract.go](../../internal/loader/contract.go).

```go
type LoaderOptions struct {
	MCVersion        string `json:"mcVersion,omitempty"`
	IncludeSnapshots bool   `json:"includeSnapshots,omitempty"`
	IncludeUnstable  bool   `json:"includeUnstable,omitempty"`
	BuildVersion     string `json:"buildVersion,omitempty"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`
	InstallerVersion string `json:"installerVersion,omitempty"`
	JavaPath         string `json:"-"`
}
```

### LoaderMetadata

Source: [contract.go](../../internal/loader/contract.go).

```go
type LoaderMetadata struct {
	LatestVersion     string   `json:"latestVersion,omitempty"`
	MinecraftVersions []string `json:"minecraftVersions,omitempty"`
	BuildVersions     []string `json:"buildVersions,omitempty"`
	LoaderVersions    []string `json:"loaderVersions,omitempty"`
	InstallerVersions []string `json:"installerVersions,omitempty"`
}
```

## Persistence and migration contract

SQLite models are separate from transport DTOs in [`gorm.go`](../../internal/storage/gorm.go). Server and User use ID primary keys; usernames are unique. Permission has composite `(UserID, ServerID)` key. PublicLink uses Token primary key and stores ServerID/action. Backup has ID key, unique Name, indexed ServerID, archive FileName and metadata; ServerName is a read-only projection. Setting uses Key as primary key and string Value. These are logical ID references; the declarations do not establish enforced database foreign-key/cascade relationships.

Startup calls AutoMigrate for Server, Setting, User, Permission, PublicLink, Backup (including `storage_backend` defaulting to `local`), UserSession, UserAPIKey, UserSSHKey, ActivityLog, Schedule, ScheduleTask, ScheduleRun, Webhook, WebhookDelivery, and Tunnel, initializes missing default settings (including `sftp_enabled=false`, `sftp_bind_address=0.0.0.0`, `sftp_port=2022`), and runs an idempotent RBAC migration for legacy `Permission` rows: `CanViewConsole=true` maps to `["console.read", "console.write", "files.read", "files.write", "addons.manage", "links.manage"]` and `CanControlPower=true` maps to `["power.control", "backups.read", "backups.manage"]`. There is no versioned rollback contract in this flow. Test schema upgrades against a copy and retain a consistent DB/config/files backup; do not promise automatic downgrade. Backup scheduling normalizes invalid/missing interval to 24 hours and maximum count to 10, with units minute/hour/day; enabled defaults false. These implementation defaults are not RPO/RTO guarantees. Java's `eula.txt` stores the accepted flag; `Server.Consent` stores the accepting actor/time receipt. Java provider-download terms are separate.

## Accepted Java EULA contract — implemented, runtime/UI acceptance pending

`POST /servers/{id}/eula` accepts `{"accepted":true}` from an authenticated administrator or user with that server's console permission; power-only permission is insufficient. The server must be stopped, enforced through the supervisor's stopped-instance lease. Success returns 200 `{"accepted":true}`, updates active `eula=` directives to `true` while preserving other file content, and records the actor and UTC acceptance time in `Server.Consent`. Missing, malformed or false EULA state is unaccepted; `accepted:false` is a 400. Admin and server-console users may accept, but no caller's role alone counts as consent.

Starting with pending consent returns 409 JSON `{ "code": "java_eula_required", "message": "..." }`. Browser start/restart asks the user to review the linked Minecraft EULA and sends acceptance only after explicit confirmation; decline leaves consent and server state unchanged. Both public-link start/control and noninteractive CLI start report the requirement and never accept on the caller's behalf. Restart checks consent before sending a stop command. Source/unit/API/CLI tests cover the current paths. A rendered browser flow and a real Java-game launch remain unverified under the Java migration acceptance tasks.

## Contract maintenance and verification

Keep router inventory, handler DTOs, SDK and frontend types synchronized when behavior changes. Type annotations alone do not prove the emitted response matches. Current checks are listed in [quality/operations](../04-quality-operations/index.md#documentation-pass-checks); no complete endpoint runtime or WebSocket compatibility suite was run for this extraction.
