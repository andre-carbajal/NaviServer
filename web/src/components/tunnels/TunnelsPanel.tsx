import {
  AlertTriangle,
  Download,
  Edit,
  ExternalLink,
  Globe,
  Link2,
  Loader2,
  Plus,
  RefreshCw,
  ScrollText,
  Trash2,
} from 'lucide-react';

import React, { useCallback, useEffect, useRef, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type {
  PlayitAgent,
  PlayitBinaryStatus,
  PlayitClaimSession,
  Server,
  Tunnel,
} from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { CopyButton } from '../ui/CopyButton';
import { FieldLabel, Input, Select } from '../ui/FormField';
import { Modal } from '../ui/Modal';

export const TunnelsPanel: React.FC = () => {
  const { t } = useTranslation();
  const [agents, setAgents] = useState<PlayitAgent[]>([]);
  const [servers, setServers] = useState<Server[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [statusNotice, setStatusNotice] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  const [isLinkModalOpen, setIsLinkModalOpen] = useState(false);
  const [agentName, setAgentName] = useState('');

  const [agentToRename, setAgentToRename] = useState<PlayitAgent | null>(null);
  const [renameValue, setRenameValue] = useState('');
  const [renamingAgent, setRenamingAgent] = useState(false);

  const [addTunnelAgent, setAddTunnelAgent] = useState<PlayitAgent | null>(
    null,
  );
  const [selectedServerId, setSelectedServerId] = useState('');
  const [addingTunnel, setAddingTunnel] = useState(false);
  const [addTunnelError, setAddTunnelError] = useState('');

  const [tunnelToDelete, setTunnelToDelete] = useState<Tunnel | null>(null);

  const [agentToDelete, setAgentToDelete] = useState<PlayitAgent | null>(null);

  const [logsAgent, setLogsAgent] = useState<PlayitAgent | null>(null);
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
  const agentNameRef = useRef(agentName);
  agentNameRef.current = agentName;

  const fetchAgents = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = await api.listPlayitAgents();
      setAgents(response.data?.agents ?? []);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load Playit agents.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void fetchAgents();
  }, [fetchAgents]);

  useEffect(() => {
    const hasPendingPlayitAddress = agents.some((agent) =>
      (agent.tunnels ?? []).some(
        (item) =>
          (item.status === 'running' || item.status === 'starting') &&
          !item.public_address?.trim() &&
          !item.hostname?.trim(),
      ),
    );
    if (!hasPendingPlayitAddress) return;

    const timer = window.setInterval(() => {
      void fetchAgents();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [agents, fetchAgents]);

  useEffect(() => {
    if (!api.getServers) return;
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
  }, []);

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
    void refreshPlayitStatus();
  }, [refreshPlayitStatus]);

  useEffect(() => {
    if (!isLinkModalOpen) {
      stopClaimPolling();
      setClaimError('');
      return;
    }
    void refreshPlayitStatus();
  }, [isLinkModalOpen, refreshPlayitStatus, stopClaimPolling]);

  useEffect(() => {
    return () => {
      if (pollTimeoutRef.current !== null) {
        window.clearTimeout(pollTimeoutRef.current);
      }
    };
  }, []);

  useEffect(() => {
    if (!claimSession || !isLinkModalOpen) return;
    if (!api.pollPlayitAgentClaim) return;

    let cancelled = false;

    const schedulePoll = (delayMs: number) => {
      pollTimeoutRef.current = window.setTimeout(() => {
        void pollClaim();
      }, delayMs);
    };

    const pollClaim = async () => {
      if (cancelled) return;
      try {
        const effectiveName = agentNameRef.current.trim() || 'Playit Agent';
        const res = await api.pollPlayitAgentClaim({
          code: claimSession.code,
          name: effectiveName,
        });
        if (cancelled) return;

        const data = res.data;
        if (data.linked) {
          setClaimSession(null);
          setIsLinkModalOpen(false);
          setStatusNotice({
            type: 'success',
            message: t('tunnels.agentLinkedSuccess'),
          });
          await fetchAgents();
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
    };

    schedulePoll(1500);

    return () => {
      cancelled = true;
      if (pollTimeoutRef.current !== null) {
        window.clearTimeout(pollTimeoutRef.current);
        pollTimeoutRef.current = null;
      }
    };
  }, [claimSession, fetchAgents, isLinkModalOpen, t]);

  const handleInstallPlayit = async (fromBanner = false) => {
    if (!api.installPlayitBinary) return;
    setInstallingPlayit(true);
    setClaimError('');
    try {
      await api.installPlayitBinary();
      await refreshPlayitStatus();
      if (fromBanner) {
        setStatusNotice({
          type: 'success',
          message: t('tunnels.playitUpdateSuccess'),
        });
      }
    } catch (err) {
      const msg = getApiErrorMessage(
        err,
        'Failed to install Playit.gg agent binary.',
      );
      if (fromBanner) {
        setStatusNotice({ type: 'error', message: msg });
      } else {
        setClaimError(msg);
      }
    } finally {
      setInstallingPlayit(false);
    }
  };

  const handleStartPlayitClaim = async () => {
    if (!api.startPlayitAgentClaim) return;
    setStartingClaim(true);
    setClaimError('');
    try {
      const res = await api.startPlayitAgentClaim();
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

  const openLinkModal = () => {
    setAgentName('');
    setClaimError('');
    stopClaimPolling();
    setIsLinkModalOpen(true);
  };

  const openRenameModal = (agent: PlayitAgent) => {
    setAgentToRename(agent);
    setRenameValue(agent.name);
  };

  const handleRenameSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!agentToRename || !renameValue.trim() || !api.updatePlayitAgent) return;
    setRenamingAgent(true);
    try {
      const nextName = renameValue.trim();
      await api.updatePlayitAgent(agentToRename.id, nextName);
      setAgentToRename(null);
      setStatusNotice({
        type: 'success',
        message: t('tunnels.agentRenamed', { name: nextName }),
      });
      await fetchAgents();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to rename Playit agent.'),
      });
    } finally {
      setRenamingAgent(false);
    }
  };

  const openAddTunnelModal = (agent: PlayitAgent) => {
    const assignedServerIds = new Set(
      agents.flatMap((a) =>
        (a.tunnels ?? []).map((tun) => tun.server_id).filter(Boolean),
      ),
    );
    const eligibleServers = servers.filter(isTunnelEligibleServer);
    const available = eligibleServers.filter(
      (s) => !assignedServerIds.has(s.id),
    );
    const defaultSrv = available[0] ?? eligibleServers[0];
    setAddTunnelAgent(agent);
    setSelectedServerId(defaultSrv?.id ?? '');
    setAddTunnelError('');
  };

  const handleAddTunnelSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!addTunnelAgent || !selectedServerId || !api.enableServerPlayit) return;
    setAddingTunnel(true);
    setAddTunnelError('');
    try {
      const matched = servers.find((s) => s.id === selectedServerId);
      const effectiveName = matched?.name || 'Tunnel';
      const res = await api.enableServerPlayit(
        selectedServerId,
        addTunnelAgent.id,
      );
      setAddTunnelAgent(null);
      const baseMsg = t('tunnels.tunnelAdded', {
        name: effectiveName,
      });
      setStatusNotice({
        type: 'success',
        message: res?.data?.restart_required
          ? `${baseMsg} ${t('tunnels.restartRequired')}`
          : baseMsg,
      });
      await fetchAgents();
    } catch (err) {
      setAddTunnelError(
        getApiErrorMessage(err, 'Failed to create Playit.gg tunnel.'),
      );
    } finally {
      setAddingTunnel(false);
    }
  };

  const handleConfirmDeleteTunnel = async () => {
    if (
      !tunnelToDelete ||
      !tunnelToDelete.server_id ||
      !api.disableServerPlayit
    )
      return;
    const target = tunnelToDelete;
    setTunnelToDelete(null);
    try {
      await api.disableServerPlayit(target.server_id!);
      setStatusNotice({
        type: 'success',
        message: t('tunnels.tunnelDeleted', { name: target.name }),
      });
      await fetchAgents();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to remove tunnel.'),
      });
    }
  };

  const handleConfirmDelete = async () => {
    if (!agentToDelete) return;
    const target = agentToDelete;
    setAgentToDelete(null);
    try {
      await api.deletePlayitAgent(target.id);
      setStatusNotice({
        type: 'success',
        message: t('tunnels.agentDeleted', { name: target.name }),
      });
      await fetchAgents();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to delete Playit agent.'),
      });
    }
  };

  const fetchLogs = useCallback(async (agent: PlayitAgent) => {
    setLoadingLogs(true);
    setLogsError('');
    try {
      const response = await api.getPlayitAgentLogs(agent.id);
      setLogs(response.data?.logs ?? []);
    } catch (err) {
      setLogsError(getApiErrorMessage(err, 'Failed to load agent logs.'));
    } finally {
      setLoadingLogs(false);
    }
  }, []);

  const openLogsModal = (agent: PlayitAgent) => {
    setLogsAgent(agent);
    setLogs([]);
    void fetchLogs(agent);
  };

  const getServerById = (id?: string | null) => {
    if (!id) return null;
    return servers.find((s) => s.id === id) ?? null;
  };

  const getServerName = (id?: string | null) => {
    if (!id) return null;
    const found = getServerById(id);
    return found ? found.name : id;
  };

  const formatServerTypeLabel = (srv?: Server | null): string => {
    if (!srv) return '';
    const raw = (srv.typeId || srv.pluginId || '').trim();
    if (!raw) return '';
    return raw
      .split(/[-_\s]+/)
      .filter(Boolean)
      .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
      .join(' ');
  };

  const isTunnelEligibleServer = (srv?: Server | null): boolean => {
    if (!srv) return false;
    if (srv.capabilities && typeof srv.capabilities.tunnels === 'boolean') {
      return srv.capabilities.tunnels;
    }
    return true;
  };

  const eligibleServers = servers.filter(isTunnelEligibleServer);

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:flex-col tw:gap-3 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between">
        <div className="tw:min-w-0 tw:flex-1">
          <h1 className="tw:m-0">{t('tunnels.title')}</h1>
          <p className="tw:mb-0 tw:mt-1 tw:text-sm tw:text-text-muted">
            {t('tunnels.description')}
          </p>
        </div>
        <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2">
          <Button
            variant="secondary"
            className="tw:min-w-[39px] tw:px-2.5"
            onClick={() => void fetchAgents()}
            aria-label={t('tunnels.refreshAriaLabel')}
          >
            <RefreshCw size={15} />
          </Button>
          <Button onClick={openLinkModal}>
            <Plus size={16} />
            {t('tunnels.linkAgent')}
          </Button>
        </div>
      </div>

      {statusNotice && (
        <div
          role={statusNotice.type === 'error' ? 'alert' : 'status'}
          className={`tw:rounded-xl tw:border tw:px-4 tw:py-3 tw:text-sm ${
            statusNotice.type === 'error'
              ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]'
              : 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-[var(--badge-emerald-text)]'
          }`}
        >
          {statusNotice.message}
        </div>
      )}

      {playitStatus?.installed && playitStatus.outdated && (
        <div
          role="alert"
          className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:rounded-xl tw:border tw:border-amber-500/30 tw:bg-amber-500/10 tw:px-4 tw:py-3 tw:text-sm tw:text-[var(--badge-amber-text)]"
        >
          <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-start tw:gap-2.5">
            <AlertTriangle size={18} className="tw:mt-0.5 tw:shrink-0" />
            <div className="tw:min-w-0">
              <div className="tw:font-semibold">
                {t('tunnels.playitBinaryOutdatedTitle')}
              </div>
              <p className="tw:m-0 tw:mt-0.5 tw:text-xs">
                {playitStatus.version
                  ? t('tunnels.playitBinaryOutdated', {
                      version: playitStatus.version,
                    })
                  : t('tunnels.playitBinaryOutdatedUnknown')}
              </p>
            </div>
          </div>
          {playitStatus.platform_supported !== false && (
            <Button
              type="button"
              variant="secondary"
              className="tw:shrink-0 tw:px-3 tw:py-1.5 tw:text-xs"
              disabled={installingPlayit}
              onClick={() => void handleInstallPlayit(true)}
            >
              <Download size={13} />
              {installingPlayit
                ? t('tunnels.playitUpdatingBinary')
                : t('tunnels.playitUpdateBinary')}
            </Button>
          )}
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
        >
          {error}
        </div>
      )}

      {loading ? (
        <Card
          padding="lg"
          className="tw:text-center tw:text-sm tw:text-text-muted"
        >
          {t('tunnels.loading')}
        </Card>
      ) : agents.length === 0 ? (
        <Card padding="lg" className="tw:py-8 tw:text-center">
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('tunnels.agentsEmpty')}
          </p>
        </Card>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-3">
          {agents.map((agent) => {
            const agentTunnels = agent.tunnels ?? [];

            return (
              <Card
                key={agent.id}
                padding="sm"
                className="tw:flex tw:flex-col tw:gap-3"
              >
                <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
                  <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2">
                    <span className="tw:text-base tw:font-semibold tw:text-text-main">
                      {agent.name}
                    </span>
                  </div>

                  <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2">
                    <Button
                      variant="primary"
                      className="tw:min-h-[38px] tw:px-3 tw:py-1.5 tw:text-xs"
                      onClick={() => openAddTunnelModal(agent)}
                      aria-label={`Add tunnel to ${agent.name}`}
                    >
                      <Plus size={14} />
                      {t('tunnels.addTunnel')}
                    </Button>
                    <Button
                      variant="secondary"
                      className="tw:min-h-[38px] tw:px-3 tw:py-1.5 tw:text-xs"
                      onClick={() => openLogsModal(agent)}
                      aria-label={`Logs for ${agent.name}`}
                    >
                      <ScrollText size={14} />
                      {t('tunnels.logs')}
                    </Button>
                    <Button
                      variant="secondary"
                      className="tw:min-h-[38px] tw:min-w-[38px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                      aria-label={`Rename ${agent.name}`}
                      onClick={() => openRenameModal(agent)}
                    >
                      <Edit size={14} />
                    </Button>
                    <Button
                      variant="danger"
                      className="tw:min-h-[38px] tw:min-w-[38px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                      aria-label={`Delete ${agent.name}`}
                      onClick={() => setAgentToDelete(agent)}
                    >
                      <Trash2 size={14} />
                    </Button>
                  </div>
                </div>

                {agentTunnels.length === 0 ? (
                  <p className="tw:m-0 tw:text-xs tw:text-text-muted">
                    {t('tunnels.agentNoServers')}
                  </p>
                ) : (
                  <div className="tw:flex tw:flex-col tw:gap-2.5">
                    {agentTunnels.map((tunnel) => {
                      const linkedServer = getServerById(tunnel.server_id);
                      const serverName =
                        linkedServer?.name ||
                        getServerName(tunnel.server_id) ||
                        tunnel.name;
                      const serverTypeLabel =
                        formatServerTypeLabel(linkedServer);
                      const displayAddress =
                        tunnel.public_address?.trim() ||
                        tunnel.hostname?.trim() ||
                        '';
                      const showBedrockPort =
                        tunnel.protocol === 'both' &&
                        Boolean(displayAddress) &&
                        !displayAddress.includes(':');

                      return (
                        <div
                          key={tunnel.id}
                          className="tw:flex tw:flex-col tw:gap-2 tw:rounded-lg tw:border tw:border-border/70 tw:bg-[var(--bg-elevated)]/40 tw:p-3"
                        >
                          <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
                            <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-x-4 tw:gap-y-1 tw:text-xs tw:text-text-muted">
                              {tunnel.name && tunnel.name !== serverName && (
                                <span>
                                  {t('tunnels.tunnelLabel')}:{' '}
                                  <strong className="tw:font-medium tw:text-text-main">
                                    {tunnel.name}
                                  </strong>
                                </span>
                              )}
                              <span>
                                {t('common.server')}:{' '}
                                <strong className="tw:font-medium tw:text-text-main">
                                  {serverName}
                                </strong>
                              </span>
                              {serverTypeLabel && (
                                <span className="tw:rounded-full tw:border tw:border-border tw:bg-bg-card tw:px-2 tw:py-0.5 tw:text-[0.68rem] tw:font-medium tw:text-text-main">
                                  {serverTypeLabel}
                                </span>
                              )}
                              <span>
                                {t('tunnels.local')}{' '}
                                <code className="tw:font-mono tw:text-text-main">
                                  localhost:{tunnel.local_port}
                                </code>
                              </span>
                            </div>
                            {tunnel.server_id && (
                              <Button
                                variant="danger"
                                className="tw:min-h-[38px] tw:min-w-[38px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                                aria-label={`Remove tunnel ${tunnel.name || serverName}`}
                                onClick={() => setTunnelToDelete(tunnel)}
                              >
                                <Trash2 size={13} />
                              </Button>
                            )}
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
                                  {showBedrockPort && (
                                    <span className="tw:opacity-75">
                                      :19132
                                    </span>
                                  )}
                                </code>
                              </div>
                              <CopyButton
                                text={displayAddress}
                                variant="secondary"
                                className="tw:shrink-0 tw:px-2.5 tw:py-1 tw:text-xs"
                                aria-label={`Copy public address for ${serverName}`}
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

                {agent.last_error && (
                  <div
                    role="alert"
                    className="tw:rounded-md tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-[var(--badge-red-text)]"
                  >
                    {agent.last_error}
                  </div>
                )}
              </Card>
            );
          })}
        </div>
      )}

      <Modal
        isOpen={isLinkModalOpen}
        onClose={() => setIsLinkModalOpen(false)}
        title={t('tunnels.linkAgentTitle')}
        contentClassName="tw:max-w-[580px]"
      >
        <div className="tw:flex tw:flex-col tw:gap-4">
          <div>
            <FieldLabel htmlFor="playit-agent-name">
              {t('tunnels.agentNameLabel')}
            </FieldLabel>
            <Input
              id="playit-agent-name"
              type="text"
              value={agentName}
              onChange={(e) => setAgentName(e.target.value)}
              placeholder={t('tunnels.agentNamePlaceholder')}
              maxLength={64}
            />
          </div>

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
              <p className="tw:m-0 tw:text-xs tw:text-[var(--badge-amber-text)]">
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
              <div className="tw:flex tw:flex-col tw:gap-2 tw:rounded-md tw:border tw:border-indigo-500/25 tw:bg-[var(--bg-elevated)]/60 tw:p-3">
                <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
                  <div className="tw:flex tw:items-center tw:gap-2 tw:text-xs">
                    <Loader2
                      size={14}
                      className="tw:animate-spin tw:text-primary"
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
                    className="tw:inline-flex tw:items-center tw:gap-1 tw:font-medium tw:text-primary tw:underline tw:hover:text-primary-hover"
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
                  variant="primary"
                  className="tw:px-3 tw:py-1.5 tw:text-xs"
                  disabled={startingClaim}
                  onClick={() => void handleStartPlayitClaim()}
                >
                  <ExternalLink size={13} />
                  {t('tunnels.playitLinkButton')}
                </Button>
              </div>
            )}
          </div>

          <div className="tw:mt-1 tw:flex tw:justify-end">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setIsLinkModalOpen(false)}
            >
              {t('common.cancel')}
            </Button>
          </div>
        </div>
      </Modal>

      <Modal
        isOpen={!!logsAgent}
        onClose={() => setLogsAgent(null)}
        title={
          logsAgent
            ? `${t('tunnels.logs')}: ${logsAgent.name}`
            : t('tunnels.agentLogs')
        }
        contentClassName="tw:max-w-[760px]"
      >
        <div className="tw:flex tw:flex-col tw:gap-3">
          <div className="tw:flex tw:justify-end">
            <Button
              variant="secondary"
              className="tw:min-h-[38px] tw:px-3 tw:py-1.5 tw:text-xs"
              disabled={loadingLogs || !logsAgent}
              onClick={() => logsAgent && void fetchLogs(logsAgent)}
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

      <Modal
        isOpen={!!agentToRename}
        onClose={() => !renamingAgent && setAgentToRename(null)}
        title={t('tunnels.renameAgent')}
        contentClassName="tw:max-w-[440px]"
      >
        <form
          onSubmit={(e) => void handleRenameSubmit(e)}
          className="tw:flex tw:flex-col tw:gap-4"
        >
          <div>
            <FieldLabel htmlFor="playit-agent-rename">
              {t('common.name')}
            </FieldLabel>
            <Input
              id="playit-agent-rename"
              type="text"
              value={renameValue}
              onChange={(e) => setRenameValue(e.target.value)}
              placeholder={t('tunnels.agentNamePlaceholder')}
              required
              autoFocus
            />
          </div>
          <div className="tw:flex tw:justify-end tw:gap-2">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setAgentToRename(null)}
              disabled={renamingAgent}
            >
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              disabled={renamingAgent || !renameValue.trim()}
            >
              {renamingAgent ? t('common.saving') : t('common.save')}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        isOpen={!!addTunnelAgent}
        onClose={() => !addingTunnel && setAddTunnelAgent(null)}
        title={
          addTunnelAgent
            ? `${t('tunnels.addTunnel')} — ${addTunnelAgent.name}`
            : t('tunnels.addTunnel')
        }
        contentClassName="tw:max-w-[480px]"
      >
        <form
          onSubmit={(e) => void handleAddTunnelSubmit(e)}
          className="tw:flex tw:flex-col tw:gap-4"
        >
          {addTunnelError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-xs tw:text-[var(--badge-red-text)]"
            >
              {addTunnelError}
            </div>
          )}

          <div>
            <FieldLabel htmlFor="playit-add-tunnel-server">
              {t('common.server')}
            </FieldLabel>
            <Select
              id="playit-add-tunnel-server"
              value={selectedServerId}
              onChange={(e) => setSelectedServerId(e.target.value)}
              disabled={eligibleServers.length === 0 || addingTunnel}
              required
            >
              {eligibleServers.length === 0 ? (
                <option value="">{t('tunnels.noJavaServers')}</option>
              ) : (
                eligibleServers.map((srv) => {
                  const typeLabel = formatServerTypeLabel(srv);
                  return (
                    <option key={srv.id} value={srv.id}>
                      {typeLabel
                        ? `${srv.name} — ${typeLabel} (:${srv.port})`
                        : `${srv.name} (:${srv.port})`}
                    </option>
                  );
                })
              )}
            </Select>
          </div>

          <div className="tw:flex tw:justify-end tw:gap-2">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setAddTunnelAgent(null)}
              disabled={addingTunnel}
            >
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={addingTunnel || !selectedServerId}>
              {addingTunnel ? (
                <>
                  <Loader2 size={14} className="tw:animate-spin" />
                  {t('tunnels.enabling')}
                </>
              ) : (
                t('tunnels.addTunnel')
              )}
            </Button>
          </div>
        </form>
      </Modal>

      <ConfirmationModal
        isOpen={!!tunnelToDelete}
        onClose={() => setTunnelToDelete(null)}
        onConfirm={() => void handleConfirmDeleteTunnel()}
        title={t('tunnels.deleteTunnelTitle')}
        message={
          tunnelToDelete
            ? t('tunnels.deleteTunnelMessage', { name: tunnelToDelete.name })
            : ''
        }
        confirmText={t('common.delete')}
        cancelText={t('common.cancel')}
        isDangerous
      />

      <ConfirmationModal
        isOpen={!!agentToDelete}
        onClose={() => setAgentToDelete(null)}
        onConfirm={handleConfirmDelete}
        title={t('tunnels.deleteAgentTitle')}
        message={
          agentToDelete
            ? t('tunnels.deleteAgentMessage', { name: agentToDelete.name })
            : ''
        }
        confirmText={t('common.delete')}
        cancelText={t('common.cancel')}
        isDangerous
      />
    </div>
  );
};
