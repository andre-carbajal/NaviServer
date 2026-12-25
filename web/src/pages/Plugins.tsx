import {
  AlertTriangle,
  BadgeCheck,
  CheckCircle2,
  Download,
  Layers,
  Lock,
  PackagePlus,
  RefreshCw,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react';

import { useCallback, useEffect, useState } from 'react';

import { PluginIcon } from '../components/plugins/PluginIcon';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';
import { pluginsApi } from '../services/plugins';
import type {
  ConfigurationResult,
  OfficialPlugin,
  PluginRecord,
} from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';

const input =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary';

export default function Plugins() {
  const { user } = useAuth();
  const { t } = useTranslation();
  const [records, setRecords] = useState<PluginRecord[]>([]);
  const [officialPlugins, setOfficialPlugins] = useState<OfficialPlugin[]>([]);
  const [repository, setRepository] = useState('');
  const [version, setVersion] = useState('');
  const [busy, setBusy] = useState(false);
  const [installingId, setInstallingId] = useState<string | null>(null);
  const [message, setMessage] = useState('');
  const load = useCallback(async () => {
    const [inventory, official] = await Promise.all([
      pluginsApi.list(),
      pluginsApi.listOfficial(),
    ]);
    setRecords(inventory.data);
    setOfficialPlugins(official.data);
  }, []);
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
  async function installOfficial(plugin: OfficialPlugin) {
    setInstallingId(plugin.id);
    try {
      await action(() => pluginsApi.install(plugin.repository, ''));
    } finally {
      setInstallingId(null);
    }
  }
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

      {/* Official Plugins */}
      <div className="tw:flex tw:flex-col tw:gap-3.5">
        <div className="tw:flex tw:flex-col tw:gap-1">
          <div className="tw:flex tw:items-center tw:gap-2">
            <BadgeCheck size={18} className="tw:text-primary" />
            <h2 className="tw:m-0 tw:text-base tw:font-semibold">
              {t('plugins.officialTitle')}
            </h2>
          </div>
          <p className="tw:m-0 tw:text-xs tw:text-text-muted">
            {t('plugins.officialDescription')}
          </p>
        </div>
        {officialPlugins.length > 0 ? (
          <div className="tw:grid tw:grid-cols-1 tw:gap-3.5 tw:lg:grid-cols-2">
            {officialPlugins.map((plugin) => (
              <OfficialPluginCard
                key={plugin.id}
                plugin={plugin}
                busy={busy}
                installing={installingId === plugin.id}
                onInstall={() => void installOfficial(plugin)}
              />
            ))}
          </div>
        ) : (
          <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted">
            {t('plugins.officialEmpty')}
          </p>
        )}
      </div>

      {/* Installed Plugins */}
      <div className="tw:flex tw:flex-col tw:gap-3.5">
        <div className="tw:flex tw:items-center tw:gap-2">
          <Layers size={18} className="tw:text-primary" />
          <h2 className="tw:m-0 tw:text-base tw:font-semibold">
            {t('plugins.installedTitle')}
          </h2>
        </div>
        <div className="tw:grid tw:gap-4">
          {records.map((record) => (
            <PluginCard
              key={record.manifest.id}
              record={record}
              busy={busy}
              action={action}
              onError={setMessage}
            />
          ))}
          {!records.length && (
            <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted">
              {t('plugins.empty')}
            </p>
          )}
        </div>
      </div>

      {/* Install Unofficial / Third-Party Plugin */}
      <form
        className="tw:flex tw:flex-col tw:gap-3.5 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
        onSubmit={(event) => {
          event.preventDefault();
          void action(() => pluginsApi.install(repository, version));
        }}
      >
        <div className="tw:flex tw:flex-col tw:gap-1">
          <div className="tw:flex tw:items-center tw:gap-2">
            <PackagePlus size={18} className="tw:text-primary" />
            <h2 className="tw:m-0 tw:text-base tw:font-semibold">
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
    </section>
  );
}

function OfficialPluginCard({
  plugin,
  busy,
  installing,
  onInstall,
}: {
  plugin: OfficialPlugin;
  busy: boolean;
  installing: boolean;
  onInstall: () => void;
}) {
  const { t } = useTranslation();
  return (
    <article className="tw:flex tw:flex-col tw:justify-between tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
      <div className="tw:flex tw:flex-col tw:gap-2">
        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
          <h3 className="tw:m-0 tw:text-base tw:font-semibold">
            {plugin.name}
          </h3>
          {plugin.installed && (
            <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-emerald-text)]">
              <CheckCircle2 size={12} aria-hidden="true" />
              {t('plugins.installedBadge')}
              {plugin.installedVersion && (
                <span className="tw:font-mono">{plugin.installedVersion}</span>
              )}
            </span>
          )}
          {plugin.required && (
            <span
              className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-bg-dark tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-text-muted"
              title={t('plugins.requiredHint')}
            >
              <Lock size={12} aria-hidden="true" />
              {t('plugins.required')}
            </span>
          )}
          {!plugin.installed && !plugin.compatible && (
            <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-amber-text)]">
              <AlertTriangle size={12} aria-hidden="true" />
              {t('plugins.unsupportedPlatform')}
            </span>
          )}
        </div>
        <p className="tw:m-0 tw:text-sm tw:text-text-muted">
          {plugin.description}
        </p>
        <p className="tw:m-0 tw:font-mono tw:text-xs tw:text-text-muted">
          {t('plugins.supportedHosts')}{' '}
          {plugin.platforms
            .map((platform) => `${platform.os}/${platform.arch}`)
            .join(', ')}
        </p>
      </div>

      {!plugin.installed && (
        <div className="tw:flex tw:items-center tw:justify-end">
          <Button
            disabled={busy || !plugin.compatible}
            onClick={onInstall}
            aria-label={`${t('plugins.officialInstall')} ${plugin.name}`}
          >
            <Download size={15} />
            {installing
              ? t('plugins.installing')
              : t('plugins.officialInstall')}
          </Button>
        </div>
      )}
    </article>
  );
}
function PluginCard({
  record,
  busy,
  action,
  onError,
}: {
  record: PluginRecord;
  busy: boolean;
  action: (fn: () => Promise<unknown>) => Promise<void>;
  onError: (msg: string) => void;
}) {
  const { t } = useTranslation();
  const [auto, setAuto] = useState(record.updatePolicy.automatic);
  const [hours, setHours] = useState(record.updatePolicy.intervalHours);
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
          <div className="tw:flex tw:h-11 tw:w-11 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-1.5">
            <PluginIcon
              key={`${record.manifest.id}/${record.manifest.version}/${record.manifest.icon}`}
              pluginId={record.manifest.id}
              version={record.manifest.version}
              icon={record.manifest.icon}
              name={record.manifest.name}
            />
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1.5">
            <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
              <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
                {record.manifest.name}
              </h2>
              <span className="tw:rounded-md tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:font-semibold tw:text-primary">
                {record.version}
              </span>
              <span className="tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-[var(--badge-emerald-text)]">
                {record.status}
              </span>
              {record.required && (
                <span
                  className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-border tw:bg-bg-dark tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-text-muted"
                  title={t('plugins.requiredHint')}
                >
                  <Lock size={12} aria-hidden="true" />
                  {t('plugins.required')}
                </span>
              )}
            </div>
            <p className="tw:m-0 tw:text-xs tw:text-text-muted">
              {record.source || t('plugins.bundled')}
            </p>
            <p className="tw:m-0 tw:font-mono tw:text-xs tw:text-text-muted">
              {t('plugins.supportedHosts')}{' '}
              {record.manifest.platforms
                .map((platform) => `${platform.os}/${platform.arch}`)
                .join(', ')}
            </p>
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
            <h3 className="tw:m-0 tw:text-sm tw:font-semibold tw:text-text-main">
              {configuration.schema?.title ?? t('plugins.pluginConfiguration')}
            </h3>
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

      <div className="tw:flex tw:flex-col tw:gap-3.5 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/40 tw:p-4">
        <form
          className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-4"
          onSubmit={(event) => {
            event.preventDefault();
            void action(() =>
              pluginsApi.policy(record.manifest.id, auto, hours),
            );
          }}
        >
          <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2.5 tw:text-sm tw:text-text-main">
            <input
              type="checkbox"
              checked={auto}
              onChange={(event) => setAuto(event.target.checked)}
            />
            <span>{t('plugins.autoUpdates')}</span>
          </label>
          <div className="tw:flex tw:flex-wrap tw:items-end tw:gap-2.5">
            <label className="tw:flex tw:flex-col tw:gap-1 tw:text-xs tw:text-text-muted">
              {t('plugins.checkInterval')}
              <input
                className={`${input} tw:w-28`}
                type="number"
                min={1}
                max={8760}
                value={hours}
                onChange={(event) => setHours(Number(event.target.value))}
              />
            </label>
            <Button type="submit" variant="secondary" disabled={busy}>
              {t('plugins.savePolicy')}
            </Button>
          </div>
        </form>

        <div className="tw:flex tw:flex-col tw:border-t tw:border-border/60 tw:pt-3.5">
          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
            <input
              className={`${input} tw:max-w-sm tw:min-w-[200px] tw:flex-1`}
              aria-label={`Update version for ${record.manifest.name}`}
              placeholder={t('plugins.releaseTagPlaceholder')}
              value={version}
              onChange={(event) => setVersion(event.target.value)}
            />
            <Button
              disabled={busy || !record.source}
              onClick={() =>
                void action(() =>
                  pluginsApi.update(record.manifest.id, version),
                )
              }
            >
              <RefreshCw size={15} />
              {t('plugins.update')}
            </Button>
          </div>
          <p className="tw:m-0 tw:mt-2 tw:w-full tw:text-xs tw:text-text-muted">
            {t('plugins.footerHint')}
          </p>
        </div>
      </div>
    </article>
  );
}
