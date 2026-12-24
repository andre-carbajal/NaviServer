import React from 'react';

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
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:text-[0.9rem] tw:text-text-main tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-primary tw:focus:shadow-[0_0_0_3px_rgba(79,70,229,0.18)] tw:placeholder:text-text-muted';

const AutomaticBackupSettings: React.FC<AutomaticBackupSettingsProps> = ({
  canConfigure,
  servers,
  drafts,
  onUpdate,
  onSave,
}) => {
  const { t } = useTranslation();

  return (
    <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
      <h2 className="tw:mt-0 tw:mr-0 tw:mb-3 tw:ml-0">
        {t('backups.autoTitle')}
      </h2>
      {!canConfigure ? (
        <p className="tw:text-text-muted">{t('backups.autoAdminOnly')}</p>
      ) : (
        <div className="tw:grid tw:gap-2.5">
          {servers.map((server) => {
            const draft = drafts[server.id];
            if (!draft) return null;

            return (
              <div
                key={server.id}
                className="tw:grid tw:grid-cols-[minmax(180px,1.4fr)_auto_minmax(200px,1fr)_120px_auto] tw:items-end tw:gap-3 tw:rounded-[10px] tw:border tw:border-border tw:p-3 tw:max-[1201px]:grid-cols-1 tw:max-[1201px]:items-stretch"
              >
                <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2.5 tw:self-center">
                  <img
                    src={api.getServerIconUrl(server.id)}
                    alt="Server icon"
                    className="tw:h-7 tw:w-7 tw:rounded-md tw:object-contain [image-rendering:pixelated]"
                    onError={(event) => {
                      const target = event.currentTarget;
                      target.style.display = 'none';
                      const fallback = target.nextElementSibling;
                      if (fallback instanceof HTMLElement) {
                        fallback.style.display = 'flex';
                      }
                    }}
                  />
                  <div className="tw:hidden tw:h-7 tw:w-7 tw:items-center tw:justify-center tw:rounded-md tw:bg-[var(--bg-elevated)] tw:text-[0.85rem] tw:font-semibold tw:text-text-muted [image-rendering:pixelated]">
                    {server.name.charAt(0).toUpperCase()}
                  </div>
                  <div className="tw:min-w-0">
                    <strong className="tw:block tw:truncate">
                      {server.name}
                    </strong>
                    <div className="tw:truncate tw:text-xs tw:text-text-muted">
                      {server.id}
                    </div>
                  </div>
                </div>

                <label className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:pb-2 tw:text-sm tw:text-text-main">
                  <input
                    type="checkbox"
                    className="tw:grid tw:h-5 tw:w-5 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:p-0 tw:before:block tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-xs tw:before:font-bold tw:before:text-white tw:checked:border-primary tw:checked:bg-primary tw:checked:before:scale-100 tw:disabled:cursor-not-allowed tw:disabled:opacity-60"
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

                <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1">
                  <label
                    htmlFor={`auto-backup-interval-${server.id}`}
                    className="tw:text-xs tw:font-medium tw:text-text-muted"
                  >
                    {t('backups.autoInterval')}
                  </label>
                  <div className="tw:grid tw:grid-cols-2 tw:gap-2">
                    <input
                      id={`auto-backup-interval-${server.id}`}
                      type="number"
                      aria-label={`${server.name} auto backup interval value`}
                      min={1}
                      className={INPUT_CLASS}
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
                      className={INPUT_CLASS}
                      value={draft.intervalUnit}
                      onChange={(event) =>
                        onUpdate(
                          server.id,
                          {
                            intervalUnit: event.target.value as AutoBackupUnit,
                          },
                          true,
                        )
                      }
                    >
                      <option value="minute">{t('backups.autoMinutes')}</option>
                      <option value="hour">{t('backups.autoHours')}</option>
                      <option value="day">{t('backups.autoDays')}</option>
                    </select>
                  </div>
                </div>

                <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1">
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
                    className={INPUT_CLASS}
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

                <div className="tw:flex tw:flex-col tw:items-end tw:gap-1 tw:max-[1201px]:items-stretch">
                  <Button
                    onClick={() => onSave(server.id)}
                    disabled={draft.saving}
                    className="tw:max-[1201px]:w-full tw:max-[1201px]:justify-center"
                  >
                    {draft.saving ? t('common.saving') : t('common.save')}
                  </Button>
                  {draft.saved && (
                    <span className="tw:text-[0.8rem] tw:font-semibold tw:text-[var(--badge-emerald-text)]">
                      {t('backups.autoSaved')}
                    </span>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

export default AutomaticBackupSettings;
