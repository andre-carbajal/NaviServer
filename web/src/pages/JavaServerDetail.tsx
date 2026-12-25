import axios from 'axios';
import {
  BarChart3,
  Clock3,
  HardDrive,
  LoaderCircle,
  MoreVertical,
  Package,
  Play,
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
import { useNavigate, useParams } from 'react-router-dom';

import type { FormEvent, KeyboardEvent } from 'react';
import React, {
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { AuditLogsViewer } from '../components/audit/AuditLogsViewer';
import AddonsPanel from '../components/server-detail/AddonsPanel';
import { ConsolePanel } from '../components/server-detail/ConsolePanel';
import {
  type PlayerFilter,
  PlayersPanel,
} from '../components/server-detail/PlayersPanel';
import { SchedulesPanel } from '../components/server-detail/SchedulesPanel';
import { ServerDetailHeader } from '../components/server-detail/ServerDetailHeader';
import { ServerDetailNavigation } from '../components/server-detail/ServerDetailNavigation';
import { ServerDetailShell } from '../components/server-detail/ServerDetailShell';
import ShareModal from '../components/server-detail/ShareModal';
import { DeleteServerModal } from '../components/server-detail/java/DeleteServerModal';
import { JavaPerformanceTab } from '../components/server-detail/java/JavaPerformanceTab';
import { JavaSettingsTab } from '../components/server-detail/java/JavaSettingsTab';
import {
  PlayerActionsModal,
  type SelectedPlayerAction,
} from '../components/server-detail/java/PlayerActionsModal';
import { Button } from '../components/ui/Button';
import { WebhooksPanel } from '../components/webhooks/WebhooksPanel';
import { useAuth } from '../context/AuthContext';
import { useConsole } from '../hooks/useConsole';
import { useModalDialog } from '../hooks/useModalDialog';
import {
  type BannedIPEntry,
  type BannedListItem,
  type BannedPlayerEntry,
  type OperatorEntry,
  type PlayerListItem,
  type WhitelistEntry,
  usePlayerLists,
} from '../hooks/usePlayerLists';
import { useServerLifecycle } from '../hooks/useServerLifecycle';
import { useServerStats } from '../hooks/useServerStats';
import { useServerStatsHistory } from '../hooks/useServerStatsHistory';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import type { Server } from '../types';
import { getApiErrorMessage } from '../utils/apiError';
import { hasServerPermission } from '../utils/permissions';
import {
  getPowerControlState,
  upsertPropertyLine,
} from '../utils/serverDetail';

const FileExplorer = React.lazy(
  () => import('../components/server-detail/FileExplorer'),
);

const SERVER_POLL_MS = 2000;
const SERVER_POLL_MAX_BACKOFF_MS = 30000;

type DetailTab =
  | 'performance'
  | 'console'
  | 'players'
  | 'files'
  | 'addons'
  | 'schedules'
  | 'webhooks'
  | 'audit'
  | 'settings';

const JAVA_DETAIL_TABS = [
  ['performance', 'serverTabs.performance', BarChart3],
  ['console', 'serverTabs.console', Terminal],
  ['players', 'serverTabs.players', Users],
  ['files', 'serverTabs.files', HardDrive],
] as const;

const ServerDetail: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { user } = useAuth();
  const { t } = useTranslation();
  const { showAlert, showConfirm, modalDialog } = useModalDialog();

  const [server, setServer] = useState<Server | null>(null);
  const [loading, setLoading] = useState(true);
  const [isShareModalOpen, setIsShareModalOpen] = useState(false);
  const [commandInput, setCommandInput] = useState('');
  const [commandHistory, setCommandHistory] = useState<string[]>([]);
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [iconError, setIconError] = useState(false);
  const [serverIconVersion, setServerIconVersion] = useState(() => Date.now());
  const [activeTab, setActiveTab] = useState<DetailTab>('performance');
  const [isPowerMenuOpen, setIsPowerMenuOpen] = useState(false);
  const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false);
  const [deleteConfirmName, setDeleteConfirmName] = useState('');
  const [isDeletingServer, setIsDeletingServer] = useState(false);
  const [playerFilter, setPlayerFilter] = useState<PlayerFilter>('all');
  const [playersSearch, setPlayersSearch] = useState('');
  const [operators, setOperators] = useState<OperatorEntry[]>([]);
  const [whitelist, setWhitelist] = useState<WhitelistEntry[]>([]);
  const [whitelistEnabled, setWhitelistEnabled] = useState(false);
  const [bannedPlayers, setBannedPlayers] = useState<BannedPlayerEntry[]>([]);
  const [bannedIps, setBannedIps] = useState<BannedIPEntry[]>([]);
  const [selectedPlayer, setSelectedPlayer] =
    useState<SelectedPlayerAction | null>(null);
  const [isPlayerActionsOpen, setIsPlayerActionsOpen] = useState(false);
  const [isPlayerActionLoading, setIsPlayerActionLoading] = useState(false);
  const powerMenuRef = useRef<HTMLDivElement>(null);
  const serverPollDelayRef = useRef(SERVER_POLL_MS);
  const hasLoggedServerOfflineRef = useRef(false);

  const { logs, sendCommand, isConnected, commandError } = useConsole(id || '');
  const {
    stats,
    history: preloadedHistory,
    isOffline: isStatsOffline,
  } = useServerStats(id || '', server?.status === 'RUNNING');

  const {
    chartRange,
    setChartRange,
    visibleHistory,
    rangeStart,
    rangeEnd,
    ramDomainMax,
    formatTimeTick,
  } = useServerStatsHistory({
    preloadedHistory,
    isRunning: server?.status === 'RUNNING',
    cpu: stats.cpu,
    ramBytes: stats.ram,
    serverRamMb: server?.ram,
  });

  const fetchServer = useCallback(async (): Promise<boolean> => {
    if (!id) return false;
    try {
      const res = await api.getServer(id);
      setServer(res.data);
      hasLoggedServerOfflineRef.current = false;
      serverPollDelayRef.current = SERVER_POLL_MS;
      return true;
    } catch (err) {
      if (!hasLoggedServerOfflineRef.current) {
        hasLoggedServerOfflineRef.current = true;
        console.warn('Server unavailable, retrying with backoff.');
      }
      serverPollDelayRef.current = Math.min(
        SERVER_POLL_MAX_BACKOFF_MS,
        serverPollDelayRef.current * 2,
      );
      if (axios.isAxiosError(err) && err.response?.status === 404) {
        setServer(null);
      }
      return false;
    } finally {
      setLoading(false);
    }
  }, [id]);

  const {
    powerAction,
    start: handleStart,
    stop: handleStop,
    restart: handleRestart,
    kill: handleKill,
  } = useServerLifecycle({
    server,
    refresh: fetchServer,
    setServer,
    showAlert,
    showConfirm,
    closeMenu: () => setIsPowerMenuOpen(false),
  });

  useEffect(() => {
    if (!id) return;

    let cancelled = false;
    let timer: number | null = null;

    const scheduleNext = (delay: number) => {
      if (cancelled) return;
      timer = window.setTimeout(async () => {
        const ok = await fetchServer();
        if (!cancelled) {
          scheduleNext(ok ? SERVER_POLL_MS : serverPollDelayRef.current);
        }
      }, delay);
    };

    scheduleNext(0);

    return () => {
      cancelled = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [fetchServer, id]);

  useEffect(() => {
    if (server?.status !== 'STOPPED') return;

    const resetCommandState = window.setTimeout(() => {
      setCommandHistory([]);
      setHistoryIndex(-1);
    }, 0);

    return () => window.clearTimeout(resetCommandState);
  }, [server?.status]);

  const readJsonList = useCallback(
    async <T,>(path: string): Promise<T[]> => {
      if (!id) return [];
      try {
        const res = await api.getFileContent(id, path);
        const parsed = JSON.parse(String(res.data));
        return Array.isArray(parsed) ? (parsed as T[]) : [];
      } catch (err) {
        console.debug(`Unable to read ${path}:`, err);
        return [];
      }
    },
    [id],
  );

  const refreshPlayerLists = useCallback(async () => {
    const [nextOps, nextWhitelist, nextBannedPlayers, nextBannedIps, propsRes] =
      await Promise.all([
        readJsonList<OperatorEntry>('/ops.json'),
        readJsonList<WhitelistEntry>('/whitelist.json'),
        readJsonList<BannedPlayerEntry>('/banned-players.json'),
        readJsonList<BannedIPEntry>('/banned-ips.json'),
        id
          ? api.getFileContent(id, '/server.properties').catch(() => null)
          : Promise.resolve(null),
      ]);
    setOperators(nextOps);
    setWhitelist(nextWhitelist);
    setBannedPlayers(nextBannedPlayers);
    setBannedIps(nextBannedIps);
    if (propsRes?.data) {
      const match = /^white-list\s*=\s*(.+)$/im.exec(String(propsRes.data));
      if (match) {
        setWhitelistEnabled(match[1].trim().toLowerCase() === 'true');
      }
    }
  }, [id, readJsonList]);

  useEffect(() => {
    if (!id || activeTab !== 'players') return;

    const refreshTimeout = window.setTimeout(() => {
      void refreshPlayerLists();
    }, 0);
    const interval = window.setInterval(() => {
      void refreshPlayerLists();
    }, 8000);

    return () => {
      window.clearTimeout(refreshTimeout);
      window.clearInterval(interval);
    };
  }, [activeTab, id, refreshPlayerLists]);

  useEffect(() => {
    const closePowerMenu = (event: MouseEvent) => {
      if (
        powerMenuRef.current &&
        !powerMenuRef.current.contains(event.target as Node)
      ) {
        setIsPowerMenuOpen(false);
      }
    };

    document.addEventListener('mousedown', closePowerMenu);
    return () => document.removeEventListener('mousedown', closePowerMenu);
  }, []);

  const handleDeleteServer = async () => {
    if (!server) return;
    try {
      setIsDeletingServer(true);
      await api.deleteServer(server.id);
      setIsDeleteModalOpen(false);
      navigate('/');
    } catch (err) {
      console.error('Failed to delete server:', err);
      setIsDeleteModalOpen(false);
      setIsDeletingServer(false);
      await showAlert({
        title: 'Delete Failed',
        message: getApiErrorMessage(err, 'Failed to delete server.'),
        variant: 'danger',
      });
    } finally {
      setIsDeletingServer(false);
    }
  };

  const handleCommandSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!commandInput.trim()) return;

    setCommandHistory((prev) => [commandInput, ...prev]);
    setHistoryIndex(-1);
    sendCommand(commandInput);
    setCommandInput('');
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (historyIndex < commandHistory.length - 1) {
        const nextIndex = historyIndex + 1;
        setHistoryIndex(nextIndex);
        setCommandInput(commandHistory[nextIndex]);
      }
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (historyIndex > 0) {
        const nextIndex = historyIndex - 1;
        setHistoryIndex(nextIndex);
        setCommandInput(commandHistory[nextIndex]);
      } else if (historyIndex === 0) {
        setHistoryIndex(-1);
        setCommandInput('');
      }
    }
  };

  const isAdmin = user?.role === 'admin';
  const canControlPower = hasServerPermission(
    server?.permissions,
    'power.control',
    isAdmin,
  );
  const canReadConsole = hasServerPermission(
    server?.permissions,
    'console.read',
    isAdmin,
  );
  const canWriteConsole = hasServerPermission(
    server?.permissions,
    'console.write',
    isAdmin,
  );
  const canReadFiles = hasServerPermission(
    server?.permissions,
    'files.read',
    isAdmin,
  );
  const canManageAddons = hasServerPermission(
    server?.permissions,
    'addons.manage',
    isAdmin,
  );
  const canManageLinks = hasServerPermission(
    server?.permissions,
    'links.manage',
    isAdmin,
  );
  const canManageSchedules = hasServerPermission(
    server?.permissions,
    'schedules.manage',
    isAdmin,
  );
  const canEditSettings = hasServerPermission(
    server?.permissions,
    'settings.edit',
    isAdmin,
  );
  const isServerStopped = server?.status === 'STOPPED';
  const supportsAddons = ['paper', 'fabric', 'forge', 'neoforge'].includes(
    server?.loader || '',
  );
  const addonsLabel =
    server?.loader === 'paper' ? t('serverTabs.plugins') : t('serverTabs.mods');

  const players = useMemo(() => stats.players ?? [], [stats.players]);
  const canModeratePlayers = canWriteConsole;
  const {
    onlineItems,
    operatorItems,
    whitelistItems,
    bannedItems,
    operatorNameSet,
    operatorUuidSet,
    whitelistNameSet,
    whitelistUuidSet,
    filteredOnlineItems,
    filteredOperatorItems,
    filteredWhitelistItems,
    filteredBannedItems,
  } = usePlayerLists(
    players,
    operators,
    bannedPlayers,
    bannedIps,
    playersSearch,
    whitelist,
  );

  const queuePlayerDataRefresh = () => {
    setTimeout(() => {
      void refreshPlayerLists();
    }, 1200);
  };

  const runConsoleAction = async (command: string) => {
    if (!canModeratePlayers) {
      void showAlert({
        title: 'Permission Required',
        message: 'You do not have permission to perform this action.',
        variant: 'danger',
      });
      return;
    }
    if (!isConnected) {
      void showAlert({
        title: 'Console Disconnected',
        message: 'Console is disconnected. Please wait and try again.',
        variant: 'danger',
      });
      return;
    }

    setIsPlayerActionLoading(true);
    try {
      sendCommand(command);
      queuePlayerDataRefresh();
    } finally {
      setIsPlayerActionLoading(false);
    }
  };

  const handleDeletePlayerData = async () => {
    if (!id || !selectedPlayer?.id || !canModeratePlayers) {
      return;
    }

    const confirmed = await showConfirm({
      title: 'Delete Player Data',
      message: `Delete ${selectedPlayer.name} playerdata file from this server?`,
      confirmText: 'Delete',
      variant: 'danger',
    });
    if (!confirmed) return;

    setIsPlayerActionLoading(true);
    try {
      await api.deleteFile(id, `/world/playerdata/${selectedPlayer.id}.dat`);
      await showAlert({
        title: 'Player Data Deleted',
        message: 'Player data deleted successfully.',
        variant: 'success',
      });
      setIsPlayerActionsOpen(false);
    } catch (err) {
      console.error('Failed to delete player data:', err);
      await showAlert({
        title: 'Delete Failed',
        message: getApiErrorMessage(err, 'Failed to delete player data.'),
        variant: 'danger',
      });
    } finally {
      setIsPlayerActionLoading(false);
    }
  };

  const handlePardon = async (item: BannedListItem) => {
    if (!canModeratePlayers) return;
    if (item.type === 'player') {
      await runConsoleAction(`pardon ${item.label}`);
    } else {
      await runConsoleAction(`pardon-ip ${item.label}`);
    }
  };

  const handleToggleWhitelist = async (enabled: boolean) => {
    if (!canModeratePlayers || !id) return;
    if (server?.status === 'RUNNING') {
      await runConsoleAction(enabled ? 'whitelist on' : 'whitelist off');
      setWhitelistEnabled(enabled);
      return;
    }
    try {
      setIsPlayerActionLoading(true);
      const fileRes = await api.getFileContent(id, '/server.properties');
      const rawContent = String(fileRes.data ?? '');
      const patched = upsertPropertyLine(
        rawContent,
        'white-list',
        enabled ? 'true' : 'false',
      );
      await api.saveFileContent(id, '/server.properties', patched);
      setWhitelistEnabled(enabled);
      queuePlayerDataRefresh();
    } catch (err) {
      await showAlert({
        title: 'Whitelist Update Failed',
        message: getApiErrorMessage(err, 'Failed to update whitelist setting.'),
        variant: 'danger',
      });
    } finally {
      setIsPlayerActionLoading(false);
    }
  };

  const handleAddWhitelist = async (playerName: string) => {
    if (!canModeratePlayers) return;
    const clean = playerName.trim();
    if (!clean) return;
    await runConsoleAction(`whitelist add ${clean}`);
  };

  const handleRemoveWhitelist = async (player: PlayerListItem) => {
    if (!canModeratePlayers || !id) return;
    if (server?.status === 'RUNNING') {
      await runConsoleAction(`whitelist remove ${player.name}`);
      return;
    }
    try {
      setIsPlayerActionLoading(true);
      const nextList = whitelist.filter((entry) => {
        if (player.uuid && entry.uuid) {
          return entry.uuid.toLowerCase() !== player.uuid.toLowerCase();
        }
        return (entry.name || '').toLowerCase() !== player.name.toLowerCase();
      });
      await api.saveFileContent(
        id,
        '/whitelist.json',
        JSON.stringify(nextList, null, 2),
      );
      setWhitelist(nextList);
    } catch (err) {
      await showAlert({
        title: 'Whitelist Update Failed',
        message: getApiErrorMessage(
          err,
          'Failed to remove player from whitelist.',
        ),
        variant: 'danger',
      });
    } finally {
      setIsPlayerActionLoading(false);
    }
  };

  if (loading) return <div>Loading...</div>;
  if (!server) return <div>Server not found</div>;

  const powerControlState = getPowerControlState(server.status, powerAction);
  const isStoppedLike = server.status === 'STOPPED';

  return (
    <>
      {modalDialog}
      <ServerDetailShell
        header={
          <ServerDetailHeader
            server={server}
            subtitle={
              <>
                <span className="tw:font-semibold tw:text-text-main">
                  {server.loader}
                </span>
                <span>•</span>
                <span>{server.version}</span>
              </>
            }
            icon={
              <div className="tw:h-full tw:w-full tw:overflow-hidden tw:rounded">
                {!iconError ? (
                  <img
                    src={`${api.getServerIconUrl(server.id)}?v=${serverIconVersion}`}
                    alt="Server Icon"
                    onError={() => setIconError(true)}
                    className="tw:h-full tw:w-full tw:rounded tw:bg-black/20 tw:object-contain [image-rendering:pixelated]"
                  />
                ) : (
                  <div className="tw:flex tw:h-full tw:w-full tw:items-center tw:justify-center tw:rounded tw:bg-white/10 tw:text-base tw:font-semibold tw:text-text-muted">
                    {server.name.charAt(0).toUpperCase()}
                  </div>
                )}
              </div>
            }
          >
            {canControlPower &&
              (isStoppedLike ? (
                <Button
                  onClick={handleStart}
                  disabled={powerAction === 'start'}
                  className="tw:max-[1024px]:!h-12 tw:max-[1024px]:!min-w-0 tw:max-[1024px]:!flex-1 tw:max-[1024px]:!justify-center tw:max-[1024px]:!text-base"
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
                  className="tw:relative tw:flex tw:items-center tw:gap-2"
                  ref={powerMenuRef}
                >
                  <Button
                    variant="danger"
                    onClick={handleStop}
                    disabled={powerControlState.stopDisabled}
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
                    onClick={() => setIsPowerMenuOpen((prev) => !prev)}
                    disabled={powerControlState.moreDisabled}
                  >
                    <MoreVertical size={16} />
                  </button>
                  {isPowerMenuOpen && (
                    <div className="tw:absolute tw:right-0 tw:top-11 tw:z-10 tw:min-w-[140px] tw:overflow-hidden tw:rounded-[10px] tw:border tw:border-border tw:bg-bg-sidebar tw:shadow-[0_10px_30px_rgba(0,0,0,0.4)]">
                      <button
                        type="button"
                        className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:px-3 tw:py-2.5 tw:text-left tw:text-text-main tw:hover:bg-white/[0.06] tw:disabled:cursor-not-allowed tw:disabled:text-text-muted tw:disabled:opacity-55"
                        onClick={handleRestart}
                        disabled={powerControlState.restartDisabled}
                      >
                        <RotateCcw size={15} /> Restart
                      </button>
                      <button
                        type="button"
                        className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:px-3 tw:py-2.5 tw:text-left tw:text-text-main tw:hover:bg-white/[0.06] tw:disabled:cursor-not-allowed tw:disabled:text-text-muted tw:disabled:opacity-55"
                        onClick={handleKill}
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
                onClick={() => setIsShareModalOpen(true)}
                title="Create Public Link"
                className="tw:max-[1024px]:!h-12 tw:max-[1024px]:!w-12 tw:max-[1024px]:!min-w-12 tw:max-[1024px]:!shrink-0 tw:max-[1024px]:!rounded-xl tw:max-[1024px]:!p-0"
              >
                <Share2 size={16} />
              </Button>
            )}
          </ServerDetailHeader>
        }
        navigation={
          <ServerDetailNavigation
            active={activeTab}
            ariaLabel={t('serverTabs.ariaLabel')}
            items={[
              ...JAVA_DETAIL_TABS.filter(([value]) => {
                if (value === 'console') return canReadConsole;
                if (value === 'files') return canReadFiles;
                return true;
              }).map(([value, labelKey, Icon]) => ({
                value,
                label: t(labelKey),
                icon: <Icon size={16} />,
              })),
              ...(supportsAddons && canManageAddons
                ? [
                    {
                      value: 'addons',
                      label: addonsLabel,
                      icon: <Package size={16} />,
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
              ...(canEditSettings
                ? [
                    {
                      value: 'settings',
                      label: t('serverTabs.settings'),
                      icon: <Settings2 size={16} />,
                    },
                  ]
                : []),
            ]}
            onSelect={(value) => setActiveTab(value as DetailTab)}
          />
        }
      >
        {activeTab === 'performance' && (
          <JavaPerformanceTab
            server={server}
            stats={stats}
            isStatsOffline={isStatsOffline}
            chartRange={chartRange}
            onChartRangeChange={setChartRange}
            visibleHistory={visibleHistory}
            rangeStart={rangeStart}
            rangeEnd={rangeEnd}
            ramDomainMax={ramDomainMax}
            formatTimeTick={formatTimeTick}
          />
        )}

        {activeTab === 'console' && canReadConsole && (
          <ConsolePanel
            command={commandInput}
            connected={isConnected}
            commandError={commandError}
            logs={logs}
            serverStatus={server.status}
            canWrite={canWriteConsole}
            onCommandChange={setCommandInput}
            onKeyDown={handleKeyDown}
            onSubmit={handleCommandSubmit}
          />
        )}

        {activeTab === 'players' && (
          <PlayersPanel
            banned={filteredBannedItems}
            bannedCount={bannedItems.length}
            canModerate={canModeratePlayers}
            filter={playerFilter}
            isActionLoading={isPlayerActionLoading}
            isServerRunning={server.status === 'RUNNING'}
            maxPlayers={stats.maxPlayers}
            online={filteredOnlineItems}
            onlineCount={onlineItems.length}
            onlinePlayers={stats.onlinePlayers}
            operators={filteredOperatorItems}
            operatorCount={operatorItems.length}
            whitelist={filteredWhitelistItems}
            whitelistCount={whitelistItems.length}
            whitelistEnabled={whitelistEnabled}
            search={playersSearch}
            onAddWhitelist={handleAddWhitelist}
            onFilterChange={setPlayerFilter}
            onPardon={handlePardon}
            onRemoveWhitelist={handleRemoveWhitelist}
            onSearchChange={setPlayersSearch}
            onToggleWhitelist={handleToggleWhitelist}
            onSelectPlayer={(player, isOperator) => {
              if (!canModeratePlayers) return;
              const normalizedName = player.name.toLowerCase();
              const normalizedUuid = player.uuid?.toLowerCase();
              setSelectedPlayer({
                name: player.name,
                id: player.uuid || '',
                isOnline: player.isOnline,
                isOperator:
                  isOperator ||
                  operatorNameSet.has(normalizedName) ||
                  Boolean(
                    normalizedUuid && operatorUuidSet.has(normalizedUuid),
                  ),
                isWhitelisted:
                  whitelistNameSet.has(normalizedName) ||
                  Boolean(
                    normalizedUuid && whitelistUuidSet.has(normalizedUuid),
                  ),
              });
              setIsPlayerActionsOpen(true);
            }}
          />
        )}

        {activeTab === 'files' && canReadFiles && (
          <Suspense
            fallback={
              <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:[&_h2]:mt-0 tw:[&_h2]:mb-2">
                <p>Loading files...</p>
              </div>
            }
          >
            <FileExplorer serverId={server.id} />
          </Suspense>
        )}

        {activeTab === 'addons' && supportsAddons && canManageAddons && (
          <AddonsPanel
            server={server}
            canManage={canManageAddons}
            confirmAction={(title, message, confirmText) =>
              showConfirm({
                title,
                message,
                confirmText,
                variant: 'danger',
              })
            }
          />
        )}

        {activeTab === 'schedules' && canManageSchedules && (
          <SchedulesPanel serverId={server.id} />
        )}

        {activeTab === 'webhooks' && canEditSettings && (
          <WebhooksPanel serverId={server.id} />
        )}

        {activeTab === 'audit' && <AuditLogsViewer serverId={server.id} />}

        {activeTab === 'settings' && (
          <JavaSettingsTab
            server={server}
            canEditSettings={canEditSettings}
            isServerStopped={isServerStopped}
            serverIconVersion={serverIconVersion}
            onIconUpdated={() => {
              setServerIconVersion(Date.now());
              setIconError(false);
            }}
            onIconRemoved={() => {
              setServerIconVersion(Date.now());
              setIconError(true);
            }}
            onRefreshServer={fetchServer}
            isDeletingServer={isDeletingServer}
            onOpenDeleteModal={() => {
              setDeleteConfirmName('');
              setIsDeleteModalOpen(true);
            }}
          />
        )}
      </ServerDetailShell>

      <PlayerActionsModal
        isOpen={isPlayerActionsOpen}
        onClose={() => setIsPlayerActionsOpen(false)}
        selectedPlayer={selectedPlayer}
        isLoading={isPlayerActionLoading}
        onRunConsoleAction={runConsoleAction}
        onDeletePlayerData={handleDeletePlayerData}
      />

      <DeleteServerModal
        isOpen={isDeleteModalOpen}
        onClose={() => setIsDeleteModalOpen(false)}
        serverName={server.name}
        confirmName={deleteConfirmName}
        onConfirmNameChange={setDeleteConfirmName}
        isDeleting={isDeletingServer}
        onConfirmDelete={handleDeleteServer}
      />

      <ShareModal
        isOpen={isShareModalOpen}
        onClose={() => setIsShareModalOpen(false)}
        serverId={server.id}
      />
    </>
  );
};

export default ServerDetail;
