import {
  BarChart3,
  Clock3,
  Gauge,
  HardDrive,
  LoaderCircle,
  MoreVertical,
  Package,
  Play,
  Puzzle,
  RotateCcw,
  ScrollText,
  Settings2,
  Share2,
  Skull,
  Square,
  Terminal,
  Users,
  Webhook,
} from 'lucide-react';
import { useNavigate } from 'react-router-dom';

import {
  type KeyboardEvent,
  type RefObject,
  Suspense,
  lazy,
  useCallback,
  useEffect,
  useRef,
  useState,
} from 'react';

import { AuditLogsViewer } from '../components/audit/AuditLogsViewer';
import { PluginIcon } from '../components/plugins/PluginIcon';
import { PluginScreen } from '../components/plugins/PluginScreen';
import AddonsPanel from '../components/server-detail/AddonsPanel';
import { ConsolePanel } from '../components/server-detail/ConsolePanel';
import { DeleteServerModal } from '../components/server-detail/DeleteServerModal';
import { PluginConfigurationTab } from '../components/server-detail/PluginConfigurationTab';
import { SchedulesPanel } from '../components/server-detail/SchedulesPanel';
import { ServerDetailHeader } from '../components/server-detail/ServerDetailHeader';
import { ServerDetailNavigation } from '../components/server-detail/ServerDetailNavigation';
import { ServerDetailShell } from '../components/server-detail/ServerDetailShell';
import { ServerMetricCard } from '../components/server-detail/ServerMetricCard';
import { ServerPerformanceTab } from '../components/server-detail/ServerPerformanceTab';
import ShareModal from '../components/server-detail/ShareModal';
import { Button } from '../components/ui/Button';
import { WebhooksPanel } from '../components/webhooks/WebhooksPanel';
import { useAuth } from '../context/AuthContext';
import { useConsole } from '../hooks/useConsole';
import { type ConfirmOptions, useModalDialog } from '../hooks/useModalDialog';
import { useContributions } from '../hooks/usePluginContributions';
import { useServerLifecycle } from '../hooks/useServerLifecycle';
import { useServerStats } from '../hooks/useServerStats';
import { useServerStatsHistory } from '../hooks/useServerStatsHistory';
import { type TranslateFn, useTranslation } from '../i18n';
import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { Server, ServerStats } from '../types';
import type {
  ConfigurationResult,
  ContributionGroup,
  RecipeRef,
  Schema,
  ServerType,
  UIContribution,
} from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';
import { hasServerPermission } from '../utils/permissions';
import { supportsCapabilities } from '../utils/pluginCapabilities';
import { getPowerControlState, formatServerLoaderLabel } from '../utils/serverDetail';

const FileExplorer = lazy(
  () => import('../components/server-detail/FileExplorer'),
);

const formatPlayerCountText = (
  status: Server['status'],
  isStatsOffline: boolean,
  stats: ServerStats,
  unavailableLabel: string,
) => {
  if (status !== 'RUNNING') return 'Offline';
  if (isStatsOffline) return unavailableLabel;
  return `${stats.onlinePlayers} / ${stats.maxPlayers}`;
};

const humanizeType = (typeId?: string) =>
  typeId?.replace(/[._-]+/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()) ||
  'Server';

const extensionIcon = (iconName?: string) => {
  if (iconName === 'users') return <Users size={16} />;
  return <Puzzle size={16} />;
};

const toNavigationItems = (
  extensions: UIContribution[],
  locale: string,
  slot: NonNullable<UIContribution['placement']>,
) =>
  extensions
    .filter((ui) => (ui.placement ?? 'end') === slot)
    .map((ui) => ({
      value: `extension:${ui.id}`,
      label: ui.titles?.[locale] || ui.title,
      icon: extensionIcon(ui.icon),
    }));

const buildServerNavigation = (
  t: TranslateFn,
  locale: string,
  flags: {
    showConsole: boolean;
    showFiles: boolean;
    showAddons: boolean;
    canManageSchedules: boolean;
    canEditSettings: boolean;
    showConfigTab: boolean;
  },
  extensions: UIContribution[],
) => [
  {
    value: 'overview',
    label: t('serverTabs.overview'),
    icon: <BarChart3 size={16} />,
  },
  ...toNavigationItems(extensions, locale, 'after:overview'),
  ...(flags.showConsole
    ? [
        {
          value: 'console',
          label: t('serverTabs.console'),
          icon: <Terminal size={16} />,
        },
      ]
    : []),
  ...toNavigationItems(extensions, locale, 'after:console'),
  ...(flags.showFiles
    ? [
        {
          value: 'files',
          label: t('serverTabs.files'),
          icon: <HardDrive size={16} />,
        },
      ]
    : []),
  ...toNavigationItems(extensions, locale, 'after:files'),
  ...(flags.showAddons
    ? [
        {
          value: 'addons',
          label: t('serverTabs.mods'),
          icon: <Package size={16} />,
        },
      ]
    : []),
  ...toNavigationItems(extensions, locale, 'after:addons'),
  ...(flags.canManageSchedules
    ? [
        {
          value: 'schedules',
          label: t('serverTabs.schedules'),
          icon: <Clock3 size={16} />,
        },
      ]
    : []),
  ...(flags.canEditSettings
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
  ...(flags.showConfigTab
    ? [
        {
          value: 'configuration',
          label: t('serverTabs.configuration'),
          icon: <Settings2 size={16} />,
        },
      ]
    : []),
  ...toNavigationItems(extensions, locale, 'end'),
];

const ServerExtraMetrics = ({
  stats,
  isStatsOffline,
  metrics,
}: {
  stats: ServerStats;
  isStatsOffline: boolean;
  metrics?: NonNullable<Server['capabilities']>['metrics'];
}) => (
  <>
    {metrics?.map((metric) => {
      const raw = stats.additional?.[metric.id];
      const valueText =
        isStatsOffline || raw === undefined
          ? 'Unavailable'
          : `${typeof raw === 'string' || typeof raw === 'number' || typeof raw === 'boolean' ? String(raw) : JSON.stringify(raw)}${metric.unit ? ` ${metric.unit}` : ''}`;
      return (
        <ServerMetricCard
          key={metric.id}
          icon={<Gauge size={16} />}
          title={metric.name}
        >
          {valueText}
        </ServerMetricCard>
      );
    })}
  </>
);

const ServerHeaderActions = ({
  server,
  canPower,
  canManageLinks,
  busy,
  powerAction,
  powerMenuRef,
  isPowerMenuOpen,
  onTogglePowerMenu,
  onStart,
  onStop,
  onRestart,
  onKill,
  onOpenShare,
}: {
  server: Server;
  canPower: boolean;
  canManageLinks: boolean;
  busy: boolean;
  powerAction: null | 'start' | 'stop' | 'restart' | 'kill';
  powerMenuRef: RefObject<HTMLDivElement | null>;
  isPowerMenuOpen: boolean;
  onTogglePowerMenu: () => void;
  onStart: () => void;
  onStop: () => void;
  onRestart: () => void;
  onKill: () => void;
  onOpenShare: () => void;
}) => {
  const powerControlState = getPowerControlState(server.status, powerAction);

  return (
    <>
      {canPower &&
        (server.status === 'STOPPED' ? (
          <Button
            className="tw:max-[1024px]:!h-12 tw:max-[1024px]:!flex-1 tw:max-[1024px]:!rounded-xl tw:max-[1024px]:!text-base tw:max-[1024px]:!font-semibold"
            disabled={busy}
            onClick={onStart}
          >
            {powerAction === 'start' ? (
              <LoaderCircle size={16} className="tw:animate-spin" />
            ) : (
              <Play size={16} />
            )}
            Start
          </Button>
        ) : (
          <div
            className="tw:relative tw:flex tw:items-center tw:gap-1.5 tw:max-[1024px]:flex-1"
            ref={powerMenuRef}
          >
            <Button
              variant="danger"
              className="tw:max-[1024px]:!h-12 tw:max-[1024px]:!flex-1 tw:max-[1024px]:!rounded-xl tw:max-[1024px]:!text-base tw:max-[1024px]:!font-semibold"
              disabled={powerControlState.stopDisabled}
              onClick={onStop}
            >
              {powerAction === 'stop' ? (
                <LoaderCircle size={16} className="tw:animate-spin" />
              ) : (
                <Square size={16} />
              )}
              Stop
            </Button>
            <button
              type="button"
              aria-label="More server actions"
              title="More server actions"
              className="tw:flex tw:h-[38px] tw:w-[38px] tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-border tw:bg-white/[0.03] tw:p-0 tw:text-text-muted tw:hover:bg-white/[0.06] tw:hover:text-text-main tw:disabled:cursor-not-allowed tw:disabled:opacity-55"
              onClick={onTogglePowerMenu}
              disabled={powerControlState.moreDisabled}
            >
              <MoreVertical size={16} />
            </button>
            {isPowerMenuOpen && (
              <div className="tw:absolute tw:right-0 tw:top-11 tw:z-10 tw:min-w-[140px] tw:overflow-hidden tw:rounded-[10px] tw:border tw:border-border tw:bg-bg-sidebar tw:shadow-[0_10px_30px_rgba(0,0,0,0.4)]">
                <button
                  type="button"
                  className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:px-3 tw:py-2.5 tw:text-left tw:text-text-main tw:hover:bg-white/[0.06] tw:disabled:cursor-not-allowed tw:disabled:text-text-muted tw:disabled:opacity-55"
                  onClick={onRestart}
                  disabled={powerControlState.restartDisabled}
                >
                  <RotateCcw size={15} /> Restart
                </button>
                <button
                  type="button"
                  className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:px-3 tw:py-2.5 tw:text-left tw:text-text-main tw:hover:bg-white/[0.06] tw:disabled:cursor-not-allowed tw:disabled:text-text-muted tw:disabled:opacity-55"
                  onClick={onKill}
                  disabled={powerControlState.killDisabled}
                >
                  <Skull size={15} /> Kill
                </button>
              </div>
            )}
          </div>
        ))}
      {canManageLinks && (
        <Button
          variant="secondary"
          onClick={onOpenShare}
          title="Create Public Link"
          aria-label="Share"
          className="tw:max-[1024px]:!h-12 tw:max-[1024px]:!w-12 tw:max-[1024px]:!min-w-12 tw:max-[1024px]:!shrink-0 tw:max-[1024px]:!rounded-xl tw:max-[1024px]:!p-0"
        >
          <Share2 size={16} />
        </Button>
      )}
    </>
  );
};

const ServerTabContent = ({
  tab,
  server,
  allocatedRamMb,
  stats,
  isStatsOffline,
  chartRange,
  onChartRangeChange,
  visibleHistory,
  rangeStart,
  rangeEnd,
  ramDomainMax,
  formatTimeTick,
  extraMetrics,
  caps,
  permissions,
  consoleProps,
  schema,
  config,
  onConfigChange,
  allocatedPortKeys,
  busy,
  supportsCustomIcon,
  serverIconVersion,
  onServerIconChanged,
  onRefreshServer,
  onOpenDeleteModal,
  showConfirm,
  extensions,
  group,
  recipe,
}: {
  tab: string;
  server: Server;
  allocatedRamMb?: number;
  stats: ServerStats;
  isStatsOffline: boolean;
  chartRange: ReturnType<typeof useServerStatsHistory>['chartRange'];
  onChartRangeChange: ReturnType<typeof useServerStatsHistory>['setChartRange'];
  visibleHistory: ReturnType<typeof useServerStatsHistory>['visibleHistory'];
  rangeStart: number;
  rangeEnd: number;
  ramDomainMax: number;
  formatTimeTick: (timestamp: number) => string;
  extraMetrics: React.ReactNode;
  caps: Server['capabilities'];
  permissions: {
    admin: boolean;
    canConsole: boolean;
    canConsoleWrite: boolean;
    canFiles: boolean;
    canManageSchedules: boolean;
    canEditSettings: boolean;
    showConfigTab: boolean;
  };
  consoleProps: {
    command: string;
    connected: boolean;
    commandError: string;
    logs: string[];
    onCommandChange: (value: string) => void;
    onKeyDown: (event: KeyboardEvent<HTMLInputElement>) => void;
    onSubmit: (event: React.FormEvent) => void;
  };
  schema: Schema | null;
  config: ConfigurationResult | null;
  onConfigChange: (next: ConfigurationResult | null) => void;
  allocatedPortKeys: string[];
  busy: boolean;
  supportsCustomIcon: boolean;
  serverIconVersion: number;
  onServerIconChanged: () => void;
  onRefreshServer: () => Promise<void>;
  onOpenDeleteModal: () => void;
  showConfirm: (options: ConfirmOptions) => Promise<boolean>;
  extensions: UIContribution[];
  group?: ContributionGroup;
  recipe?: RecipeRef;
}) => {
  if (tab === 'overview') {
    return (
      <ServerPerformanceTab
        server={server}
        allocatedRamMb={allocatedRamMb}
        stats={stats}
        isStatsOffline={isStatsOffline}
        chartRange={chartRange}
        onChartRangeChange={onChartRangeChange}
        visibleHistory={visibleHistory}
        rangeStart={rangeStart}
        rangeEnd={rangeEnd}
        ramDomainMax={ramDomainMax}
        formatTimeTick={formatTimeTick}
        extraMetrics={extraMetrics}
      />
    );
  }
  if (tab === 'console' && caps?.console && permissions.canConsole) {
    return (
      <ConsolePanel
        command={consoleProps.command}
        connected={consoleProps.connected}
        commandError={consoleProps.commandError}
        logs={consoleProps.logs}
        serverStatus={server.status}
        canWrite={permissions.canConsoleWrite}
        onCommandChange={consoleProps.onCommandChange}
        onKeyDown={consoleProps.onKeyDown}
        onSubmit={consoleProps.onSubmit}
      />
    );
  }
  if (tab === 'files' && caps?.files && permissions.canFiles) {
    return (
      <Suspense
        fallback={
          <p className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4 tw:text-sm tw:text-text-muted">
            Loading files…
          </p>
        }
      >
        <FileExplorer serverId={server.id} />
      </Suspense>
    );
  }
  if (tab === 'addons' && caps?.addons) {
    return (
      <AddonsPanel
        server={server}
        canManage={permissions.canEditSettings}
        confirmAction={(title, message, confirmText) =>
          showConfirm({ title, message, confirmText })
        }
      />
    );
  }
  if (tab === 'configuration' && permissions.showConfigTab) {
    return (
      <PluginConfigurationTab
        server={server}
        schema={schema}
        config={config}
        onConfigChange={onConfigChange}
        allocatedPortKeys={allocatedPortKeys}
        admin={permissions.admin}
        canEditSettings={permissions.canEditSettings}
        busy={busy}
        supportsCustomIcon={supportsCustomIcon}
        serverIconVersion={serverIconVersion}
        onServerIconChanged={onServerIconChanged}
        onRefreshServer={onRefreshServer}
        onOpenDeleteModal={onOpenDeleteModal}
      />
    );
  }
  if (tab === 'schedules' && permissions.canManageSchedules) {
    return <SchedulesPanel serverId={server.id} />;
  }
  if (tab === 'webhooks' && permissions.canEditSettings) {
    return <WebhooksPanel serverId={server.id} />;
  }
  if (tab === 'audit') {
    return <AuditLogsViewer serverId={server.id} />;
  }

  return (
    <>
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
    </>
  );
};

export default function PluginServerDetail({
  initialServer,
}: {
  initialServer: Server;
}) {
  const [server, setServer] = useState(initialServer);
  const [tab, setTab] = useState('overview');
  const [command, setCommand] = useState('');
  const [commandHistory, setCommandHistory] = useState<string[]>([]);
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [error, setError] = useState('');
  const [isPowerMenuOpen, setIsPowerMenuOpen] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false);
  const [deleteConfirmName, setDeleteConfirmName] = useState('');
  const [isDeletingServer, setIsDeletingServer] = useState(false);
  const [config, setConfig] = useState<ConfigurationResult | null>(null);
  const [serverType, setServerType] = useState<ServerType | null>(null);
  const [serverIconVersion, setServerIconVersion] = useState(() => Date.now());
  const [failedHeaderIconKey, setFailedHeaderIconKey] = useState<string | null>(
    null,
  );
  const powerMenuRef = useRef<HTMLDivElement>(null);
  const navigate = useNavigate();
  const { user } = useAuth();
  const { locale, t } = useTranslation();
  const { showAlert, showConfirm, modalDialog } = useModalDialog();

  const refreshServer = useCallback(async (): Promise<boolean> => {
    try {
      const response = await api.getServer(initialServer.id);
      setServer(response.data);
      return true;
    } catch {
      return false;
    }
  }, [initialServer.id]);

  const handleRefreshServer = useCallback(async (): Promise<void> => {
    const response = await api.getServer(initialServer.id);
    setServer(response.data);
  }, [initialServer.id]);

  const { powerAction, start, stop, restart, kill } = useServerLifecycle({
    server,
    refresh: refreshServer,
    setServer: (updater) =>
      setServer((previous) =>
        typeof updater === 'function'
          ? (updater(previous) ?? previous)
          : (updater ?? previous),
      ),
    showAlert,
    showConfirm,
    closeMenu: () => setIsPowerMenuOpen(false),
    onError: setError,
  });
  const busy = powerAction !== null;

  const rawConfiguredRam = config?.configuration?.ram;
  const allocatedRamMb =
    typeof rawConfiguredRam === 'number' && rawConfiguredRam > 0
      ? rawConfiguredRam
      : undefined;

  const consoleState = useConsole(
    server.capabilities?.console ? server.id : '',
  );
  const {
    stats,
    history: preloadedHistory,
    isOffline: isStatsOffline,
  } = useServerStats(server.id, server.status === 'RUNNING');
  const historyState = useServerStatsHistory({
    preloadedHistory,
    isRunning: server.status === 'RUNNING',
    cpu: stats.cpu,
    ramBytes: stats.ram,
    serverRamMb: allocatedRamMb,
  });

  const groups = useContributions();
  const group = groups.find(
    (entry) => entry.pluginId === (server.providerId ?? server.pluginId),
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

  useEffect(() => {
    if (tab === 'addons' && caps && !caps.addons) {
      setTab('overview');
    }
  }, [tab, caps]);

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
  const supportsCustomIcon = Boolean(serverType?.iconFile);
  const headerIconKey = `${server.id}:${serverIconVersion}`;
  const headerIconError = failedHeaderIconKey === headerIconKey;
  const allocatedPortKeys =
    config?.portAllocations
      ?.map((allocation) => allocation.configKey)
      .filter((key): key is string => Boolean(key)) ?? [];

  useEffect(() => {
    const handleOutsideClick = (event: MouseEvent) => {
      if (
        powerMenuRef.current &&
        !powerMenuRef.current.contains(event.target as Node)
      ) {
        setIsPowerMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', handleOutsideClick);
    return () => document.removeEventListener('mousedown', handleOutsideClick);
  }, []);

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const response = await api.getServer(initialServer.id);
        if (active) setServer(response.data);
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
        if (!active) return;
        setServerType(
          data.find(
            (type) =>
              type.typeId === server.typeId &&
              (type.pluginId === server.pluginId ||
                type.providerId === server.providerId),
          ) ?? null,
        );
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

  const handleConsoleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowUp') {
      if (commandHistory.length === 0) return;
      event.preventDefault();
      const nextIndex = Math.min(historyIndex + 1, commandHistory.length - 1);
      setHistoryIndex(nextIndex);
      setCommand(commandHistory[commandHistory.length - 1 - nextIndex]);
      return;
    }
    if (event.key === 'ArrowDown' && historyIndex !== -1) {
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

  const handleConsoleSubmit = (event: React.FormEvent) => {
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
  };

  const showConfigTab = admin || (canEditSettings && Boolean(schema));
  const navigation = buildServerNavigation(
    t,
    locale,
    {
      showConsole: Boolean(caps?.console && canConsole),
      showFiles: Boolean(caps?.files && canFiles),
      showAddons: Boolean(caps?.addons),
      canManageSchedules,
      canEditSettings,
      showConfigTab,
    },
    extensions,
  );
  const playerBadgeText = formatPlayerCountText(
    server.status,
    isStatsOffline,
    stats,
    t('dashboard.unavailable'),
  );
  const loaderLabel = formatServerLoaderLabel(server.metadata);

  return (
    <ServerDetailShell
      header={
        <ServerDetailHeader
          server={server}
          headerBadge={
            caps?.players ? (
              <span
                className="tw:inline-flex tw:items-center tw:gap-1.5 tw:rounded-full tw:border tw:border-border tw:bg-bg-dark/60 tw:px-2.5 tw:py-0.5 tw:font-mono tw:text-xs tw:font-semibold tw:text-text-main"
                title={t('dashboard.players')}
                aria-label={`${t('dashboard.players')}: ${playerBadgeText}`}
              >
                <Users
                  size={12}
                  aria-hidden="true"
                  className="tw:text-primary"
                />
                <span>{playerBadgeText}</span>
              </span>
            ) : undefined
          }
          subtitle={
            <>
              <span className="tw:font-semibold tw:text-text-main">
                {typeName}
              </span>
              {loaderLabel && (
                <>
                  <span>•</span>
                  <span>{loaderLabel}</span>
                </>
              )}
              <span>•</span>
              <span>{server.version}</span>
            </>
          }
          icon={
            supportsCustomIcon ? (
              !headerIconError ? (
                <img
                  src={`${api.getServerIconUrl(server.id)}?v=${serverIconVersion}`}
                  alt="Server Icon"
                  onError={() => setFailedHeaderIconKey(headerIconKey)}
                  className="tw:h-full tw:w-full tw:rounded-lg tw:bg-black/20 tw:object-contain [image-rendering:pixelated]"
                />
              ) : (
                <span
                  aria-hidden="true"
                  className="tw:flex tw:h-full tw:w-full tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:text-base tw:font-semibold tw:text-text-muted"
                >
                  {server.name.charAt(0).toUpperCase() || '?'}
                </span>
              )
            ) : (
              <PluginIcon
                pluginId={iconPluginId}
                version={iconVersion}
                icon={serverType?.icon}
                name={typeName}
                className="tw:h-10 tw:w-10"
              />
            )
          }
        >
          <ServerHeaderActions
            server={server}
            canPower={canPower}
            canManageLinks={canManageLinks}
            busy={busy}
            powerAction={powerAction}
            powerMenuRef={powerMenuRef}
            isPowerMenuOpen={isPowerMenuOpen}
            onTogglePowerMenu={() => setIsPowerMenuOpen((prev) => !prev)}
            onStart={() => {
              setError('');
              void start();
            }}
            onStop={() => {
              setError('');
              void stop();
            }}
            onRestart={() => {
              setError('');
              void restart();
            }}
            onKill={() => {
              setError('');
              void kill();
            }}
            onOpenShare={() => setShareOpen(true)}
          />
        </ServerDetailHeader>
      }
      navigation={
        <ServerDetailNavigation
          active={tab}
          ariaLabel={t('serverTabs.ariaLabel')}
          items={navigation}
          onSelect={setTab}
        />
      }
      contentClassName="tw:grid tw:content-start tw:gap-4"
    >
      {server.pluginAvailable === false && (
        <output className="tw:block tw:m-0 tw:rounded-xl tw:border tw:border-amber-400/35 tw:bg-amber-400/10 tw:px-4 tw:py-3 tw:text-sm tw:text-amber-200">
          Plugin unavailable. The game’s process state is independent; common
          controls remain available.
        </output>
      )}
      {error && (
        <p
          role="alert"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-danger/40 tw:bg-danger/10 tw:px-4 tw:py-3 tw:text-sm tw:text-red-200"
        >
          {error}
        </p>
      )}
      <ServerTabContent
        tab={tab}
        server={server}
        allocatedRamMb={allocatedRamMb}
        stats={stats}
        isStatsOffline={isStatsOffline}
        chartRange={historyState.chartRange}
        onChartRangeChange={historyState.setChartRange}
        visibleHistory={historyState.visibleHistory}
        rangeStart={historyState.rangeStart}
        rangeEnd={historyState.rangeEnd}
        ramDomainMax={historyState.ramDomainMax}
        formatTimeTick={historyState.formatTimeTick}
        extraMetrics={
          <ServerExtraMetrics
            stats={stats}
            isStatsOffline={isStatsOffline}
            metrics={caps?.metrics}
          />
        }
        caps={caps}
        permissions={{
          admin,
          canConsole,
          canConsoleWrite,
          canFiles,
          canManageSchedules,
          canEditSettings,
          showConfigTab,
        }}
        consoleProps={{
          command,
          connected: consoleState.isConnected,
          commandError: consoleState.commandError,
          logs: consoleState.logs,
          onCommandChange: setCommand,
          onKeyDown: handleConsoleKeyDown,
          onSubmit: handleConsoleSubmit,
        }}
        schema={schema}
        config={config}
        onConfigChange={setConfig}
        allocatedPortKeys={allocatedPortKeys}
        busy={busy || isDeletingServer}
        supportsCustomIcon={supportsCustomIcon}
        serverIconVersion={serverIconVersion}
        onServerIconChanged={() => setServerIconVersion(Date.now())}
        onRefreshServer={handleRefreshServer}
        onOpenDeleteModal={() => {
          setDeleteConfirmName('');
          setIsDeleteModalOpen(true);
        }}
        showConfirm={showConfirm}
        extensions={extensions}
        group={group}
        recipe={recipe}
      />
      <DeleteServerModal
        isOpen={isDeleteModalOpen}
        onClose={() => {
          if (!isDeletingServer) setIsDeleteModalOpen(false);
        }}
        serverName={server.name}
        confirmName={deleteConfirmName}
        onConfirmNameChange={setDeleteConfirmName}
        isDeleting={isDeletingServer}
        onConfirmDelete={async () => {
          if (deleteConfirmName.trim() !== server.name) return;
          setIsDeletingServer(true);
          setError('');
          try {
            await api.deleteServer(server.id);
            void navigate('/');
          } catch (err) {
            setError(getApiErrorMessage(err, 'Failed to delete server.'));
          } finally {
            setIsDeletingServer(false);
          }
        }}
      />
      {shareOpen && (
        <ShareModal
          isOpen={shareOpen}
          onClose={() => setShareOpen(false)}
          serverId={server.id}
        />
      )}
      {modalDialog}
    </ServerDetailShell>
  );
}
