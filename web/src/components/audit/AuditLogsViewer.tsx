import { ChevronLeft, ChevronRight, RefreshCw, Search } from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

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
): { items: AuditLog[]; total: number | null } => {
  if (!data) return { items: [], total: 0 };
  if (Array.isArray(data)) {
    return { items: data, total: null };
  }
  const items = Array.isArray(data.items) ? data.items : [];
  return {
    items,
    total: typeof data.total === 'number' ? data.total : null,
  };
};

const formatDetails = (details: AuditLog['details']): string => {
  if (!details) return '-';
  if (typeof details === 'string') return details;
  try {
    return JSON.stringify(details);
  } catch {
    return String(details);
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
      setLogs(normalized.items);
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
            Action
          </label>
          <input
            id={`audit-action-${serverId || 'global'}`}
            type="text"
            placeholder="e.g. server.start, auth.login"
            value={actionFilter}
            onChange={(e) => setActionFilter(e.target.value)}
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3 tw:py-2 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
          />
        </div>

        {!serverId && (
          <>
            <div className="tw:min-w-[160px] tw:flex-1">
              <label
                htmlFor="audit-actor-global"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                Actor
              </label>
              <input
                id="audit-actor-global"
                type="text"
                placeholder="Username or actor ID"
                value={actorFilter}
                onChange={(e) => setActorFilter(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3 tw:py-2 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
              />
            </div>

            <div className="tw:min-w-[160px] tw:flex-1">
              <label
                htmlFor="audit-server-global"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                Server ID
              </label>
              <input
                id="audit-server-global"
                type="text"
                placeholder="Filter by server ID"
                value={serverFilter}
                onChange={(e) => setServerFilter(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3 tw:py-2 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
              />
            </div>
          </>
        )}

        <div className="tw:flex tw:items-center tw:gap-2">
          <Button type="submit">
            <Search size={15} />
            Filter
          </Button>
          <Button
            type="button"
            variant="secondary"
            onClick={handleResetFilters}
          >
            Reset
          </Button>
          <Button
            type="button"
            variant="secondary"
            onClick={() => void fetchLogs()}
            title="Refresh audit logs"
            aria-label="Refresh audit logs"
          >
            <RefreshCw size={15} />
          </Button>
        </div>
      </form>

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-red-300"
        >
          {error}
        </div>
      )}

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4">
        {loading ? (
          <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
            Loading audit logs...
          </div>
        ) : logs.length === 0 ? (
          <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
            No audit events match the current filters.
          </div>
        ) : (
          <div className="tw:overflow-x-auto">
            <table className="tw:w-full tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-3 tw:[&_th]:py-2.5 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-3 tw:[&_td]:py-3 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>Time</th>
                  <th>Actor</th>
                  <th>Action</th>
                  {!serverId && <th>Resource / Server</th>}
                  <th>IP</th>
                  <th>Details</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((entry) => {
                  const actorLabel =
                    entry.actor_username ||
                    entry.actor ||
                    entry.actor_id ||
                    'System';
                  const resourceLabel =
                    entry.server_id ||
                    (entry.resource_type && entry.resource_id
                      ? `${entry.resource_type}:${entry.resource_id}`
                      : entry.resource_id || entry.resource_type || '-');
                  return (
                    <tr key={entry.id}>
                      <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                        {formatTimestamp(entry.created_at)}
                      </td>
                      <td className="tw:font-medium">{actorLabel}</td>
                      <td>
                        <code className="tw:rounded tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-primary">
                          {entry.action}
                        </code>
                      </td>
                      {!serverId && (
                        <td className="tw:font-mono tw:text-xs tw:text-text-muted">
                          {resourceLabel}
                        </td>
                      )}
                      <td className="tw:font-mono tw:text-xs tw:text-text-muted">
                        {entry.ip_address || '-'}
                      </td>
                      <td className="tw:max-w-[320px] tw:truncate tw:text-xs tw:text-text-muted">
                        {formatDetails(entry.details ?? entry.metadata)}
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
            Showing {logs.length} {logs.length === 1 ? 'event' : 'events'}
            {total !== null ? ` of ${total}` : ''}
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
              Previous
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={!hasNext || loading}
              onClick={() => setOffset((prev) => prev + pageSize)}
              className="tw:px-2.5 tw:py-1 tw:text-xs"
            >
              Next
              <ChevronRight size={14} />
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
};
