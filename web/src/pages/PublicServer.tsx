import {
  AlertCircle,
  Check,
  Loader2,
  Power,
  Square,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { useParams } from 'react-router-dom';

import React, { useCallback, useEffect, useState } from 'react';

import { CopyButton } from '../components/ui/CopyButton';
import { api } from '../services/api';
import { getApiErrorMessage } from '../utils/apiError';

interface PublicServerInfo {
  pluginId?: string;
  typeId?: string;
  capabilities?: { players?: boolean };
  name: string;
  version: string;
  status: string;
  id: string;
  onlinePlayers: number;
  maxPlayers: number;
  tunnel_address?: string;
}

const STATUS_BADGE_CLASSES: Record<string, string> = {
  RUNNING: 'tw:bg-green-600',
  STOPPED: 'tw:bg-red-500',
  CREATING: 'tw:bg-blue-500',
  STARTING: 'tw:bg-orange-500',
  STOPPING: 'tw:bg-orange-500',
};

const getStatusBadgeClass = (status: string): string =>
  STATUS_BADGE_CLASSES[status] ?? 'tw:bg-slate-600';

const PublicServerActionButton: React.FC<{
  status: string;
  actionLoading: boolean;
  onAction: (action: 'start' | 'stop') => Promise<void>;
}> = ({ status, actionLoading, onAction }) => {
  const isOffline = status === 'OFFLINE' || status === 'STOPPED';
  if (isOffline) {
    return (
      <button
        type="button"
        className="tw:flex tw:flex-1 tw:cursor-pointer tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:border tw:border-transparent tw:bg-primary tw:px-4 tw:py-3 tw:font-semibold tw:text-white tw:transition-all tw:duration-200 tw:hover:bg-primary-hover tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
        onClick={() => void onAction('start')}
        disabled={actionLoading}
      >
        {actionLoading ? (
          <Loader2 className="tw:animate-spin" />
        ) : (
          <Power size={20} />
        )}
        Start Server
      </button>
    );
  }

  const disabled =
    actionLoading || status === 'STOPPING' || status === 'STARTING';
  const cursorClass =
    status === 'STOPPING' || status === 'STARTING'
      ? 'tw:opacity-50'
      : 'tw:cursor-pointer';

  return (
    <button
      type="button"
      className={`tw:flex tw:flex-1 tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500 tw:px-4 tw:py-3 tw:font-semibold tw:text-white tw:transition-all tw:duration-200 tw:hover:bg-red-600 tw:disabled:cursor-not-allowed tw:disabled:opacity-50 ${cursorClass}`}
      onClick={() => void onAction('stop')}
      disabled={disabled}
    >
      {actionLoading ? (
        <Loader2 className="tw:animate-spin" />
      ) : (
        <Square size={20} />
      )}
      Stop Server
    </button>
  );
};

const PublicServer: React.FC = () => {
  const { token } = useParams<{ token: string }>();
  const [info, setInfo] = useState<PublicServerInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [actionLoading, setActionLoading] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);

  const fetchInfo = useCallback(async () => {
    if (!token) return;
    try {
      const res = await api.getPublicServerInfo(token);
      setInfo(res.data as unknown as PublicServerInfo);
      setError('');
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load server info'));
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    const initialFetch = window.setTimeout(() => {
      void fetchInfo();
    }, 0);
    const interval = setInterval(() => void fetchInfo(), 5000);
    return () => {
      window.clearTimeout(initialFetch);
      clearInterval(interval);
    };
  }, [fetchInfo, refreshKey]);

  const handleAction = async (action: 'start' | 'stop') => {
    if (!token) return;
    setActionLoading(true);
    setMessage('');
    try {
      await api.accessPublicLink(token, action);
      setMessage(`Server ${action} command sent!`);
      setTimeout(() => setRefreshKey((prev) => prev + 1), 1000);
    } catch (err) {
      setError(getApiErrorMessage(err, `Failed to ${action} server`));
    } finally {
      setActionLoading(false);
    }
  };

  if (loading) {
    return (
      <div className="tw:relative tw:z-[9999] tw:box-border tw:flex tw:min-h-dvh tw:w-full tw:items-center tw:justify-center tw:bg-bg-dark tw:p-5">
        <div className="tw:flex tw:items-center tw:justify-center tw:gap-2 tw:text-text-main">
          <Loader2 className="tw:animate-spin" size={32} /> Loading...
        </div>
      </div>
    );
  }

  if (error && !info) {
    return (
      <div className="tw:relative tw:z-[9999] tw:box-border tw:flex tw:min-h-dvh tw:w-full tw:items-center tw:justify-center tw:bg-bg-dark tw:p-5">
        <div className="tw:w-full tw:max-w-[400px] tw:rounded-3xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center tw:text-[var(--badge-red-text)] tw:shadow-[0_25px_50px_-12px_rgba(0,0,0,0.28)] tw:backdrop-blur-2xl tw:max-[480px]:rounded-2xl tw:max-[480px]:p-6">
          <AlertCircle size={48} className="tw:mx-auto tw:mb-4" />
          <p className="tw:m-0">{error}</p>
        </div>
      </div>
    );
  }

  if (!info) return null;

  const showPlayers =
    info.status === 'RUNNING' && info.capabilities?.players === true;

  return (
    <div className="tw:relative tw:z-[9999] tw:box-border tw:flex tw:min-h-dvh tw:w-full tw:flex-col tw:items-center tw:justify-center tw:gap-4 tw:bg-bg-dark tw:p-5 tw:max-[480px]:p-4">
      <div className="tw:w-full tw:max-w-[400px] tw:rounded-3xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center tw:text-text-main tw:shadow-[0_25px_50px_-12px_rgba(0,0,0,0.28)] tw:backdrop-blur-2xl tw:max-[480px]:rounded-2xl tw:max-[480px]:p-6">
        <div className="tw:mb-6 tw:flex tw:flex-col tw:items-center">
          <div className="tw:mb-4 tw:h-24 tw:w-24 tw:overflow-hidden tw:rounded-2xl tw:border tw:border-border tw:bg-[var(--bg-elevated)]">
            <img
              src={`${api.getServerIconUrl(info.id)}`}
              alt="Server Icon"
              className="tw:h-full tw:w-full tw:object-contain [image-rendering:pixelated]"
              onError={(e) => {
                e.currentTarget.style.display = 'none';
                e.currentTarget.nextElementSibling?.setAttribute(
                  'style',
                  'display: flex; width: 100%; height: 100%; align-items: center; justify-content: center; font-size: 48px; color: var(--text-muted);',
                );
              }}
            />
            <div className="tw:hidden">{info.name.charAt(0).toUpperCase()}</div>
          </div>

          <h2 className="tw:mt-0 tw:mb-1 tw:text-2xl tw:font-bold tw:text-text-main">
            {info.name}
          </h2>

          <div className="tw:mb-4 tw:flex tw:flex-wrap tw:items-center tw:justify-center tw:gap-2 tw:text-sm tw:text-text-muted">
            <span className="tw:font-semibold tw:text-text-main">
              {info.typeId ?? info.pluginId ?? ''}
            </span>
            <span>•</span>
            <span>{info.version}</span>
          </div>

          <div
            className={`tw:mb-4 tw:inline-flex tw:items-center tw:gap-2 tw:rounded-xl tw:px-4 tw:py-1.5 tw:text-[0.9rem] tw:font-bold tw:text-white tw:uppercase ${getStatusBadgeClass(info.status)}`}
          >
            {info.status === 'RUNNING' ? (
              <Wifi size={16} />
            ) : (
              <WifiOff size={16} />
            )}
            {info.status}
          </div>

          {showPlayers && (
            <div className="tw:mb-6 tw:flex tw:items-center tw:gap-2 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3 tw:py-1 tw:text-sm tw:text-text-muted">
              <div className="tw:h-2 tw:w-2 tw:rounded-full tw:bg-green-500"></div>
              <span className="tw:font-medium tw:text-text-main">
                {info.onlinePlayers ?? 'Unavailable'} /{' '}
                {info.maxPlayers ?? 'Unavailable'}
              </span>
              <span>Players Online</span>
            </div>
          )}

          {info.tunnel_address && (
            <div className="tw:mb-4 tw:w-full tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-3 tw:text-left">
              <div className="tw:mb-1 tw:text-[0.7rem] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Server Address
              </div>
              <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
                <code className="tw:min-w-0 tw:truncate tw:font-mono tw:text-sm tw:text-text-main">
                  {info.tunnel_address}
                </code>
                <CopyButton
                  text={info.tunnel_address}
                  className="tw:h-8! tw:min-h-0! tw:shrink-0 tw:px-2.5 tw:py-1 tw:text-xs"
                >
                  Copy
                </CopyButton>
              </div>
            </div>
          )}
        </div>

        {message && (
          <div className="tw:my-4 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:bg-emerald-500/15 tw:p-3 tw:text-sm tw:text-[var(--badge-emerald-text)]">
            <Check size={18} /> {message}
          </div>
        )}

        {error && (
          <div className="tw:my-4 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-lg tw:bg-red-500/15 tw:p-3 tw:text-sm tw:text-[var(--badge-red-text)]">
            <AlertCircle size={18} /> {error}
          </div>
        )}

        <div className="tw:mt-6 tw:flex tw:justify-center tw:gap-3">
          <PublicServerActionButton
            status={info.status}
            actionLoading={actionLoading}
            onAction={handleAction}
          />
        </div>
      </div>

      <div className="tw:text-center tw:text-sm tw:text-text-muted">
        Powered by NaviServer
      </div>
    </div>
  );
};

export default PublicServer;
