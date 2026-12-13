import { ArrowLeft } from 'lucide-react';
import { Link } from 'react-router-dom';

import { type ReactNode, useEffect, useState } from 'react';

import { api } from '../../services/api';
import type { Server } from '../../types';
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
  children,
}: {
  server: Server;
  subtitle: ReactNode;
  icon: ReactNode;
  children?: ReactNode;
}) {
  const [publicIP, setPublicIP] = useState(
    typeof window !== 'undefined' ? window.location.hostname : 'localhost',
  );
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

  return (
    <header className="tw:flex tw:min-w-0 tw:items-center tw:gap-3.5 tw:rounded-2xl tw:border tw:border-border tw:bg-bg-card tw:p-3.5 tw:max-[1024px]:!flex-col tw:max-[1024px]:!items-stretch tw:max-[1024px]:!gap-2.5 tw:max-[1024px]:!p-3">
      <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-3.5 tw:max-[1024px]:!w-full tw:max-[480px]:!gap-2">
        <Link
          to="/"
          className="tw:flex tw:h-[42px] tw:w-[42px] tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border tw:border-border tw:bg-white/[0.02] tw:text-text-muted tw:no-underline tw:hover:bg-white/[0.06] tw:hover:text-text-main tw:max-[640px]:h-12 tw:max-[640px]:w-12"
          title="Back to dashboard"
          aria-label="Back to dashboard"
        >
          <ArrowLeft size={22} />
        </Link>
        <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-3 tw:max-[640px]:!gap-2.5">
          <div className="tw:flex tw:h-10 tw:w-10 tw:shrink-0 tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-lg tw:max-[640px]:h-11 tw:max-[640px]:w-11">
            {icon}
          </div>
          <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-1.5">
            <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2.5">
              <h1 className="tw:m-0 tw:min-w-0 tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap tw:text-[1.8rem] tw:leading-[1.1] tw:max-[1024px]:text-2xl tw:max-[640px]:text-2xl">
                {server.name}
              </h1>
              <span
                className={`tw:rounded-full tw:px-3 tw:py-1 tw:text-[0.75rem] tw:font-bold tw:tracking-[0.04em] tw:text-white tw:max-[640px]:px-3.5 tw:max-[640px]:py-1.5 tw:max-[640px]:text-[0.8rem] ${statusClass(server.status)}`}
                aria-label={`Status: ${server.status}`}
              >
                {server.status}
              </span>
            </div>
            <div className="tw:flex tw:min-w-0 tw:flex-wrap tw:items-center tw:gap-2 tw:text-[0.9rem] tw:text-text-muted tw:max-[640px]:text-[0.82rem]">
              {subtitle}
            </div>
          </div>
        </div>
      </div>

      <div
        className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-wrap tw:items-center tw:gap-2 tw:max-[1024px]:!w-full"
        aria-label="Server endpoints"
      >
        {endpoints.length ? (
          endpoints.map((endpoint) => (
            <div
              key={endpoint.id}
              className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1 tw:rounded-lg tw:border tw:border-white/10 tw:bg-white/4 tw:px-2.5 tw:py-1.5"
            >
              <span className="tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-semibold tw:text-text-main">
                {endpoint.label}
                <span className="tw:font-normal tw:uppercase tw:text-text-muted">
                  {endpoint.protocol}
                </span>
              </span>
              <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-1.5">
                <span className="tw:font-mono tw:text-xs tw:text-text-main">
                  {endpoint.address}
                </span>
                <CopyButton
                  text={endpoint.address}
                  title={`Copy ${endpoint.label} address`}
                  aria-label={`Copy ${endpoint.label} address`}
                  className="tw:!h-6 tw:!w-6 tw:!min-h-6 tw:!min-w-6 tw:shrink-0 tw:p-0"
                />
              </div>
              <span className="tw:text-[0.7rem] tw:text-text-muted">
                Bind: {endpoint.bind}
              </span>
            </div>
          ))
        ) : (
          <span className="tw:text-sm tw:text-text-muted">
            No public endpoints
          </span>
        )}
      </div>

      {children && (
        <div className="tw:flex tw:shrink-0 tw:items-center tw:gap-2 tw:max-[1024px]:!w-full tw:max-[1024px]:!justify-between">
          {children}
        </div>
      )}
    </header>
  );
}
