export interface Server {
  pluginId?: string;
  providerId?: string;
  typeId?: string;
  recipeId?: string;
  recipeVersion?: string;
  recipeDigest?: string;
  configurationRevision?: number;
  endpoints?: ServerEndpoint[];
  pluginAvailable?: boolean;
  capabilities?: import('./plugins').Capabilities;
  pluginUI?: import('./plugins').UIContribution[];
  pluginVersion?: string;
  id: string;
  name: string;
  version: string;
  loader: string;
  port: number;
  ram: number;
  status: 'STOPPED' | 'RUNNING' | 'STARTING' | 'STOPPING' | 'CREATING';
  customArgs?: string;
  autoBackupEnabled?: boolean;
  autoBackupIntervalValue?: number;
  autoBackupIntervalUnit?: 'minute' | 'hour' | 'day';
  autoBackupMaxBackups?: number;
  autoBackupLastRunAt?: string;
  progress?: number;
  progressMessage?: string;
  steps?: ProgressStep[];
  permissions?: Permission;
}

export interface ServerEndpoint {
  name: string;
  protocol: 'tcp' | 'udp';
  host?: string;
  port: number;
  portEnd?: number;
}

interface ProgressStep {
  label: string;
  state: 'pending' | 'running' | 'done' | 'failed';
  progress?: number;
}

export interface Backup {
  name: string;
  size: number;
  createdAt?: string;
  serverId?: string;
  serverName?: string;
  status?: 'CREATING' | 'READY' | 'ERROR';
  progress?: number;
  requestId?: string;
  progressMessage?: string;
  storage_backend?: 'local' | 's3';
}

type BackupStorageProvider = 'local' | 's3';

export interface BackupStorageConfig {
  provider: BackupStorageProvider;
  endpoint: string;
  region: string;
  bucket: string;
  prefix: string;
  access_key_id: string;
  has_secret_key: boolean;
  use_path_style: boolean;
}

export interface UpdateBackupStorageRequest {
  provider: BackupStorageProvider;
  endpoint: string;
  region: string;
  bucket: string;
  prefix: string;
  access_key_id: string;
  secret_access_key?: string;
  use_path_style: boolean;
}

export interface BackupStorageTestResponse {
  ok: boolean;
  message: string;
}

export type ScheduleTaskAction =
  'send_command' | 'power_action' | 'create_backup' | 'delay';

export type ScheduleStatus = 'idle' | 'running' | 'success' | 'failed';

export type ScheduleRunStatus = 'running' | 'success' | 'failed' | 'skipped';

type ScheduleRunTrigger = 'cron' | 'manual';

export interface ScheduleTask {
  id?: string;
  sequence_order: number;
  action: ScheduleTaskAction;
  payload: string;
  continue_on_failure: boolean;
}

export interface Schedule {
  id: string;
  server_id: string;
  name: string;
  cron_expression: string;
  enabled: boolean;
  only_when_online: boolean;
  last_run_at?: string | null;
  next_run_at?: string | null;
  last_status: ScheduleStatus;
  tasks: ScheduleTask[];
  created_at: string;
  updated_at: string;
}

export interface ScheduleInput {
  name: string;
  cron_expression: string;
  enabled: boolean;
  only_when_online: boolean;
  tasks: ScheduleTask[];
}

export interface ScheduleRun {
  id: string;
  schedule_id: string;
  server_id: string;
  status: ScheduleRunStatus;
  trigger: ScheduleRunTrigger;
  started_at: string;
  finished_at?: string | null;
  error_message?: string;
  tasks_executed: number;
}

export type WebhookFormat = 'json' | 'discord';

export type WebhookEvent =
  | 'server.started'
  | 'server.stopped'
  | 'server.crashed'
  | 'backup.completed'
  | 'backup.failed'
  | 'schedule.completed'
  | 'schedule.failed'
  | 'plugin.updated'
  | 'auth.login_failed';

export interface Webhook {
  id: string;
  server_id?: string | null;
  name: string;
  url: string;
  format: WebhookFormat;
  events: string[];
  enabled: boolean;
  has_secret: boolean;
  created_at: string;
  updated_at: string;
}

export interface WebhookInput {
  name: string;
  url: string;
  format: WebhookFormat;
  events: string[];
  enabled: boolean;
  secret?: string;
}

export interface WebhookDelivery {
  id: string;
  webhook_id: string;
  event: string;
  status_code: number;
  success: boolean;
  attempts: number;
  error_message?: string;
  created_at: string;
}

export interface ServerStats {
  additional?: Record<string, unknown>;
  pluginAvailable?: boolean;
  cpu: number;
  ram: number;
  disk: number;
  onlinePlayers: number;
  maxPlayers: number;
  uptimeSeconds: number;
  players: PlayerInfo[];
}

export interface ServerStatsSample {
  timestamp: string;
  cpu_percent: number;
  memory_bytes: number;
  disk_bytes: number;
  players_online: number;
  players_max: number;
}

export interface ServerStatsHistoryResponse {
  samples: ServerStatsSample[];
}

export interface PlayerInfo {
  name: string;
  id: string;
}

export type PermissionKey =
  | 'console.read'
  | 'console.write'
  | 'power.control'
  | 'files.read'
  | 'files.write'
  | 'backups.read'
  | 'backups.manage'
  | 'addons.manage'
  | 'settings.edit'
  | 'schedules.manage'
  | 'links.manage';

export interface User {
  id: string;
  username: string;
  role: string;
  totp_enabled?: boolean;
}

export interface Permission {
  userId: string;
  serverId: string;
  canViewConsole: boolean;
  canControlPower: boolean;
  permissions?: PermissionKey[];
}

export interface TwoFactorStatus {
  enabled: boolean;
  recovery_codes_remaining: number;
}

export interface TwoFactorSetupResponse {
  secret: string;
  otpauth_url: string;
}

export interface TwoFactorEnableResponse {
  recovery_codes: string[];
}

export interface LoginResponse {
  user?: User;
  token?: string;
  requires_2fa?: boolean;
  challenge_token?: string;
}

export interface ActiveSession {
  id: string;
  user_agent: string;
  ip_address: string;
  created_at: string;
  last_used_at?: string;
  current: boolean;
}

export interface ApiKey {
  id: string;
  name: string;
  prefix: string;
  scopes: string[];
  expires_at?: string | null;
  last_used_at?: string | null;
  created_at: string;
}

export interface CreateApiKeyRequest {
  name: string;
  scopes: string[];
  expires_in_days?: number;
}

export interface CreateApiKeyResponse {
  api_key: ApiKey;
  key: string;
}

export interface UserSSHKey {
  id: string;
  user_id: string;
  name: string;
  public_key: string;
  fingerprint: string;
  last_used_at?: string | null;
  created_at: string;
}

export interface CreateUserSSHKeyRequest {
  name: string;
  public_key: string;
}

export interface SFTPSettings {
  enabled: boolean;
  bind_address: string;
  port: number;
  running: boolean;
  host_fingerprint: string;
}

export interface UpdateSFTPSettingsRequest {
  enabled: boolean;
  bind_address: string;
  port: number;
}

export interface ServerSFTPInfo {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  can_write: boolean;
  host_fingerprint: string;
}

export type TunnelProvider = 'playit';

export type TunnelStatus = 'stopped' | 'starting' | 'running' | 'error';

export interface Tunnel {
  id: string;
  name: string;
  provider: TunnelProvider;
  server_id?: string | null;
  agent_id?: string;
  playit_tunnel_id?: string;
  protocol?: string;
  binary_path?: string;
  local_port: number;
  hostname?: string;
  args?: string[];
  enabled: boolean;
  auto_start: boolean;
  has_secret: boolean;
  status: TunnelStatus;
  public_address?: string;
  last_error?: string;
  started_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface PlayitAgent {
  id: string;
  name: string;
  playit_agent_id?: string;
  has_secret: boolean;
  binary_path?: string;
  status: TunnelStatus;
  last_error?: string;
  started_at?: string | null;
  tunnels: Tunnel[];
  created_at: string;
  updated_at: string;
}

export interface PlayitAgentClaimPollRequest {
  code: string;
  name?: string;
}

export interface PlayitAgentClaimPollResponse {
  status: string;
  linked: boolean;
  agent?: PlayitAgent;
}

export interface TunnelInput {
  name: string;
  provider: TunnelProvider;
  server_id?: string | null;
  binary_path?: string;
  local_port: number;
  hostname?: string;
  args?: string[];
  enabled: boolean;
  auto_start: boolean;
  secret?: string;
}

export interface PlayitBinaryStatus {
  installed: boolean;
  binary_path?: string;
  platform_supported: boolean;
  os: string;
  arch: string;
}

export interface PlayitClaimSession {
  code: string;
  claim_url: string;
  status: string;
}

export interface PlayitClaimPollRequest {
  code: string;
  tunnel_id?: string;
  name?: string;
  server_id?: string;
  local_port?: number;
  auto_create_tunnel?: boolean;
  protocol?: string;
}

export interface PlayitClaimPollResponse {
  status: string;
  linked: boolean;
  public_address?: string;
  tunnel?: Tunnel;
  warning?: string;
}

export interface AuditLog {
  id: string;
  timestamp: string;
  actor_user_id?: string;
  actor_username?: string;
  actor_ip?: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  server_id?: string;
  metadata?: Record<string, unknown>;
}

export interface AuditLogQueryParams {
  limit?: number;
  offset?: number;
  action?: string;
  actor?: string;
  server_id?: string;
}

export interface AuditLogListResponse {
  logs: AuditLog[];
  total: number;
  limit: number;
  offset: number;
}

export interface FileEntry {
  name: string;
  path: string;
  isDirectory: boolean;
  size: number;
  lastModified: string;
}

type UploadKind = 'server-file' | 'backup' | 'server-icon';

type UploadStatus =
  | 'pending'
  | 'uploading'
  | 'ready'
  | 'processing'
  | 'completed'
  | 'error'
  | 'cancelled';

export interface UploadTarget {
  kind: UploadKind;
  serverId?: string;
  directoryPath?: string;
  relativePath?: string;
}

export interface UploadStatusResponse {
  id: string;
  clientId: string;
  kind: UploadKind;
  serverId?: string;
  filename: string;
  status: UploadStatus;
  receivedBytes: number;
  totalBytes: number;
  progress: number;
  message?: string;
  error?: string;
}

export interface ServerSettings {
  name: string;
  ram: number;
  customArgs: string;
  loader: string;
  version: string;
  javaVersion: number;
  requiredJavaVersion: number;
  gamemode: 'survival' | 'creative' | 'adventure' | 'spectator';
  difficulty: 'peaceful' | 'easy' | 'normal' | 'hard';
  motd: string;
  onlineMode: boolean;
  spawnProtection: number;
  pvp: boolean;
  allowFlight: boolean;
  enableCommandBlock: boolean;
  hardcore: boolean;
  whiteList?: boolean;
  enforceWhitelist?: boolean;
  maxPlayers: number;
  viewDistance: number;
  simulationDistance: number;
}

export type AddonSource = 'modrinth' | 'curseforge' | 'manual';

type AddonStatus = 'installed' | 'update_available' | 'unknown_source';

type AddonType = 'mod' | 'plugin';

export type AddonReleaseType = 'release' | 'beta' | 'alpha' | 'unknown';

interface AddonVersion {
  versionId: string;
  versionName: string;
  versionLabel: string;
  releaseType: AddonReleaseType;
  publishedAt?: string;
  downloadUrl: string;
  filename: string;
  source: AddonSource;
  fileId?: number;
}

interface AddonDependency {
  projectId: string;
  fileId?: number;
  name?: string;
  required: boolean;
  source: string;
  description?: string;
}

export interface Addon {
  id: string;
  name: string;
  fileName: string;
  path: string;
  iconUrl?: string;
  source: AddonSource;
  type: AddonType;
  status: AddonStatus;
  projectId?: string;
  projectSlug?: string;
  projectName?: string;
  projectUrl?: string;
  versionId?: string;
  versionName?: string;
  versionLabel?: string;
  releaseType?: AddonReleaseType;
  hashSha1?: string;
  hashSha512?: string;
  curseFingerprint?: number;
  size: number;
  modifiedAt: string;
  latest?: AddonVersion;
  missingDependencies?: AddonDependency[];
  disabled: boolean;
}

export interface AddonListResponse {
  addonType: AddonType;
  items: Addon[];
}

export interface AddonSearchResult {
  source: AddonSource;
  projectId: string;
  projectSlug?: string;
  projectName: string;
  authorName?: string;
  description?: string;
  projectUrl?: string;
  iconUrl?: string;
  downloads?: number;
  latest?: AddonVersion;
  versions?: AddonVersion[];
}

export interface AddonCategory {
  id: string;
  name: string;
  slug?: string;
}

export interface AddonCategoriesResponse {
  source: AddonSource;
  categories: AddonCategory[];
}

export interface AddonSearchResponse {
  items: AddonSearchResult[];
  hasMore: boolean;
  nextOffset: number;
}

export interface AddonVersionsResponse {
  versions: AddonVersion[];
}

export interface AddonInstallDependency {
  name: string;
  source: Exclude<AddonSource, 'manual'>;
  projectId: string;
  iconUrl?: string;
  versionId?: string;
  fileId?: number;
  versionLabel?: string;
  filename?: string;
}

export interface AddonInstallPreviewResponse {
  dependencies: AddonInstallDependency[];
}

export interface ServerVersionUpdateResult {
  backupName: string;
  restored: boolean;
  serverUpdated: boolean;
  version: string;
  reconciliationRequired?: boolean;
  addons?: {
    updated: Addon[];
    disabled: Addon[];
    failed: Array<{
      id: string;
      name?: string;
      reason: string;
    }>;
  } | null;
}
