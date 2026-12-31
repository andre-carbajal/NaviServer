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
import { formatServerLoaderLabel } from '../../utils/serverDetail';
import {
  type DisplayServerEndpoint,
  getDisplayServerEndpoints,
} from '../../utils/serverEndpoints';
import { Button } from '../ui/Button';
import { CopyButton } from '../ui/CopyButton';

interface ServerListItemProps {
  server: Server;
  stats?: ServerStats;
  onStart: (id: string) => void;
  onStop: (id: string) => void;
}

const resolveActiveTunnel = (serverTunnels: Tunnel[]) => {
  const activeTunnel =
    serverTunnels.find(
      (tun) =>
        tun.enabled &&
        (tun.public_address?.trim() ||
          (tun.status === 'running' && tun.hostname?.trim())),
    ) ??
    serverTunnels.find(
      (tun) => tun.enabled && tun.status === 'running' && tun.hostname?.trim(),
    );
  const address =
    activeTunnel?.public_address?.trim() ||
    activeTunnel?.hostname?.trim() ||
    '';
  const showBedrockPlayitPort =
    activeTunnel?.protocol === 'both' &&
    Boolean(address) &&
    !address.includes(':');
  return { address, showBedrockPlayitPort };
};

const formatRunningMetric = (
  isRunning: boolean,
  status: Server['status'],
  hasStats: boolean,
  runningValue: string,
  stoppedValue: string,
  unavailableLabel: string,
): string => {
  if (isRunning) {
    return hasStats ? runningValue : unavailableLabel;
  }
  return status === 'STOPPED' ? stoppedValue : unavailableLabel;
};

const ServerAvatar: React.FC<{ server: Server }> = ({ server }) => {
  const [failedServerId, setFailedServerId] = useState<string | null>(null);
  const iconError = failedServerId === server.id;

  if (!iconError) {
    return (
      <img
        src={api.getServerIconUrl(server.id)}
        alt="Server Icon"
        onError={() => setFailedServerId(server.id)}
        className="tw:aspect-square tw:h-8 tw:w-8 tw:shrink-0 tw:rounded-sm tw:bg-black/20 tw:object-contain [image-rendering:pixelated]"
      />
    );
  }

  return (
    <div className="tw:box-border tw:flex tw:aspect-square tw:h-8 tw:w-8 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-sm tw:bg-[var(--bg-elevated)] tw:text-sm tw:font-semibold tw:text-text-muted">
      {server.name.charAt(0).toUpperCase()}
    </div>
  );
};

const CreatingServerItem: React.FC<{
  server: Server;
  creatingLabel: string;
  initializingLabel: string;
}> = ({ server, creatingLabel, initializingLabel }) => (
  <div className="tw:flex tw:flex-col tw:items-start tw:justify-between tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:px-3.5 tw:py-2.5 tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:sm:flex-row tw:sm:items-center tw:sm:px-4">
    <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-3">
      <div className="tw:h-2.5 tw:w-2.5 tw:shrink-0 tw:animate-pulse tw:rounded-full tw:bg-blue-500"></div>
      <ServerAvatar server={server} />
      <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-0.5 tw:overflow-hidden">
        <div className="tw:flex tw:items-center tw:gap-2">
          <span className="tw:overflow-hidden tw:text-[0.98rem] tw:font-semibold tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
            {server.name}
          </span>
        </div>
        <div className="tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:text-text-muted">
          {creatingLabel}
        </div>
      </div>
    </div>
    <div className="tw:shrink-0">
      <div className="tw:rounded-sm tw:bg-blue-500/10 tw:px-2.5 tw:py-1 tw:font-mono tw:text-xs tw:text-blue-500">
        {server.steps && server.steps.length > 0
          ? server.steps[server.steps.length - 1].label
          : initializingLabel}
      </div>
    </div>
  </div>
);

const ServerEndpointBadges: React.FC<{
  endpoints: DisplayServerEndpoint[];
  tunnelAddress: string;
  showBedrockPlayitPort: boolean;
  onCopy: (value: string) => void;
}> = ({ endpoints, tunnelAddress, showBedrockPlayitPort, onCopy }) => {
  const { t } = useTranslation();
  const primaryEndpoint = endpoints[0];
  const address = primaryEndpoint?.address ?? '';
  const extraEndpointsTitle = endpoints
    .map(
      (endpoint) =>
        `${endpoint.label} (${endpoint.protocol.toUpperCase()}): ${endpoint.address}`,
    )
    .join('\n');

  return (
    <>
      <div className="tw:flex tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1 tw:whitespace-nowrap">
        {primaryEndpoint ? (
          <>
            <div className="tw:inline-flex tw:h-[22px] tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1.5 tw:overflow-hidden tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-1.5">
              <ServerIcon
                size={13}
                aria-hidden="true"
                className="tw:shrink-0 tw:text-text-muted"
              />
              <button
                type="button"
                onClick={() => address && onCopy(address)}
                aria-label={t('dashboard.copyAddress')}
                className="tw:h-full tw:min-w-0 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-[0.74rem] tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-text-muted tw:transition-colors tw:duration-150 tw:hover:text-text-main tw:focus-visible:outline-2 tw:focus-visible:outline-offset-2 tw:focus-visible:outline-indigo-500/70"
                title={
                  endpoints.length > 1
                    ? extraEndpointsTitle
                    : t('dashboard.clickToCopy')
                }
              >
                {address}
              </button>
            </div>

            <CopyButton
              text={address}
              aria-label={t('dashboard.copyAddress')}
              variant="secondary"
              title={t('dashboard.copyToClipboard')}
              className="tw:inline-flex tw:h-[22px]! tw:min-h-[22px]! tw:w-[22px]! tw:min-w-[22px]! tw:p-0! tw:shrink-0 tw:items-center tw:justify-center tw:overflow-visible tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-[var(--text-secondary)] tw:transition-none tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-[var(--text-primary)] tw:focus:outline-2 tw:focus:outline-offset-2 tw:focus:outline-primary/20"
            />
          </>
        ) : (
          <span className="tw:text-xs tw:text-text-muted">
            {t('dashboard.noPublicEndpoints')}
          </span>
        )}
      </div>
      {tunnelAddress && (
        <div className="tw:flex tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1">
          <div
            className="tw:inline-flex tw:h-[22px] tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1 tw:overflow-hidden tw:rounded-md tw:border tw:border-emerald-500/35 tw:bg-emerald-500/10 tw:px-1.5"
            title={
              showBedrockPlayitPort
                ? 'Playit.gg public tunnel address (Port 19132)'
                : 'Playit.gg public tunnel address'
            }
          >
            <Globe
              size={12}
              aria-hidden="true"
              className="tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
            />
            <button
              type="button"
              onClick={() => onCopy(tunnelAddress)}
              aria-label="Copy Playit.gg tunnel address"
              className="tw:h-full tw:min-w-0 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-[0.74rem] tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-[var(--badge-emerald-text)] tw:transition-opacity tw:hover:opacity-85"
              title={t('dashboard.clickToCopy')}
            >
              {tunnelAddress}
              {showBedrockPlayitPort && (
                <span className="tw:opacity-75">:19132</span>
              )}
            </button>
          </div>
          <CopyButton
            text={tunnelAddress}
            aria-label="Copy Playit.gg tunnel address"
            variant="secondary"
            title={t('dashboard.copyToClipboard')}
            className="tw:inline-flex tw:h-[22px]! tw:min-h-[22px]! tw:w-[22px]! tw:min-w-[22px]! tw:p-0! tw:shrink-0 tw:items-center tw:justify-center tw:overflow-visible tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-[var(--text-secondary)] tw:transition-none tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-[var(--text-primary)]"
          />
        </div>
      )}
    </>
  );
};

const ServerStatsSummary: React.FC<{
  server: Server;
  stats?: ServerStats;
  isRunning: boolean;
}> = ({ server, stats, isRunning }) => {
  const { t } = useTranslation();
  const unavailable = t('dashboard.unavailable');
  const hasStats = Boolean(stats);

  const cpuValue = formatRunningMetric(
    isRunning,
    server.status,
    hasStats,
    stats ? `${stats.cpu.toFixed(1)}%` : unavailable,
    '0.0%',
    unavailable,
  );
  const ramValue = formatRunningMetric(
    isRunning,
    server.status,
    hasStats,
    stats ? formatBytes(stats.ram) : unavailable,
    '0 B',
    unavailable,
  );
  const diskValue = stats
    ? formatBytes(stats.disk)
    : server.status === 'STOPPED'
      ? '0 B'
      : unavailable;
  const playersValue = formatRunningMetric(
    isRunning,
    server.status,
    hasStats,
    stats ? `${stats.onlinePlayers} / ${stats.maxPlayers}` : unavailable,
    '0 / 0',
    unavailable,
  );

  return (
    <div className="tw:flex tw:w-full tw:flex-col tw:gap-1.5 tw:sm:col-span-2 tw:sm:row-start-2 tw:min-[1120px]:w-auto tw:min-[1120px]:shrink-0">
      <div className="tw:grid tw:w-full tw:grid-cols-2 tw:items-center tw:gap-y-2 tw:border-t tw:border-border tw:pt-2 tw:sm:grid-cols-4 tw:min-[1120px]:flex tw:min-[1120px]:w-auto tw:min-[1120px]:items-center tw:min-[1120px]:gap-0 tw:min-[1120px]:border-0 tw:min-[1120px]:pt-0">
        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-0.5 tw:border-r tw:border-border tw:px-2.5 tw:min-[1120px]:min-w-[66px]">
          <div className="tw:flex tw:items-center tw:gap-1 tw:text-[0.65rem] tw:font-medium tw:tracking-[0.03em] tw:text-text-muted tw:uppercase">
            <Cpu size={13} aria-hidden="true" className="tw:shrink-0" />
            <span>{t('dashboard.cpu')}</span>
          </div>
          <div className="tw:whitespace-nowrap tw:text-center tw:font-mono tw:text-xs tw:font-semibold tw:text-text-main">
            {cpuValue}
          </div>
        </div>

        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-0.5 tw:px-2.5 tw:sm:border-r tw:sm:border-border tw:min-[1120px]:min-w-[96px]">
          <div className="tw:flex tw:items-center tw:gap-1 tw:text-[0.65rem] tw:font-medium tw:tracking-[0.03em] tw:text-text-muted tw:uppercase">
            <MemoryStick size={13} aria-hidden="true" className="tw:shrink-0" />
            <span>{t('dashboard.memory')}</span>
          </div>
          <div className="tw:whitespace-nowrap tw:text-center tw:font-mono tw:text-xs tw:font-semibold tw:text-text-main">
            {ramValue}
          </div>
        </div>

        <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-0.5 tw:border-r tw:border-border tw:px-2.5 tw:min-[1120px]:min-w-[82px]">
          <div className="tw:flex tw:items-center tw:gap-1 tw:text-[0.65rem] tw:font-medium tw:tracking-[0.03em] tw:text-text-muted tw:uppercase">
            <HardDrive size={13} aria-hidden="true" className="tw:shrink-0" />
            <span>{t('dashboard.disk')}</span>
          </div>
          <div className="tw:whitespace-nowrap tw:text-center tw:font-mono tw:text-xs tw:font-semibold tw:text-text-main">
            {diskValue}
          </div>
        </div>

        {server.capabilities?.players === true && (
          <div className="tw:flex tw:min-w-0 tw:flex-col tw:items-center tw:gap-0.5 tw:px-2.5 tw:min-[1120px]:min-w-[66px]">
            <div className="tw:flex tw:items-center tw:gap-1 tw:text-[0.65rem] tw:font-medium tw:tracking-[0.03em] tw:text-text-muted tw:uppercase">
              <Users size={13} aria-hidden="true" className="tw:shrink-0" />
              <span>{t('dashboard.players')}</span>
            </div>
            <div className="tw:whitespace-nowrap tw:text-center tw:font-mono tw:text-xs tw:font-semibold tw:text-text-main">
              {playersValue}
            </div>
          </div>
        )}
      </div>

      {server.capabilities?.metrics?.length ? (
        <div className="tw:flex tw:flex-wrap tw:gap-x-3 tw:gap-y-1 tw:border-t tw:border-border tw:pt-1.5 tw:text-xs tw:text-text-muted">
          {server.capabilities.metrics.map((metric) => {
            const rawMetric = stats?.additional?.[metric.id];
            const metricUnit = metric.unit ? ` ${metric.unit}` : '';
            const metricDisplay =
              isRunning && rawMetric !== undefined
                ? `${typeof rawMetric === 'string' || typeof rawMetric === 'number' || typeof rawMetric === 'boolean' ? String(rawMetric) : JSON.stringify(rawMetric)}${metricUnit}`
                : unavailable;
            return (
              <span key={metric.id}>
                {metric.name}: {metricDisplay}
              </span>
            );
          })}
        </div>
      ) : null}
    </div>
  );
};

const ServerListItem: React.FC<ServerListItemProps> = ({
  server,
  stats,
  onStart,
  onStop,
}) => {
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

    void fetchPublicIP();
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

  if (server.status === 'CREATING') {
    return (
      <CreatingServerItem
        server={server}
        creatingLabel={t('dashboard.creating')}
        initializingLabel={t('dashboard.initializing')}
      />
    );
  }

  const { address: activeTunnelAddress, showBedrockPlayitPort } =
    resolveActiveTunnel(serverTunnels);
  const endpoints = getDisplayServerEndpoints(server, publicIP);
  const loaderLabel = formatServerLoaderLabel(server.metadata);
  const isRunning = server.status === 'RUNNING';
  const canPower = hasServerPermission(server.permissions, 'power.control');
  const canViewDetails = hasAnyServerPermission(server.permissions, [
    'console.read',
    'files.read',
    'backups.read',
    'addons.manage',
    'settings.edit',
  ]);

  return (
    <div className="tw:grid tw:grid-cols-1 tw:gap-2.5 tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:px-3.5 tw:py-2.5 tw:transition-colors tw:duration-200 tw:hover:bg-[var(--bg-elevated)] tw:sm:grid-cols-[minmax(0,1fr)_auto] tw:sm:items-center tw:sm:gap-x-3 tw:sm:gap-y-2 tw:min-[1120px]:flex tw:min-[1120px]:flex-row tw:min-[1120px]:items-center tw:min-[1120px]:gap-3 tw:min-[1120px]:px-4">
      <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-3 tw:sm:col-start-1 tw:sm:row-start-1 tw:min-[1120px]:flex-1">
        <div
          className={`tw:h-2.5 tw:w-2.5 tw:shrink-0 tw:rounded-full ${isRunning ? 'tw:bg-emerald-500 tw:shadow-[0_0_8px_rgba(16,185,129,0.45)]' : 'tw:bg-red-500'}`}
        ></div>

        <ServerAvatar server={server} />

        <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-0.5 tw:overflow-hidden">
          <div className="tw:flex tw:items-center tw:gap-2">
            <span className="tw:overflow-hidden tw:text-[0.98rem] tw:leading-tight tw:font-semibold tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
              {server.name}
            </span>
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-x-2 tw:gap-y-1 tw:text-xs tw:text-text-muted">
            <div className="tw:flex tw:items-center tw:gap-1.5 tw:whitespace-nowrap">
              <span className="tw:font-semibold tw:text-text-main">
                {server.typeId ?? server.pluginId ?? ''}
              </span>
              {loaderLabel && (
                <>
                  <span>•</span>
                  <span>{loaderLabel}</span>
                </>
              )}
              <span>•</span>
              <span>{server.version}</span>
            </div>
            <div className="tw:h-1 tw:w-1 tw:rounded-full tw:bg-text-muted tw:max-[481px]:hidden"></div>
            <ServerEndpointBadges
              endpoints={endpoints}
              tunnelAddress={activeTunnelAddress}
              showBedrockPlayitPort={showBedrockPlayitPort}
              onCopy={(value) => void copy(value)}
            />
          </div>
        </div>
      </div>

      <ServerStatsSummary server={server} stats={stats} isRunning={isRunning} />

      <div className="tw:flex tw:w-full tw:min-w-0 tw:items-center tw:justify-end tw:gap-2 tw:border-t tw:border-border tw:pt-2 tw:sm:col-start-2 tw:sm:row-start-1 tw:sm:w-auto tw:sm:border-t-0 tw:sm:pt-0 tw:min-[1120px]:shrink-0 tw:min-[1120px]:border-l tw:min-[1120px]:border-border tw:min-[1120px]:pl-3">
        {canPower &&
          (isRunning ? (
            <Button
              variant="danger"
              onClick={() => onStop(server.id)}
              className="tw:h-8 tw:px-3 tw:text-xs tw:max-sm:h-9 tw:max-sm:flex-1"
            >
              <Square size={14} fill="currentColor" /> {t('common.stop')}
            </Button>
          ) : (
            <Button
              onClick={() => onStart(server.id)}
              disabled={server.status !== 'STOPPED'}
              className="tw:h-8 tw:px-3 tw:text-xs tw:max-sm:h-9 tw:max-sm:flex-1"
            >
              <Play size={14} /> {t('common.start')}
            </Button>
          ))}

        {canViewDetails && (
          <Link
            to={`/servers/${server.id}`}
            aria-label={t('dashboard.viewServerDetails')}
            className="tw:flex tw:h-8 tw:w-8 tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-0 tw:text-[var(--text-primary)] tw:transition-all tw:duration-200 tw:hover:bg-[var(--bg-elevated-hover)] tw:max-sm:h-9 tw:max-sm:w-9"
            title={t('dashboard.openServerDashboard')}
          >
            <BarChart3 size={18} />
          </Link>
        )}
      </div>
    </div>
  );
};

export default ServerListItem;
