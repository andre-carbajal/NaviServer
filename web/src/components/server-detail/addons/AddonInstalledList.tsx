import { Download, Loader2, Power, Trash2 } from 'lucide-react';

import React from 'react';

import type { Addon } from '../../../types';
import { Button } from '../../ui/Button';

interface AddonInstalledListProps {
  title: string;
  items: Addon[];
  loading: boolean;
  canManage: boolean;
  isStopped: boolean;
  actionKey: string | null;
  onToggle: (addon: Addon) => void;
  onUpdate: (addon: Addon) => void;
  onDelete: (addon: Addon) => void;
}

export const AddonInstalledList: React.FC<AddonInstalledListProps> = ({
  title,
  items,
  loading,
  canManage,
  isStopped,
  actionKey,
  onToggle,
  onUpdate,
  onDelete,
}) => {
  return (
    <div className="tw:box-border tw:min-w-0 tw:rounded-[14px] tw:border tw:border-border tw:bg-bg-card tw:p-[14px]">
      <h3 className="tw:m-0 tw:text-base tw:font-semibold">
        Installed {title}
      </h3>
      {loading && (
        <p className="tw:mt-2 tw:mb-0 tw:text-sm tw:text-text-muted">
          Loading...
        </p>
      )}
      {!loading && items.length === 0 && (
        <p className="tw:mt-2 tw:mb-0 tw:text-sm tw:text-text-muted">
          No {title.toLowerCase()} found.
        </p>
      )}
      {!loading && items.length > 0 && (
        <ul className="tw:mt-2.5 tw:flex tw:list-none tw:flex-col tw:gap-2.5 tw:p-0">
          {items.map((addon) => {
            const canUpdate =
              addon.status === 'update_available' && !addon.disabled;
            return (
              <li
                key={addon.id}
                className={`tw:flex tw:flex-col tw:gap-3 tw:rounded-[10px] tw:border tw:border-border tw:px-3 tw:py-2.5 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between ${addon.disabled ? 'tw:opacity-65' : ''}`}
              >
                <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-start tw:gap-2.5 tw:sm:items-center">
                  {addon.iconUrl ? (
                    <img
                      src={addon.iconUrl}
                      alt={`${addon.projectName || addon.name} icon`}
                      className="tw:h-7 tw:w-7 tw:shrink-0 tw:rounded-md tw:object-cover"
                    />
                  ) : (
                    <div className="tw:h-7 tw:w-7 tw:shrink-0 tw:rounded-md tw:bg-[var(--bg-elevated)]" />
                  )}
                  <div className="tw:min-w-0 tw:flex-1 tw:break-words">
                    <strong className="tw:block tw:break-words">
                      {addon.projectName || addon.name}
                    </strong>
                    <small className="tw:block tw:break-words tw:text-text-muted">
                      {addon.source} • {addon.fileName}
                      {addon.versionLabel ? ` • ${addon.versionLabel}` : ''}
                    </small>
                    {addon.disabled && (
                      <small className="tw:block tw:text-text-muted">
                        Disabled
                      </small>
                    )}
                    {canUpdate && addon.latest && (
                      <small className="tw:block tw:text-text-muted">
                        Update available: {addon.latest.versionLabel}
                      </small>
                    )}
                  </div>
                </div>
                <div className="tw:flex tw:shrink-0 tw:items-center tw:justify-end tw:gap-2">
                  <Button
                    variant="secondary"
                    className="tw:min-h-[38px] tw:min-w-[38px]"
                    onClick={() => onToggle(addon)}
                    disabled={!canManage || !isStopped || actionKey !== null}
                    aria-label={`${addon.disabled ? 'Enable' : 'Disable'} ${addon.projectName || addon.name}`}
                    title={addon.disabled ? 'Enable' : 'Disable'}
                  >
                    {actionKey === `toggle-${addon.id}` ? (
                      <Loader2 size={14} className="tw:animate-spin" />
                    ) : (
                      <Power size={14} />
                    )}
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[38px] tw:min-w-[38px]"
                    onClick={() => onUpdate(addon)}
                    disabled={
                      !canManage ||
                      !isStopped ||
                      !canUpdate ||
                      actionKey !== null
                    }
                    aria-label={`Update ${addon.projectName || addon.name}`}
                  >
                    {actionKey === `update-${addon.id}` ? (
                      <Loader2 size={14} className="tw:animate-spin" />
                    ) : (
                      <Download size={14} />
                    )}
                  </Button>
                  <Button
                    variant="danger"
                    className="tw:min-h-[38px] tw:min-w-[38px]"
                    onClick={() => onDelete(addon)}
                    disabled={!canManage || !isStopped || actionKey !== null}
                    aria-label={`Delete ${addon.projectName || addon.name}`}
                  >
                    {actionKey === `delete-${addon.id}` ? (
                      <Loader2 size={14} className="tw:animate-spin" />
                    ) : (
                      <Trash2 size={14} />
                    )}
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
};
