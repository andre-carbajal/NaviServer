import {
  AlertTriangle,
  CheckCircle2,
  Download,
  Layers,
  Lock,
  PackagePlus,
  Puzzle,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react';

import { useCallback, useEffect, useMemo, useState } from 'react';

import { PlatformBadges } from '../components/plugins/PlatformBadges';
import { PluginIcon } from '../components/plugins/PluginIcon';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { INPUT_CLASS } from '../components/ui/FormField';
import { useAuth } from '../context/AuthContext';
import { useOptionalUploads } from '../context/UploadContext';
import { useTranslation } from '../i18n';
import { pluginsApi } from '../services/plugins';
import type {
  ConfigurationResult,
  OfficialPlugin,
  OfficialPluginPlatform,
  PluginRecord,
  PluginUpdateStatus,
} from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';

const input = INPUT_CLASS;

function useIsNarrowMobile(): boolean {
  const [narrow, setNarrow] = useState(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return false;
    }
    return window.matchMedia('(max-width: 480px)').matches;
  });

  useEffect(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return;
    }
    const mq = window.matchMedia('(max-width: 480px)');
    const onChange = (event: MediaQueryListEvent) => {
      setNarrow(event.matches);
    };
    setNarrow(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  return narrow;
}

type PluginFilter = 'all' | 'installed' | 'available' | 'updates';

type UnifiedPluginItem =
  | {
      kind: 'installed';
      id: string;
      name: string;
      description: string;
      source: string;
      platforms: OfficialPluginPlatform[];
      record: PluginRecord;
      updateStatus?: PluginUpdateStatus;
    }
  | {
      kind: 'available';
      id: string;
      name: string;
      description: string;
      source: string;
      official: OfficialPlugin;
    };

function mergePlatforms(
  ...groups: (OfficialPluginPlatform[] | undefined)[]
): OfficialPluginPlatform[] {
  const seen = new Set<string>();
  const merged: OfficialPluginPlatform[] = [];
  for (const group of groups) {
    if (!group) continue;
    for (const p of group) {
      const key = `${p.os}/${p.arch}`;
      if (!seen.has(key)) {
        seen.add(key);
        merged.push(p);
      }
    }
  }
  return merged;
}

function notifyPluginUpdatesChanged() {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('naviserver:plugin-updates-changed'));
  }
}

export default function Plugins() {
  const { user } = useAuth();
  const { t } = useTranslation();
  const isNarrowMobile = useIsNarrowMobile();
  const [records, setRecords] = useState<PluginRecord[]>([]);
  const [officialPlugins, setOfficialPlugins] = useState<OfficialPlugin[]>([]);
  const [updateStatuses, setUpdateStatuses] = useState<
    Record<string, PluginUpdateStatus>
  >({});
  const [repository, setRepository] = useState('');
  const [version, setVersion] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<PluginFilter>('all');
  const [busy, setBusy] = useState(false);
  const [checkingUpdates, setCheckingUpdates] = useState(false);
  const [installingId, setInstallingId] = useState<string | null>(null);
  const [message, setMessage] = useState('');
  const uploadContext = useOptionalUploads();
  const trackJob = uploadContext?.trackJob;
  const activeTrayJobs = uploadContext?.jobs ?? [];

  const applyUpdateStatuses = useCallback((list: PluginUpdateStatus[]) => {
    const next: Record<string, PluginUpdateStatus> = {};
    for (const item of list) {
      next[item.pluginId] = item;
    }
    setUpdateStatuses(next);
  }, []);

  const load = useCallback(async () => {
    const [inventory, official, cachedUpdates] = await Promise.all([
      pluginsApi.list(),
      pluginsApi.listOfficial(),
      pluginsApi
        .updates?.()
        .catch(() => ({ data: [] as PluginUpdateStatus[] })),
    ]);
    setRecords(inventory.data);
    setOfficialPlugins(official.data);
    applyUpdateStatuses(cachedUpdates?.data ?? []);
    notifyPluginUpdatesChanged();
  }, [applyUpdateStatuses]);

  useEffect(() => {
    if (user?.role === 'admin')
      void Promise.resolve()
        .then(load)
        .catch((error) =>
          setMessage(getApiErrorMessage(error, t('plugins.loadFailed'))),
        );
  }, [load, t, user?.role]);

  async function action(fn: () => Promise<unknown>) {
    setBusy(true);
    setMessage('');
    try {
      await fn();
      await load();
      setMessage(t('plugins.operationCompleted'));
    } catch (error) {
      setMessage(getApiErrorMessage(error, t('plugins.operationFailed')));
    } finally {
      setBusy(false);
    }
  }

  async function runTrackedPluginOp(
    kind: 'plugin-install' | 'plugin-update',
    displayName: string,
    call: (asyncMode: boolean) => Promise<{ data?: unknown }>,
  ) {
    if (!trackJob) {
      await action(() => call(false));
      return;
    }
    setMessage('');
    try {
      const response = await call(true);
      const payload = response?.data as
        { id?: string; status?: string } | undefined;
      if (payload?.id && payload.status === 'running') {
        trackJob({
          id: payload.id,
          kind,
          name: displayName,
          message:
            kind === 'plugin-update'
              ? 'Updating plugin...'
              : 'Installing plugin...',
          onSuccess: () => {
            void load().then(() => setMessage(t('plugins.operationCompleted')));
          },
          onError: (errMsg) => setMessage(errMsg),
        });
        return;
      }
      await load();
      setMessage(t('plugins.operationCompleted'));
    } catch (error) {
      setMessage(getApiErrorMessage(error, t('plugins.operationFailed')));
    }
  }

  async function installOfficial(plugin: OfficialPlugin) {
    setInstallingId(plugin.id);
    try {
      await runTrackedPluginOp('plugin-install', plugin.name, (asyncMode) =>
        asyncMode
          ? pluginsApi.install(plugin.repository, '', true)
          : pluginsApi.install(plugin.repository, ''),
      );
    } finally {
      setInstallingId(null);
    }
  }

  async function handleCheckUpdates() {
    setCheckingUpdates(true);
    setMessage('');
    try {
      const response = await pluginsApi.checkUpdates();
      const list = response.data ?? [];
      applyUpdateStatuses(list);
      notifyPluginUpdatesChanged();
      const availableCount = list.filter((item) => item.updateAvailable).length;
      setMessage(
        availableCount > 0
          ? t('plugins.updatesFoundCount', { count: availableCount })
          : t('plugins.updatesChecked'),
      );
    } catch (error) {
      setMessage(getApiErrorMessage(error, t('plugins.operationFailed')));
    } finally {
      setCheckingUpdates(false);
    }
  }

  const unifiedPlugins = useMemo<UnifiedPluginItem[]>(() => {
    const officialById = new Map<string, OfficialPlugin>();
    for (const item of officialPlugins) {
      officialById.set(item.id, item);
    }

    const items: UnifiedPluginItem[] = [];
    const seen = new Set<string>();

    for (const record of records) {
      const official = officialById.get(record.manifest.id);
      seen.add(record.manifest.id);
      items.push({
        kind: 'installed',
        id: record.manifest.id,
        name: record.manifest.name,
        description: official?.description ?? '',
        source: record.source || official?.repository || '',
        platforms: mergePlatforms(
          official?.platforms,
          record.manifest.platforms,
        ),
        record,
        updateStatus: updateStatuses[record.manifest.id],
      });
    }

    for (const official of officialPlugins) {
      if (official.installed || seen.has(official.id)) {
        continue;
      }
      items.push({
        kind: 'available',
        id: official.id,
        name: official.name,
        description: official.description,
        source: official.repository,
        official,
      });
    }

    return items;
  }, [officialPlugins, records, updateStatuses]);

  const updatesAvailableCount = useMemo(
    () =>
      unifiedPlugins.filter(
        (item) =>
          item.kind === 'installed' && item.updateStatus?.updateAvailable,
      ).length,
    [unifiedPlugins],
  );

  const filteredPlugins = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return unifiedPlugins.filter((item) => {
      if (statusFilter === 'installed' && item.kind !== 'installed') {
        return false;
      }
      if (statusFilter === 'available' && item.kind !== 'available') {
        return false;
      }
      if (
        statusFilter === 'updates' &&
        (item.kind !== 'installed' || !item.updateStatus?.updateAvailable)
      ) {
        return false;
      }
      if (!query) {
        return true;
      }
      return (
        item.name.toLowerCase().includes(query) ||
        item.id.toLowerCase().includes(query) ||
        item.description.toLowerCase().includes(query) ||
        item.source.toLowerCase().includes(query)
      );
    });
  }, [searchQuery, statusFilter, unifiedPlugins]);

  if (user?.role !== 'admin')
    return (
      <p
        role="alert"
        className="tw:m-0 tw:rounded-xl tw:border tw:border-danger/40 tw:bg-danger/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
      >
        {t('plugins.adminRequired')}
      </p>
    );

  return (
    <section className="tw:flex tw:flex-col tw:gap-6">
      <h1 className="tw:m-0">{t('nav.plugins')}</h1>
      {message && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-primary/35 tw:bg-primary/10 tw:px-4 tw:py-3 tw:text-sm tw:text-text-main"
        >
          {message}
        </p>
      )}

      {/* Install Third-Party Plugin */}
      <form
        className="tw:flex tw:flex-col tw:gap-3.5 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
        onSubmit={(event) => {
          event.preventDefault();
          void runTrackedPluginOp(
            'plugin-install',
            repository.trim() || 'Plugin',
            (asyncMode) =>
              asyncMode
                ? pluginsApi.install(repository, version, true)
                : pluginsApi.install(repository, version),
          );
        }}
      >
        <div className="tw:flex tw:flex-col tw:gap-1">
          <div className="tw:flex tw:items-center tw:gap-2">
            <PackagePlus size={18} className="tw:shrink-0 tw:text-primary" />
            <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
              {t('plugins.installTitle')}
            </h2>
          </div>
          <p className="tw:m-0 tw:text-xs tw:text-text-muted">
            {t('plugins.installThirdPartyDescription')}
          </p>
        </div>
        <div className="tw:grid tw:grid-cols-1 tw:items-end tw:gap-3 tw:md:grid-cols-[1fr_220px_auto]">
          <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
            {t('plugins.repoUrl')}
            <input
              className={input}
              type="url"
              required
              placeholder="https://github.com/owner/plugin"
              value={repository}
              onChange={(event) => setRepository(event.target.value)}
            />
          </label>
          <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:font-medium tw:text-text-muted">
            {t('plugins.releaseTag')}
            <input
              className={input}
              placeholder="v1.0.0"
              value={version}
              onChange={(event) => setVersion(event.target.value)}
            />
          </label>
          <Button type="submit" disabled={busy}>
            <Download size={15} />
            {t('plugins.installButton')}
          </Button>
        </div>
      </form>

      {/* Unified Plugins List */}
      <div className="tw:flex tw:flex-col tw:gap-4">
        <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:items-center tw:gap-2">
            <Layers size={18} className="tw:shrink-0 tw:text-primary" />
            <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
              {t('plugins.listTitle')}
            </h2>
          </div>
          <Button
            variant="secondary"
            disabled={busy || checkingUpdates || records.length === 0}
            onClick={() => void handleCheckUpdates()}
          >
            <RefreshCw
              size={15}
              className={checkingUpdates ? 'tw:animate-spin' : ''}
            />
            {checkingUpdates
              ? t('plugins.checkingUpdates')
              : t('plugins.checkUpdates')}
          </Button>
        </div>

        {/* Filter Bar */}
        <div className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:md:flex-row tw:md:items-center tw:md:justify-between">
          <div className="tw:relative tw:flex-1">
            <Search
              size={15}
              aria-hidden="true"
              className="tw:pointer-events-none tw:absolute tw:top-1/2 tw:left-3 tw:-translate-y-1/2 tw:text-text-muted"
            />
            <input
              className={`${input} tw:pl-9`}
              type="search"
              aria-label={t('plugins.searchPlaceholder')}
              placeholder={
                isNarrowMobile
                  ? t('plugins.searchPlaceholderShort')
                  : t('plugins.searchPlaceholder')
              }
              value={searchQuery}
              onChange={(event) => setSearchQuery(event.target.value)}
            />
          </div>
          <div
            className="tw:flex tw:flex-wrap tw:items-center tw:gap-1.5"
            role="group"
            aria-label={t('plugins.listTitle')}
          >
            {(
              [
                ['all', t('plugins.filterAll')],
                ['installed', t('plugins.filterInstalled')],
                ['available', t('plugins.filterAvailable')],
                ['updates', t('plugins.filterUpdates')],
              ] as const
            ).map(([key, label]) => {
              const active = statusFilter === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => setStatusFilter(key)}
                  aria-pressed={active}
                  className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:px-3 tw:py-1.5 tw:text-xs tw:font-semibold tw:transition-colors ${
                    active
                      ? 'tw:border-primary tw:bg-primary tw:text-white'
                      : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:bg-primary/10 tw:hover:text-text-main'
                  }`}
                >
                  <span>{label}</span>
                  {key === 'updates' && updatesAvailableCount > 0 && (
                    <span
                      className={`tw:rounded-full tw:px-1.5 tw:py-0.2 tw:text-[0.68rem] ${
                        active
                          ? 'tw:bg-white/20 tw:text-white'
                          : 'tw:bg-amber-500/20 tw:text-[var(--badge-amber-text)]'
                      }`}
                    >
                      {updatesAvailableCount}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        <div className="tw:grid tw:gap-4">
          {filteredPlugins.map((item) =>
            item.kind === 'installed' ? (
              <InstalledPluginCard
                key={item.id}
                record={item.record}
                description={item.description}
                platforms={item.platforms}
                updateStatus={item.updateStatus}
                busy={busy}
                activeJobProgress={
                  activeTrayJobs.find(
                    (job) =>
                      job.kind === 'plugin-update' &&
                      job.status === 'running' &&
                      job.name === item.record.manifest.name,
                  )?.progress
                }
                action={action}
                onUpdate={(targetVersion) =>
                  void runTrackedPluginOp(
                    'plugin-update',
                    item.record.manifest.name,
                    (asyncMode) =>
                      asyncMode
                        ? pluginsApi.update(
                            item.record.manifest.id,
                            targetVersion,
                            true,
                          )
                        : pluginsApi.update(
                            item.record.manifest.id,
                            targetVersion,
                          ),
                  )
                }
                onError={setMessage}
              />
            ) : (
              <AvailablePluginCard
                key={item.id}
                plugin={item.official}
                busy={busy}
                installing={
                  installingId === item.id ||
                  activeTrayJobs.some(
                    (job) =>
                      job.kind === 'plugin-install' &&
                      job.status === 'running' &&
                      job.name === item.official.name,
                  )
                }
                installingProgress={
                  activeTrayJobs.find(
                    (job) =>
                      job.kind === 'plugin-install' &&
                      job.status === 'running' &&
                      job.name === item.official.name,
                  )?.progress
                }
                onInstall={() => void installOfficial(item.official)}
              />
            ),
          )}
          {unifiedPlugins.length === 0 && (
            <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted">
              {t('plugins.empty')}
            </p>
          )}
          {unifiedPlugins.length > 0 && filteredPlugins.length === 0 && (
            <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted">
              {t('plugins.filterEmpty')}
            </p>
          )}
        </div>
      </div>
    </section>
  );
}

function AvailablePluginCard({
  plugin,
  busy,
  installing,
  installingProgress,
  onInstall,
}: {
  plugin: OfficialPlugin;
  busy: boolean;
  installing: boolean;
  installingProgress?: number;
  onInstall: () => void;
}) {
  const { t } = useTranslation();
  return (
    <article className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
      <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-4">
        <div className="tw:flex tw:min-w-0 tw:items-start tw:gap-3.5">
          <div className="tw:flex tw:h-11 tw:w-11 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-1.5 tw:text-text-muted">
            <Puzzle size={22} aria-hidden="true" />
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1.5">
            <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
              <h3 className="tw:m-0 tw:text-base tw:font-semibold">
                {plugin.name}
              </h3>
              {plugin.required && (
                <span
                  className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-text-muted"
                  title={t('plugins.requiredHint')}
                >
                  <Lock size={12} aria-hidden="true" />
                  {t('plugins.required')}
                </span>
              )}
              {!plugin.compatible && (
                <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-amber-text)]">
                  <AlertTriangle size={12} aria-hidden="true" />
                  {t('plugins.unsupportedPlatform')}
                </span>
              )}
            </div>
            {plugin.description && (
              <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                {plugin.description}
              </p>
            )}
            <p className="tw:m-0 tw:break-all tw:text-xs tw:text-text-muted">
              {plugin.repository}
            </p>
            <PlatformBadges platforms={plugin.platforms} />
          </div>
        </div>

        <div className="tw:flex tw:shrink-0 tw:items-center">
          <Button
            disabled={busy || installing || !plugin.compatible}
            onClick={onInstall}
            aria-label={`${t('plugins.officialInstall')} ${plugin.name}`}
          >
            <Download size={15} />
            {installing
              ? installingProgress !== undefined
                ? `${t('plugins.installing')} (${installingProgress}%)`
                : t('plugins.installing')
              : t('plugins.officialInstall')}
          </Button>
        </div>
      </div>
    </article>
  );
}

function InstalledPluginCard({
  record,
  description,
  platforms,
  updateStatus,
  busy,
  activeJobProgress,
  action,
  onUpdate,
  onError,
}: {
  record: PluginRecord;
  description: string;
  platforms: OfficialPluginPlatform[];
  updateStatus?: PluginUpdateStatus;
  busy: boolean;
  activeJobProgress?: number;
  action: (fn: () => Promise<unknown>) => Promise<void>;
  onUpdate: (version: string) => void;
  onError: (msg: string) => void;
}) {
  const { t } = useTranslation();
  const [version, setVersion] = useState('');
  const [configuration, setConfiguration] =
    useState<ConfigurationResult | null>(null);
  const [configurationOpen, setConfigurationOpen] = useState(false);
  const [loadingConfiguration, setLoadingConfiguration] = useState(false);
  const hasConfiguration = !!record.manifest.pluginConfiguration;

  const toggleConfiguration = () => {
    if (configuration) {
      setConfigurationOpen(!configurationOpen);
      return;
    }
    setLoadingConfiguration(true);
    void pluginsApi
      .pluginConfiguration(record.manifest.id)
      .then((response) => {
        setConfiguration(response.data);
        setConfigurationOpen(true);
      })
      .catch((error) => {
        onError(getApiErrorMessage(error, t('plugins.operationFailed')));
      })
      .finally(() => {
        setLoadingConfiguration(false);
      });
  };

  return (
    <article className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
      <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-4">
        <div className="tw:flex tw:min-w-0 tw:items-start tw:gap-3.5">
          <PluginIcon
            key={`${record.manifest.id}/${record.manifest.version}/${record.manifest.icon}`}
            pluginId={record.manifest.id}
            version={record.manifest.version}
            icon={record.manifest.icon}
            name={record.manifest.name}
            className="tw:h-11 tw:w-11 tw:rounded-xl tw:bg-[var(--bg-elevated)] tw:p-1.5"
          />
          <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1.5">
            <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
              <h3 className="tw:m-0 tw:text-base tw:font-semibold">
                {record.manifest.name}
              </h3>
              <span className="tw:rounded-md tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:font-semibold tw:text-primary">
                {record.version}
              </span>
              <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-emerald-text)]">
                <CheckCircle2 size={12} aria-hidden="true" />
                {record.status}
              </span>
              {record.required && (
                <span
                  className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-text-muted"
                  title={t('plugins.requiredHint')}
                >
                  <Lock size={12} aria-hidden="true" />
                  {t('plugins.required')}
                </span>
              )}
              {updateStatus?.updateAvailable && updateStatus.latestVersion && (
                <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-amber-400/35 tw:bg-amber-400/15 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-amber-text)]">
                  <AlertTriangle size={12} aria-hidden="true" />
                  {t('plugins.updateAvailableBadge')}{' '}
                  <span className="tw:font-mono">
                    {updateStatus.latestVersion}
                  </span>
                </span>
              )}
              {updateStatus?.checkedAt &&
                !updateStatus.updateAvailable &&
                !updateStatus.error && (
                  <span className="tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:text-text-muted">
                    {t('plugins.upToDate')}
                  </span>
                )}
            </div>
            {description && (
              <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                {description}
              </p>
            )}
            <p className="tw:m-0 tw:break-all tw:text-xs tw:text-text-muted">
              {record.source || t('plugins.bundled')}
            </p>
            <PlatformBadges platforms={platforms} />
          </div>
        </div>

        <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2">
          {hasConfiguration && (
            <Button
              variant="secondary"
              disabled={busy || loadingConfiguration}
              onClick={toggleConfiguration}
            >
              <SlidersHorizontal size={15} />
              {configurationOpen
                ? t('plugins.hideConfiguration')
                : t('plugins.configurePlugin')}
            </Button>
          )}
          {!record.required && (
            <Button
              variant="danger"
              disabled={busy}
              onClick={() => {
                if (
                  window.confirm(
                    t('plugins.removeConfirm', { name: record.manifest.name }),
                  )
                )
                  void action(() => pluginsApi.remove(record.manifest.id));
              }}
            >
              <Trash2 size={15} />
              {t('plugins.remove')}
            </Button>
          )}
        </div>
      </div>

      {record.deferred && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-3.5 tw:py-2 tw:text-sm tw:text-[var(--badge-amber-text)]"
        >
          {t('plugins.updateDeferred')} {record.deferred}
        </p>
      )}

      {hasConfiguration && configurationOpen && configuration && (
        <form
          className="tw:grid tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-4"
          onSubmit={(event) => {
            event.preventDefault();
            void action(async () => {
              await pluginsApi.savePluginConfiguration(
                record.manifest.id,
                configuration.configuration,
                configuration.revision,
              );
              setConfiguration(
                (await pluginsApi.pluginConfiguration(record.manifest.id)).data,
              );
            });
          }}
        >
          <div>
            <h4 className="tw:m-0 tw:text-sm tw:font-semibold tw:text-text-main">
              {configuration.schema?.title ?? t('plugins.pluginConfiguration')}
            </h4>
            {configuration.schema?.description && (
              <p className="tw:m-0 tw:mt-1 tw:text-xs tw:text-text-muted">
                {configuration.schema.description}
              </p>
            )}
          </div>
          <div className="tw:max-w-2xl">
            <SchemaForm
              schema={
                configuration.schema ?? record.manifest.pluginConfiguration!
              }
              value={configuration.configuration}
              onChange={(next) =>
                setConfiguration({ ...configuration, configuration: next })
              }
            />
          </div>
          <div>
            <Button type="submit" disabled={busy}>
              {t('plugins.saveConfiguration')}
            </Button>
          </div>
        </form>
      )}

      <div className="tw:flex tw:flex-col tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)]/40 tw:p-4">
        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
          <input
            className={`${input} tw:max-w-sm tw:min-w-[200px] tw:flex-1`}
            aria-label={`Update version for ${record.manifest.name}`}
            placeholder={
              updateStatus?.updateAvailable && updateStatus.latestVersion
                ? updateStatus.latestVersion
                : t('plugins.releaseTagPlaceholder')
            }
            value={version}
            onChange={(event) => setVersion(event.target.value)}
          />
          <Button
            disabled={busy || activeJobProgress !== undefined || !record.source}
            onClick={() =>
              onUpdate(
                version ||
                  (updateStatus?.updateAvailable
                    ? (updateStatus.latestVersion ?? '')
                    : ''),
              )
            }
          >
            <RefreshCw
              size={15}
              className={
                activeJobProgress !== undefined ? 'tw:animate-spin' : ''
              }
            />
            {activeJobProgress !== undefined
              ? `${t('plugins.update')} (${activeJobProgress}%)`
              : t('plugins.update')}
          </Button>
        </div>
        <p className="tw:m-0 tw:mt-2 tw:w-full tw:text-xs tw:text-text-muted">
          {t('plugins.footerHint')}
        </p>
      </div>
    </article>
  );
}
