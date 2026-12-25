import {
  BarChart3,
  Clock3,
  Gauge,
  HardDrive,
  MemoryStick,
  Puzzle,
  RotateCcw,
  ScrollText,
  Settings2,
  Share2,
  Skull,
  Terminal,
  Webhook,
} from 'lucide-react';
import { Link, useNavigate } from 'react-router-dom';

import { type KeyboardEvent, Suspense, lazy, useEffect, useState } from 'react';

import { AuditLogsViewer } from '../components/audit/AuditLogsViewer';
import { PluginIcon } from '../components/plugins/PluginIcon';
import { PluginScreen } from '../components/plugins/PluginScreen';
import { SchemaForm } from '../components/plugins/SchemaForm';
import { ConsolePanel } from '../components/server-detail/ConsolePanel';
import { SchedulesPanel } from '../components/server-detail/SchedulesPanel';
import { ServerDetailHeader } from '../components/server-detail/ServerDetailHeader';
import { ServerDetailNavigation } from '../components/server-detail/ServerDetailNavigation';
import { ServerDetailShell } from '../components/server-detail/ServerDetailShell';
import { ServerMetricCard } from '../components/server-detail/ServerMetricCard';
import { ServerPlayitCard } from '../components/server-detail/ServerPlayitCard';
import ShareModal from '../components/server-detail/ShareModal';
import { Button } from '../components/ui/Button';
import { WebhooksPanel } from '../components/webhooks/WebhooksPanel';
import { useAuth } from '../context/AuthContext';
import { useConsole } from '../hooks/useConsole';
import { useModalDialog } from '../hooks/useModalDialog';
import { useContributions } from '../hooks/usePluginContributions';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { Server, ServerStats } from '../types';
import type { ConfigurationResult, ServerType } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';
import { hasServerPermission } from '../utils/permissions';
import { supportsCapabilities } from '../utils/pluginCapabilities';

const FileExplorer = lazy(
  () => import('../components/server-detail/FileExplorer'),
);

const humanizeType = (typeId?: string) =>
  typeId?.replace(/[._-]+/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()) ||
  'Server';

export default function PluginServerDetail({
  initialServer,
}: {
  initialServer: Server;
}) {
  const [server, setServer] = useState(initialServer);
  const [stats, setStats] = useState<ServerStats | null>(null);
  const [tab, setTab] = useState('overview');
  const [command, setCommand] = useState('');
  const [commandHistory, setCommandHistory] = useState<string[]>([]);
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [config, setConfig] = useState<ConfigurationResult | null>(null);
  const [serverType, setServerType] = useState<ServerType | null>(null);
  const navigate = useNavigate();
  const { showConfirm, modalDialog } = useModalDialog();
  const { user } = useAuth();
  const { t } = useTranslation();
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
  const canPower = hasServerPermission(
    server.permissions,
    'power.control',
    admin,
  );
  const canConsole = hasServerPermission(
    server.permissions,
    'console.read',
    admin,
  );
  const canConsoleWrite = hasServerPermission(
    server.permissions,
    'console.write',
    admin,
  );
  const canFiles = hasServerPermission(server.permissions, 'files.read', admin);
  const canManageLinks = hasServerPermission(
    server.permissions,
    'links.manage',
    admin,
  );
  const canManageSchedules = hasServerPermission(
    server.permissions,
    'schedules.manage',
    admin,
  );
  const canEditSettings = hasServerPermission(
    server.permissions,
    'settings.edit',
    admin,
  );
  const schema = config?.schema ?? serverType?.configuration ?? null;
  const typeName = serverType?.name ?? humanizeType(server.typeId);
  const iconPluginId =
    serverType?.pluginId ?? server.providerId ?? server.pluginId ?? '';
  const iconVersion = serverType?.pluginVersion ?? server.pluginVersion;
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
    let active = true;
    void pluginsApi
      .types()
      .then(({ data }) => {
        if (active) {
          setServerType(
            data.find(
              (type) =>
                type.typeId === server.typeId &&
                (type.pluginId === server.pluginId ||
                  type.providerId === server.providerId),
            ) ?? null,
          );
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [server.pluginId, server.providerId, server.typeId]);
  useEffect(() => {
    if (!admin) return;
    let active = true;
    void pluginsApi
      .configuration(server.id)
      .then(({ data }) => {
        if (active) setConfig(data);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [admin, server.id]);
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
  const handleConsoleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowUp') {
      if (commandHistory.length === 0) return;
      event.preventDefault();
      const nextIndex = Math.min(historyIndex + 1, commandHistory.length - 1);
      setHistoryIndex(nextIndex);
      setCommand(commandHistory[commandHistory.length - 1 - nextIndex]);
    } else if (event.key === 'ArrowDown') {
      if (historyIndex === -1) return;
      event.preventDefault();
      const nextIndex = historyIndex - 1;
      setHistoryIndex(nextIndex);
      setCommand(
        nextIndex === -1
          ? ''
          : commandHistory[commandHistory.length - 1 - nextIndex],
      );
    }
  };
  const navigation = [
    {
      value: 'overview',
      label: t('serverTabs.overview'),
      icon: <BarChart3 size={16} />,
    },
    ...(caps?.console && canConsole
      ? [
          {
            value: 'console',
            label: t('serverTabs.console'),
            icon: <Terminal size={16} />,
          },
        ]
      : []),
    ...(caps?.files && canFiles
      ? [
          {
            value: 'files',
            label: t('serverTabs.files'),
            icon: <HardDrive size={16} />,
          },
        ]
      : []),
    ...(canEditSettings && schema
      ? [
          {
            value: 'configuration',
            label: t('serverTabs.configuration'),
            icon: <Settings2 size={16} />,
          },
        ]
      : []),
    ...(canManageSchedules
      ? [
          {
            value: 'schedules',
            label: t('serverTabs.schedules'),
            icon: <Clock3 size={16} />,
          },
        ]
      : []),
    ...(canEditSettings
      ? [
          {
            value: 'webhooks',
            label: t('serverTabs.webhooks'),
            icon: <Webhook size={16} />,
          },
        ]
      : []),
    {
      value: 'audit',
      label: t('serverTabs.auditLogs'),
      icon: <ScrollText size={16} />,
    },
    ...extensions.map((ui) => ({
      value: `extension:${ui.id}`,
      label: ui.title,
      icon: <Puzzle size={16} />,
    })),
  ];

  return (
    <ServerDetailShell
      header={
        <ServerDetailHeader
          server={server}
          subtitle={
            <>
              <span className="tw:font-semibold tw:text-text-main">
                {typeName}
              </span>
              <span>•</span>
              <span>{server.version}</span>
            </>
          }
          icon={
            <PluginIcon
              pluginId={iconPluginId}
              version={iconVersion}
              icon={serverType?.icon}
              name={typeName}
              className="tw:h-10 tw:w-10"
            />
          }
        >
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
              <Button
                variant="secondary"
                disabled={busy || server.status !== 'RUNNING'}
                onClick={() => void run(() => api.restartServer(server.id))}
              >
                <RotateCcw size={16} />
                Restart
              </Button>
              <Button
                variant="danger"
                disabled={
                  busy ||
                  server.status === 'STOPPED' ||
                  server.status === 'CREATING'
                }
                onClick={() => void run(() => api.killServer(server.id))}
              >
                <Skull size={16} />
                Kill
              </Button>
            </>
          )}
          {canManageLinks && (
            <Button variant="secondary" onClick={() => setShareOpen(true)}>
              <Share2 size={16} />
              Share
            </Button>
          )}
          {caps?.backups && (
            <Link
              className="tw:inline-flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:border tw:border-white/20 tw:bg-white/[0.02] tw:px-4 tw:py-2 tw:text-[0.9rem] tw:leading-[1.5] tw:font-semibold tw:text-text-main tw:no-underline tw:transition-all tw:duration-200 tw:hover:border-text-muted tw:hover:bg-white/5"
              to={`/servers/${server.id}/backups`}
            >
              Backups
            </Link>
          )}
          {admin && (
            <Button
              variant="danger"
              disabled={busy || server.status !== 'STOPPED'}
              onClick={() => {
                void showConfirm({
                  title: 'Delete Server',
                  message:
                    'Delete this server and its files? This action cannot be undone.',
                  confirmText: 'Delete',
                  variant: 'danger',
                }).then((confirmed) => {
                  if (!confirmed) return;
                  void run(async () => {
                    await api.deleteServer(server.id);
                    void navigate('/');
                  });
                });
              }}
            >
              Delete
            </Button>
          )}
        </ServerDetailHeader>
      }
      navigation={
        <ServerDetailNavigation
          active={tab}
          items={navigation}
          onSelect={setTab}
        />
      }
      contentClassName="tw:grid tw:content-start tw:gap-4"
    >
      {server.pluginAvailable === false && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-4 tw:py-3 tw:text-sm tw:text-amber-200"
        >
          Plugin unavailable. The game’s process state is independent; common
          controls remain available.
        </p>
      )}
      {error && (
        <p
          role="alert"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-4 tw:py-3 tw:text-sm tw:text-red-200"
        >
          {error}
        </p>
      )}
      {tab === 'overview' && (
        <div className="tw:grid tw:grid-cols-4 tw:gap-3 tw:max-[1024px]:grid-cols-2 tw:max-[640px]:grid-cols-1">
          <ServerMetricCard icon={<Gauge size={16} />} title="CPU Usage">
            {stats ? `${stats.cpu.toFixed(1)}%` : 'Unavailable'}
          </ServerMetricCard>
          <ServerMetricCard icon={<MemoryStick size={16} />} title="RAM Usage">
            {stats
              ? `${Math.round(stats.ram / 1024 / 1024)} MiB`
              : 'Unavailable'}
          </ServerMetricCard>
          <ServerMetricCard icon={<HardDrive size={16} />} title="Disk">
            {stats
              ? `${Math.round(stats.disk / 1024 / 1024)} MiB`
              : 'Unavailable'}
          </ServerMetricCard>
          {caps?.players && (
            <ServerMetricCard icon={<Puzzle size={16} />} title="Players">
              {stats
                ? `${stats.onlinePlayers} / ${stats.maxPlayers}`
                : 'Unavailable'}
            </ServerMetricCard>
          )}
          {caps?.metrics?.map((metric) => (
            <ServerMetricCard
              key={metric.id}
              icon={<Gauge size={16} />}
              title={metric.name}
            >
              {stats?.additional?.[metric.id] === undefined
                ? 'Unavailable'
                : `${String(stats.additional[metric.id])}${metric.unit ? ` ${metric.unit}` : ''}`}
            </ServerMetricCard>
          ))}
        </div>
      )}
      {tab === 'console' && caps?.console && canConsole && (
        <ConsolePanel
          command={command}
          connected={consoleState.isConnected}
          commandError={consoleState.commandError}
          logs={consoleState.logs}
          serverStatus={server.status}
          canWrite={canConsoleWrite}
          onCommandChange={setCommand}
          onKeyDown={handleConsoleKeyDown}
          onSubmit={(event) => {
            event.preventDefault();
            if (!canConsoleWrite) return;
            const trimmed = command.trim();
            if (!trimmed) return;
            consoleState.sendCommand(trimmed);
            setCommandHistory((previous) =>
              previous[previous.length - 1] === trimmed
                ? previous
                : [...previous, trimmed],
            );
            setHistoryIndex(-1);
            setCommand('');
          }}
        />
      )}
      {tab === 'files' && caps?.files && canFiles && (
        <Suspense
          fallback={
            <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4 tw:text-sm tw:text-text-muted">
              Loading files…
            </p>
          }
        >
          <FileExplorer serverId={server.id} />
        </Suspense>
      )}
      {tab === 'configuration' && canEditSettings && (
        <>
          {schema && config && (
            <form
              className="tw:grid tw:gap-4 tw:rounded-2xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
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
              <h2 className="tw:m-0 tw:text-lg tw:font-semibold">
                Configuration
              </h2>
              <SchemaForm
                schema={schema}
                value={config.configuration}
                onChange={(configuration) =>
                  setConfig({ ...config, configuration })
                }
                hiddenKeys={allocatedPortKeys}
              />
              <Button
                type="submit"
                className="tw:justify-self-start"
                disabled={busy || server.status !== 'STOPPED'}
              >
                Save configuration
              </Button>
            </form>
          )}
          <ServerPlayitCard server={server} canManage={canEditSettings} />
        </>
      )}
      {tab === 'schedules' && canManageSchedules && (
        <SchedulesPanel serverId={server.id} />
      )}
      {tab === 'webhooks' && canEditSettings && (
        <WebhooksPanel serverId={server.id} />
      )}
      {tab === 'audit' && <AuditLogsViewer serverId={server.id} />}
      {modalDialog}
      {shareOpen && (
        <ShareModal
          isOpen={shareOpen}
          onClose={() => setShareOpen(false)}
          serverId={server.id}
        />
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
    </ServerDetailShell>
  );
}
