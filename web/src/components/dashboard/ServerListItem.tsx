import {
  BarChart3,
  Cpu,
  Globe,
  HardDrive,
  MemoryStick,
  Play,
  Server as ServerIcon,
  Square,
  Users,
} from 'lucide-react';
import { Link } from 'react-router-dom';

import React, { useEffect, useState } from 'react';

import { useCopy } from '../../hooks/useCopy';
import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { Server, ServerStats, Tunnel } from '../../types';
import { formatBytes } from '../../utils/format';
import {
  hasAnyServerPermission,
  hasServerPermission,
} from '../../utils/permissions';
import { getDisplayServerEndpoints } from '../../utils/serverEndpoints';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';

interface ServerListItemProps {
  server: Server;
  stats?: ServerStats;
  onStart: (id: string) => void;
  onStop: (id: string) => void;
}

const ServerListItem: React.FC<ServerListItemProps> = ({
  server,
  stats,
  onStart,
  onStop,
}) => {
  const [iconError, setIconError] = useState(false);
  const [publicIP, setPublicIP] = useState<string>(
    typeof window !== 'undefined' ? window.location.hostname : 'localhost',
  );
  const [serverTunnels, setServerTunnels] = useState<Tunnel[]>([]);
  const { copy } = useCopy(1200);
  const { t } = useTranslation();

  useEffect(() => {
    const fetchPublicIP = async () => {
      try {
        const response = await api.getPublicIP();
        if (response.data?.public_ip) {
          setPublicIP(response.data.public_ip);
        }
      } catch (err) {
        console.error('Failed to fetch public IP:', err);
      }
    };

    fetchPublicIP();
  }, []);

  useEffect(() => {
    if (!api.listServerTunnels) return;
    let active = true;

    const loadTunnels = () => {
      void api
        .listServerTunnels(server.id)
        .then((res) => {
          if (active) {
            setServerTunnels(res.data?.tunnels ?? []);
          }
        })
        .catch(() => {});
    };

    loadTunnels();
    if (server.status !== 'RUNNING') {
      return () => {
        active = false;
      };
    }

    const timer = window.setInterval(loadTunnels, 5000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [server.id, server.status]);

  const activeTunnelAddress =
    serverTunnels
      .find(
        (tun) =>
          tun.enabled &&
          (tun.public_address?.trim() ||
            (tun.status === 'running' && tun.hostname?.trim())),
      )
      ?.public_address?.trim() ||
    serverTunnels
      .find(
        (tun) =>
          tun.enabled && tun.status === 'running' && tun.hostname?.trim(),
      )
      ?.hostname?.trim() ||
    '';

  const endpoints = getDisplayServerEndpoints(server, publicIP);
  const primaryEndpoint = endpoints[0];
  const address = primaryEndpoint?.address ?? '';
  const extraEndpointsTitle = endpoints
    .map(
      (endpoint) =>
        `${endpoint.label} (${endpoint.protocol.toUpperCase()}): ${endpoint.address}`,
    )
    .join('\n');
  const handleCopyAddress = () => {
    if (address) copy(address);
  };

  if (server.status === 'CREATING') {
    return (
      <div className="tw:flex tw:min-h-0 tw:flex-col tw:items-start tw:justify-between tw:gap-3 tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:px-4 tw:py-3 tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:min-[1350px]:min-h-[72px] tw:min-[1350px]:flex-row tw:min-[1350px]:items-center tw:min-[1350px]:px-5 tw:min-[1350px]:py-4">
        <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-4 tw:max-[1349px]:w-full">
          <div className="tw:h-2.5 tw:w-2.5 tw:shrink-0 tw:animate-pulse tw:rounded-full tw:bg-blue-500"></div>

          <div className="tw:box-border tw:flex tw:aspect-square tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-sm tw:bg-[var(--bg-elevated)] tw:text-base tw:font-semibold tw:text-text-muted">
            {server.name.charAt(0).toUpperCase()}
          </div>

          <div className="tw:flex tw:min-w-0 tw:overflow-hidden tw:flex-col tw:gap-1">
            <div className="tw:flex tw:items-center tw:gap-2">
              <span className="tw:overflow-hidden tw:text-[1.1rem] tw:font-semibold tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
                {server.name}
              </span>
            </div>
            <div className="tw:flex tw:items-center tw:gap-1.5 tw:text-[0.85rem] tw:text-text-muted">
              {t('dashboard.creating')}
            </div>
          </div>
        </div>
        <div>
          <div className="tw:rounded-sm tw:bg-blue-500/10 tw:px-3 tw:py-1 tw:font-mono tw:text-[0.9rem] tw:text-blue-500">
            {server.steps && server.steps.length > 0
              ? server.steps[server.steps.length - 1].label
              : t('dashboard.initializing')}
          </div>
        </div>
      </div>
    );
  }

  const isRunning = server.status === 'RUNNING';

  return (
    <div className="tw:flex tw:min-h-0 tw:flex-col tw:items-start tw:justify-between tw:gap-3 tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:px-4 tw:py-3 tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:min-[1350px]:min-h-[72px] tw:min-[1350px]:flex-row tw:min-[1350px]:items-center tw:min-[1350px]:px-5 tw:min-[1350px]:py-4">
      <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-4 tw:max-[1349px]:w-full tw:min-[1350px]:flex-1">
        <div
          className={`tw:h-2.5 tw:w-2.5 tw:shrink-0 tw:rounded-full ${isRunning ? 'tw:bg-emerald-500 tw:shadow-[0_0_10px_rgba(16,185,129,0.4)]' : 'tw:bg-red-500'}`}
        ></div>

        {!iconError ? (
          <img
            src={api.getServerIconUrl(server.id)}
            alt="Server Icon"
            onError={() => setIconError(true)}
            className="tw:aspect-square tw:h-9 tw:w-9 tw:shrink-0 tw:rounded-sm tw:bg-black/20 tw:object-contain [image-rendering:pixelated]"
          />
        ) : (
          <div className="tw:box-border tw:flex tw:aspect-square tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-sm tw:bg-[var(--bg-elevated)] tw:text-base tw:font-semibold tw:text-text-muted">
            {server.name.charAt(0).toUpperCase()}
          </div>
        )}

        <div className="tw:flex tw:min-w-0 tw:overflow-hidden tw:flex-col tw:gap-1 tw:max-[1349px]:flex-1 tw:min-[1350px]:flex-1 tw:min-[1350px]:overflow-visible">
          <div className="tw:flex tw:items-center tw:gap-2">
            <span className="tw:overflow-hidden tw:text-[1.1rem] tw:font-semibold tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
              {server.name}
            </span>
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-x-3 tw:gap-y-1.5 tw:text-[0.85rem] tw:text-text-muted tw:max-[481px]:flex-col tw:max-[481px]:items-start tw:max-[481px]:gap-1.5">
            <div className="tw:flex tw:items-center tw:gap-1.5 tw:whitespace-nowrap">
              <span className="tw:font-semibold tw:text-text-main">
                {server.typeId ?? server.loader}
              </span>
              <span>{server.version}</span>
            </div>
            <div className="tw:h-1 tw:w-1 tw:rounded-full tw:bg-text-muted tw:max-[481px]:hidden"></div>
            <div className="tw:flex tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1.5 tw:whitespace-nowrap tw:max-[481px]:w-full">
              {primaryEndpoint ? (
                <>
                  <div className="tw:inline-flex tw:h-6 tw:min-w-0 tw:max-w-full tw:flex-1 tw:items-center tw:gap-1.5 tw:overflow-hidden tw:rounded-[7px] tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2">
                    <ServerIcon
                      size={15}
                      aria-hidden="true"
                      className="tw:shrink-0 tw:text-text-muted"
                    />
                    <button
                      type="button"
                      onClick={handleCopyAddress}
                      aria-label={t('dashboard.copyAddress')}
                      className="tw:h-full tw:min-w-0 tw:flex-1 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-[0.78rem] tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-text-muted tw:transition-colors tw:duration-150 tw:hover:text-text-main tw:focus-visible:outline-2 tw:focus-visible:outline-offset-2 tw:focus-visible:outline-indigo-500/70"
                      title={
                        endpoints.length > 1
                          ? extraEndpointsTitle
                          : t('dashboard.clickToCopy')
                      }
                    >
                      {address}
                    </button>
                  </div>
                  {endpoints.length > 1 && (
                    <span
                      title={extraEndpointsTitle}
                      className="tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-1.5 tw:py-0.5 tw:font-mono tw:text-[0.7rem] tw:text-text-muted"
                    >
                      +{endpoints.length - 1}
                    </span>
                  )}

                  <CopyButton
                    text={address}
                    aria-label={t('dashboard.copyAddress')}
                    variant="secondary"
                    title={t('dashboard.copyToClipboard')}
                    className="tw:inline-flex tw:h-9! tw:min-h-[36px]! tw:w-9! tw:min-w-[36px]! tw:p-0! tw:shrink-0 tw:items-center tw:justify-center tw:overflow-visible tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-[var(--text-secondary)] tw:transition-none tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-[var(--text-primary)] tw:focus:outline-2 tw:focus:outline-offset-2 tw:focus:outline-primary/20 tw:sm:h-6! tw:sm:min-h-6! tw:sm:w-6! tw:sm:min-w-6!"
                  />
                </>
              ) : (
                <span className="tw:text-xs tw:text-text-muted">
                  {t('dashboard.noPublicEndpoints')}
                </span>
              )}
            </div>
          </div>
          {activeTunnelAddress && (
            <div className="tw:mt-1 tw:flex tw:min-w-0 tw:items-center tw:gap-1.5">
              <div
                className="tw:inline-flex tw:h-6 tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1.5 tw:overflow-hidden tw:rounded-[7px] tw:border tw:border-emerald-500/35 tw:bg-emerald-500/10 tw:px-2"
                title="Playit.gg public tunnel address"
              >
                <Globe
                  size={13}
                  aria-hidden="true"
                  className="tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
                />
                <button
                  type="button"
                  onClick={() => copy(activeTunnelAddress)}
                  aria-label="Copy Playit.gg tunnel address"
                  className="tw:h-full tw:min-w-0 tw:flex-1 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-[0.78rem] tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-[var(--badge-emerald-text)] tw:transition-opacity hover:tw:opacity-85"
                  title={t('dashboard.clickToCopy')}
                >
                  {activeTunnelAddress}
                </button>
              </div>
              <CopyButton
                text={activeTunnelAddress}
                aria-label="Copy Playit.gg tunnel address"
                variant="secondary"
                title={t('dashboard.copyToClipboard')}
                className="tw:inline-flex tw:h-9! tw:min-h-[36px]! tw:w-9! tw:min-w-[36px]! tw:p-0! tw:shrink-0 tw:items-center tw:justify-center tw:overflow-visible tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-[var(--text-secondary)] tw:transition-none tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-[var(--text-primary)] tw:sm:h-6! tw:sm:min-h-6! tw:sm:w-6! tw:sm:min-w-6!"
              />
            </div>
          )}
        </div>
      </div>

      <div className="tw:grid tw:w-full tw:shrink-0 tw:grid-cols-2 tw:sm:grid-cols-4 tw:items-center tw:gap-3 tw:border-t tw:border-border tw:pt-3 tw:min-[1350px]:ml-auto tw:min-[1350px]:flex tw:min-[1350px]:w-auto tw:min-[1350px]:shrink tw:min-[1350px]:gap-4 tw:min-[1350px]:border-0 tw:min-[1350px]:pt-0">
        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-1 tw:border-r tw:border-border tw:pr-3 tw:min-[1350px]:min-w-[70px]">
          <Cpu size={22} aria-hidden="true" className="tw:text-text-muted" />
          <div className="tw:text-[0.65rem] tw:font-medium tw:tracking-[0.02em] tw:text-text-muted tw:uppercase tw:min-[1350px]:text-xs">
            {t('dashboard.cpu')}
          </div>
          <div className="tw:text-center tw:font-mono tw:text-[0.75rem] tw:font-semibold tw:text-text-main tw:min-[1350px]:text-[0.95rem]">
            {isRunning
              ? stats
                ? `${stats.cpu.toFixed(1)}%`
                : t('dashboard.unavailable')
              : server.status === 'STOPPED'
                ? '0.0%'
                : t('dashboard.unavailable')}
          </div>
        </div>

        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-1 tw:sm:border-r tw:sm:border-border tw:sm:pr-3 tw:min-[1350px]:min-w-[70px]">
          <MemoryStick
            size={22}
            aria-hidden="true"
            className="tw:text-text-muted"
          />
          <div className="tw:text-[0.65rem] tw:font-medium tw:tracking-[0.02em] tw:text-text-muted tw:uppercase tw:min-[1350px]:text-xs">
            {t('dashboard.memory')}
          </div>
          <div className="tw:text-center tw:font-mono tw:text-[0.75rem] tw:font-semibold tw:text-text-main tw:min-[1350px]:text-[0.95rem]">
            {isRunning
              ? stats
                ? `${formatBytes(stats.ram)} / ${formatBytes(server.ram * 1024 * 1024)}`
                : `${t('dashboard.unavailable')} / ${formatBytes(server.ram * 1024 * 1024)}`
              : server.status === 'STOPPED'
                ? `0 B / ${formatBytes(server.ram * 1024 * 1024)}`
                : `${t('dashboard.unavailable')} / ${formatBytes(server.ram * 1024 * 1024)}`}
          </div>
        </div>

        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-1 tw:border-r tw:border-border tw:pr-3 tw:min-[1350px]:min-w-[70px]">
          <HardDrive
            size={22}
            aria-hidden="true"
            className="tw:text-text-muted"
          />
          <div className="tw:text-[0.65rem] tw:font-medium tw:tracking-[0.02em] tw:text-text-muted tw:uppercase tw:min-[1350px]:text-xs">
            {t('dashboard.disk')}
          </div>
          <div className="tw:text-center tw:font-mono tw:text-[0.75rem] tw:font-semibold tw:text-text-main tw:min-[1350px]:text-[0.95rem]">
            {stats
              ? formatBytes(stats.disk)
              : server.status === 'STOPPED'
                ? '0 B'
                : t('dashboard.unavailable')}
          </div>
        </div>

        {server.capabilities?.players === true && (
          <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-1 tw:min-[1350px]:min-w-[70px]">
            <Users
              size={22}
              aria-hidden="true"
              className="tw:text-text-muted"
            />
            <div className="tw:text-[0.65rem] tw:font-medium tw:tracking-[0.02em] tw:text-text-muted tw:uppercase tw:min-[1350px]:text-xs">
              {t('dashboard.players')}
            </div>
            <div className="tw:text-center tw:font-mono tw:text-[0.75rem] tw:font-semibold tw:text-text-main tw:min-[1350px]:text-[0.95rem]">
              {isRunning
                ? stats
                  ? `${stats.onlinePlayers} / ${stats.maxPlayers}`
                  : t('dashboard.unavailable')
                : server.status === 'STOPPED'
                  ? '0 / 0'
                  : t('dashboard.unavailable')}
            </div>
          </div>
        )}

        {server.capabilities?.metrics?.length ? (
          <div className="tw:col-span-full tw:flex tw:flex-wrap tw:gap-x-4 tw:gap-y-1 tw:border-t tw:border-border tw:pt-2 tw:text-xs">
            {server.capabilities.metrics.map((metric) => (
              <span key={metric.id}>
                {metric.name}:{' '}
                {isRunning && stats?.additional?.[metric.id] !== undefined
                  ? `${String(stats.additional[metric.id])}${metric.unit ? ` ${metric.unit}` : ''}`
                  : t('dashboard.unavailable')}
              </span>
            ))}
          </div>
        ) : null}

        <div className="tw:col-span-full tw:flex tw:w-full tw:min-w-0 tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:border-t tw:border-border tw:pt-3 tw:sm:justify-end tw:min-[1350px]:ml-3 tw:min-[1350px]:w-auto tw:min-[1350px]:min-w-[180px] tw:min-[1350px]:flex-nowrap tw:min-[1350px]:justify-start tw:min-[1350px]:border-t-0 tw:min-[1350px]:border-l tw:min-[1350px]:pt-0 tw:min-[1350px]:pl-3">
          {hasServerPermission(server.permissions, 'power.control') &&
            (isRunning ? (
              <Button
                variant="danger"
                onClick={() => onStop(server.id)}
                className="tw:max-sm:h-11 tw:max-sm:flex-1 tw:max-sm:text-base"
              >
                <Square size={20} fill="currentColor" /> {t('common.stop')}
              </Button>
            ) : (
              <Button
                onClick={() => onStart(server.id)}
                disabled={server.status !== 'STOPPED'}
                className="tw:max-sm:h-11 tw:max-sm:flex-1 tw:max-sm:text-base"
              >
                <Play size={20} /> {t('common.start')}
              </Button>
            ))}

          {hasAnyServerPermission(server.permissions, [
            'console.read',
            'files.read',
            'backups.read',
            'addons.manage',
            'settings.edit',
          ]) && (
            <Link
              to={`/servers/${server.id}`}
              aria-label={t('dashboard.viewServerDetails')}
              className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-sm tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-0 tw:text-[var(--text-primary)] tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated-hover)] tw:max-sm:h-11 tw:max-sm:w-11 tw:max-sm:rounded-lg"
              title={t('dashboard.openServerDashboard')}
            >
              <BarChart3 size={24} />
            </Link>
          )}
        </div>
      </div>
    </div>
  );
};

export default ServerListItem;
