import { ChevronLeft, ChevronRight, RefreshCw, Search } from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { AuditLog, AuditLogListResponse } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import { Button } from '../ui/Button';

interface AuditLogsViewerProps {
  serverId?: string;
  pageSize?: number;
}

const normalizeAuditResponse = (
  data: AuditLog[] | AuditLogListResponse | null | undefined,
): { logs: AuditLog[]; total: number | null } => {
  if (!data) return { logs: [], total: 0 };
  if (Array.isArray(data)) {
    return { logs: data, total: null };
  }
  const logs = Array.isArray(data.logs) ? data.logs : [];
  return {
    logs,
    total: typeof data.total === 'number' ? data.total : null,
  };
};

const formatMetadata = (metadata: AuditLog['metadata']): string => {
  if (!metadata || Object.keys(metadata).length === 0) return '-';
  try {
    return JSON.stringify(metadata);
  } catch {
    return '[unserializable metadata]';
  }
};

const formatTimestamp = (value?: string): string => {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
};

export const AuditLogsViewer: React.FC<AuditLogsViewerProps> = ({
  serverId,
  pageSize = 25,
}) => {
  const { t } = useTranslation();
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [total, setTotal] = useState<number | null>(null);
  const [offset, setOffset] = useState(0);
  const [actionFilter, setActionFilter] = useState('');
  const [actorFilter, setActorFilter] = useState('');
  const [serverFilter, setServerFilter] = useState('');
  const [appliedFilters, setAppliedFilters] = useState({
    action: '',
    actor: '',
    server_id: '',
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const fetchLogs = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = serverId
        ? await api.listServerAuditLogs(serverId, {
            limit: pageSize,
            offset,
            ...(appliedFilters.action ? { action: appliedFilters.action } : {}),
          })
        : await api.listAuditLogs({
            limit: pageSize,
            offset,
            ...(appliedFilters.action ? { action: appliedFilters.action } : {}),
            ...(appliedFilters.actor ? { actor: appliedFilters.actor } : {}),
            ...(appliedFilters.server_id
              ? { server_id: appliedFilters.server_id }
              : {}),
          });

      const normalized = normalizeAuditResponse(response.data);
      setLogs(normalized.logs);
      setTotal(normalized.total);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load audit logs.'));
    } finally {
      setLoading(false);
    }
  }, [serverId, pageSize, offset, appliedFilters]);

  useEffect(() => {
    void fetchLogs();
  }, [fetchLogs]);

  const handleApplyFilters = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setOffset(0);
    setAppliedFilters({
      action: actionFilter.trim(),
      actor: actorFilter.trim(),
      server_id: serverFilter.trim(),
    });
  };

  const handleResetFilters = () => {
    setActionFilter('');
    setActorFilter('');
    setServerFilter('');
    setOffset(0);
    setAppliedFilters({ action: '', actor: '', server_id: '' });
  };

  const hasPrev = offset > 0;
  const hasNext =
    total !== null ? offset + logs.length < total : logs.length === pageSize;

  return (
    <div className="tw:flex tw:flex-col tw:gap-4">
      <form
        onSubmit={handleApplyFilters}
        className="tw:flex tw:flex-wrap tw:items-end tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4"
      >
        <div className="tw:min-w-[180px] tw:flex-1">
          <label
            htmlFor={`audit-action-${serverId || 'global'}`}
            className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
          >
            {t('auditLogs.action')}
          </label>
          <input
            id={`audit-action-${serverId || 'global'}`}
            type="text"
            placeholder={t('auditLogs.actionPlaceholder')}
            value={actionFilter}
            onChange={(e) => setActionFilter(e.target.value)}
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary"
          />
        </div>

        {!serverId && (
          <>
            <div className="tw:min-w-[160px] tw:flex-1">
              <label
                htmlFor="audit-actor-global"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                {t('auditLogs.actor')}
              </label>
              <input
                id="audit-actor-global"
                type="text"
                placeholder={t('auditLogs.actorPlaceholder')}
                value={actorFilter}
                onChange={(e) => setActorFilter(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary"
              />
            </div>

            <div className="tw:min-w-[160px] tw:flex-1">
              <label
                htmlFor="audit-server-global"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                {t('auditLogs.serverId')}
              </label>
              <input
                id="audit-server-global"
                type="text"
                placeholder={t('auditLogs.serverIdPlaceholder')}
                value={serverFilter}
                onChange={(e) => setServerFilter(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary"
              />
            </div>
          </>
        )}

        <div className="tw:flex tw:items-center tw:gap-2">
          <Button type="submit">
            <Search size={15} />
            {t('auditLogs.filter')}
          </Button>
          <Button
            type="button"
            variant="secondary"
            onClick={handleResetFilters}
          >
            {t('auditLogs.reset')}
          </Button>
          <Button
            type="button"
            variant="secondary"
            onClick={() => void fetchLogs()}
            title={t('auditLogs.refreshAriaLabel')}
            aria-label={t('auditLogs.refreshAriaLabel')}
          >
            <RefreshCw size={15} />
          </Button>
        </div>
      </form>

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
        >
          {error}
        </div>
      )}

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4">
        {loading ? (
          <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
            {t('auditLogs.loading')}
          </div>
        ) : logs.length === 0 ? (
          <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
            {t('auditLogs.empty')}
          </div>
        ) : (
          <div className="tw:overflow-x-auto">
            <table className="tw:w-full tw:table-auto tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-2.5 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:whitespace-nowrap tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-2.5 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>{t('auditLogs.time')}</th>
                  <th>{t('auditLogs.actor')}</th>
                  <th>{t('auditLogs.action')}</th>
                  {!serverId && <th>{t('auditLogs.resourceServer')}</th>}
                  <th>{t('auditLogs.ip')}</th>
                  <th>{t('auditLogs.details')}</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((entry) => {
                  const actorLabel =
                    entry.actor_username || entry.actor_user_id || 'System';
                  const resourceLabel =
                    entry.server_id ||
                    (entry.resource_type && entry.resource_id
                      ? `${entry.resource_type}:${entry.resource_id}`
                      : entry.resource_id || entry.resource_type || '-');
                  const metadataText = formatMetadata(entry.metadata);
                  return (
                    <tr key={entry.id}>
                      <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                        {formatTimestamp(entry.timestamp)}
                      </td>
                      <td className="tw:max-w-[120px] tw:truncate tw:font-medium">
                        {actorLabel}
                      </td>
                      <td className="tw:whitespace-nowrap">
                        <code className="tw:rounded tw:bg-primary/15 tw:px-1.5 tw:py-0.5 tw:font-mono tw:text-xs tw:text-primary">
                          {entry.action}
                        </code>
                      </td>
                      {!serverId && (
                        <td
                          className="tw:max-w-[160px] tw:truncate tw:font-mono tw:text-xs tw:text-text-muted"
                          title={resourceLabel}
                        >
                          {resourceLabel}
                        </td>
                      )}
                      <td className="tw:whitespace-nowrap tw:font-mono tw:text-xs tw:text-text-muted">
                        {entry.actor_ip || '-'}
                      </td>
                      <td
                        className="tw:max-w-[200px] tw:truncate tw:break-all tw:text-xs tw:text-text-muted"
                        title={metadataText}
                      >
                        {metadataText}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        <div className="tw:mt-4 tw:flex tw:items-center tw:justify-between tw:border-t tw:border-border tw:pt-3 tw:text-xs tw:text-text-muted">
          <span>
            {t('auditLogs.showing', {
              count: logs.length,
              label:
                logs.length === 1
                  ? t('auditLogs.event')
                  : t('auditLogs.events'),
            })}
            {total !== null ? t('auditLogs.ofTotal', { total }) : ''}
          </span>
          <div className="tw:flex tw:items-center tw:gap-2">
            <Button
              type="button"
              variant="secondary"
              disabled={!hasPrev || loading}
              onClick={() => setOffset((prev) => Math.max(0, prev - pageSize))}
              className="tw:px-2.5 tw:py-1 tw:text-xs"
            >
              <ChevronLeft size={14} />
              {t('auditLogs.previous')}
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={!hasNext || loading}
              onClick={() => setOffset((prev) => prev + pageSize)}
              className="tw:px-2.5 tw:py-1 tw:text-xs"
            >
              {t('auditLogs.next')}
              <ChevronRight size={14} />
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
};
