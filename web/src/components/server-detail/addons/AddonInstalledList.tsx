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
      <h3>Installed {title}</h3>
      {loading && <p>Loading...</p>}
      {!loading && items.length === 0 && <p>No {title.toLowerCase()} found.</p>}
      {!loading && items.length > 0 && (
        <ul className="tw:mt-2.5 tw:flex tw:list-none tw:flex-col tw:gap-2.5 tw:p-0 tw:[&_li]:flex tw:[&_li]:items-center tw:[&_li]:justify-between tw:[&_li]:gap-3 tw:[&_li]:rounded-[10px] tw:[&_li]:border tw:[&_li]:border-border tw:[&_li]:px-3 tw:[&_li]:py-2.5 tw:[&_li.disabled]:opacity-65 tw:[&_small]:block tw:[&_small]:text-text-muted">
          {items.map((addon) => {
            const canUpdate =
              addon.status === 'update_available' && !addon.disabled;
            return (
              <li
                key={addon.id}
                className={addon.disabled ? 'tw:opacity-65' : undefined}
              >
                <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2.5 tw:[&_div]:min-w-0 tw:[&_strong]:[overflow-wrap:anywhere] tw:[&_small]:[overflow-wrap:anywhere]">
                  {addon.iconUrl ? (
                    <img
                      src={addon.iconUrl}
                      alt={`${addon.projectName || addon.name} icon`}
                      className="tw:h-7 tw:w-7 tw:rounded-md tw:object-cover"
                    />
                  ) : (
                    <div className="tw:h-7 tw:w-7 tw:rounded-md tw:bg-white/8" />
                  )}
                  <div>
                    <strong>{addon.projectName || addon.name}</strong>
                    <small>
                      {addon.source} • {addon.fileName}
                      {addon.versionLabel ? ` • ${addon.versionLabel}` : ''}
                    </small>
                    {addon.disabled && <small>Disabled</small>}
                    {canUpdate && addon.latest && (
                      <small>
                        Update available: {addon.latest.versionLabel}
                      </small>
                    )}
                  </div>
                </div>
                <div className="tw:flex tw:shrink-0 tw:gap-2">
                  <Button
                    variant="secondary"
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
