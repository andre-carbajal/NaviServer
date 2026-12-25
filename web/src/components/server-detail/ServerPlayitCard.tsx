import { Globe, Link2, Loader2, Unlink } from 'lucide-react';
import { Link } from 'react-router-dom';

import React, { useCallback, useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { PlayitAgent, Server, Tunnel } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { CopyButton } from '../ui/CopyButton';
import { FieldLabel, Input, Select } from '../ui/FormField';

export interface ServerPlayitCardProps {
  server: Server;
  canManage: boolean;
  onTunnelChange?: () => void;
}

export const ServerPlayitCard: React.FC<ServerPlayitCardProps> = ({
  server,
  canManage,
  onTunnelChange,
}) => {
  const { t } = useTranslation();
  const [tunnels, setTunnels] = useState<Tunnel[]>([]);
  const [agents, setAgents] = useState<PlayitAgent[]>([]);
  const [selectedAgentId, setSelectedAgentId] = useState('');
  const [tunnelName, setTunnelName] = useState(server.name || '');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [isEnabling, setIsEnabling] = useState(false);
  const [isDisabling, setIsDisabling] = useState(false);
  const [confirmDisableOpen, setConfirmDisableOpen] = useState(false);

  const loadData = useCallback(async () => {
    if (!api.listServerTunnels || !api.listPlayitAgents) {
      setLoading(false);
      return;
    }

    setError('');
    try {
      const [tunnelsRes, agentsRes] = await Promise.all([
        api.listServerTunnels(server.id),
        api.listPlayitAgents(),
      ]);
      const nextTunnels = tunnelsRes.data?.tunnels ?? [];
      const nextAgents = agentsRes.data?.agents ?? [];
      setTunnels(nextTunnels);
      setAgents(nextAgents);
      setSelectedAgentId((prev) => {
        if (prev && nextAgents.some((agent) => agent.id === prev)) {
          return prev;
        }
        return nextAgents[0]?.id ?? '';
      });
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load Playit.gg status.'));
    } finally {
      setLoading(false);
    }
  }, [server.id]);

  useEffect(() => {
    setLoading(true);
    setNotice('');
    setTunnelName(server.name || '');
    void loadData();
  }, [loadData, server.name]);

  const activeTunnel =
    tunnels.find((item) => item.provider === 'playit' && item.enabled) ??
    tunnels.find((item) => item.provider === 'playit') ??
    null;

  const displayAddress =
    activeTunnel?.public_address?.trim() ||
    activeTunnel?.hostname?.trim() ||
    '';

  useEffect(() => {
    if (!activeTunnel || displayAddress || !api.listServerTunnels) return;

    const timer = window.setInterval(() => {
      void api
        .listServerTunnels(server.id)
        .then((res) => {
          setTunnels(res.data?.tunnels ?? []);
        })
        .catch(() => {});
    }, 5000);
    return () => window.clearInterval(timer);
  }, [activeTunnel, displayAddress, server.id]);

  const activeAgentName =
    agents.find((agent) => agent.id === activeTunnel?.agent_id)?.name ||
    t('serverPlayit.unknownAgent');

  const handleEnable = async () => {
    if (!selectedAgentId || !api.enableServerPlayit) return;
    setIsEnabling(true);
    setError('');
    setNotice('');
    try {
      await api.enableServerPlayit(
        server.id,
        selectedAgentId,
        tunnelName.trim() || server.name,
      );
      await loadData();
      setNotice(t('serverPlayit.enabledSuccess'));
      onTunnelChange?.();
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to enable Playit.gg.'));
    } finally {
      setIsEnabling(false);
    }
  };

  const handleConfirmDisable = async () => {
    if (!api.disableServerPlayit) return;
    setIsDisabling(true);
    setError('');
    setNotice('');
    try {
      await api.disableServerPlayit(server.id);
      await loadData();
      setNotice(t('serverPlayit.disabledSuccess'));
      onTunnelChange?.();
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to disable Playit.gg.'));
    } finally {
      setIsDisabling(false);
    }
  };

  return (
    <>
      <Card padding="md" className="tw:flex tw:flex-col tw:gap-4">
        <div className="tw:flex tw:items-center tw:gap-3">
          <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-primary/25 tw:bg-primary/10 tw:text-primary">
            <Globe size={18} />
          </div>
          <div className="tw:min-w-0">
            <h3 className="tw:m-0 tw:text-base tw:font-semibold tw:text-text-main">
              {t('serverPlayit.title')}
            </h3>
            <p className="tw:m-0 tw:text-xs tw:text-text-muted">
              {t('serverPlayit.description')}
            </p>
          </div>
        </div>

        {error && (
          <div
            role="alert"
            className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-xs tw:text-[var(--badge-red-text)]"
          >
            {error}
          </div>
        )}

        {notice && (
          <div
            role="status"
            className="tw:rounded-lg tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-3 tw:py-2 tw:text-xs tw:text-[var(--badge-emerald-text)]"
          >
            {notice}
          </div>
        )}

        {loading ? (
          <p className="tw:m-0 tw:text-xs tw:text-text-muted">
            {t('serverPlayit.loading')}
          </p>
        ) : activeTunnel ? (
          <div className="tw:flex tw:flex-col tw:gap-3">
            <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
              <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-x-4 tw:gap-y-1 tw:text-xs tw:text-text-muted">
                {activeTunnel.name && (
                  <span>
                    {t('serverPlayit.tunnelName')}:{' '}
                    <strong className="tw:font-medium tw:text-text-main">
                      {activeTunnel.name}
                    </strong>
                  </span>
                )}
                <span>
                  {t('serverPlayit.activeAgent')}:{' '}
                  <strong className="tw:font-medium tw:text-text-main">
                    {activeAgentName}
                  </strong>
                </span>
              </div>

              {canManage && (
                <Button
                  type="button"
                  variant="danger"
                  className="tw:px-3 tw:py-1.5 tw:text-xs"
                  disabled={isDisabling}
                  onClick={() => setConfirmDisableOpen(true)}
                >
                  <Unlink size={14} />
                  {isDisabling
                    ? t('serverPlayit.disabling')
                    : t('serverPlayit.disableButton')}
                </Button>
              )}
            </div>

            {displayAddress ? (
              <div className="tw:flex tw:flex-col tw:gap-1.5">
                <span className="tw:text-xs tw:font-medium tw:text-text-muted">
                  {t('serverPlayit.publicAddress')}
                </span>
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
                    aria-label={`Copy public address for ${server.name}`}
                  >
                    {t('common.copy')}
                  </CopyButton>
                </div>
              </div>
            ) : (
              <div className="tw:flex tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/40 tw:px-3 tw:py-2 tw:text-xs tw:text-text-muted">
                <Loader2 size={14} className="tw:shrink-0 tw:animate-spin" />
                <span>{t('serverPlayit.pendingAddress')}</span>
              </div>
            )}

            {activeTunnel.last_error && (
              <div
                role="alert"
                className="tw:rounded-md tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-[var(--badge-red-text)]"
              >
                {activeTunnel.last_error}
              </div>
            )}
          </div>
        ) : agents.length === 0 ? (
          <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/40 tw:px-3.5 tw:py-3">
            <p className="tw:m-0 tw:text-xs tw:text-text-muted">
              {t('serverPlayit.noAgents')}
            </p>
            <Link
              to="/tunnels"
              className="tw:inline-flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-medium tw:text-primary tw:no-underline hover:tw:underline"
            >
              <Link2 size={13} />
              {t('serverPlayit.goToTunnels')}
            </Link>
          </div>
        ) : (
          <div className="tw:flex tw:flex-wrap tw:items-end tw:gap-2.5">
            <div className="tw:min-w-[180px] tw:flex-1">
              <FieldLabel htmlFor={`server-playit-name-${server.id}`}>
                {t('serverPlayit.tunnelName')}
              </FieldLabel>
              <Input
                id={`server-playit-name-${server.id}`}
                type="text"
                value={tunnelName}
                onChange={(e) => setTunnelName(e.target.value)}
                placeholder={
                  server.name || t('serverPlayit.tunnelNamePlaceholder')
                }
                disabled={!canManage || isEnabling}
              />
            </div>
            <div className="tw:min-w-[180px] tw:flex-1">
              <FieldLabel htmlFor={`server-playit-agent-${server.id}`}>
                {t('serverPlayit.selectAgent')}
              </FieldLabel>
              <Select
                id={`server-playit-agent-${server.id}`}
                value={selectedAgentId}
                onChange={(e) => setSelectedAgentId(e.target.value)}
                disabled={!canManage || isEnabling}
              >
                {agents.map((agent) => (
                  <option key={agent.id} value={agent.id}>
                    {agent.name}
                  </option>
                ))}
              </Select>
            </div>
            <Button
              type="button"
              disabled={!canManage || isEnabling || !selectedAgentId}
              onClick={() => void handleEnable()}
            >
              <Globe size={15} />
              {isEnabling
                ? t('serverPlayit.enabling')
                : t('serverPlayit.enableButton')}
            </Button>
          </div>
        )}
      </Card>

      <ConfirmationModal
        isOpen={confirmDisableOpen}
        onClose={() => setConfirmDisableOpen(false)}
        onConfirm={() => void handleConfirmDisable()}
        title={t('serverPlayit.disableTitle')}
        message={t('serverPlayit.disableMessage', { name: server.name })}
        confirmText={t('serverPlayit.disableButton')}
        cancelText={t('common.cancel')}
        isDangerous
      />
    </>
  );
};
