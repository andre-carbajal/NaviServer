import {
  Edit,
  Globe,
  Lock,
  Play,
  Plus,
  RefreshCw,
  ScrollText,
  Square,
  Trash2,
} from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type {
  Server,
  Tunnel,
  TunnelInput,
  TunnelProvider,
  TunnelStatus,
} from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';
import { Modal } from '../ui/Modal';

const INPUT_CLASS =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary';

const PROVIDER_LABELS: Record<TunnelProvider, string> = {
  cloudflared: 'Cloudflared',
  playit: 'Playit.gg',
  frp: 'FRP',
};

const PROVIDER_BADGE_CLASSES: Record<TunnelProvider, string> = {
  cloudflared: 'tw:border-orange-500/35 tw:bg-orange-500/15 tw:text-orange-300',
  playit: 'tw:border-indigo-500/35 tw:bg-indigo-500/15 tw:text-indigo-300',
  frp: 'tw:border-cyan-500/35 tw:bg-cyan-500/15 tw:text-cyan-300',
};

const STATUS_BADGE_CLASSES: Record<TunnelStatus, string> = {
  running: 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-emerald-300',
  starting: 'tw:border-amber-500/30 tw:bg-amber-500/15 tw:text-amber-300',
  error: 'tw:border-red-500/30 tw:bg-red-500/15 tw:text-red-300',
  stopped: 'tw:border-border tw:bg-white/5 tw:text-text-muted',
};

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
  const [provider, setProvider] = useState<TunnelProvider>('cloudflared');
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

  const openCreateModal = () => {
    setEditingTunnel(null);
    setName('');
    setProvider('cloudflared');
    setSelectedServerId(serverId ?? '');
    setLocalPort('25565');
    setHostname('');
    setBinaryPath('');
    setArgs('');
    setSecret('');
    setEnabled(true);
    setAutoStart(false);
    setFormError('');
    setIsFormOpen(true);
  };

  const openEditModal = (tunnel: Tunnel) => {
    setEditingTunnel(tunnel);
    setName(tunnel.name);
    setProvider(tunnel.provider);
    setSelectedServerId(tunnel.server_id ?? '');
    setLocalPort(String(tunnel.local_port));
    setHostname(tunnel.hostname ?? '');
    setBinaryPath(tunnel.binary_path ?? '');
    setArgs(Array.isArray(tunnel.args) ? tunnel.args.join(' ') : '');
    setSecret('');
    setEnabled(tunnel.enabled);
    setAutoStart(tunnel.auto_start);
    setFormError('');
    setIsFormOpen(true);
  };

  const handleServerChange = (nextServerId: string) => {
    setSelectedServerId(nextServerId);
    const matched = servers.find((s) => s.id === nextServerId);
    if (matched && matched.port) {
      setLocalPort(String(matched.port));
    }
  };

  const handleSubmitForm = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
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
      enabled,
      auto_start: autoStart,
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

            return (
              <div
                key={tunnel.id}
                className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4"
              >
                <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-3">
                  <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-1.5">
                    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                      <span className="tw:text-base tw:font-semibold tw:text-text-main">
                        {tunnel.name}
                      </span>
                      <span
                        className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium ${PROVIDER_BADGE_CLASSES[tunnel.provider]}`}
                      >
                        {PROVIDER_LABELS[tunnel.provider] ?? tunnel.provider}
                      </span>
                      <span
                        className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium tw:capitalize ${STATUS_BADGE_CLASSES[tunnel.status]}`}
                      >
                        {tunnel.status}
                      </span>
                      {tunnel.auto_start && (
                        <span className="tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:text-xs tw:text-text-muted">
                          {t('tunnels.autoStart')}
                        </span>
                      )}
                      {tunnel.has_secret && (
                        <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:text-xs tw:text-[var(--badge-emerald-text)]">
                          <Lock size={11} />
                          {t('tunnels.secret')}
                        </span>
                      )}
                    </div>

                    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-3 tw:text-xs tw:text-text-muted">
                      <span>
                        {t('tunnels.local')}{' '}
                        <code className="tw:font-mono tw:text-text-main">
                          localhost:{tunnel.local_port}
                        </code>
                      </span>
                      {serverName && (
                        <span>
                          {t('common.server')}:{' '}
                          <strong className="tw:font-medium tw:text-text-main">
                            {serverName}
                          </strong>
                        </span>
                      )}
                      {tunnel.hostname && (
                        <span>
                          {t('tunnels.hostname')}{' '}
                          <code className="tw:font-mono tw:text-text-main">
                            {tunnel.hostname}
                          </code>
                        </span>
                      )}
                    </div>

                    {tunnel.public_address && (
                      <div className="tw:mt-1 tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                        <span className="tw:text-xs tw:text-text-muted">
                          {t('tunnels.publicAddress')}
                        </span>
                        <code className="tw:rounded tw:border tw:border-emerald-500/25 tw:bg-emerald-500/10 tw:px-2.5 tw:py-0.5 tw:font-mono tw:text-xs tw:text-[var(--badge-emerald-text)]">
                          {tunnel.public_address}
                        </code>
                        <CopyButton
                          text={tunnel.public_address}
                          className="tw:px-2 tw:py-0.5 tw:text-xs"
                          aria-label={`Copy public address for ${tunnel.name}`}
                        >
                          {t('common.copy')}
                        </CopyButton>
                      </div>
                    )}

                    {tunnel.last_error && (
                      <div
                        role="alert"
                        className="tw:mt-1 tw:rounded-md tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-[var(--badge-red-text)]"
                      >
                        {tunnel.last_error}
                      </div>
                    )}
                  </div>

                  {!serverId && (
                    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                      {isActive ? (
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
                      )}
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

          <div className="tw:grid tw:grid-cols-1 tw:gap-3 tw:sm:grid-cols-2">
            <div>
              <label
                htmlFor="tunnel-name"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('common.name')}
              </label>
              <input
                id="tunnel-name"
                type="text"
                className={INPUT_CLASS}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. Survival Tunnel"
                required
              />
            </div>

            <div>
              <label
                htmlFor="tunnel-provider"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('tunnels.provider')}
              </label>
              <select
                id="tunnel-provider"
                className={INPUT_CLASS}
                value={provider}
                onChange={(e) => setProvider(e.target.value as TunnelProvider)}
              >
                <option value="cloudflared">Cloudflared</option>
                <option value="playit">Playit.gg</option>
                <option value="frp">FRP</option>
              </select>
            </div>
          </div>

          <div className="tw:grid tw:grid-cols-1 tw:gap-3 tw:sm:grid-cols-2">
            <div>
              <label
                htmlFor="tunnel-server"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('tunnels.serverOptional')}
              </label>
              <select
                id="tunnel-server"
                className={INPUT_CLASS}
                value={selectedServerId}
                onChange={(e) => handleServerChange(e.target.value)}
              >
                <option value="">{t('tunnels.noneCustomPort')}</option>
                {servers.map((server) => (
                  <option key={server.id} value={server.id}>
                    {server.name} (:{server.port})
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="tunnel-local-port"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('tunnels.localPort')}
              </label>
              <input
                id="tunnel-local-port"
                type="number"
                min={1}
                max={65535}
                step={1}
                className={INPUT_CLASS}
                value={localPort}
                onChange={(e) => setLocalPort(e.target.value)}
                required
              />
            </div>
          </div>

          <div className="tw:grid tw:grid-cols-1 tw:gap-3 tw:sm:grid-cols-2">
            <div>
              <label
                htmlFor="tunnel-hostname"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('tunnels.hostnameOptional')}
              </label>
              <input
                id="tunnel-hostname"
                type="text"
                className={INPUT_CLASS}
                value={hostname}
                onChange={(e) => setHostname(e.target.value)}
                placeholder="mc.example.com"
              />
            </div>

            <div>
              <label
                htmlFor="tunnel-binary-path"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('tunnels.binaryPathOptional')}
              </label>
              <input
                id="tunnel-binary-path"
                type="text"
                className={INPUT_CLASS}
                value={binaryPath}
                onChange={(e) => setBinaryPath(e.target.value)}
                placeholder={t('tunnels.binaryPathPlaceholder')}
              />
            </div>
          </div>

          <div>
            <label
              htmlFor="tunnel-args"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              {t('tunnels.extraArgsOptional')}
            </label>
            <input
              id="tunnel-args"
              type="text"
              className={INPUT_CLASS}
              value={args}
              onChange={(e) => setArgs(e.target.value)}
              placeholder="--protocol quic"
            />
          </div>

          <div>
            <label
              htmlFor="tunnel-secret"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              {t('tunnels.secretOptional')}
            </label>
            <input
              id="tunnel-secret"
              type="password"
              className={INPUT_CLASS}
              value={secret}
              onChange={(e) => setSecret(e.target.value)}
              placeholder={
                editingTunnel?.has_secret
                  ? t('settings.backupSecretConfigured')
                  : t('tunnels.secretPlaceholder')
              }
            />
          </div>

          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-5">
            <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
              <input
                type="checkbox"
                checked={enabled}
                onChange={(e) => setEnabled(e.target.checked)}
              />
              <span>{t('common.enabled')}</span>
            </label>

            <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
              <input
                type="checkbox"
                checked={autoStart}
                onChange={(e) => setAutoStart(e.target.checked)}
              />
              <span>{t('tunnels.autoStartOnBoot')}</span>
            </label>
          </div>

          <div className="tw:mt-2 tw:flex tw:justify-end tw:gap-2.5">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setIsFormOpen(false)}
              disabled={isSaving}
            >
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={isSaving}>
              {isSaving
                ? t('common.saving')
                : editingTunnel
                  ? t('tunnels.saveTunnel')
                  : t('tunnels.createTunnel')}
            </Button>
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
