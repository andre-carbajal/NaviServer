import { ChevronDown, Clock } from 'lucide-react';

import React, { useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { Server } from '../../types';
import { Button } from '../ui/Button';

export type AutoBackupUnit = 'minute' | 'hour' | 'day';

export interface AutoBackupDraft {
  enabled: boolean;
  intervalValue: number;
  intervalUnit: AutoBackupUnit;
  maxBackups: number;
  saving: boolean;
  dirty: boolean;
  saved: boolean;
}

interface AutomaticBackupSettingsProps {
  canConfigure: boolean;
  servers: Server[];
  drafts: Record<string, AutoBackupDraft>;
  onUpdate: (
    serverId: string,
    patch: Partial<AutoBackupDraft>,
    markDirty?: boolean,
  ) => void;
  onSave: (serverId: string) => void;
}

const INPUT_CLASS =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-sm tw:text-text-main tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-primary tw:focus:shadow-[0_0_0_3px_rgba(79,70,229,0.18)] tw:placeholder:text-text-muted';

const AutomaticBackupSettings: React.FC<AutomaticBackupSettingsProps> = ({
  canConfigure,
  servers,
  drafts,
  onUpdate,
  onSave,
}) => {
  const { t } = useTranslation();
  const [isExpanded, setIsExpanded] = useState(false);

  const enabledCount = servers.filter((s) => drafts[s.id]?.enabled).length;

  return (
    <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card">
      <button
        type="button"
        onClick={() => setIsExpanded((prev) => !prev)}
        aria-expanded={isExpanded}
        className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:justify-between tw:gap-3 tw:border-0 tw:bg-transparent tw:px-5 tw:py-4 tw:text-left tw:text-text-main tw:transition-colors tw:hover:bg-[var(--bg-elevated)]/40"
      >
        <div className="tw:flex tw:items-center tw:gap-2.5">
          <Clock size={18} className="tw:text-primary" />
          <h2 className="tw:m-0 tw:text-base tw:font-semibold">
            {t('backups.autoTitle')}
          </h2>
          {canConfigure && servers.length > 0 && (
            <span className="tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-medium tw:text-text-muted">
              {enabledCount}/{servers.length}{' '}
              {t('common.enabled').toLowerCase()}
            </span>
          )}
        </div>
        <ChevronDown
          size={18}
          className={`tw:shrink-0 tw:text-text-muted tw:transition-transform tw:duration-200 ${isExpanded ? 'tw:rotate-180' : ''}`}
        />
      </button>

      {isExpanded && (
        <div className="tw:border-t tw:border-border tw:p-5">
          {!canConfigure ? (
            <p className="tw:m-0 tw:text-sm tw:text-text-muted">
              {t('backups.autoAdminOnly')}
            </p>
          ) : (
            <div className="tw:grid tw:gap-2.5">
              {servers.map((server) => {
                const draft = drafts[server.id];
                if (!draft) return null;

                return (
                  <div
                    key={server.id}
                    className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/40 tw:px-4 tw:py-3"
                  >
                    <div className="tw:flex tw:min-w-[180px] tw:flex-1 tw:items-center tw:gap-3">
                      <img
                        src={api.getServerIconUrl(server.id)}
                        alt="Server icon"
                        className="tw:h-9 tw:w-9 tw:shrink-0 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:object-contain tw:p-1 [image-rendering:pixelated]"
                        onError={(event) => {
                          const target = event.currentTarget;
                          target.style.display = 'none';
                          const fallback = target.nextElementSibling;
                          if (fallback instanceof HTMLElement) {
                            fallback.style.display = 'flex';
                          }
                        }}
                      />
                      <div className="tw:hidden tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:text-sm tw:font-semibold tw:text-text-muted">
                        {server.name.charAt(0).toUpperCase()}
                      </div>
                      <div className="tw:min-w-0">
                        <div className="tw:truncate tw:text-sm tw:font-semibold tw:text-text-main">
                          {server.name}
                        </div>
                        <div
                          title={server.id}
                          className="tw:truncate tw:font-mono tw:text-xs tw:text-text-muted"
                        >
                          {server.id.slice(0, 8)}
                        </div>
                      </div>
                    </div>

                    <div className="tw:flex tw:flex-wrap tw:items-end tw:gap-3">
                      <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:pb-2 tw:text-sm tw:text-text-main">
                        <input
                          type="checkbox"
                          checked={draft.enabled}
                          onChange={(event) =>
                            onUpdate(
                              server.id,
                              { enabled: event.target.checked },
                              true,
                            )
                          }
                        />
                        <span>{t('common.enabled')}</span>
                      </label>

                      <div className="tw:flex tw:flex-col tw:gap-1">
                        <label
                          htmlFor={`auto-backup-interval-${server.id}`}
                          className="tw:text-xs tw:font-medium tw:text-text-muted"
                        >
                          {t('backups.autoInterval')}
                        </label>
                        <div className="tw:flex tw:items-center tw:gap-2">
                          <input
                            id={`auto-backup-interval-${server.id}`}
                            type="number"
                            aria-label={`${server.name} auto backup interval value`}
                            min={1}
                            className={`${INPUT_CLASS} tw:w-20`}
                            value={draft.intervalValue}
                            onChange={(event) =>
                              onUpdate(
                                server.id,
                                { intervalValue: Number(event.target.value) },
                                true,
                              )
                            }
                          />
                          <select
                            aria-label={`${server.name} auto backup interval unit`}
                            className={`${INPUT_CLASS} tw:w-28`}
                            value={draft.intervalUnit}
                            onChange={(event) =>
                              onUpdate(
                                server.id,
                                {
                                  intervalUnit: event.target
                                    .value as AutoBackupUnit,
                                },
                                true,
                              )
                            }
                          >
                            <option value="minute">
                              {t('backups.autoMinutes')}
                            </option>
                            <option value="hour">
                              {t('backups.autoHours')}
                            </option>
                            <option value="day">{t('backups.autoDays')}</option>
                          </select>
                        </div>
                      </div>

                      <div className="tw:flex tw:flex-col tw:gap-1">
                        <label
                          htmlFor={`auto-backup-max-${server.id}`}
                          className="tw:text-xs tw:font-medium tw:text-text-muted"
                        >
                          {t('backups.autoMaxBackups')}
                        </label>
                        <input
                          id={`auto-backup-max-${server.id}`}
                          type="number"
                          aria-label={`${server.name} maximum automatic backups`}
                          min={1}
                          className={`${INPUT_CLASS} tw:w-24`}
                          value={draft.maxBackups}
                          onChange={(event) =>
                            onUpdate(
                              server.id,
                              { maxBackups: Number(event.target.value) },
                              true,
                            )
                          }
                        />
                      </div>

                      <div className="tw:flex tw:items-center tw:gap-2">
                        <Button
                          onClick={() => onSave(server.id)}
                          disabled={draft.saving}
                        >
                          {draft.saving ? t('common.saving') : t('common.save')}
                        </Button>
                        {draft.saved && (
                          <span className="tw:text-xs tw:font-semibold tw:text-[var(--badge-emerald-text)]">
                            {t('backups.autoSaved')}
                          </span>
                        )}
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

export default AutomaticBackupSettings;
