import type { AxiosProgressEvent } from 'axios';
import axios from 'axios';

import type {
  ActiveSession,
  AddonCategoriesResponse,
  AddonInstallPreviewResponse,
  AddonListResponse,
  AddonSearchResponse,
  AddonVersionsResponse,
  ApiKey,
  AuditLog,
  AuditLogListResponse,
  AuditLogQueryParams,
  Backup,
  BackupStorageConfig,
  BackupStorageTestResponse,
  CreateApiKeyRequest,
  CreateApiKeyResponse,
  CreateUserSSHKeyRequest,
  FileEntry,
  LoginResponse,
  Permission,
  PlayitAgent,
  PlayitAgentClaimPollRequest,
  PlayitAgentClaimPollResponse,
  PlayitBinaryStatus,
  PlayitClaimPollRequest,
  PlayitClaimPollResponse,
  PlayitClaimSession,
  SFTPSettings,
  Schedule,
  ScheduleInput,
  ScheduleRun,
  Server,
  ServerSFTPInfo,
  ServerSettings,
  ServerStats,
  ServerStatsHistoryResponse,
  ServerVersionUpdateResult,
  Tunnel,
  TunnelInput,
  TwoFactorEnableResponse,
  TwoFactorSetupResponse,
  TwoFactorStatus,
  UpdateBackupStorageRequest,
  UpdateSFTPSettingsRequest,
  UploadStatusResponse,
  UploadTarget,
  UserSSHKey,
  Webhook,
  WebhookDelivery,
  WebhookInput,
} from '../types';
import type { OperationAccepted } from '../types/plugins';
import { resolveApiBaseUrl, resolveWsBaseUrl } from '../utils/apiUrls';

export const API_BASE_URL = resolveApiBaseUrl(import.meta.env, window.location);
export const WS_BASE_URL = resolveWsBaseUrl(API_BASE_URL, import.meta.env);
const NETWORK_OUTAGE_GRACE_MS = 8000;
const UPLOAD_CHUNK_TIMEOUT_MS = 60000;
const UPLOAD_COMPLETE_TIMEOUT_MS = 30000;
const ADDON_SYNC_TIMEOUT_MS = 30000;
const ADDON_DOWNLOAD_TIMEOUT_MS = 300000;

let networkOutageStartedAt: number | null = null;
let networkOutageTimer: number | null = null;
let networkErrorAnnounced = false;

const clearNetworkOutage = () => {
  if (networkOutageTimer !== null) {
    window.clearTimeout(networkOutageTimer);
  }
  networkOutageStartedAt = null;
  networkOutageTimer = null;
  networkErrorAnnounced = false;
};

const startNetworkOutage = () => {
  if (networkOutageStartedAt !== null) return;

  networkOutageStartedAt = Date.now();
  networkOutageTimer = window.setTimeout(() => {
    if (networkOutageStartedAt === null) return;
    networkErrorAnnounced = true;
    networkOutageTimer = null;
    window.dispatchEvent(
      new CustomEvent('network-error', {
        detail: {
          message: 'Backend unavailable. Make sure NaviServer is running.',
        },
      }),
    );
  }, NETWORK_OUTAGE_GRACE_MS);
};

export const apiInstance = axios.create({
  baseURL: API_BASE_URL,
  timeout: 5000,
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
});

apiInstance.interceptors.response.use(
  (response) => {
    if (networkOutageStartedAt !== null) {
      const shouldAnnounceRecovery = networkErrorAnnounced;
      clearNetworkOutage();
      if (shouldAnnounceRecovery) {
        window.dispatchEvent(new CustomEvent('network-recovered'));
      }
    }
    return response;
  },
  (error) => {
    if (error.code === 'ERR_NETWORK') {
      startNetworkOutage();
    }
    return Promise.reject(error);
  },
);

export const api = {
  getLoaders: () => apiInstance.get<string[]>('/loaders'),
  getLoaderVersions: (loader: string) =>
    apiInstance.get<string[]>(`/loaders/${loader}/versions`),
  getServers: () => apiInstance.get<Server[]>('/servers'),
  getServer: (id: string) => apiInstance.get<Server>(`/servers/${id}`),
  getServerStats: (id: string) =>
    apiInstance.get<ServerStats>(`/servers/${id}/stats`),
  getServerStatsHistory: (id: string) =>
    apiInstance.get<ServerStatsHistoryResponse>(
      `/servers/${encodeURIComponent(id)}/stats/history`,
    ),
  getAllServerStats: () =>
    apiInstance.get<Record<string, ServerStats>>('/servers-stats'),
  getServerIconUrl: (id: string) => `${API_BASE_URL}/servers/${id}/icon`,
  deleteServerIcon: (id: string) =>
    apiInstance.delete<{ deleted: boolean }>(`/servers/${id}/icon`),
  createServer: (data: {
    name: string;
    loader: string;
    version?: string;
    ram: number;
    requestId?: string;
    loaderOptions?: {
      mcVersion?: string;
      includeSnapshots?: boolean;
      includeUnstable?: boolean;
      buildVersion?: string;
      loaderVersion?: string;
      installerVersion?: string;
    };
  }) => apiInstance.post<Server>('/servers', data),
  getServerSettings: (id: string) =>
    apiInstance.get<ServerSettings>(`/servers/${id}/settings`),
  updateServerSettings: (id: string, data: ServerSettings) =>
    apiInstance.put(`/servers/${id}/settings`, data),
  updateServerAutoBackup: (
    id: string,
    data: {
      enabled: boolean;
      intervalValue: number;
      intervalUnit: 'minute' | 'hour' | 'day';
      maxBackups: number;
    },
  ) => apiInstance.put<Server>(`/servers/${id}/auto-backup`, data),
  getServerVersionOptions: (id: string) =>
    apiInstance.get<{ versions: string[] }>(`/servers/${id}/version-options`),
  updateServerVersion: (
    id: string,
    data: {
      version: string;
      includeDependencies?: boolean;
      requestId?: string;
    },
  ) =>
    apiInstance.post<ServerVersionUpdateResult | OperationAccepted>(
      `/servers/${id}/version-update`,
      data,
      { timeout: 300000 },
    ),
  deleteServer: (id: string) => apiInstance.delete(`/servers/${id}`),
  startServer: (id: string) => apiInstance.post(`/servers/${id}/start`),
  acceptJavaEULA: (id: string) =>
    apiInstance.post(`/servers/${id}/eula`, { accepted: true }),
  stopServer: (id: string) => apiInstance.post(`/servers/${id}/stop`),
  restartServer: (id: string) => apiInstance.post(`/servers/${id}/restart`),
  killServer: (id: string) => apiInstance.post(`/servers/${id}/kill`),
  getPortRange: () => apiInstance.get('/settings/port-range'),
  updatePortRange: (data: { start: number; end: number }) =>
    apiInstance.put('/settings/port-range', data),
  getLogBufferSize: () => apiInstance.get('/settings/log-buffer-size'),
  updateLogBufferSize: (data: { log_buffer_size: number }) =>
    apiInstance.put('/settings/log-buffer-size', data),
  getPublicIP: () =>
    apiInstance.get<{ public_ip: string }>('/settings/public-ip'),
  updatePublicIP: (data: { public_ip: string }) =>
    apiInstance.put('/settings/public-ip', data),
  getBackupStorage: () =>
    apiInstance.get<BackupStorageConfig>('/settings/backup-storage'),
  updateBackupStorage: (data: UpdateBackupStorageRequest) =>
    apiInstance.put<BackupStorageConfig>('/settings/backup-storage', data),
  testBackupStorage: (data?: UpdateBackupStorageRequest) =>
    apiInstance.post<BackupStorageTestResponse>(
      '/settings/backup-storage/test',
      data ?? {},
      { timeout: 15000 },
    ),
  getSFTPSettings: () => apiInstance.get<SFTPSettings>('/settings/sftp'),
  updateSFTPSettings: (data: UpdateSFTPSettingsRequest) =>
    apiInstance.put<SFTPSettings>('/settings/sftp', data),
  getServerSFTPInfo: (serverId: string) =>
    apiInstance.get<ServerSFTPInfo>(
      `/servers/${encodeURIComponent(serverId)}/sftp-info`,
    ),
  listTunnels: () => apiInstance.get<{ tunnels: Tunnel[] }>('/tunnels'),
  createTunnel: (data: TunnelInput) =>
    apiInstance.post<{ tunnel: Tunnel }>('/tunnels', data),
  updateTunnel: (id: string, data: TunnelInput) =>
    apiInstance.put<{ tunnel: Tunnel }>(
      `/tunnels/${encodeURIComponent(id)}`,
      data,
    ),
  deleteTunnel: (id: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/tunnels/${encodeURIComponent(id)}`,
    ),
  startTunnel: (id: string) =>
    apiInstance.post<{ tunnel: Tunnel }>(
      `/tunnels/${encodeURIComponent(id)}/start`,
    ),
  stopTunnel: (id: string) =>
    apiInstance.post<{ tunnel: Tunnel }>(
      `/tunnels/${encodeURIComponent(id)}/stop`,
    ),
  getTunnelLogs: (id: string) =>
    apiInstance.get<{ logs: string[] }>(
      `/tunnels/${encodeURIComponent(id)}/logs`,
    ),
  listServerTunnels: (serverId: string) =>
    apiInstance.get<{ tunnels: Tunnel[] }>(
      `/servers/${encodeURIComponent(serverId)}/tunnels`,
    ),
  listPlayitAgents: () =>
    apiInstance.get<{ agents: PlayitAgent[] }>('/tunnels/agents'),
  startPlayitAgentClaim: () =>
    apiInstance.post<PlayitClaimSession>('/tunnels/agents/claim', undefined, {
      timeout: 30000,
    }),
  pollPlayitAgentClaim: (data: PlayitAgentClaimPollRequest) =>
    apiInstance.post<PlayitAgentClaimPollResponse>(
      '/tunnels/agents/claim/poll',
      data,
      { timeout: 30000 },
    ),
  getPlayitAgentLogs: (id: string) =>
    apiInstance.get<{ logs: string[] }>(
      `/tunnels/agents/${encodeURIComponent(id)}/logs`,
    ),
  updatePlayitAgent: (id: string, name: string) =>
    apiInstance.put<{ agent: PlayitAgent }>(
      `/tunnels/agents/${encodeURIComponent(id)}`,
      { name },
    ),
  deletePlayitAgent: (id: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/tunnels/agents/${encodeURIComponent(id)}`,
      { timeout: 30000 },
    ),
  enableServerPlayit: (serverId: string, agentId: string, name?: string) =>
    apiInstance.post<{ tunnel: Tunnel }>(
      `/servers/${encodeURIComponent(serverId)}/playit`,
      {
        agent_id: agentId,
        ...(name?.trim() ? { name: name.trim() } : {}),
      },
      { timeout: 30000 },
    ),
  disableServerPlayit: (serverId: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/servers/${encodeURIComponent(serverId)}/playit`,
      { timeout: 30000 },
    ),
  getPlayitStatus: () =>
    apiInstance.get<PlayitBinaryStatus>('/tunnels/playit/status'),
  installPlayitBinary: () =>
    apiInstance.post<{ installed: boolean; binary_path: string }>(
      '/tunnels/playit/install',
    ),
  startPlayitClaim: () =>
    apiInstance.post<PlayitClaimSession>('/tunnels/playit/claim'),
  pollPlayitClaim: (data: PlayitClaimPollRequest) =>
    apiInstance.post<PlayitClaimPollResponse>(
      '/tunnels/playit/claim/poll',
      data,
    ),
  listSchedules: (serverId: string) =>
    apiInstance.get<{ schedules: Schedule[] }>(
      `/servers/${encodeURIComponent(serverId)}/schedules`,
    ),
  createSchedule: (serverId: string, data: ScheduleInput) =>
    apiInstance.post<{ schedule: Schedule }>(
      `/servers/${encodeURIComponent(serverId)}/schedules`,
      data,
    ),
  updateSchedule: (serverId: string, scheduleId: string, data: ScheduleInput) =>
    apiInstance.put<{ schedule: Schedule }>(
      `/servers/${encodeURIComponent(serverId)}/schedules/${encodeURIComponent(scheduleId)}`,
      data,
    ),
  deleteSchedule: (serverId: string, scheduleId: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/servers/${encodeURIComponent(serverId)}/schedules/${encodeURIComponent(scheduleId)}`,
    ),
  runSchedule: (serverId: string, scheduleId: string) =>
    apiInstance.post<{ run: ScheduleRun }>(
      `/servers/${encodeURIComponent(serverId)}/schedules/${encodeURIComponent(scheduleId)}/run`,
    ),
  listScheduleRuns: (serverId: string, scheduleId: string) =>
    apiInstance.get<{ runs: ScheduleRun[] }>(
      `/servers/${encodeURIComponent(serverId)}/schedules/${encodeURIComponent(scheduleId)}/runs`,
    ),
  listWebhooks: () => apiInstance.get<{ webhooks: Webhook[] }>('/webhooks'),
  createWebhook: (data: WebhookInput) =>
    apiInstance.post<{ webhook: Webhook }>('/webhooks', data),
  updateWebhook: (id: string, data: WebhookInput) =>
    apiInstance.put<{ webhook: Webhook }>(
      `/webhooks/${encodeURIComponent(id)}`,
      data,
    ),
  deleteWebhook: (id: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/webhooks/${encodeURIComponent(id)}`,
    ),
  testWebhook: (id: string) =>
    apiInstance.post<{ delivery: WebhookDelivery }>(
      `/webhooks/${encodeURIComponent(id)}/test`,
      undefined,
      { timeout: 15000 },
    ),
  listWebhookDeliveries: (id: string) =>
    apiInstance.get<{ deliveries: WebhookDelivery[] }>(
      `/webhooks/${encodeURIComponent(id)}/deliveries`,
    ),
  listServerWebhooks: (serverId: string) =>
    apiInstance.get<{ webhooks: Webhook[] }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks`,
    ),
  createServerWebhook: (serverId: string, data: WebhookInput) =>
    apiInstance.post<{ webhook: Webhook }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks`,
      data,
    ),
  updateServerWebhook: (
    serverId: string,
    webhookId: string,
    data: WebhookInput,
  ) =>
    apiInstance.put<{ webhook: Webhook }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks/${encodeURIComponent(webhookId)}`,
      data,
    ),
  deleteServerWebhook: (serverId: string, webhookId: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks/${encodeURIComponent(webhookId)}`,
    ),
  testServerWebhook: (serverId: string, webhookId: string) =>
    apiInstance.post<{ delivery: WebhookDelivery }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks/${encodeURIComponent(webhookId)}/test`,
      undefined,
      { timeout: 15000 },
    ),
  listServerWebhookDeliveries: (serverId: string, webhookId: string) =>
    apiInstance.get<{ deliveries: WebhookDelivery[] }>(
      `/servers/${encodeURIComponent(serverId)}/webhooks/${encodeURIComponent(webhookId)}/deliveries`,
    ),
  getNetworkInterfaces: () =>
    apiInstance.get<{ interfaces: string[] }>('/system/interfaces'),
  getSystemResources: () =>
    apiInstance.get<{ totalMemoryMb: number }>('/system/resources'),
  listBackups: (serverId: string) =>
    apiInstance.get<Backup[]>(`/servers/${serverId}/backups`),
  listAllBackups: () => apiInstance.get<Backup[]>('/backups'),
  createUpload: (
    data: {
      clientId: string;
      filename: string;
      totalBytes: number;
      contentType?: string;
      target: UploadTarget;
    },
    signal?: AbortSignal,
  ) =>
    apiInstance.post<UploadStatusResponse>(
      '/uploads',
      {
        clientId: data.clientId,
        filename: data.filename,
        totalBytes: data.totalBytes,
        contentType: data.contentType,
        ...data.target,
      },
      { signal },
    ),
  getUpload: (id: string, signal?: AbortSignal) =>
    apiInstance.get<UploadStatusResponse>(`/uploads/${id}`, { signal }),
  uploadChunk: (
    id: string,
    start: number,
    end: number,
    totalBytes: number,
    chunk: Blob,
    onUploadProgress?: (progressEvent: AxiosProgressEvent) => void,
    signal?: AbortSignal,
  ) =>
    apiInstance.put<UploadStatusResponse>(`/uploads/${id}/chunk`, chunk, {
      timeout: UPLOAD_CHUNK_TIMEOUT_MS,
      signal,
      headers: {
        'Content-Type': 'application/octet-stream',
        'Content-Range': `bytes ${start}-${end - 1}/${totalBytes}`,
      },
      onUploadProgress,
    }),
  completeUpload: (id: string, signal?: AbortSignal) =>
    apiInstance.post<UploadStatusResponse>(`/uploads/${id}/complete`, null, {
      timeout: UPLOAD_COMPLETE_TIMEOUT_MS,
      signal,
    }),
  cancelUpload: (id: string) => apiInstance.delete(`/uploads/${id}`),
  cancelUploadKeepAlive: (id: string) => {
    void fetch(`${API_BASE_URL}/uploads/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      credentials: 'include',
      keepalive: true,
    }).catch(() => undefined);
  },
  createBackup: (serverId: string, name?: string, requestId?: string) =>
    apiInstance.post<{
      status: string;
      id: string;
    }>(`/servers/${serverId}/backup`, { name, requestId }),
  deleteBackup: (backupName: string) =>
    apiInstance.delete(`/backups/${backupName}`),
  updateBackup: (backupName: string, serverId: string) =>
    apiInstance.put(`/backups/${backupName}`, { serverId }),
  getBackupDownloadUrl: (backupName: string) =>
    `${API_BASE_URL}/backups/${backupName}/download`,
  cancelBackupCreation: (requestId: string) =>
    apiInstance.delete(`/backups/progress/${requestId}`),
  restoreBackup: (
    backupName: string,
    data: {
      targetServerId?: string;
      newServerName?: string;
      newServerRam?: number;
      newServerLoader?: string;
      newServerVersion?: string;
    },
  ) => apiInstance.post(`/backups/${backupName}/restore`, data),
  checkUpdates: () =>
    apiInstance.get<{
      current_version: string;
      latest_version: string;
      update_available: boolean;
      release_url: string;
    }>('/updates'),
  getVersion: () => apiInstance.get<{ version: string }>('/version'),
  restartDaemon: () => apiInstance.post('/system/restart'),
  listFiles: (serverId: string, path: string) =>
    apiInstance.get<FileEntry[]>(`/servers/${serverId}/files`, {
      params: { path },
    }),
  getFileContent: (serverId: string, path: string) =>
    apiInstance.get(`/servers/${serverId}/files/content`, {
      params: { path },
      responseType: 'text',
    }),
  saveFileContent: (serverId: string, path: string, content: string) =>
    apiInstance.put(`/servers/${serverId}/files/content`, content, {
      params: { path },
      headers: { 'Content-Type': 'text/plain' },
    }),
  createDirectory: (serverId: string, path: string) =>
    apiInstance.post(`/servers/${serverId}/files/directory`, { path }),
  deleteFile: (serverId: string, path: string) =>
    apiInstance.delete(`/servers/${serverId}/files`, { params: { path } }),
  downloadFile: (serverId: string, path: string, archive = false) =>
    apiInstance.get(`/servers/${serverId}/files/download`, {
      params: { path, ...(archive ? { archive: 'true' } : {}) },
      responseType: 'blob',
    }),
  listAddons: (serverId: string) =>
    apiInstance.get<AddonListResponse>(`/servers/${serverId}/addons`, {
      timeout: ADDON_SYNC_TIMEOUT_MS,
    }),
  syncAddons: (serverId: string) =>
    apiInstance.post<AddonListResponse>(
      `/servers/${serverId}/addons/sync`,
      undefined,
      {
        timeout: ADDON_SYNC_TIMEOUT_MS,
      },
    ),
  getAddonCategories: (serverId: string, source: 'modrinth' | 'curseforge') =>
    apiInstance.get<AddonCategoriesResponse>(
      `/servers/${serverId}/addons/categories`,
      {
        params: { source },
        timeout: 30000,
      },
    ),
  searchAddons: (
    serverId: string,
    data: {
      query: string;
      source?: 'modrinth' | 'curseforge';
      offset?: number;
      limit?: number;
      gameVersion?: string;
      categories?: string[];
      releaseTypes?: string[];
    },
  ) =>
    apiInstance.post<AddonSearchResponse>(
      `/servers/${serverId}/addons/search`,
      data,
      {
        timeout: 30000,
      },
    ),
  getAddonVersions: (
    serverId: string,
    data: {
      source: 'modrinth' | 'curseforge';
      projectId: string;
      gameVersion?: string;
      releaseTypes?: string[];
    },
  ) =>
    apiInstance.post<AddonVersionsResponse>(
      `/servers/${serverId}/addons/versions`,
      data,
      {
        timeout: 30000,
      },
    ),
  previewAddonInstall: (
    serverId: string,
    data: {
      source: 'modrinth' | 'curseforge';
      projectId: string;
      versionId?: string;
      fileId?: number;
    },
  ) =>
    apiInstance.post<AddonInstallPreviewResponse>(
      `/servers/${serverId}/addons/install-preview`,
      data,
      {
        timeout: 30000,
      },
    ),
  installAddon: (
    serverId: string,
    data: {
      source: 'modrinth' | 'curseforge';
      projectId: string;
      versionId?: string;
      fileId?: number;
      includeDependencies?: boolean;
    },
  ) =>
    apiInstance.post(`/servers/${serverId}/addons/install`, data, {
      timeout: ADDON_DOWNLOAD_TIMEOUT_MS,
    }),
  updateAddon: (
    serverId: string,
    addonId: string,
    data?: {
      includeDependencies?: boolean;
    },
  ) =>
    apiInstance.post(
      `/servers/${serverId}/addons/${encodeURIComponent(addonId)}/update`,
      data,
      {
        timeout: ADDON_DOWNLOAD_TIMEOUT_MS,
      },
    ),
  setAddonDisabled: (
    serverId: string,
    addonId: string,
    data: {
      disabled: boolean;
    },
  ) =>
    apiInstance.post(
      `/servers/${serverId}/addons/${encodeURIComponent(addonId)}/disabled`,
      data,
    ),
  updateAllAddons: (
    serverId: string,
    data?: {
      includeDependencies?: boolean;
    },
  ) =>
    apiInstance.post(`/servers/${serverId}/addons/update-all`, data, {
      timeout: ADDON_DOWNLOAD_TIMEOUT_MS,
    }),
  deleteAddon: (serverId: string, addonId: string) =>
    apiInstance.delete(
      `/servers/${serverId}/addons/${encodeURIComponent(addonId)}`,
    ),
  login: (username: string, password: string) =>
    apiInstance.post<LoginResponse>('/auth/login', { username, password }),
  verify2FA: (challengeToken: string, code: string) =>
    apiInstance.post<LoginResponse>('/auth/2fa/verify', {
      challenge_token: challengeToken,
      code,
    }),
  get2FAStatus: () => apiInstance.get<TwoFactorStatus>('/auth/2fa/status'),
  setup2FA: () => apiInstance.post<TwoFactorSetupResponse>('/auth/2fa/setup'),
  enable2FA: (code: string) =>
    apiInstance.post<TwoFactorEnableResponse>('/auth/2fa/enable', { code }),
  disable2FA: (password: string, code: string) =>
    apiInstance.post('/auth/2fa/disable', { password, code }),
  listSessions: () => apiInstance.get<ActiveSession[]>('/auth/sessions'),
  revokeSession: (id: string) =>
    apiInstance.delete(`/auth/sessions/${encodeURIComponent(id)}`),
  listApiKeys: () => apiInstance.get<ApiKey[]>('/auth/api-keys'),
  createApiKey: (data: CreateApiKeyRequest) =>
    apiInstance.post<CreateApiKeyResponse>('/auth/api-keys', data),
  revokeApiKey: (id: string) =>
    apiInstance.delete(`/auth/api-keys/${encodeURIComponent(id)}`),
  listSSHKeys: () =>
    apiInstance.get<{ ssh_keys: UserSSHKey[] }>('/auth/ssh-keys'),
  createSSHKey: (data: CreateUserSSHKeyRequest) =>
    apiInstance.post<{ ssh_key: UserSSHKey }>('/auth/ssh-keys', data),
  deleteSSHKey: (id: string) =>
    apiInstance.delete<{ deleted: boolean }>(
      `/auth/ssh-keys/${encodeURIComponent(id)}`,
    ),
  listAuditLogs: (params?: AuditLogQueryParams) =>
    apiInstance.get<AuditLog[] | AuditLogListResponse>('/audit-logs', {
      params,
    }),
  listServerAuditLogs: (
    serverId: string,
    params?: Pick<AuditLogQueryParams, 'limit' | 'offset' | 'action'>,
  ) =>
    apiInstance.get<AuditLog[] | AuditLogListResponse>(
      `/servers/${encodeURIComponent(serverId)}/audit-logs`,
      { params },
    ),
  logout: () => apiInstance.post('/auth/logout'),
  setup: (username: string, password: string) =>
    apiInstance.post('/auth/setup', { username, password }),
  checkSetup: () => apiInstance.get<{ setup_needed: boolean }>('/auth/setup'),
  getMe: () => apiInstance.get('/auth/me'),
  listUsers: () => apiInstance.get('/users'),
  createUser: (data: { username: string; password?: string }) =>
    apiInstance.post('/users', data),
  deleteUser: (id: string) => apiInstance.delete(`/users/${id}`),
  updatePassword: (id: string, password: string) =>
    apiInstance.put(`/users/${id}/password`, { password }),
  updatePermissions: (perms: Permission[]) =>
    apiInstance.put('/users/permissions', perms),
  getPermissions: (userId: string) =>
    apiInstance.get(`/users/${userId}/permissions`),
  createPublicLink: (serverId: string) =>
    apiInstance.post<{
      token: string;
      serverId: string;
      action: string;
    }>('/public-links', { serverId }),
  getPublicLink: (serverId: string) =>
    apiInstance.get<{
      token: string;
      serverId: string;
      action: string;
    }>(`/servers/${serverId}/public-link`),
  deletePublicLink: (token: string) =>
    apiInstance.delete(`/public-links/${token}`),
  getPublicServerInfo: (token: string) =>
    apiInstance.get<{
      name: string;
      version: string;
      loader: string;
      status: string;
      id: string;
      tunnel_address?: string;
    }>(`/public-links/${token}`),
  accessPublicLink: (token: string, action: 'start' | 'stop') =>
    apiInstance.post(`/public-links/${token}/access`, { action }),
};
