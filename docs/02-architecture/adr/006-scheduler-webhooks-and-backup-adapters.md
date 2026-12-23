# ADR-006 — Pure-Go cron scheduler, online backup quiesce hooks, S3 storage adapter, and async webhooks dispatcher

- **Status:** Accepted for NaviServer v3 Fase 2 implementation.
- **Date:** 2026-12-23.
- **Related:** [security and automation functional spec](../../01-functional/security-and-automation.md), [technical contracts](../contracts.md), [plugin architecture](../plugins.md), [architecture overview](../index.md), [ADR-005](005-security-rbac-and-audit.md).

## Context

NaviServer v3 Fase 1 established granular RBAC (including the `schedules.manage`, `backups.manage`, and `settings.edit` permission keys), 2FA, revocable sessions, personal API keys, rate limiting, and the `ActivityLog` audit trail. However, day-to-day server operation still had three structural limitations:

1. **No programmable automation:** Operators could only toggle a basic fixed-interval auto-backup; there was no cron scheduler or multi-step task chaining (e.g., broadcast warning -> delay -> stop/backup -> restart).
2. **Stopped-only local backups:** Backups required the target server to be `STOPPED`, disrupting active players, and archives were written solely to the local `backups_path` disk directory with no off-host object storage option.
3. **No outbound event notifications:** Server lifecycle transitions, backup outcomes, schedule failures, plugin updates, and failed logins were recorded in SQLite `ActivityLog` but could not notify external systems such as Discord or automation webhooks.

## Decision drivers

- Preserve NaviServer's single-binary, zero-external-broker deployment model (no Redis, Celery, external cron daemon, or heavy cloud SDK dependencies).
- Keep binary size lean and builds deterministic by relying on the Go standard library for cron parsing, AWS Signature V4 request signing, and HMAC-SHA256 webhook signing.
- Guarantee world-save safety during online backups: a failure or cancellation during archiving must never leave a live server stuck with `save-off`.
- Protect stored credentials: S3 `secret_access_key` and webhook `secret` must never be echoed in `GET` responses and must be preserved when omitted on `PUT`.
- Enforce Fase 1 RBAC (`schedules.manage`, `backups.manage`, `settings.edit`, `admin`) and emit `ActivityLog` entries on all mutations.

## Considered options

1. **External scheduler/queue + official `aws-sdk-go-v2`:** Adds significant dependency weight, build time, and operational complexity for a self-hosted single-process daemon.
2. **Shelling out to system `cron` / `rclone` / `curl`:** Fragile across Linux, macOS, and Windows; breaks container/non-root portability and bypasses NaviServer's RBAC, audit trail, and live supervisor coordination.
3. **In-process pure-Go scheduler, plugin-SDK online backup quiesce hooks, pure-Go SigV4 `BackupStorageAdapter`, and async webhook dispatcher (selected):** Fits cleanly into the modular monolith, works identically across platforms and Docker, keeps binary size small, and is fully testable via deterministic Go unit tests and `httptest` mocks.

## Decision

Adopt option 3 across four cohesive subsystems for Fase 2:

### 1. Pure-Go 5-field cron scheduler with persisted SQLite task chains

- Implement a deterministic 5-field cron parser (`minute hour day-of-month month day-of-week`) and scheduler loop in `internal/scheduler/` using pure Go with no external runtime dependencies.
- Supported cron syntax: wildcards (`*`), steps (`*/n`), ranges (`a-b`), lists (`a,b`), stepped ranges (`a-b/n`), and standard presets (`@hourly`, `@daily`, `@weekly`).
- Persist `Schedule`, `ScheduleTask`, and `ScheduleRun` models in SQLite (`internal/domain/schedule.go`, `internal/storage/schedules.go`):
  - A `Schedule` belongs to a server (`server_id`), declares `cron_expression`, `enabled`, `only_when_online`, tracks `last_run_at`, `next_run_at`, `last_status` (`idle` | `running` | `success` | `failed`), and owns an ordered list of `ScheduleTask` entries (`sequence_order`).
  - Supported `ScheduleTask.action` types:
    - `send_command` — dispatches `payload` to the running server console.
    - `power_action` — executes `start`, `stop`, or `restart` via the supervisor.
    - `create_backup` — invokes the backup manager (using `payload` as optional backup label/name).
    - `delay` — waits for the configured number of seconds in `payload` (context-cancellable on shutdown).
  - Each task carries `continue_on_failure`; when `false`, a task error halts the chain and marks the `ScheduleRun` as `failed`.
  - When `only_when_online` is `true` and the server is offline at trigger time, the run records `status: "skipped"`.
- Support both scheduled (`trigger: "cron"`) and on-demand (`POST /servers/{id}/schedules/{scheduleId}/run`, `trigger: "manual"`, HTTP `202`) execution, wired into daemon startup and graceful shutdown in [`cmd/server/main.go`](../../../cmd/server/main.go).
- Protect all schedule endpoints with `schedules.manage` (or `admin`) and log CRUD and manual runs to `ActivityLog`.

### 2. Online backups via plugin-SDK quiesce hooks with guaranteed `defer` resume

- Lift the hard `srv.Status == "STOPPED"` block on manual, auto-backup, and scheduled backups.
- Extend `plugin-sdk` and the plugin host (`internal/plugins/host.go`, `internal/backup/plugins.go`) with two optional lifecycle hooks:
  - `PrepareOnlineBackup` — pauses/flushes live world writes before the core reads instance files.
  - `FinalizeOnlineBackup` — resumes live world writes after archiving completes.
- For running Minecraft Java servers (via the Java plugin hook or fallback console coordination), `PrepareOnlineBackup` issues `save-off` followed by `save-all flush`, and `FinalizeOnlineBackup` issues `save-on`.
- **Safety invariant:** Whenever `PrepareOnlineBackup` succeeds, the core registers `FinalizeOnlineBackup` (or fallback `save-on`) via Go `defer` immediately, guaranteeing that world saving is always re-enabled even if archiving fails, panics, or is cancelled mid-transfer.

### 3. Pure-Go AWS SigV4 `BackupStorageAdapter` (`local` + `s3`)

- Introduce a `BackupStorageAdapter` interface in `internal/backup/storage/` covering upload, download, delete, connectivity testing, and retention pruning:
  - `local.go` — default adapter preserving existing local `backups_path` disk storage behavior.
  - `s3.go` — pure-Go S3-compatible client built on `net/http`, `crypto/hmac`, and `crypto/sha256` implementing AWS Signature Version 4 (SigV4). Works with AWS S3, Cloudflare R2, MinIO, and Backblaze B2 without pulling in heavy cloud SDKs.
- Configuration supports `provider` (`local` | `s3`), `endpoint`, `region`, `bucket`, `prefix`, `access_key_id`, `secret_access_key`, and `use_path_style`.
- Add `storage_backend` (`local` | `s3`, defaulting to `local`) to the `Backup` domain and SQLite models so existing local backups remain fully backward-compatible while new archives record where they live.
- Expose admin-only endpoints `GET /settings/backup-storage`, `PUT /settings/backup-storage`, and `POST /settings/backup-storage/test`. `GET` returns `has_secret_key: bool` and **never** returns the raw `secret_access_key`; `PUT` preserves the existing stored secret when `secret_access_key` is omitted or empty.

### 4. Async HMAC-SHA256 + Discord Embed webhook dispatcher with bounded retries

- Implement an asynchronous event dispatcher in `internal/webhooks/` with SQLite persistence for `Webhook` and `WebhookDelivery` (`internal/domain/webhook.go`, `internal/storage/webhooks.go`).
- Support both global webhooks (`server_id == nil`, admin-only under `/webhooks*`) and server-scoped webhooks (`admin` or `settings.edit` under `/servers/{id}/webhooks*`).
- Supported event catalog:
  - `server.started`, `server.stopped`, `server.crashed`
  - `backup.completed`, `backup.failed`
  - `schedule.completed`, `schedule.failed`
  - `plugin.updated`
  - `auth.login_failed`
- Payload formatting and signing:
  - `format: "json"` — sends structured JSON payloads with `X-NaviServer-Event: <event>` and, when a secret is configured, `X-NaviServer-Signature-256: sha256=<hex>` computed via HMAC-SHA256 over the raw request body.
  - `format: "discord"` — formats notifications as Discord Embed payloads compatible with Discord webhook URLs.
- Reliability and bounds:
  - Dispatch occurs asynchronously on background worker goroutines so HTTP handlers and game lifecycle transitions never block on slow remote endpoints.
  - Network errors and `5xx` responses are retried up to **3 attempts** with bounded backoff; `4xx` client errors are not retried indefinitely. Every delivery attempt outcome is recorded in `WebhookDelivery` (`status_code`, `success`, `attempts`, `error_message`).
  - `GET` responses expose `has_secret: bool` and **never** return the raw `secret`; `PUT` preserves the existing secret when omitted/empty.
  - Graceful shutdown drains or cancels in-flight deliveries cleanly in [`cmd/server/main.go`](../../../cmd/server/main.go).

## Consequences

- **Benefits:** Full in-process automation (cron + chained tasks), zero-downtime online backups with safe quiesce/resume, off-host S3/R2/MinIO/B2 backup durability without SDK bloat, and real-time operational alerting (generic HMAC webhooks + Discord) — all inside the single-binary SQLite architecture.
- **Costs:** In-process cron scheduling runs only while the NaviServer daemon is active (missed runs during daemon downtime are not retroactively replayed); pure-Go SigV4 covers single-object put/get/delete/head operations rather than full multipart S3 uploads for extreme archive sizes; webhook delivery queues are bounded in memory and do not act as a persistent message broker across hard crashes.
- **Security boundary note:** S3 `secret_access_key` and webhook `secret` are stored locally in `manager.db` alongside other configuration secrets; operators must protect the config directory and database backups with restrictive permissions (`0600`/`0700`) and ensure webhook URLs point only to trusted destinations.

## Revisit when

- Backup archives routinely exceed single-PUT S3 object size limits (5 GiB) and require S3 multipart upload support.
- Operators require dead-letter queues, persistent retry replay across daemon restarts, or SSRF egress allowlists for multi-tenant webhook destinations.
- Envelope encryption or external KMS/vault integration is introduced for secrets at rest in `manager.db`.
