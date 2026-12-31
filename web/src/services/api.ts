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
  PlayitBinaryStatus,
  PluginUpdateSettings,
  SFTPSettings,
  Schedule,
  ScheduleInput,
  ScheduleRun,
  Server,
  ServerSFTPInfo,
  ServerStats,
  ServerStatsHistoryResponse,
  ServerVersionOptionsResponse,
  ServerVersionUpdateResult,
  Tunnel,
  TwoFactorEnableResponse,
  TwoFactorSetupResponse,
  TwoFactorStatus,
  UpdateBackupStorageRequest,
  UpdateSFTPSettingsRequest,
  UploadStatusResponse,
  UploadTarget,
  User,
  UserSSHKey,
  Webhook,
  WebhookDelivery,
  WebhookInput,
} from '../types';
import type { ConsentRequirement, OperationAccepted } from '../types/plugins';
import { ApiError } from '../utils/apiError';
import {
  getClientEnv,
  resolveApiBaseUrl,
  resolveWsBaseUrl,
} from '../utils/apiUrls';

const clientEnv = getClientEnv();
export const API_BASE_URL = resolveApiBaseUrl(clientEnv, window.location);
export const WS_BASE_URL = resolveWsBaseUrl(API_BASE_URL, clientEnv);
const DEFAULT_TIMEOUT_MS = 5000;
const NETWORK_OUTAGE_GRACE_MS = 8000;
const UPLOAD_CHUNK_TIMEOUT_MS = 60000;
const UPLOAD_COMPLETE_TIMEOUT_MS = 30000;
const ADDON_SYNC_TIMEOUT_MS = 30000;
const ADDON_DOWNLOAD_TIMEOUT_MS = 300000;

export interface UploadProgressEvent {
  loaded: number;
  total?: number;
}

export interface ApiResponse<T = unknown> {
  data: T;
  status: number;
  statusText: string;
  headers: Record<string, string>;
}

export interface ApiRequestConfig {
  params?: object;
  headers?: Record<string, string>;
  timeout?: number;
  signal?: AbortSignal;
  responseType?: 'json' | 'text' | 'blob';
}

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

const markNetworkRecovered = () => {
  if (networkOutageStartedAt === null) return;
  const shouldAnnounceRecovery = networkErrorAnnounced;
  clearNetworkOutage();
  if (shouldAnnounceRecovery) {
    window.dispatchEvent(new CustomEvent('network-recovered'));
  }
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

const buildUrl = (path: string, params?: object): string => {
  const base = `${API_BASE_URL}${path}`;
  if (!params) return base;

  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null) {
      search.set(
        key,
        typeof value === 'string' ||
          typeof value === 'number' ||
          typeof value === 'boolean'
          ? String(value)
          : JSON.stringify(value),
      );
    }
  }
  const query = search.toString();
  return query ? `${base}?${query}` : base;
};

const headersToRecord = (headers: Headers): Record<string, string> => {
  const record: Record<string, string> = {};
  headers.forEach((value, key) => {
    record[key.toLowerCase()] = value;
  });
  return record;
};

const parseRawHeaderString = (rawHeaders: string): Record<string, string> => {
  const record: Record<string, string> = {};
  for (const line of rawHeaders.trim().split(/[\r\n]+/)) {
    if (!line) continue;
    const sep = line.indexOf(':');
    if (sep <= 0) continue;
    const key = line.slice(0, sep).trim().toLowerCase();
    const value = line.slice(sep + 1).trim();
    record[key] = value;
  }
  return record;
};

const parseTextOrJson = (text: string, contentType: string): unknown => {
  if (!text) return undefined;
  const trimmed = text.trim();
  if (
    contentType.includes('application/json') ||
    trimmed.startsWith('{') ||
    trimmed.startsWith('[')
  ) {
    try {
      return JSON.parse(text) as unknown;
    } catch {
      return text;
    }
  }
  return text;
};

const parseFetchResponseBody = async (
  response: Response,
  responseType: 'json' | 'text' | 'blob',
): Promise<unknown> => {
  if (responseType === 'blob' && response.ok) {
    return response.blob();
  }
  if (responseType === 'text' && response.ok) {
    return response.text();
  }
  const text = await response.text();
  const contentType = response.headers.get('content-type') ?? '';
  return parseTextOrJson(text, contentType);
};

const createCombinedSignal = (
  userSignal?: AbortSignal,
  timeoutMs = DEFAULT_TIMEOUT_MS,
): {
  signal?: AbortSignal;
  timeoutSignal?: AbortSignal;
  cleanup: () => void;
} => {
  const timeoutSignal =
    timeoutMs > 0 ? AbortSignal.timeout(timeoutMs) : undefined;
  if (!userSignal) {
    return { signal: timeoutSignal, timeoutSignal, cleanup: () => {} };
  }
  if (!timeoutSignal) {
    return { signal: userSignal, cleanup: () => {} };
  }
  if (typeof AbortSignal.any === 'function') {
    return {
      signal: AbortSignal.any([userSignal, timeoutSignal]),
      timeoutSignal,
      cleanup: () => {},
    };
  }
  const controller = new AbortController();
  const abortFromUser = () => controller.abort(userSignal.reason);
  const abortFromTimeout = () => controller.abort(timeoutSignal.reason);
  if (userSignal.aborted) {
    abortFromUser();
  } else if (timeoutSignal.aborted) {
    abortFromTimeout();
  } else {
    userSignal.addEventListener('abort', abortFromUser, { once: true });
    timeoutSignal.addEventListener('abort', abortFromTimeout, { once: true });
  }
  return {
    signal: controller.signal,
    timeoutSignal,
    cleanup: () => {
      userSignal.removeEventListener('abort', abortFromUser);
      timeoutSignal.removeEventListener('abort', abortFromTimeout);
    },
  };
};

const toFetchApiError = (
  err: unknown,
  userSignal: AbortSignal | undefined,
  timeoutSignal: AbortSignal | undefined,
  timeoutMs: number,
): ApiError => {
  if (userSignal?.aborted) {
    return new ApiError('Request canceled', 'ERR_CANCELED');
  }
  if (
    timeoutSignal?.aborted ||
    (err instanceof DOMException && err.name === 'TimeoutError')
  ) {
    return new ApiError(`timeout of ${timeoutMs}ms exceeded`, 'ECONNABORTED');
  }
  if (err instanceof DOMException && err.name === 'AbortError') {
    return new ApiError('Request canceled', 'ERR_CANCELED');
  }
  startNetworkOutage();
  const message = err instanceof Error ? err.message : 'Network Error';
  return new ApiError(message || 'Network Error', 'ERR_NETWORK');
};

async function request<T>(
  method: string,
  path: string,
  data?: unknown,
  config?: ApiRequestConfig,
): Promise<ApiResponse<T>> {
  const timeoutMs = config?.timeout ?? DEFAULT_TIMEOUT_MS;
  const responseType = config?.responseType ?? 'json';
  const url = buildUrl(path, config?.params);

  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...config?.headers,
  };

  let body: BodyInit | undefined;
  if (data !== undefined && data !== null) {
    if (data instanceof Blob || typeof data === 'string') {
      body = data;
    } else {
      body = JSON.stringify(data);
    }
  }

  const { signal, timeoutSignal, cleanup } = createCombinedSignal(
    config?.signal,
    timeoutMs,
  );

  let response: Response;
  try {
    response = await fetch(url, {
      method,
      headers,
      body,
      credentials: 'include',
      signal,
    });
  } catch (err) {
    throw toFetchApiError(err, config?.signal, timeoutSignal, timeoutMs);
  } finally {
    cleanup();
  }

  markNetworkRecovered();
  const parsedData = await parseFetchResponseBody(response, responseType);
  const responseHeaders = headersToRecord(response.headers);

  if (!response.ok) {
    throw new ApiError(
      `Request failed with status code ${response.status}`,
      'ERR_BAD_REQUEST',
      {
        data: parsedData,
        status: response.status,
        statusText: response.statusText,
        headers: responseHeaders,
      },
    );
  }

  return {
    data: parsedData as T,
    status: response.status,
    statusText: response.statusText,
    headers: responseHeaders,
  };
}

function uploadWithXhr<T>(
  path: string,
  body: Blob,
  config: {
    timeout: number;
    headers: Record<string, string>;
    onUploadProgress?: (progressEvent: UploadProgressEvent) => void;
    signal?: AbortSignal;
  },
): Promise<ApiResponse<T>> {
  if (config.signal?.aborted) {
    return Promise.reject(new ApiError('Request canceled', 'ERR_CANCELED'));
  }

  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', buildUrl(path));
    xhr.withCredentials = true;
    xhr.timeout = config.timeout;

    for (const [key, value] of Object.entries(config.headers)) {
      xhr.setRequestHeader(key, value);
    }

    const onAbortSignal = () => {
      xhr.abort();
    };
    const cleanup = () => {
      config.signal?.removeEventListener('abort', onAbortSignal);
    };

    if (config.signal) {
      config.signal.addEventListener('abort', onAbortSignal, { once: true });
    }

    if (config.onUploadProgress && xhr.upload) {
      xhr.upload.onprogress = (event) => {
        config.onUploadProgress?.({
          loaded: event.loaded,
          total: event.lengthComputable ? event.total : undefined,
        });
      };
    }

    xhr.onload = () => {
      cleanup();
      markNetworkRecovered();
      const responseHeaders = parseRawHeaderString(
        xhr.getAllResponseHeaders() ?? '',
      );
      const contentType = responseHeaders['content-type'] ?? '';
      const parsedData = parseTextOrJson(xhr.responseText ?? '', contentType);

      if (xhr.status >= 200 && xhr.status < 300) {
        resolve({
          data: parsedData as T,
          status: xhr.status,
          statusText: xhr.statusText,
          headers: responseHeaders,
        });
        return;
      }

      reject(
        new ApiError(
          `Request failed with status code ${xhr.status}`,
          'ERR_BAD_REQUEST',
          {
            data: parsedData,
            status: xhr.status,
            statusText: xhr.statusText,
            headers: responseHeaders,
          },
        ),
      );
    };

    xhr.onerror = () => {
      cleanup();
      startNetworkOutage();
      reject(new ApiError('Network Error', 'ERR_NETWORK'));
    };

    xhr.ontimeout = () => {
      cleanup();
      reject(
        new ApiError(`timeout of ${config.timeout}ms exceeded`, 'ECONNABORTED'),
      );
    };

    xhr.onabort = () => {
      cleanup();
      reject(new ApiError('Request canceled', 'ERR_CANCELED'));
    };

    xhr.send(body);
  });
}

export const apiInstance = {
  get: <T = unknown>(path: string, config?: ApiRequestConfig) =>
    request<T>('GET', path, undefined, config),
  post: <T = unknown>(
    path: string,
    data?: unknown,
    config?: ApiRequestConfig,
  ) => request<T>('POST', path, data, config),
  put: <T = unknown>(path: string, data?: unknown, config?: ApiRequestConfig) =>
    request<T>('PUT', path, data, config),
  delete: <T = unknown>(path: string, config?: ApiRequestConfig) =>
    request<T>('DELETE', path, undefined, config),
};

export const api = {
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
  updateServerAutoBackup: (
    id: string,
    data: {
      enabled: boolean;
      intervalValue: number;
      intervalUnit: 'minute' | 'hour' | 'day';
      maxBackups: number;
    },
  ) => apiInstance.put<Server>(`/servers/${id}/auto-backup`, data),
  getServerVersionOptions: (id: string, version?: string) =>
    apiInstance.get<ServerVersionOptionsResponse>(
      `/servers/${id}/version-options`,
      { params: version ? { version } : undefined },
    ),
  updateServerVersion: (
    id: string,
    data: {
      version: string;
      loaderVersion?: string;
      buildVersion?: string;
      installerVersion?: string;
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
  acceptConsent: (id: string) =>
    apiInstance.post(`/servers/${id}/consent`, { accepted: true }),
  getPluginConsentRequirements: (pluginId: string) =>
    apiInstance.get<ConsentRequirement[]>(
      `/plugins/${encodeURIComponent(pluginId)}/consent-requirements`,
    ),
  stopServer: (id: string) => apiInstance.post(`/servers/${id}/stop`),
  restartServer: (id: string) => apiInstance.post(`/servers/${id}/restart`),
  killServer: (id: string) => apiInstance.post(`/servers/${id}/kill`),
  getPortRange: () =>
    apiInstance.get<{ start: number; end: number }>('/settings/port-range'),
  updatePortRange: (data: { start: number; end: number }) =>
    apiInstance.put('/settings/port-range', data),
  getLogBufferSize: () =>
    apiInstance.get<{ log_buffer_size: number }>('/settings/log-buffer-size'),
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
  getPluginUpdateSettings: () =>
    apiInstance.get<PluginUpdateSettings>('/settings/plugin-updates'),
  updatePluginUpdateSettings: (data: PluginUpdateSettings) =>
    apiInstance.put<PluginUpdateSettings>('/settings/plugin-updates', data),
  getServerSFTPInfo: (serverId: string) =>
    apiInstance.get<ServerSFTPInfo>(
      `/servers/${encodeURIComponent(serverId)}/sftp-info`,
    ),
  listServerTunnels: (serverId: string) =>
    apiInstance.get<{ tunnels: Tunnel[] }>(
      `/servers/${encodeURIComponent(serverId)}/tunnels`,
    ),
  listPlayitAgents: () =>
    apiInstance.get<{ agents: PlayitAgent[] }>('/tunnels/agents'),
  startPlayitAgentClaim: () =>
    apiInstance.post<{ code: string; claim_url: string; status: string }>(
      '/tunnels/agents/claim',
      undefined,
      { timeout: 30000 },
    ),
  pollPlayitAgentClaim: (data: { code: string; name?: string }) =>
    apiInstance.post<{ status: string; linked: boolean; agent?: PlayitAgent }>(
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
    apiInstance.post<{ tunnel: Tunnel; restart_required?: boolean }>(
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
    onUploadProgress?: (progressEvent: UploadProgressEvent) => void,
    signal?: AbortSignal,
  ) =>
    uploadWithXhr<UploadStatusResponse>(`/uploads/${id}/chunk`, chunk, {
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
    apiInstance.get<string>(`/servers/${serverId}/files/content`, {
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
    apiInstance.get<Blob>(`/servers/${serverId}/files/download`, {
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
    apiInstance.post<LoginResponse>('/auth/setup', { username, password }),
  checkSetup: () => apiInstance.get<{ setup_needed: boolean }>('/auth/setup'),
  getMe: () => apiInstance.get<User>('/auth/me'),
  listUsers: () => apiInstance.get<User[]>('/users'),
  createUser: (data: { username: string; password?: string }) =>
    apiInstance.post<User>('/users', data),
  deleteUser: (id: string) => apiInstance.delete(`/users/${id}`),
  updatePassword: (id: string, password: string) =>
    apiInstance.put(`/users/${id}/password`, { password }),
  updatePermissions: (perms: Permission[]) =>
    apiInstance.put('/users/permissions', perms),
  getPermissions: (userId: string) =>
    apiInstance.get<Permission[]>(`/users/${userId}/permissions`),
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
