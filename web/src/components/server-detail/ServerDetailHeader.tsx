import { ArrowLeft, Globe, Server as ServerIcon } from 'lucide-react';
import { Link } from 'react-router-dom';

import { type ReactNode, useEffect, useState } from 'react';

import { useCopy } from '../../hooks/useCopy';
import { api } from '../../services/api';
import type { Server, Tunnel } from '../../types';
import { getDisplayServerEndpoints } from '../../utils/serverEndpoints';
import { CopyButton } from '../ui/CopyButton';

const statusClass = (status: Server['status']) =>
  status === 'RUNNING'
    ? 'tw:bg-emerald-500'
    : status === 'STOPPED'
      ? 'tw:bg-red-500'
      : status === 'CREATING'
        ? 'tw:bg-blue-500'
        : 'tw:bg-orange-500';

export function ServerDetailHeader({
  server,
  subtitle,
  icon,
  headerBadge,
  children,
}: {
  server: Server;
  subtitle: ReactNode;
  icon: ReactNode;
  headerBadge?: ReactNode;
  children?: ReactNode;
}) {
  const [publicIP, setPublicIP] = useState(
    typeof window !== 'undefined' ? window.location.hostname : 'localhost',
  );
  const [serverTunnels, setServerTunnels] = useState<Tunnel[]>([]);
  const { copy } = useCopy(1500);
  const endpoints = getDisplayServerEndpoints(server, publicIP);

  useEffect(() => {
    let active = true;
    void api
      .getPublicIP()
      .then((response) => {
        if (active && response.data?.public_ip) {
          setPublicIP(response.data.public_ip);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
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
  const activeTunnelAddress =
    activeTunnel?.public_address?.trim() ||
    activeTunnel?.hostname?.trim() ||
    '';

  const showBedrockPlayitPort =
    activeTunnel?.protocol === 'both' &&
    Boolean(activeTunnelAddress) &&
    !activeTunnelAddress.includes(':');

  const hasPendingRunningTunnel =
    !activeTunnelAddress &&
    serverTunnels.some(
      (tun) =>
        tun.enabled && (tun.status === 'running' || tun.status === 'starting'),
    );

  const primaryEndpoint =
    endpoints.find((endpoint) => !endpoint.address.includes('-')) ??
    endpoints[0];

  const hasEndpointsBar =
    Boolean(primaryEndpoint) ||
    Boolean(activeTunnelAddress) ||
    hasPendingRunningTunnel;

  return (
    <header className="tw:flex tw:min-w-0 tw:flex-col tw:gap-3 tw:rounded-2xl tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:max-[640px]:!p-3">
      <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
        <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-3 tw:max-[480px]:!gap-2">
          <Link
            to="/"
            className="tw:flex tw:h-10 tw:w-10 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:no-underline tw:hover:bg-[var(--bg-elevated-hover)] tw:hover:text-text-main"
            title="Back to dashboard"
            aria-label="Back to dashboard"
          >
            <ArrowLeft size={20} />
          </Link>
          <div className="tw:flex tw:h-10 tw:w-10 tw:shrink-0 tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-lg">
            {icon}
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-0.5">
            <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2">
              <h1 className="tw:m-0 tw:min-w-0 tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap tw:text-2xl tw:leading-tight tw:max-[640px]:text-xl">
                {server.name}
              </h1>
              <span
                className={`tw:rounded-full tw:px-2.5 tw:py-0.5 tw:text-[0.7rem] tw:font-bold tw:tracking-[0.04em] tw:text-white ${statusClass(server.status)}`}
                aria-label={`Status: ${server.status}`}
              >
                {server.status}
              </span>
              {headerBadge}
            </div>
            <div className="tw:inline-flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-1.5 tw:text-xs tw:text-text-muted">
              {subtitle}
            </div>
          </div>
        </div>

        {children && (
          <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2 tw:max-[540px]:!w-full tw:max-[540px]:!justify-between">
            {children}
          </div>
        )}
      </div>

      {hasEndpointsBar && (
        <div
          className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2 tw:border-t tw:border-border/60 tw:pt-2.5"
          aria-label="Server endpoints"
        >
          {primaryEndpoint && (
            <div
              key={primaryEndpoint.id}
              className="tw:inline-flex tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1"
            >
              <div
                className="tw:inline-flex tw:h-8 tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1.5 tw:overflow-hidden tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:px-2.5"
                title={`${primaryEndpoint.label} (${primaryEndpoint.protocol.toUpperCase()}) • Bind: ${primaryEndpoint.bind}`}
              >
                <ServerIcon
                  size={13}
                  aria-hidden="true"
                  className="tw:shrink-0 tw:text-text-muted"
                />
                <button
                  type="button"
                  aria-label={`Copy ${primaryEndpoint.label} address`}
                  className="tw:h-full tw:min-w-0 tw:flex-1 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-xs tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main tw:transition-colors tw:duration-150 tw:hover:text-primary"
                  onClick={() => copy(primaryEndpoint.address)}
                  title="Click to copy server connection address"
                >
                  {primaryEndpoint.address}
                </button>
              </div>
              <CopyButton
                text={primaryEndpoint.address}
                variant="secondary"
                title={`Copy ${primaryEndpoint.label} address`}
                aria-label={`Copy ${primaryEndpoint.label} address`}
                className="tw:!h-8 tw:!w-8 tw:!min-h-[32px] tw:!min-w-[32px] tw:shrink-0 tw:p-0!"
              />
            </div>
          )}
          {activeTunnelAddress && (
            <div className="tw:inline-flex tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1">
              <div
                className="tw:inline-flex tw:h-8 tw:min-w-0 tw:max-w-full tw:items-center tw:gap-1.5 tw:overflow-hidden tw:rounded-lg tw:border tw:border-emerald-500/35 tw:bg-emerald-500/10 tw:px-2.5"
                title={
                  showBedrockPlayitPort
                    ? 'Playit.gg public tunnel address (Port 19132)'
                    : 'Playit.gg public tunnel address'
                }
              >
                <Globe
                  size={13}
                  aria-hidden="true"
                  className="tw:shrink-0 tw:text-[var(--badge-emerald-text)]"
                />
                <button
                  type="button"
                  aria-label="Copy Playit.gg tunnel address"
                  className="tw:h-full tw:min-w-0 tw:flex-1 tw:cursor-pointer tw:appearance-none tw:overflow-hidden tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:font-mono tw:text-xs tw:leading-none tw:text-ellipsis tw:whitespace-nowrap tw:text-[var(--badge-emerald-text)] tw:transition-opacity tw:hover:opacity-85"
                  onClick={() => copy(activeTunnelAddress)}
                  title="Click to copy Playit.gg address"
                >
                  {activeTunnelAddress}
                  {showBedrockPlayitPort && (
                    <span className="tw:opacity-75">:19132</span>
                  )}
                </button>
              </div>
              <CopyButton
                text={activeTunnelAddress}
                variant="secondary"
                title="Copy Playit.gg tunnel address"
                aria-label="Copy Playit.gg tunnel address"
                className="tw:!h-8 tw:!w-8 tw:!min-h-[32px] tw:!min-w-[32px] tw:shrink-0 tw:p-0!"
              />
            </div>
          )}
          {hasPendingRunningTunnel && (
            <Link
              to="/tunnels"
              className="tw:inline-flex tw:h-8 tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:border-indigo-500/35 tw:bg-indigo-500/10 tw:px-2.5 tw:text-xs tw:font-medium tw:text-primary tw:no-underline tw:hover:bg-indigo-500/20"
            >
              <Globe size={12} aria-hidden="true" />
              <span>Playit.gg active</span>
            </Link>
          )}
        </div>
      )}
    </header>
  );
}
