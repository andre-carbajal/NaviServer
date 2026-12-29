import type {
  ConfigurationResult,
  ContributionGroup,
  OfficialPlugin,
  PluginJob,
  PluginRecord,
  PluginUpdateStatus,
  RecipeRef,
  ServerType,
} from '../types/plugins';
import { apiInstance } from './api';

export const pluginsApi = {
  list: () => apiInstance.get<PluginRecord[]>('/plugins'),
  listOfficial: () => apiInstance.get<OfficialPlugin[]>('/plugins/official'),
  updates: (id?: string) =>
    apiInstance.get<PluginUpdateStatus[]>('/plugins/updates', {
      params: id ? { id } : undefined,
    }),
  checkUpdates: (id?: string) =>
    apiInstance.post<PluginUpdateStatus[]>('/plugins/updates/check', null, {
      params: id ? { id } : undefined,
      timeout: 60000,
    }),
  install: (repository: string, version: string) =>
    apiInstance.post('/plugins', { repository, version }, { timeout: 300000 }),
  update: (id: string, version = '') =>
    apiInstance.post(
      `/plugins/${encodeURIComponent(id)}/update`,
      { version },
      { timeout: 300000 },
    ),
  remove: (id: string) =>
    apiInstance.delete(`/plugins/${encodeURIComponent(id)}`),
  policy: (id: string, auto: boolean, intervalHours: number) =>
    apiInstance.put(`/plugins/${encodeURIComponent(id)}/policy`, {
      auto,
      intervalHours,
    }),
  pluginConfiguration: (id: string) =>
    apiInstance.get<ConfigurationResult>(
      `/plugins/${encodeURIComponent(id)}/configuration`,
    ),
  savePluginConfiguration: (
    id: string,
    configuration: Record<string, unknown>,
    revision: number,
  ) =>
    apiInstance.put(`/plugins/${encodeURIComponent(id)}/configuration`, {
      configuration,
      revision,
    }),
  types: () => apiInstance.get<ServerType[]>('/server-types'),
  recipeTerms: (recipe: RecipeRef) =>
    apiInstance.get<
      { id: string; title: string; url: string; version: string }[]
    >(
      `/recipes/${encodeURIComponent(recipe.id)}/${encodeURIComponent(recipe.version)}/terms`,
      { params: { digest: recipe.digest } },
    ),
  contributions: () =>
    apiInstance.get<ContributionGroup[]>('/plugin-contributions'),
  create: (data: {
    name: string;
    pluginId: string;
    typeId: string;
    version: string;
    configuration: Record<string, unknown>;
    consent?: unknown[];
    recipe?: RecipeRef;
    requestId: string;
  }) =>
    apiInstance.post<{ id: string; status: 'running' }>(
      '/plugin-servers',
      data,
    ),
  job: (id: string) =>
    apiInstance.get<PluginJob>(`/plugin-jobs/${encodeURIComponent(id)}`),
  cancelJob: (id: string) =>
    apiInstance.delete(`/plugin-jobs/${encodeURIComponent(id)}`),
  configuration: (id: string) =>
    apiInstance.get<ConfigurationResult>(
      `/servers/${encodeURIComponent(id)}/configuration`,
    ),
  saveConfiguration: (
    id: string,
    configuration: Record<string, unknown>,
    revision: number,
  ) =>
    apiInstance.put(`/servers/${encodeURIComponent(id)}/configuration`, {
      configuration,
      revision,
    }),
  operation: (
    pluginId: string,
    pluginVersion: string,
    contributionId: string,
    resourcePath: string,
    serverId: string | undefined,
    method: string,
    params: unknown,
    recipe?: RecipeRef,
  ) =>
    apiInstance.post(`/plugins/${encodeURIComponent(pluginId)}/operations`, {
      pluginVersion,
      contributionId,
      resourcePath,
      serverId,
      method,
      params,
      recipe,
    }),
  asset: (id: string, version: string, path: string) =>
    apiInstance.get<string>(
      `/plugin-assets/${encodeURIComponent(id)}/${encodeURIComponent(version)}/${path.split('/').map(encodeURIComponent).join('/')}`,
      { responseType: 'text' },
    ),
  assetResource: (id: string, version: string, path: string) =>
    apiInstance.get<Blob>(
      `/plugin-assets/${encodeURIComponent(id)}/${encodeURIComponent(version)}/${path.split('/').map(encodeURIComponent).join('/')}`,
      { responseType: 'blob' },
    ),
};
