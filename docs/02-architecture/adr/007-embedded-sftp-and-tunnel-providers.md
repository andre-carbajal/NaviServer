# ADR-007 — Embedded Go SFTP-only server, user SSH keys, and pluggable tunnel providers

- **Status:** Accepted for NaviServer v3 Fase 4 implementation.
- **Date:** 2026-12-23.
- **Related:** [security and automation functional spec](../../01-functional/security-and-automation.md), [technical contracts](../contracts.md), [architecture overview](../index.md), [ADR-005](005-security-rbac-and-audit.md), [ADR-006](006-scheduler-webhooks-and-backup-adapters.md).

## Context

After NaviServer v3 Fase 1 (granular RBAC, 2FA, revocable sessions, API keys, rate limiting, audit trail) and Fase 2 (cron schedules, online/S3 backups, webhooks), self-hosted operators still faced two high-friction operational gaps:

1. **Bulk file management without OS-level SSH accounts:** The browser File Explorer handles single-file edits and chunked uploads well, but uploading modpacks, world saves, or syncing directories with standard desktop tools (FileZilla, WinSCP, Cyberduck, OpenSSH `sftp`) required operators to grant host-level OS/SSH accounts or configure system `sshd` manually outside NaviServer's RBAC and audit model.
2. **Remote / NAT-traversal access without hard-coding a single SaaS:** Many home and small-community hosts run behind CGNAT or residential routers where port forwarding is unavailable or undesirable. Exposing either the NaviServer web panel or game server ports remotely required manual sidecar configuration, while locking NaviServer into a single proprietary relay/tunnel vendor would break operators who prefer Cloudflare Tunnel, Playit.gg, or self-hosted `frp`.

Meanwhile, **Fase 3 (rootless Podman/Docker container execution)** has been **deferred / placed on hold** by project decision so that operator-facing access and file-transfer capabilities in Fase 4 could be delivered first without waiting on container runtime certification.

## Decision drivers

- **Zero host-OS account coupling:** SFTP access must authenticate directly against NaviServer's existing `User` accounts (bcrypt password or per-user OpenSSH public keys) and enforce Fase 1 per-server RBAC (`files.read` / `files.write`) plus `ActivityLog` auditing.
- **Minimal SSH attack surface:** An embedded SSH listener must **never** expose interactive shells, arbitrary command execution (`exec`), or TCP port forwarding (`tcpip-forward`). Only the `sftp` subsystem may be accepted.
- **Strict filesystem isolation:** Every SFTP session must be chrooted to a single target server directory, defending against both lexical path traversal (`..`) and symlinks resolving outside the server root.
- **Vendor-neutral tunneling:** Tunnel management must support multiple tunnel providers (`cloudflared`, `playit`, `frp`) behind a clean Go `Provider` interface, supervising external binaries without coupling NaviServer to one SaaS or bundling proprietary binaries.
- **Secret protection & clean lifecycle:** Tunnel secrets/tokens must never be returned in `GET` responses (`has_secret: bool` only), must be preserved when omitted on `PUT`, and all listeners/tunnel subprocesses must shut down cleanly with the daemon.

## Considered options

### SFTP server

1. **System `sshd` with OS user provisioning (`ChrootDirectory` / `ForceCommand internal-sftp`):** Requires root privileges, platform-specific OS user management (breaks Windows/macOS/rootless Docker), and cannot enforce NaviServer's dynamic per-server RBAC or SQLite `ActivityLog`.
2. **Full SSH server with shell + SFTP:** Unacceptable attack surface — granting shell or `exec` access inside the daemon host bypasses game-server isolation and turns a file-transfer feature into arbitrary remote code execution.
3. **Embedded Go SSH/SFTP-only subsystem (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`) with strict symlink-aware chroot and RBAC (selected):** Cross-platform (Linux, macOS, Windows, rootless Docker), zero OS user creation, direct integration with `GormStore`, Fase 1 RBAC, and `ActivityLog`, and strictly limited to the `sftp` subsystem.

### Tunnel management

1. **Hard-coded single SaaS integration (e.g., Cloudflare-only or Playit-only):** Excludes common self-hosted setups (e.g., `frpc` to a personal VPS) and creates vendor lock-in.
2. **External unmanaged sidecars only:** Forces operators to manage separate `systemd` units or Compose containers, copy public URLs manually, and loses visibility into tunnel status, logs, and public-link integration.
3. **Supervised pluggable `TunnelProvider` manager in `internal/tunnel/` (`cloudflared`, `playit`, `frp`) (selected):** Keeps NaviServer vendor-neutral while providing unified start/stop/auto-start supervision, bounded log inspection, live `public_address` parsing, secret redaction, and optional `tunnel_address` surfacing on public links.

## Decision

Adopt option 3 for both subsystems in Fase 4:

### 1. User SSH Keys (`UserSSHKey`)

- Persist OpenSSH public keys per user in SQLite (`internal/domain/user.go`, `internal/storage/ssh_keys.go`) with `id`, `user_id`, `name`, `public_key`, `fingerprint` (SHA-256 computed via `ssh.FingerprintSHA256`), `last_used_at`, and `created_at`.
- Validate incoming keys on `POST /auth/ssh-keys` with `ssh.ParseAuthorizedKey`, rejecting malformed keys (`400`) and duplicate keys (`409`).
- Enforce strict ownership isolation: authenticated users can only list (`GET /auth/ssh-keys`), add (`POST /auth/ssh-keys`), and delete (`DELETE /auth/ssh-keys/{id}`) their own keys.
- Emit `ActivityLog` entries (`ssh_key.create`, `ssh_key.delete`).

### 2. Embedded Go SSH/SFTP-only Server (`internal/sftp/`)

- Build on `golang.org/x/crypto/ssh` and `github.com/pkg/sftp`.
- **Persisted Ed25519 host key:** Auto-generate an Ed25519 host key at `<configDir>/.naviserver_sftp_host_key` (`0600` permissions) on first start and expose its SHA-256 `host_fingerprint` via `GET /settings/sftp` and `GET /servers/{id}/sftp-info` so clients can verify host identity across daemon restarts.
- **Scoped username format (`<username>.<serverId>`):** Encodes both the NaviServer account and the target server in the standard SFTP username field, compatible with all standard SFTP clients (OpenSSH `sftp`, FileZilla, WinSCP, Cyberduck).
- **Dual authentication:** Accept either the user's bcrypt password (`User.Password`) or a registered OpenSSH public key (`UserSSHKey`, updating `last_used_at` on successful login).
- **SFTP-only subsystem enforcement:** Reject `shell`, `exec`, `pty-req`, and `tcpip-forward` / `direct-tcpip` channel or request types. Accept only `session` channels requesting the `sftp` subsystem.
- **Fase 1 RBAC enforcement:**
  - Connection requires `admin` or `files.read` on `<serverId>`.
  - Mutating SFTP operations (file write/create, `mkdir`, `rename`, `remove`, `setstat`) require `admin` or `files.write` on `<serverId>`; read-only users receive SFTP permission denied.
- **Strict symlink-aware chroot (`internal/sftp/fs_handler.go`):**
  - Map virtual root `/` strictly to the target server's root directory (`serverRoot`).
  - Resolve requested paths using `filepath.Clean` combined with `filepath.EvalSymlinks` on existing target or parent directories, rejecting any resolved path that escapes `serverRoot` (blocks both `../../` traversal and symlinks pointing outside `serverRoot`).
- **Configuration & runtime control:**
  - Disabled by default (`sftp_enabled = false`, `sftp_bind_address = 0.0.0.0`, `sftp_port = 2022`) persisted in SQLite `Setting` table with optional environment overrides (`NAVISERVER_SFTP_ENABLED`, `NAVISERVER_SFTP_PORT`, `NAVISERVER_SFTP_BIND_ADDRESS`).
  - Administrators manage the listener live via `GET /settings/sftp` and `PUT /settings/sftp` (cleanly starting, restarting, or stopping the listener without restarting the daemon).
  - Emit `ActivityLog` entries for `sftp.login`, `sftp.login_failed`, `sftp.file_write`, `sftp.file_delete`, `sftp.file_rename`, and SFTP settings updates.

### 3. Supervised Pluggable Tunnel Manager (`internal/tunnel/`)

- Define a `Provider` interface in `internal/tunnel/` with three built-in implementations:
  - `cloudflared` (Cloudflare Tunnel — quick tunnels or token-authenticated named tunnels)
  - `playit` (Playit.gg — game-oriented TCP/UDP relay)
  - `frp` (`frpc` — self-hosted Fast Reverse Proxy client)
- Persist `Tunnel` records in SQLite (`internal/domain/tunnel.go`, `internal/storage/tunnels.go`) supporting both panel tunnels (`server_id == nil`) and game-server tunnels (`server_id != nil`), with `binary_path`, `local_port`, `hostname`, `args`, `enabled`, `auto_start`, and write-only `secret`.
- Expose runtime state via `TunnelView` (`status`: `stopped` | `starting` | `running` | `error`, `public_address`, `last_error`, `started_at`) alongside `has_secret: bool` (never returning the raw `secret` on `GET`, and preserving the stored `secret` when omitted/empty on `PUT`).
- Supervise tunnel child processes in `internal/tunnel/manager.go`:
  - Capture combined stdout/stderr into a bounded in-memory ring buffer (last 200 lines) exposed via `GET /tunnels/{id}/logs`.
  - Parse live `public_address` from provider output (e.g., `https://*.trycloudflare.com`, configured hostname, or Playit.gg address).
  - Automatically start `enabled && auto_start` tunnels on daemon boot and terminate all running tunnels cleanly during daemon shutdown in [`cmd/server/main.go`](../../../cmd/server/main.go).
- Surface an active server tunnel's `public_address` as optional `tunnel_address` on `GET /public-links/{token}` so public-link visitors can copy the live remote connection address directly.
- Enforce `admin` RBAC on `/tunnels*` CRUD/start/stop/logs and `admin` or `console.read` / `settings.edit` on `GET /servers/{id}/tunnels`, emitting `ActivityLog` entries on tunnel mutations and lifecycle actions.

## Consequences

- **Benefits:**
  - Standard SFTP clients work out of the box with per-user SSH keys or passwords, enforced by Fase 1 RBAC, strict symlink-aware chroot, and audit logs — with zero OS user provisioning and no shell exposure.
  - Operators behind CGNAT/firewalls can expose the panel or game servers using `cloudflared`, `playit`, or self-hosted `frp` under unified supervision, log inspection, and public-link integration without vendor lock-in.
- **Costs:**
  - Operators using tunnel providers must install the corresponding provider binary (`cloudflared`, `playit`, or `frpc`) on the host/container or specify `binary_path`; NaviServer does not bundle third-party tunnel binaries.
  - Tunnel logs are kept in a bounded in-memory ring buffer (last 200 lines) and reset on daemon restart.
  - SFTP authentication validates passwords or SSH keys directly (interactive 2FA/TOTP prompts are not part of standard SFTP client flows; operators requiring strong SFTP auth should prefer SSH keys and disable SFTP when unused).
- **Security boundary note:** Both `.naviserver_sftp_host_key` (`0600`) and tunnel `secret` values in `manager.db` reside in the NaviServer config directory; operators must protect that directory with restrictive permissions (`0700`/`0600`). Tunneling the web panel onto the public Internet increases exposure — pair public tunnels with 2FA (Fase 1) and `NAVISERVER_TRUST_PROXY=true` only behind trusted HTTPS termination.

## Revisit when

- Operators request SFTP connection rate limiting or per-user SFTP enable/disable flags independent of `files.read`/`files.write`.
- Envelope encryption or external KMS/vault storage is added for `manager.db` secrets (S3 keys, webhook secrets, tunnel tokens) in Fase 5.
- Additional tunnel providers (e.g., Tailscale Funnel, ngrok, Bore) are requested beyond `cloudflared`, `playit`, and `frp`.
- Fase 3 rootless container execution is resumed and SFTP/tunnel bind-mount paths need container-aware coordination.
