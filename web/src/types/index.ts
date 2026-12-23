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

export interface ProgressStep {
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
  two_factor_enabled?: boolean;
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

export interface AuditLog {
  id: string;
  actor?: string;
  actor_id?: string;
  actor_username?: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  server_id?: string;
  ip_address?: string;
  details?: string | Record<string, unknown>;
  metadata?: string | Record<string, unknown>;
  created_at: string;
}

export interface AuditLogQueryParams {
  limit?: number;
  offset?: number;
  action?: string;
  actor?: string;
  server_id?: string;
}

export interface AuditLogListResponse {
  items: AuditLog[];
  total?: number;
  limit?: number;
  offset?: number;
}

export interface FileEntry {
  name: string;
  path: string;
  isDirectory: boolean;
  size: number;
  lastModified: string;
}

export type UploadKind = 'server-file' | 'backup' | 'server-icon';

export type UploadStatus =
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
  maxPlayers: number;
  viewDistance: number;
  simulationDistance: number;
}

export type AddonSource = 'modrinth' | 'curseforge' | 'manual';

export type AddonStatus = 'installed' | 'update_available' | 'unknown_source';

export type AddonType = 'mod' | 'plugin';

export type AddonReleaseType = 'release' | 'beta' | 'alpha';

export interface AddonVersion {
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

export interface AddonDependency {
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
