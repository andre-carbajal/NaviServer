import { FileCode2 } from 'lucide-react';

import { useCallback, useEffect, useState } from 'react';

import { EggImporterModal } from '../components/plugins/EggImporterModal';
import { PluginIcon } from '../components/plugins/PluginIcon';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';
import { pluginsApi } from '../services/plugins';
import type { ConfigurationResult, PluginRecord } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';

const input =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-[0.95rem] tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary';
export default function Plugins() {
  const { user } = useAuth();
  const { t } = useTranslation();
  const [records, setRecords] = useState<PluginRecord[]>([]);
  const [repository, setRepository] = useState('');
  const [version, setVersion] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [eggImporterOpen, setEggImporterOpen] = useState(false);
  const load = useCallback(async () => {
    const inventory = await pluginsApi.list();
    setRecords(inventory.data);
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
    <section className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
        <h1 className="tw:m-0">{t('nav.plugins')}</h1>
        <Button variant="secondary" onClick={() => setEggImporterOpen(true)}>
          <FileCode2 size={16} />
          {t('eggImporter.button')}
        </Button>
      </div>
      <EggImporterModal
        isOpen={eggImporterOpen}
        onClose={() => setEggImporterOpen(false)}
      />
      {message && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-primary/35 tw:bg-primary/10 tw:px-4 tw:py-3 tw:text-sm tw:text-text-main"
        >
          {message}
        </p>
      )}
      <form
        className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
        onSubmit={(event) => {
          event.preventDefault();
          void action(() => pluginsApi.install(repository, version));
        }}
      >
        <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
          {t('plugins.installTitle')}
        </h2>
        <div className="tw:grid tw:grid-cols-2 tw:gap-4 tw:max-[769px]:grid-cols-1">
          <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-[0.9rem] tw:text-text-muted">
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
          <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-[0.9rem] tw:text-text-muted">
            {t('plugins.releaseTag')}
            <input
              className={input}
              value={version}
              onChange={(event) => setVersion(event.target.value)}
            />
          </label>
        </div>
        <Button type="submit" className="tw:self-start" disabled={busy}>
          {t('plugins.installButton')}
        </Button>
      </form>
      <div className="tw:grid tw:gap-4">
        {records.map((record) => (
          <PluginCard
            key={record.manifest.id}
            record={record}
            busy={busy}
            action={action}
          />
        ))}
        {!records.length && (
          <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted">
            {t('plugins.empty')}
          </p>
        )}
      </div>
    </section>
  );
}
function PluginCard({
  record,
  busy,
  action,
}: {
  record: PluginRecord;
  busy: boolean;
  action: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [auto, setAuto] = useState(record.updatePolicy.automatic);
  const [hours, setHours] = useState(record.updatePolicy.intervalHours);
  const [version, setVersion] = useState('');
  const [configuration, setConfiguration] =
    useState<ConfigurationResult | null>(null);
  const [configurationOpen, setConfigurationOpen] = useState(false);
  const hasConfiguration = !!record.manifest.pluginConfiguration;
  const toggleConfiguration = () => {
    if (configuration) {
      setConfigurationOpen(!configurationOpen);
      return;
    }
    void action(async () => {
      const response = await pluginsApi.pluginConfiguration(record.manifest.id);
      setConfiguration(response.data);
      setConfigurationOpen(true);
    });
  };
  return (
    <article className="tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
      <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-3 tw:text-lg tw:font-semibold">
        <PluginIcon
          key={`${record.manifest.id}/${record.manifest.version}/${record.manifest.icon}`}
          pluginId={record.manifest.id}
          version={record.manifest.version}
          icon={record.manifest.icon}
          name={record.manifest.name}
        />
        <span>
          {record.manifest.name}{' '}
          <small className="tw:ml-2 tw:rounded-md tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:text-xs tw:font-semibold tw:text-primary">
            {record.version}
          </small>
        </span>
      </h2>
      <p className="tw:m-0 tw:text-sm tw:text-text-muted">
        {record.source || t('plugins.bundled')} · {record.status}
      </p>
      <p className="tw:m-0 tw:text-sm tw:text-text-muted">
        {t('plugins.supportedHosts')}{' '}
        {record.manifest.platforms
          .map((platform) => `${platform.os}/${platform.arch}`)
          .join(', ')}
      </p>
      {record.deferred && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-lg tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-3.5 tw:py-2 tw:text-sm tw:text-[var(--badge-amber-text)]"
        >
          {t('plugins.updateDeferred')} {record.deferred}
        </p>
      )}
      {hasConfiguration && (
        <div className="tw:grid tw:gap-3">
          <Button
            variant="secondary"
            className="tw:justify-self-start"
            disabled={busy}
            onClick={toggleConfiguration}
          >
            {configurationOpen
              ? t('plugins.hideConfiguration')
              : t('plugins.configurePlugin')}
          </Button>
          {configurationOpen && configuration && (
            <form
              className="tw:grid tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/60 tw:p-4"
              onSubmit={(event) => {
                event.preventDefault();
                void action(async () => {
                  await pluginsApi.savePluginConfiguration(
                    record.manifest.id,
                    configuration.configuration,
                    configuration.revision,
                  );
                  setConfiguration(
                    (await pluginsApi.pluginConfiguration(record.manifest.id))
                      .data,
                  );
                });
              }}
            >
              <h3 className="tw:m-0 tw:text-base tw:font-semibold">
                {configuration.schema?.title ??
                  t('plugins.pluginConfiguration')}
              </h3>
              {configuration.schema?.description && (
                <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                  {configuration.schema.description}
                </p>
              )}
              <SchemaForm
                schema={
                  configuration.schema ?? record.manifest.pluginConfiguration!
                }
                value={configuration.configuration}
                onChange={(next) =>
                  setConfiguration({ ...configuration, configuration: next })
                }
              />
              <Button
                type="submit"
                className="tw:justify-self-start"
                disabled={busy}
              >
                {t('plugins.saveConfiguration')}
              </Button>
            </form>
          )}
        </div>
      )}
      <form
        className="tw:flex tw:flex-wrap tw:items-end tw:gap-4 tw:border-t tw:border-border tw:pt-4"
        onSubmit={(event) => {
          event.preventDefault();
          void action(() => pluginsApi.policy(record.manifest.id, auto, hours));
        }}
      >
        <label className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
          <input
            type="checkbox"
            className="tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:accent-primary"
            checked={auto}
            onChange={(event) => setAuto(event.target.checked)}
          />
          <span>{t('plugins.autoUpdates')}</span>
        </label>
        <label className="tw:flex tw:flex-col tw:gap-1.5 tw:text-xs tw:text-text-muted">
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
        <Button type="submit" disabled={busy}>
          {t('plugins.savePolicy')}
        </Button>
      </form>
      <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
        <input
          className={`${input} tw:min-w-[220px] tw:flex-1`}
          aria-label={`Update version for ${record.manifest.name}`}
          placeholder={t('plugins.releaseTagPlaceholder')}
          value={version}
          onChange={(event) => setVersion(event.target.value)}
        />
        <Button
          disabled={busy || !record.source}
          onClick={() =>
            void action(() => pluginsApi.update(record.manifest.id, version))
          }
        >
          {t('plugins.update')}
        </Button>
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
          {t('plugins.remove')}
        </Button>
      </div>
      <p className="tw:m-0 tw:text-xs tw:text-text-muted">
        {t('plugins.footerHint')}
      </p>
    </article>
  );
}
