import { useCallback, useEffect, useState } from 'react';

import { PluginIcon } from '../components/plugins/PluginIcon';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { pluginsApi } from '../services/plugins';
import type { ConfigurationResult, PluginRecord } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';

const input =
  'tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:p-2 tw:text-text-main';
export default function Plugins() {
  const { user } = useAuth();
  const [records, setRecords] = useState<PluginRecord[]>([]);
  const [repository, setRepository] = useState('');
  const [version, setVersion] = useState('');
  const [trusted, setTrusted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const load = useCallback(async () => {
    const inventory = await pluginsApi.list();
    setRecords(inventory.data);
  }, []);
  useEffect(() => {
    if (user?.role === 'admin')
      void Promise.resolve()
        .then(load)
        .catch((error) =>
          setMessage(getApiErrorMessage(error, 'Could not load plugins.')),
        );
  }, [load, user?.role]);
  async function action(fn: () => Promise<unknown>) {
    setBusy(true);
    setMessage('');
    try {
      await fn();
      await load();
      setMessage('Operation completed.');
    } catch (error) {
      setMessage(getApiErrorMessage(error, 'Plugin operation failed.'));
    } finally {
      setBusy(false);
    }
  }
  if (user?.role !== 'admin')
    return <p role="alert">Plugin management requires an administrator.</p>;
  return (
    <section className="tw:grid tw:gap-5 tw:p-5">
      <h1>Plugins</h1>
      <p role="alert" className="tw:rounded tw:border tw:border-danger tw:p-3">
        Plugins execute code with the daemon’s permissions. They can access
        files, credentials and commands. Install only repositories and authors
        you trust. Checksums are not author verification.
      </p>
      {message && <p role="status">{message}</p>}
      <form
        className="tw:grid tw:gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          void action(() => pluginsApi.install(repository, version));
        }}
      >
        <h2>Install from GitHub Releases</h2>
        <label>
          Repository URL{' '}
          <input
            className={input}
            type="url"
            required
            placeholder="https://github.com/owner/plugin"
            value={repository}
            onChange={(event) => setRepository(event.target.value)}
          />
        </label>
        <label>
          Release tag (blank for latest stable){' '}
          <input
            className={input}
            value={version}
            onChange={(event) => setVersion(event.target.value)}
          />
        </label>
        <label>
          <input
            type="checkbox"
            checked={trusted}
            onChange={(event) => setTrusted(event.target.checked)}
          />{' '}
          I trust this plugin’s author and understand these permissions.
        </label>
        <Button type="submit" disabled={busy || !trusted}>
          Install plugin
        </Button>
      </form>
      <div className="tw:grid tw:gap-3">
        {records.map((record) => (
          <PluginCard
            key={record.manifest.id}
            record={record}
            busy={busy}
            action={action}
          />
        ))}
        {!records.length && <p>No plugins installed.</p>}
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
    <article className="tw:grid tw:gap-3 tw:rounded-lg tw:border tw:border-border tw:p-4">
      <h2 className="tw:flex tw:items-center tw:gap-3">
        <PluginIcon
          key={`${record.manifest.id}/${record.manifest.version}/${record.manifest.icon}`}
          pluginId={record.manifest.id}
          version={record.manifest.version}
          icon={record.manifest.icon}
          name={record.manifest.name}
        />
        <span>
          {record.manifest.name} <small>{record.version}</small>
        </span>
      </h2>
      <p>
        {record.source || 'Bundled plugin'} · {record.status}
      </p>
      <p>
        Supported hosts:{' '}
        {record.manifest.platforms
          .map((platform) => `${platform.os}/${platform.arch}`)
          .join(', ')}
      </p>
      {record.deferred && (
        <p role="status">Update deferred: {record.deferred}</p>
      )}
      {hasConfiguration && (
        <div className="tw:grid tw:gap-3">
          <Button
            variant="secondary"
            disabled={busy}
            onClick={toggleConfiguration}
          >
            {configurationOpen ? 'Hide configuration' : 'Configure plugin'}
          </Button>
          {configurationOpen && configuration && (
            <form
              className="tw:grid tw:gap-3 tw:rounded tw:border tw:border-border tw:p-3"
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
              <h3>{configuration.schema?.title ?? 'Plugin configuration'}</h3>
              {configuration.schema?.description && (
                <p>{configuration.schema.description}</p>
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
              <Button type="submit" disabled={busy}>
                Save configuration
              </Button>
            </form>
          )}
        </div>
      )}
      <form
        className="tw:flex tw:flex-wrap tw:items-center tw:gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          void action(() => pluginsApi.policy(record.manifest.id, auto, hours));
        }}
      >
        <label>
          <input
            type="checkbox"
            checked={auto}
            onChange={(event) => setAuto(event.target.checked)}
          />{' '}
          Automatic compatible stable updates
        </label>
        <label>
          Check interval (hours){' '}
          <input
            className={input}
            type="number"
            min={1}
            max={8760}
            value={hours}
            onChange={(event) => setHours(Number(event.target.value))}
          />
        </label>
        <Button type="submit" disabled={busy}>
          Save policy
        </Button>
      </form>
      <div className="tw:flex tw:flex-wrap tw:gap-2">
        <input
          className={input}
          aria-label={`Update version for ${record.manifest.name}`}
          placeholder="Release tag (latest if blank)"
          value={version}
          onChange={(event) => setVersion(event.target.value)}
        />
        <Button
          disabled={busy || !record.source}
          onClick={() =>
            void action(() => pluginsApi.update(record.manifest.id, version))
          }
        >
          Update
        </Button>
        <Button
          variant="danger"
          disabled={busy}
          onClick={() => {
            if (
              window.confirm(
                `Remove ${record.manifest.name}? Associated servers must be removed first. Game files are not removed by this action.`,
              )
            )
              void action(() => pluginsApi.remove(record.manifest.id));
          }}
        >
          Remove
        </Button>
      </div>
      <p className="tw:text-text-muted">
        Updates wait for all associated servers to stop. Removal is blocked
        while any associated server exists.
      </p>
    </article>
  );
}
