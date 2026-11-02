import { Link } from 'react-router-dom';

import { Suspense, lazy, useEffect, useState } from 'react';

import { PluginScreen } from '../components/plugins/PluginScreen';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { ConsolePanel } from '../components/server-detail/ConsolePanel';
import { Button } from '../components/ui/Button';
import { useAuth } from '../context/AuthContext';
import { useConsole } from '../hooks/useConsole';
import { useContributions } from '../hooks/usePluginContributions';
import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { Server, ServerStats } from '../types';
import type { ConfigurationResult, Schema } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';
import { supportsCapabilities } from '../utils/pluginCapabilities';

const FileExplorer = lazy(
  () => import('../components/server-detail/FileExplorer'),
);

export default function PluginServerDetail({
  initialServer,
}: {
  initialServer: Server;
}) {
  const [server, setServer] = useState(initialServer);
  const [stats, setStats] = useState<ServerStats | null>(null);
  const [tab, setTab] = useState('overview');
  const [command, setCommand] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [config, setConfig] = useState<ConfigurationResult | null>(null);
  const [schema, setSchema] = useState<Schema | null>(null);
  const { user } = useAuth();
  const consoleState = useConsole(
    server.capabilities?.console ? server.id : '',
  );
  const groups = useContributions();
  const group = groups.find(
    (group) => group.pluginId === (server.providerId ?? server.pluginId),
  );
  const extensions = (group?.ui ?? []).filter(
    (ui) =>
      ui.scope === 'server' &&
      (!ui.typeId || ui.typeId === server.typeId) &&
      supportsCapabilities(server.capabilities, ui.requiresCapabilities),
  );
  const recipe =
    server.recipeId && server.recipeVersion && server.recipeDigest
      ? {
          id: server.recipeId,
          version: server.recipeVersion,
          digest: server.recipeDigest,
        }
      : undefined;
  const caps = server.capabilities;
  const admin = user?.role === 'admin';
  const canPower = admin || server.permissions?.canControlPower;
  const canConsole = admin || server.permissions?.canViewConsole;
  const allocatedPortKeys =
    config?.portAllocations
      ?.map((allocation) => allocation.configKey)
      .filter((key): key is string => Boolean(key)) ?? [];
  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const response = await api.getServer(initialServer.id);
        if (!active) return;
        setServer(response.data);
        try {
          const stats = await api.getServerStats(initialServer.id);
          if (active) setStats(stats.data);
        } catch {
          if (active) setStats(null);
        }
      } catch {
        if (active) setError('Could not refresh server observations.');
      }
    };
    void load();
    const timer = window.setInterval(() => void load(), 2000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [initialServer.id]);
  useEffect(() => {
    if (!admin) return;
    let active = true;
    void Promise.all([pluginsApi.configuration(server.id), pluginsApi.types()])
      .then(([config, types]) => {
        if (active) {
          setConfig(config.data);
          setSchema(
            config.data.schema ??
              types.data.find(
                (type) =>
                  type.pluginId === server.pluginId &&
                  type.typeId === server.typeId,
              )?.configuration ??
              null,
          );
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [admin, server.id, server.pluginId, server.typeId]);
  async function run(fn: () => Promise<unknown>) {
    setBusy(true);
    setError('');
    try {
      await fn();
    } catch (error) {
      setError(getApiErrorMessage(error, 'Operation failed.'));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="tw:grid tw:gap-4 tw:p-5">
      <Link to="/">← Dashboard</Link>
      <h1>{server.name}</h1>
      <p>
        {server.typeId} · {server.version} · {server.status}
      </p>
      {server.pluginAvailable === false && (
        <p role="status">
          Plugin unavailable. The game’s process state is independent; common
          controls remain available.
        </p>
      )}
      {error && <p role="alert">{error}</p>}
      <div className="tw:flex tw:flex-wrap tw:gap-2">
        {canPower && (
          <>
            <Button
              disabled={busy || server.status !== 'STOPPED'}
              onClick={() => void run(() => api.startServer(server.id))}
            >
              Start
            </Button>
            <Button
              variant="secondary"
              disabled={busy || server.status !== 'RUNNING'}
              onClick={() => void run(() => api.stopServer(server.id))}
            >
              Stop
            </Button>
          </>
        )}
        {caps?.backups && (
          <Link to={`/servers/${server.id}/backups`}>Backups</Link>
        )}
        {admin && (
          <Button
            variant="danger"
            disabled={busy || server.status !== 'STOPPED'}
            onClick={() => {
              if (window.confirm('Delete this server and its files?'))
                void run(async () => {
                  await api.deleteServer(server.id);
                  window.location.assign('/');
                });
            }}
          >
            Delete
          </Button>
        )}
      </div>
      <nav className="tw:flex tw:flex-wrap tw:gap-2" aria-label="Server tabs">
        <Button variant="secondary" onClick={() => setTab('overview')}>
          Overview
        </Button>
        {caps?.console && canConsole && (
          <Button variant="secondary" onClick={() => setTab('console')}>
            Console
          </Button>
        )}
        {caps?.files && admin && (
          <Button variant="secondary" onClick={() => setTab('files')}>
            Files
          </Button>
        )}
        {admin && schema && (
          <Button variant="secondary" onClick={() => setTab('configuration')}>
            Configuration
          </Button>
        )}
        {extensions.map((ui) => (
          <Button
            key={ui.id}
            variant="secondary"
            onClick={() => setTab(`extension:${ui.id}`)}
          >
            {ui.title}
          </Button>
        ))}
      </nav>
      {tab === 'overview' && (
        <div className="tw:grid tw:gap-3">
          <p>
            CPU: {stats ? `${stats.cpu.toFixed(1)}%` : 'Unavailable'} · RAM:{' '}
            {stats
              ? `${Math.round(stats.ram / 1024 / 1024)} MiB`
              : 'Unavailable'}{' '}
            · Disk:{' '}
            {stats
              ? `${Math.round(stats.disk / 1024 / 1024)} MiB`
              : 'Unavailable'}
          </p>
          {caps?.players && (
            <p>
              Players: {stats?.onlinePlayers ?? 'Unavailable'} /{' '}
              {stats?.maxPlayers ?? 'Unavailable'}
            </p>
          )}
          {caps?.metrics?.map((metric) => (
            <p key={metric.id}>
              {metric.name}:{' '}
              {stats?.additional?.[metric.id] === undefined
                ? 'Unavailable'
                : String(stats.additional[metric.id])}{' '}
              {metric.unit}
            </p>
          ))}
        </div>
      )}
      {tab === 'console' && caps?.console && canConsole && (
        <ConsolePanel
          command={command}
          connected={consoleState.isConnected}
          logs={consoleState.logs}
          onCommandChange={setCommand}
          onKeyDown={() => {}}
          onSubmit={(event) => {
            event.preventDefault();
            consoleState.sendCommand(command);
            setCommand('');
          }}
        />
      )}
      {tab === 'files' && caps?.files && admin && (
        <Suspense fallback={<p>Loading files…</p>}>
          <FileExplorer serverId={server.id} />
        </Suspense>
      )}
      {tab === 'configuration' && admin && schema && config && (
        <form
          className="tw:grid tw:gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            void run(async () => {
              await pluginsApi.saveConfiguration(
                server.id,
                config.configuration,
                config.revision,
              );
              const response = await pluginsApi.configuration(server.id);
              setConfig(response.data);
            });
          }}
        >
          {!!config.portAllocations?.length && (
            <p className="tw:m-0 tw:text-sm tw:text-text-muted">
              NaviServer manages this server type&apos;s declared ports and
              overwrites mapped values. Dynamic ports are assigned automatically
              from the shared Settings range.
            </p>
          )}
          <SchemaForm
            schema={schema}
            value={config.configuration}
            onChange={(configuration) =>
              setConfig({ ...config, configuration })
            }
            hiddenKeys={allocatedPortKeys}
          />
          <Button type="submit" disabled={busy || server.status !== 'STOPPED'}>
            Save configuration
          </Button>
        </form>
      )}
      {extensions
        .filter((ui) => tab === `extension:${ui.id}`)
        .map(
          (ui) =>
            group && (
              <PluginScreen
                key={`${group.version}/${ui.id}`}
                pluginId={group.pluginId}
                version={group.version}
                contribution={ui}
                serverId={server.id}
                recipe={recipe}
              />
            ),
        )}
    </section>
  );
}
