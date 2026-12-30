import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import type { SelectedPlayerAction } from '../components/server-detail/PlayerActionsModal';
import type { PlayerFilter } from '../components/server-detail/PlayersPanel';
import { api } from '../services/api';
import type { PlayerInfo, Server } from '../types';
import { getApiErrorMessage } from '../utils/apiError';
import { upsertPropertyLine } from '../utils/serverDetail';
import type { AlertOptions, ConfirmOptions } from './useModalDialog';
import {
  type BannedIPEntry,
  type BannedListItem,
  type BannedPlayerEntry,
  type OperatorEntry,
  type PlayerListItem,
  type WhitelistEntry,
  usePlayerLists,
} from './usePlayerLists';

interface UseServerPlayersOptions {
  server: Server;
  active: boolean;
  canReadFiles: boolean;
  canModerate: boolean;
  isConsoleConnected: boolean;
  onlinePlayersList: PlayerInfo[];
  sendCommand: (command: string) => void;
  showAlert: (options: AlertOptions) => Promise<void>;
  showConfirm: (options: ConfirmOptions) => Promise<boolean>;
}

const playerInSet = (
  player: PlayerListItem,
  names: Set<string>,
  uuids: Set<string>,
) =>
  names.has(player.name.toLowerCase()) ||
  Boolean(player.uuid && uuids.has(player.uuid.toLowerCase()));

export function useServerPlayers({
  server,
  active,
  canReadFiles,
  canModerate,
  isConsoleConnected,
  onlinePlayersList,
  sendCommand,
  showAlert,
  showConfirm,
}: UseServerPlayersOptions) {
  const [filter, setFilter] = useState<PlayerFilter>('all');
  const [search, setSearch] = useState('');
  const [operators, setOperators] = useState<OperatorEntry[]>([]);
  const [whitelist, setWhitelist] = useState<WhitelistEntry[]>([]);
  const [whitelistEnabled, setWhitelistEnabled] = useState(false);
  const [bannedPlayers, setBannedPlayers] = useState<BannedPlayerEntry[]>([]);
  const [bannedIps, setBannedIps] = useState<BannedIPEntry[]>([]);
  const [selectedPlayer, setSelectedPlayer] =
    useState<SelectedPlayerAction | null>(null);
  const [isActionsOpen, setIsActionsOpen] = useState(false);
  const [isActionLoading, setIsActionLoading] = useState(false);
  const refreshTimerRef = useRef<number | null>(null);

  const readJsonList = useCallback(
    async <T>(path: string): Promise<T[]> => {
      if (!server.id || !canReadFiles) return [];
      try {
        const res = await api.getFileContent(server.id, path);
        const parsed: unknown = JSON.parse(String(res.data));
        return Array.isArray(parsed) ? (parsed as T[]) : [];
      } catch {
        return [];
      }
    },
    [canReadFiles, server.id],
  );

  const refreshPlayerLists = useCallback(async () => {
    if (!server.id || !canReadFiles) return;
    const [nextOps, nextWhitelist, nextBannedPlayers, nextBannedIps, propsRes] =
      await Promise.all([
        readJsonList<OperatorEntry>('/ops.json'),
        readJsonList<WhitelistEntry>('/whitelist.json'),
        readJsonList<BannedPlayerEntry>('/banned-players.json'),
        readJsonList<BannedIPEntry>('/banned-ips.json'),
        api.getFileContent(server.id, '/server.properties').catch(() => null),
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
  }, [canReadFiles, readJsonList, server.id]);

  useEffect(() => {
    if (!active || !canReadFiles) return;

    const initialTimer = window.setTimeout(() => {
      void refreshPlayerLists();
    }, 0);
    const interval = window.setInterval(() => {
      void refreshPlayerLists();
    }, 8000);

    return () => {
      window.clearTimeout(initialTimer);
      window.clearInterval(interval);
    };
  }, [active, canReadFiles, refreshPlayerLists]);

  useEffect(
    () => () => {
      if (refreshTimerRef.current !== null) {
        window.clearTimeout(refreshTimerRef.current);
      }
    },
    [],
  );

  const queuePlayerDataRefresh = useCallback(() => {
    if (refreshTimerRef.current !== null) {
      window.clearTimeout(refreshTimerRef.current);
    }
    refreshTimerRef.current = window.setTimeout(() => {
      refreshTimerRef.current = null;
      void refreshPlayerLists();
    }, 1200);
  }, [refreshPlayerLists]);

  const players = useMemo(() => onlinePlayersList ?? [], [onlinePlayersList]);
  const lists = usePlayerLists(
    players,
    operators,
    bannedPlayers,
    bannedIps,
    search,
    whitelist,
  );

  const runConsoleAction = useCallback(
    async (command: string) => {
      if (!canModerate) {
        await showAlert({
          title: 'Permission Required',
          message: 'You do not have permission to perform this action.',
          variant: 'danger',
        });
        return;
      }
      if (!isConsoleConnected) {
        await showAlert({
          title: 'Console Disconnected',
          message: 'Console is disconnected. Please wait and try again.',
          variant: 'danger',
        });
        return;
      }
      setIsActionLoading(true);
      try {
        sendCommand(command);
        queuePlayerDataRefresh();
      } finally {
        setIsActionLoading(false);
      }
    },
    [
      canModerate,
      isConsoleConnected,
      queuePlayerDataRefresh,
      sendCommand,
      showAlert,
    ],
  );

  const handleDeletePlayerData = useCallback(async () => {
    if (!server.id || !selectedPlayer?.id || !canModerate) return;
    const confirmed = await showConfirm({
      title: 'Delete Player Data',
      message: `Delete ${selectedPlayer.name} playerdata file from this server?`,
      confirmText: 'Delete',
      variant: 'danger',
    });
    if (!confirmed) return;

    setIsActionLoading(true);
    try {
      await api.deleteFile(
        server.id,
        `/world/playerdata/${selectedPlayer.id}.dat`,
      );
      await showAlert({
        title: 'Player Data Deleted',
        message: 'Player data deleted successfully.',
        variant: 'success',
      });
      setIsActionsOpen(false);
    } catch (err) {
      await showAlert({
        title: 'Delete Failed',
        message: getApiErrorMessage(err, 'Failed to delete player data.'),
        variant: 'danger',
      });
    } finally {
      setIsActionLoading(false);
    }
  }, [canModerate, selectedPlayer, server.id, showAlert, showConfirm]);

  const handlePardon = useCallback(
    async (item: BannedListItem) => {
      if (!canModerate) return;
      const command =
        item.type === 'player'
          ? `pardon ${item.label}`
          : `pardon-ip ${item.label}`;
      await runConsoleAction(command);
    },
    [canModerate, runConsoleAction],
  );

  const handleToggleWhitelist = useCallback(
    async (enabled: boolean) => {
      if (!canModerate || !server.id) return;
      if (server.status === 'RUNNING') {
        await runConsoleAction(enabled ? 'whitelist on' : 'whitelist off');
        setWhitelistEnabled(enabled);
        return;
      }
      setIsActionLoading(true);
      try {
        const fileRes = await api.getFileContent(
          server.id,
          '/server.properties',
        );
        const rawContent = String(fileRes.data ?? '');
        const patched = upsertPropertyLine(
          rawContent,
          'white-list',
          enabled ? 'true' : 'false',
        );
        await api.saveFileContent(server.id, '/server.properties', patched);
        setWhitelistEnabled(enabled);
        queuePlayerDataRefresh();
      } catch (err) {
        await showAlert({
          title: 'Whitelist Update Failed',
          message: getApiErrorMessage(
            err,
            'Failed to update whitelist setting.',
          ),
          variant: 'danger',
        });
      } finally {
        setIsActionLoading(false);
      }
    },
    [
      canModerate,
      queuePlayerDataRefresh,
      runConsoleAction,
      server.id,
      server.status,
      showAlert,
    ],
  );

  const handleAddWhitelist = useCallback(
    async (playerName: string) => {
      const clean = playerName.trim();
      if (!canModerate || !clean) return;
      await runConsoleAction(`whitelist add ${clean}`);
    },
    [canModerate, runConsoleAction],
  );

  const handleRemoveWhitelist = useCallback(
    async (player: PlayerListItem) => {
      if (!canModerate || !server.id) return;
      if (server.status === 'RUNNING') {
        await runConsoleAction(`whitelist remove ${player.name}`);
        return;
      }
      setIsActionLoading(true);
      try {
        const nextList = whitelist.filter((entry) => {
          if (player.uuid && entry.uuid) {
            return entry.uuid.toLowerCase() !== player.uuid.toLowerCase();
          }
          return (entry.name || '').toLowerCase() !== player.name.toLowerCase();
        });
        await api.saveFileContent(
          server.id,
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
        setIsActionLoading(false);
      }
    },
    [
      canModerate,
      runConsoleAction,
      server.id,
      server.status,
      showAlert,
      whitelist,
    ],
  );

  const openPlayerActions = useCallback(
    (player: PlayerListItem, operator: boolean) => {
      setSelectedPlayer({
        name: player.name,
        id: player.uuid ?? '',
        isOnline: player.isOnline,
        isOperator:
          operator ||
          playerInSet(player, lists.operatorNameSet, lists.operatorUuidSet),
        isWhitelisted: playerInSet(
          player,
          lists.whitelistNameSet,
          lists.whitelistUuidSet,
        ),
      });
      setIsActionsOpen(true);
    },
    [
      lists.operatorNameSet,
      lists.operatorUuidSet,
      lists.whitelistNameSet,
      lists.whitelistUuidSet,
    ],
  );

  return {
    filter,
    setFilter,
    search,
    setSearch,
    whitelistEnabled,
    lists,
    selectedPlayer,
    isActionsOpen,
    setIsActionsOpen,
    isActionLoading,
    runConsoleAction,
    handleDeletePlayerData,
    handlePardon,
    handleToggleWhitelist,
    handleAddWhitelist,
    handleRemoveWhitelist,
    openPlayerActions,
  };
}
