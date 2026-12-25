import {
  Download,
  Edit,
  ExternalLink,
  Globe,
  Link2,
  Loader2,
  Play,
  Plus,
  RefreshCw,
  ScrollText,
  Square,
  Trash2,
} from 'lucide-react';

import React, { useCallback, useEffect, useRef, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type {
  PlayitBinaryStatus,
  PlayitClaimSession,
  Server,
  Tunnel,
  TunnelInput,
  TunnelProvider,
} from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';
import { Modal } from '../ui/Modal';

const INPUT_CLASS =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary';

interface TunnelsPanelProps {
  serverId?: string;
}

export const TunnelsPanel: React.FC<TunnelsPanelProps> = ({ serverId }) => {
  const { t } = useTranslation();
  const [tunnels, setTunnels] = useState<Tunnel[]>([]);
  const [servers, setServers] = useState<Server[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [statusNotice, setStatusNotice] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  const [isFormOpen, setIsFormOpen] = useState(false);
  const [editingTunnel, setEditingTunnel] = useState<Tunnel | null>(null);
  const [name, setName] = useState('');
  const provider: TunnelProvider = 'playit';
  const [selectedServerId, setSelectedServerId] = useState<string>(
    serverId ?? '',
  );
  const [localPort, setLocalPort] = useState('25565');
  const [hostname, setHostname] = useState('');
  const [binaryPath, setBinaryPath] = useState('');
  const [args, setArgs] = useState('');
  const [secret, setSecret] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [autoStart, setAutoStart] = useState(false);
  const [formError, setFormError] = useState('');
  const [isSaving, setIsSaving] = useState(false);

  const [actionTunnelId, setActionTunnelId] = useState<string | null>(null);
  const [tunnelToDelete, setTunnelToDelete] = useState<Tunnel | null>(null);

  const [logsTunnel, setLogsTunnel] = useState<Tunnel | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [loadingLogs, setLoadingLogs] = useState(false);
  const [logsError, setLogsError] = useState('');

  const [playitStatus, setPlayitStatus] = useState<PlayitBinaryStatus | null>(
    null,
  );
  const [installingPlayit, setInstallingPlayit] = useState(false);
  const [startingClaim, setStartingClaim] = useState(false);
  const [claimSession, setClaimSession] = useState<PlayitClaimSession | null>(
    null,
  );
  const [claimError, setClaimError] = useState('');
  const pollTimeoutRef = useRef<number | null>(null);
  const claimPollContextRef = useRef<{
    tunnelId?: string;
    name: string;
    serverId: string;
    localPort: number;
  }>({ name: '', serverId: '', localPort: 25565 });

  const fetchTunnels = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = serverId
        ? await api.listServerTunnels(serverId)
        : await api.listTunnels();
      setTunnels(response.data?.tunnels ?? []);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load tunnels.'));
    } finally {
      setLoading(false);
    }
  }, [serverId]);

  useEffect(() => {
    void fetchTunnels();
  }, [fetchTunnels]);

  useEffect(() => {
    const hasPendingPlayitAddress = tunnels.some(
      (item) =>
        item.provider === 'playit' &&
        (item.status === 'running' || item.status === 'starting') &&
        !item.public_address,
    );
    if (!hasPendingPlayitAddress) return;

    const timer = window.setInterval(() => {
      void fetchTunnels();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [tunnels, fetchTunnels]);

  useEffect(() => {
    if (serverId || !api.getServers) return;
    let active = true;
    api
      .getServers()
      .then((res) => {
        if (active) {
          setServers(Array.isArray(res.data) ? res.data : []);
        }
      })
      .catch(() => {
        if (active) {
          setServers([]);
        }
      });
    return () => {
      active = false;
    };
  }, [serverId]);

  const stopClaimPolling = useCallback(() => {
    if (pollTimeoutRef.current !== null) {
      window.clearTimeout(pollTimeoutRef.current);
      pollTimeoutRef.current = null;
    }
    setClaimSession(null);
    setStartingClaim(false);
  }, []);

  const refreshPlayitStatus = useCallback(async () => {
    if (!api.getPlayitStatus) return;
    try {
      const res = await api.getPlayitStatus();
      setPlayitStatus(res.data ?? null);
    } catch {
      setPlayitStatus(null);
    }
  }, []);

  useEffect(() => {
    if (!isFormOpen || provider !== 'playit') {
      stopClaimPolling();
      setClaimError('');
      return;
    }
    void refreshPlayitStatus();
  }, [isFormOpen, provider, refreshPlayitStatus, stopClaimPolling]);

  useEffect(() => {
    return () => {
      if (pollTimeoutRef.current !== null) {
        window.clearTimeout(pollTimeoutRef.current);
      }
    };
  }, []);

  claimPollContextRef.current = {
    tunnelId: editingTunnel?.id,
    name: name.trim(),
    serverId: selectedServerId,
    localPort: Number.parseInt(localPort, 10) || 25565,
  };

  useEffect(() => {
    if (!claimSession || !isFormOpen || provider !== 'playit') return;
    if (!api.pollPlayitClaim) return;

    let cancelled = false;

    const schedulePoll = (delayMs: number) => {
      pollTimeoutRef.current = window.setTimeout(async () => {
        if (cancelled) return;
        const ctx = claimPollContextRef.current;
        try {
          const matchedServer = servers.find((s) => s.id === ctx.serverId);
          const effectiveName = matchedServer
            ? matchedServer.name
            : ctx.name || 'Playit.gg Tunnel';
          const effectivePort = matchedServer?.port || ctx.localPort;
          const res = await api.pollPlayitClaim({
            code: claimSession.code,
            ...(ctx.tunnelId ? { tunnel_id: ctx.tunnelId } : {}),
            name: effectiveName,
            ...(ctx.serverId ? { server_id: ctx.serverId } : {}),
            local_port: effectivePort,
            auto_create_tunnel: !ctx.tunnelId,
          });
          if (cancelled) return;

          const data = res.data;
          if (data.linked) {
            setClaimSession(null);
            setIsFormOpen(false);
            setStatusNotice({
              type: 'success',
              message: data.public_address
                ? `${t('tunnels.playitClaimSuccess')} (${data.public_address})`
                : t('tunnels.playitClaimSuccess'),
            });
            await fetchTunnels();
            return;
          }

          if (data.status === 'UserRejected') {
            setClaimSession(null);
            setClaimError(t('tunnels.playitClaimRejected'));
            return;
          }

          setClaimSession((prev) =>
            prev ? { ...prev, status: data.status } : prev,
          );
          schedulePoll(2000);
        } catch (err) {
          if (cancelled) return;
          setClaimError(
            getApiErrorMessage(err, 'Failed to poll Playit.gg claim status.'),
          );
          schedulePoll(3000);
        }
      }, delayMs);
    };

    schedulePoll(1500);

    return () => {
      cancelled = true;
      if (pollTimeoutRef.current !== null) {
        window.clearTimeout(pollTimeoutRef.current);
        pollTimeoutRef.current = null;
      }
    };
  }, [claimSession, fetchTunnels, isFormOpen, provider, servers, t]);

  const handleInstallPlayit = async () => {
    if (!api.installPlayitBinary) return;
    setInstallingPlayit(true);
    setClaimError('');
    try {
      await api.installPlayitBinary();
      await refreshPlayitStatus();
    } catch (err) {
      setClaimError(
        getApiErrorMessage(err, 'Failed to install Playit.gg agent binary.'),
      );
    } finally {
      setInstallingPlayit(false);
    }
  };

  const handleStartPlayitClaim = async () => {
    if (!api.startPlayitClaim) return;
    setStartingClaim(true);
    setClaimError('');
    try {
      const res = await api.startPlayitClaim();
      const session = res.data;
      setClaimSession(session);
      if (session?.claim_url) {
        window.open(session.claim_url, '_blank', 'noopener,noreferrer');
      }
    } catch (err) {
      setClaimError(
        getApiErrorMessage(err, 'Failed to start Playit.gg browser linking.'),
      );
    } finally {
      setStartingClaim(false);
    }
  };

  const openCreateModal = () => {
    const defaultServer = serverId
      ? servers.find((s) => s.id === serverId)
      : servers[0];
    setEditingTunnel(null);
    setSelectedServerId(defaultServer ? defaultServer.id : (serverId ?? ''));
    setName(defaultServer ? defaultServer.name : '');
    setLocalPort(defaultServer ? String(defaultServer.port) : '25565');
    setHostname('');
    setBinaryPath('');
    setArgs('');
    setSecret('');
    setEnabled(true);
    setAutoStart(false);
    setFormError('');
    setClaimError('');
    stopClaimPolling();
    setIsFormOpen(true);
  };

  const openEditModal = (tunnel: Tunnel, autoLinkPlayit = false) => {
    const resolvedServerId = tunnel.server_id || servers[0]?.id || '';
    const matched = resolvedServerId
      ? servers.find((s) => s.id === resolvedServerId)
      : undefined;
    setEditingTunnel(tunnel);
    setName(matched ? matched.name : tunnel.name);
    setSelectedServerId(resolvedServerId);
    setLocalPort(String(matched ? matched.port : tunnel.local_port));
    setHostname(tunnel.hostname ?? '');
    setBinaryPath(tunnel.binary_path ?? '');
    setArgs(Array.isArray(tunnel.args) ? tunnel.args.join(' ') : '');
    setSecret('');
    setEnabled(tunnel.enabled);
    setAutoStart(tunnel.auto_start);
    setFormError('');
    setClaimError('');
    stopClaimPolling();
    setIsFormOpen(true);
    if (autoLinkPlayit) {
      void handleStartPlayitClaim();
    }
  };

  const handleServerChange = (nextServerId: string) => {
    setSelectedServerId(nextServerId);
    const matched = servers.find((s) => s.id === nextServerId);
    if (matched) {
      setName(matched.name);
      if (matched.port) {
        setLocalPort(String(matched.port));
      }
    }
  };

  const handleSubmitForm = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!selectedServerId) {
      setFormError('Please select a server.');
      return;
    }

    const trimmedName = name.trim();
    const parsedPort = Number.parseInt(localPort, 10);

    if (!trimmedName) {
      setFormError('Tunnel name is required.');
      return;
    }
    if (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
      setFormError('Local port must be a whole number from 1 to 65535.');
      return;
    }

    const parsedArgs = args
      .trim()
      .split(/\s+/)
      .filter((token) => token.length > 0);

    const payload: TunnelInput = {
      name: trimmedName,
      provider,
      local_port: parsedPort,
      enabled: selectedServerId ? true : enabled,
      auto_start: selectedServerId ? false : autoStart,
      ...(selectedServerId ? { server_id: selectedServerId } : {}),
      ...(hostname.trim() ? { hostname: hostname.trim() } : {}),
      ...(binaryPath.trim() ? { binary_path: binaryPath.trim() } : {}),
      ...(parsedArgs.length > 0
        ? { args: parsedArgs }
        : editingTunnel
          ? { args: [] }
          : {}),
      ...(secret.trim() ? { secret: secret.trim() } : {}),
    };

    setIsSaving(true);
    setFormError('');
    try {
      if (editingTunnel) {
        await api.updateTunnel(editingTunnel.id, payload);
        setStatusNotice({
          type: 'success',
          message: `Updated tunnel "${trimmedName}".`,
        });
      } else {
        await api.createTunnel(payload);
        setStatusNotice({
          type: 'success',
          message: `Created tunnel "${trimmedName}".`,
        });
      }
      setIsFormOpen(false);
      await fetchTunnels();
    } catch (err) {
      setFormError(getApiErrorMessage(err, 'Failed to save tunnel.'));
    } finally {
      setIsSaving(false);
    }
  };

  const handleStart = async (tunnel: Tunnel) => {
    setActionTunnelId(tunnel.id);
    setStatusNotice(null);
    try {
      const response = await api.startTunnel(tunnel.id);
      const updated = response.data?.tunnel;
      if (updated) {
        setTunnels((prev) =>
          prev.map((item) => (item.id === updated.id ? updated : item)),
        );
      } else {
        await fetchTunnels();
      }
      setStatusNotice({
        type: 'success',
        message: `Started tunnel "${tunnel.name}".`,
      });
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, `Failed to start "${tunnel.name}".`),
      });
    } finally {
      setActionTunnelId(null);
    }
  };

  const handleStop = async (tunnel: Tunnel) => {
    setActionTunnelId(tunnel.id);
    setStatusNotice(null);
    try {
      const response = await api.stopTunnel(tunnel.id);
      const updated = response.data?.tunnel;
      if (updated) {
        setTunnels((prev) =>
          prev.map((item) => (item.id === updated.id ? updated : item)),
        );
      } else {
        await fetchTunnels();
      }
      setStatusNotice({
        type: 'success',
        message: `Stopped tunnel "${tunnel.name}".`,
      });
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, `Failed to stop "${tunnel.name}".`),
      });
    } finally {
      setActionTunnelId(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!tunnelToDelete) return;
    const target = tunnelToDelete;
    setTunnelToDelete(null);
    try {
      await api.deleteTunnel(target.id);
      setStatusNotice({
        type: 'success',
        message: `Deleted tunnel "${target.name}".`,
      });
      await fetchTunnels();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to delete tunnel.'),
      });
    }
  };

  const fetchLogs = useCallback(async (tunnel: Tunnel) => {
    setLoadingLogs(true);
    setLogsError('');
    try {
      const response = await api.getTunnelLogs(tunnel.id);
      setLogs(response.data?.logs ?? []);
    } catch (err) {
      setLogsError(getApiErrorMessage(err, 'Failed to load tunnel logs.'));
    } finally {
      setLoadingLogs(false);
    }
  }, []);

  const openLogsModal = (tunnel: Tunnel) => {
    setLogsTunnel(tunnel);
    setLogs([]);
    void fetchLogs(tunnel);
  };

  const getServerName = (id?: string | null) => {
    if (!id) return null;
    const found = servers.find((s) => s.id === id);
    return found ? found.name : id;
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div
        className={
          serverId
            ? 'tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4'
            : 'tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-4'
        }
      >
        <div className="tw:min-w-0 tw:flex-1">
          {serverId ? (
            <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
              <Globe size={18} className="tw:shrink-0 tw:text-primary" />
              <span>{t('tunnels.serverTitle')}</span>
            </h2>
          ) : (
            <h1 className="tw:m-0">{t('tunnels.title')}</h1>
          )}
          <p className="tw:mb-0 tw:mt-1 tw:text-sm tw:text-text-muted">
            {t('tunnels.description')}
          </p>
        </div>
        <div className="tw:flex tw:shrink-0 tw:items-center tw:gap-2">
          <Button
            variant="secondary"
            onClick={() => void fetchTunnels()}
            aria-label={t('tunnels.refreshAriaLabel')}
          >
            <RefreshCw size={15} />
          </Button>
          {!serverId && (
            <Button onClick={openCreateModal}>
              <Plus size={16} />
              {t('tunnels.createTunnel')}
            </Button>
          )}
        </div>
      </div>

      {statusNotice && (
        <div
          role={statusNotice.type === 'error' ? 'alert' : 'status'}
          className={`tw:rounded-xl tw:border tw:px-4 tw:py-3 tw:text-sm ${
            statusNotice.type === 'error'
              ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-red-300'
              : 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-emerald-300'
          }`}
        >
          {statusNotice.message}
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-red-300"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-center tw:text-sm tw:text-text-muted">
          {t('tunnels.loading')}
        </div>
      ) : tunnels.length === 0 ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center">
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('tunnels.empty')}
          </p>
        </div>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-3">
          {tunnels.map((tunnel) => {
            const isActive =
              tunnel.status === 'running' || tunnel.status === 'starting';
            const isBusy = actionTunnelId === tunnel.id;
            const serverName = getServerName(tunnel.server_id);
            const displayAddress =
              tunnel.public_address?.trim() || tunnel.hostname?.trim() || '';

            return (
              <div
                key={tunnel.id}
                className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4"
              >
                <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
                  <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2">
                    <span className="tw:text-base tw:font-semibold tw:text-text-main">
                      {tunnel.name}
                    </span>
                  </div>

                  {!serverId && (
                    <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2">
                      {tunnel.provider === 'playit' && !tunnel.has_secret && (
                        <Button
                          variant="secondary"
                          className="tw:px-3 tw:py-1.5 tw:text-xs"
                          onClick={() => openEditModal(tunnel, true)}
                          aria-label={`Link Playit for ${tunnel.name}`}
                        >
                          <Link2 size={13} />
                          {t('tunnels.playitLinkExistingButton')}
                        </Button>
                      )}
                      {!tunnel.server_id &&
                        (isActive ? (
                          <Button
                            variant="danger"
                            className="tw:px-3 tw:py-1.5 tw:text-xs"
                            disabled={isBusy}
                            onClick={() => void handleStop(tunnel)}
                            aria-label={`Stop ${tunnel.name}`}
                          >
                            <Square size={13} />
                            {isBusy ? t('tunnels.stopping') : t('common.stop')}
                          </Button>
                        ) : (
                          <Button
                            variant="primary"
                            className="tw:px-3 tw:py-1.5 tw:text-xs"
                            disabled={isBusy || !tunnel.enabled}
                            onClick={() => void handleStart(tunnel)}
                            aria-label={`Start ${tunnel.name}`}
                          >
                            <Play size={13} />
                            {isBusy ? t('tunnels.starting') : t('common.start')}
                          </Button>
                        ))}
                      <Button
                        variant="secondary"
                        className="tw:px-3 tw:py-1.5 tw:text-xs"
                        onClick={() => openLogsModal(tunnel)}
                        aria-label={`Logs for ${tunnel.name}`}
                      >
                        <ScrollText size={14} />
                        {t('tunnels.logs')}
                      </Button>
                      <Button
                        variant="secondary"
                        className="tw:px-2.5 tw:py-1.5 tw:text-xs"
                        aria-label={`Edit ${tunnel.name}`}
                        onClick={() => openEditModal(tunnel)}
                      >
                        <Edit size={14} />
                      </Button>
                      <Button
                        variant="danger"
                        className="tw:px-2.5 tw:py-1.5 tw:text-xs"
                        aria-label={`Delete ${tunnel.name}`}
                        onClick={() => setTunnelToDelete(tunnel)}
                      >
                        <Trash2 size={14} />
                      </Button>
                    </div>
                  )}
                </div>

                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-x-4 tw:gap-y-1 tw:text-xs tw:text-text-muted">
                  {serverName && (
                    <span>
                      {t('common.server')}:{' '}
                      <strong className="tw:font-medium tw:text-text-main">
                        {serverName}
                      </strong>
                    </span>
                  )}
                  <span>
                    {t('tunnels.local')}{' '}
                    <code className="tw:font-mono tw:text-text-main">
                      localhost:{tunnel.local_port}
                    </code>
                  </span>
                </div>

                {displayAddress && (
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2 tw:rounded-lg tw:border tw:border-emerald-500/25 tw:bg-emerald-500/10 tw:px-3 tw:py-2">
                    <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                      <Globe
                        size={14}
                        className="tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
                      />
                      <code className="tw:break-all tw:font-mono tw:text-xs tw:font-medium tw:text-[var(--badge-emerald-text)]">
                        {displayAddress}
                      </code>
                    </div>
                    <CopyButton
                      text={displayAddress}
                      variant="secondary"
                      className="tw:shrink-0 tw:px-2.5 tw:py-1 tw:text-xs"
                      aria-label={`Copy public address for ${tunnel.name}`}
                    >
                      {t('common.copy')}
                    </CopyButton>
                  </div>
                )}

                {tunnel.last_error && (
                  <div
                    role="alert"
                    className="tw:rounded-md tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-[var(--badge-red-text)]"
                  >
                    {tunnel.last_error}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <Modal
        isOpen={isFormOpen}
        onClose={() => setIsFormOpen(false)}
        title={
          editingTunnel ? t('tunnels.editTunnel') : t('tunnels.createTunnel')
        }
        contentClassName="tw:max-w-[620px]"
      >
        <form
          onSubmit={handleSubmitForm}
          className="tw:flex tw:flex-col tw:gap-4"
        >
          {formError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {formError}
            </div>
          )}

          <div>
            <label
              htmlFor="tunnel-server"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              {t('common.server')}
            </label>
            <select
              id="tunnel-server"
              className={INPUT_CLASS}
              value={selectedServerId}
              onChange={(e) => handleServerChange(e.target.value)}
              disabled={servers.length === 0}
              required
            >
              {servers.length === 0 ? (
                <option value="">{t('dashboard.empty')}</option>
              ) : (
                servers.map((server) => (
                  <option key={server.id} value={server.id}>
                    {server.name} (:{server.port})
                  </option>
                ))
              )}
            </select>
          </div>

          {provider === 'playit' && (
            <div className="tw:flex tw:flex-col tw:gap-3 tw:rounded-lg tw:border tw:border-indigo-500/30 tw:bg-indigo-500/5 tw:p-3.5">
              <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-2">
                <div>
                  <div className="tw:flex tw:items-center tw:gap-1.5 tw:text-sm tw:font-semibold tw:text-text-main">
                    <Link2 size={15} className="tw:text-indigo-400" />
                    <span>{t('tunnels.playitLinkTitle')}</span>
                  </div>
                  <p className="tw:mb-0 tw:mt-1 tw:text-xs tw:text-text-muted">
                    {t('tunnels.playitLinkHint')}
                  </p>
                </div>

                {playitStatus &&
                  !playitStatus.installed &&
                  playitStatus.platform_supported && (
                    <Button
                      type="button"
                      variant="secondary"
                      className="tw:px-2.5 tw:py-1 tw:text-xs"
                      disabled={installingPlayit}
                      onClick={() => void handleInstallPlayit()}
                    >
                      <Download size={13} />
                      {installingPlayit
                        ? t('tunnels.playitInstallingBinary')
                        : t('tunnels.playitInstallBinary')}
                    </Button>
                  )}
              </div>

              {playitStatus && !playitStatus.installed && (
                <p className="tw:m-0 tw:text-xs tw:text-amber-300">
                  {t('tunnels.playitBinaryMissing')}
                </p>
              )}

              {claimError && (
                <div
                  role="alert"
                  className="tw:rounded-md tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-[var(--badge-red-text)]"
                >
                  {claimError}
                </div>
              )}

              {claimSession ? (
                <div className="tw:flex tw:flex-col tw:gap-2 tw:rounded-md tw:border tw:border-indigo-500/25 tw:bg-bg-dark/60 tw:p-3">
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
                    <div className="tw:flex tw:items-center tw:gap-2 tw:text-xs">
                      <Loader2
                        size={14}
                        className="tw:animate-spin tw:text-indigo-400"
                      />
                      <span className="tw:font-medium tw:text-text-main">
                        {claimSession.status === 'WaitingForUser'
                          ? t('tunnels.playitClaimWaitingUser')
                          : t('tunnels.playitClaimWaitingVisit')}
                      </span>
                    </div>
                    <Button
                      type="button"
                      variant="secondary"
                      className="tw:px-2.5 tw:py-1 tw:text-xs"
                      onClick={stopClaimPolling}
                    >
                      {t('tunnels.playitStopLinking')}
                    </Button>
                  </div>

                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2 tw:text-xs">
                    <span className="tw:text-text-muted">
                      {t('tunnels.playitClaimCodeLabel')}
                    </span>
                    <code className="tw:rounded tw:border tw:border-border tw:bg-bg-card tw:px-2 tw:py-0.5 tw:font-mono tw:text-text-main">
                      {claimSession.code}
                    </code>
                    <a
                      href={claimSession.claim_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="tw:inline-flex tw:items-center tw:gap-1 tw:font-medium tw:text-indigo-400 tw:underline hover:tw:text-indigo-300"
                    >
                      {t('tunnels.playitClaimOpenBrowser')}
                      <ExternalLink size={12} />
                    </a>
                  </div>
                </div>
              ) : (
                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                  <Button
                    type="button"
                    variant={editingTunnel ? 'secondary' : 'primary'}
                    className="tw:px-3 tw:py-1.5 tw:text-xs"
                    disabled={startingClaim || isSaving || !selectedServerId}
                    onClick={() => void handleStartPlayitClaim()}
                  >
                    <ExternalLink size={13} />
                    {t('tunnels.playitLinkButton')}
                  </Button>
                </div>
              )}
            </div>
          )}

          <div className="tw:mt-2 tw:flex tw:justify-end tw:gap-2.5">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setIsFormOpen(false)}
              disabled={isSaving}
            >
              {t('common.cancel')}
            </Button>
            {editingTunnel && (
              <Button type="submit" disabled={isSaving || !selectedServerId}>
                {isSaving ? t('common.saving') : t('tunnels.saveTunnel')}
              </Button>
            )}
          </div>
        </form>
      </Modal>

      <Modal
        isOpen={!!logsTunnel}
        onClose={() => setLogsTunnel(null)}
        title={
          logsTunnel
            ? `${t('tunnels.logs')}: ${logsTunnel.name}`
            : t('tunnels.tunnelLogs')
        }
        contentClassName="tw:max-w-[760px]"
      >
        <div className="tw:flex tw:flex-col tw:gap-3">
          <div className="tw:flex tw:justify-end">
            <Button
              variant="secondary"
              className="tw:px-3 tw:py-1.5 tw:text-xs"
              disabled={loadingLogs || !logsTunnel}
              onClick={() => logsTunnel && void fetchLogs(logsTunnel)}
            >
              <RefreshCw size={14} />
              {t('common.refresh')}
            </Button>
          </div>

          {logsError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {logsError}
            </div>
          )}

          {loadingLogs ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              {t('tunnels.loadingLogs')}
            </div>
          ) : logs.length === 0 ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              {t('tunnels.noLogs')}
            </div>
          ) : (
            <pre className="tw:m-0 tw:max-h-[420px] tw:overflow-auto tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:p-3 tw:font-mono tw:text-xs tw:leading-relaxed tw:text-text-main">
              {logs.join('\n')}
            </pre>
          )}
        </div>
      </Modal>

      <ConfirmationModal
        isOpen={!!tunnelToDelete}
        onClose={() => setTunnelToDelete(null)}
        onConfirm={handleConfirmDelete}
        title="Delete Tunnel"
        message={
          tunnelToDelete
            ? `Are you sure you want to delete tunnel "${tunnelToDelete.name}"?`
            : ''
        }
        confirmText="Delete"
        isDangerous
      />
    </div>
  );
};
