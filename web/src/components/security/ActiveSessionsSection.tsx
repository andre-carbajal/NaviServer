import { Laptop } from 'lucide-react';

import React, { useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { ActiveSession } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Alert } from '../ui/Alert';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { formatSecurityDateTime } from './formatDateTime';

export interface ActiveSessionsSectionProps {
  sessions: ActiveSession[];
  onSessionRevoked: (sessionId: string) => void;
}

function useIsXlViewport(): boolean {
  const [isXl, setIsXl] = useState(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return true;
    }
    return window.matchMedia('(min-width: 1280px)').matches;
  });

  useEffect(() => {
    if (
      typeof window === 'undefined' ||
      typeof window.matchMedia !== 'function'
    ) {
      return;
    }
    const mediaQuery = window.matchMedia('(min-width: 1280px)');
    const handleChange = (event: MediaQueryListEvent) => {
      setIsXl(event.matches);
    };
    setIsXl(mediaQuery.matches);
    mediaQuery.addEventListener('change', handleChange);
    return () => mediaQuery.removeEventListener('change', handleChange);
  }, []);

  return isXl;
}

export const ActiveSessionsSection: React.FC<ActiveSessionsSectionProps> = ({
  sessions,
  onSessionRevoked,
}) => {
  const { t } = useTranslation();
  const isXlViewport = useIsXlViewport();
  const [sessionToRevoke, setSessionToRevoke] = useState<ActiveSession | null>(
    null,
  );
  const [error, setError] = useState('');

  const handleConfirmRevokeSession = async () => {
    if (!sessionToRevoke) return;
    setError('');
    try {
      await api.revokeSession(sessionToRevoke.id);
      onSessionRevoked(sessionToRevoke.id);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to revoke session.'));
    } finally {
      setSessionToRevoke(null);
    }
  };

  return (
    <>
      <Card as="section" aria-labelledby="security-sessions-heading">
        <div className="tw:mb-3 tw:flex tw:items-center tw:gap-2.5">
          <Laptop size={20} className="tw:shrink-0 tw:text-primary" />
          <h2
            id="security-sessions-heading"
            className="tw:m-0 tw:text-lg tw:font-semibold"
          >
            {t('security.activeSessionsTitle')}
          </h2>
        </div>

        {error && (
          <Alert variant="error" className="tw:mb-3">
            {error}
          </Alert>
        )}

        {sessions.length === 0 ? (
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('security.noActiveSessions')}
          </p>
        ) : isXlViewport ? (
          <div className="tw:hidden tw:overflow-x-auto tw:xl:block">
            <table className="tw:w-full tw:table-auto tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-2.5 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:whitespace-nowrap tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-2.5 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>{t('security.deviceUserAgent')}</th>
                  <th>{t('security.ipAddress')}</th>
                  <th>{t('security.created')}</th>
                  <th>{t('security.lastUsed')}</th>
                  <th className="tw:text-right">{t('common.action')}</th>
                </tr>
              </thead>
              <tbody>
                {sessions.map((session) => (
                  <tr key={session.id}>
                    <td className="tw:max-w-[220px]">
                      <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                        <span
                          className="tw:min-w-0 tw:truncate"
                          title={
                            session.user_agent || t('security.unknownDevice')
                          }
                        >
                          {session.user_agent || t('security.unknownDevice')}
                        </span>
                        {session.current && (
                          <span className="tw:shrink-0 tw:rounded-full tw:bg-primary/20 tw:px-2 tw:py-0.5 tw:text-[0.7rem] tw:font-semibold tw:text-primary">
                            {t('security.current')}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="tw:whitespace-nowrap tw:font-mono tw:text-xs">
                      {session.ip_address || '-'}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatSecurityDateTime(session.created_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatSecurityDateTime(session.last_used_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-right">
                      {session.current ? (
                        <span className="tw:text-xs tw:text-text-muted">
                          {t('security.activeNow')}
                        </span>
                      ) : (
                        <Button
                          variant="danger"
                          onClick={() => setSessionToRevoke(session)}
                          className="tw:px-2.5 tw:py-1 tw:text-xs"
                        >
                          {t('security.revoke')}
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="tw:flex tw:flex-col tw:gap-3 tw:xl:hidden">
            {sessions.map((session) => (
              <div
                key={session.id}
                className="tw:flex tw:flex-col tw:gap-2.5 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)]/40 tw:p-3.5"
              >
                <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-2">
                  <span className="tw:min-w-0 tw:flex-1 tw:break-words tw:text-sm tw:font-medium tw:text-text-main">
                    {session.user_agent || t('security.unknownDevice')}
                  </span>
                  {session.current && (
                    <span className="tw:shrink-0 tw:rounded-full tw:bg-primary/20 tw:px-2 tw:py-0.5 tw:text-[0.7rem] tw:font-semibold tw:text-primary">
                      {t('security.current')}
                    </span>
                  )}
                </div>

                <dl className="tw:m-0 tw:grid tw:grid-cols-1 tw:gap-2 tw:text-xs tw:sm:grid-cols-3">
                  <div className="tw:flex tw:flex-col tw:gap-0.5">
                    <dt className="tw:text-[0.7rem] tw:font-semibold tw:text-text-muted tw:uppercase">
                      {t('security.ipAddress')}
                    </dt>
                    <dd className="tw:m-0 tw:break-all tw:font-mono tw:text-text-main">
                      {session.ip_address || '-'}
                    </dd>
                  </div>
                  <div className="tw:flex tw:flex-col tw:gap-0.5">
                    <dt className="tw:text-[0.7rem] tw:font-semibold tw:text-text-muted tw:uppercase">
                      {t('security.created')}
                    </dt>
                    <dd className="tw:m-0 tw:text-text-muted">
                      {formatSecurityDateTime(session.created_at)}
                    </dd>
                  </div>
                  <div className="tw:flex tw:flex-col tw:gap-0.5">
                    <dt className="tw:text-[0.7rem] tw:font-semibold tw:text-text-muted tw:uppercase">
                      {t('security.lastUsed')}
                    </dt>
                    <dd className="tw:m-0 tw:text-text-muted">
                      {formatSecurityDateTime(session.last_used_at)}
                    </dd>
                  </div>
                </dl>

                <div className="tw:flex tw:items-center tw:justify-end tw:border-t tw:border-border/60 tw:pt-2.5">
                  {session.current ? (
                    <span className="tw:text-xs tw:text-text-muted">
                      {t('security.activeNow')}
                    </span>
                  ) : (
                    <Button
                      variant="danger"
                      onClick={() => setSessionToRevoke(session)}
                      className="tw:min-h-[38px] tw:px-3 tw:py-1.5 tw:text-xs"
                    >
                      {t('security.revoke')}
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>

      <ConfirmationModal
        isOpen={!!sessionToRevoke}
        onClose={() => setSessionToRevoke(null)}
        onConfirm={handleConfirmRevokeSession}
        title="Revoke Session"
        message={`Revoke the session from "${sessionToRevoke?.ip_address || 'unknown IP'}"? That device will be signed out immediately.`}
        confirmText="Revoke Session"
        isDangerous={true}
      />
    </>
  );
};
