import { Ban, Globe, Shield, ShieldCheck, Trash2, UserX } from 'lucide-react';

import React from 'react';

import type { PlayerInfo } from '../../../types';
import { Modal } from '../../ui/Modal';

export interface SelectedPlayerAction extends PlayerInfo {
  isOnline: boolean;
  isOperator: boolean;
  isWhitelisted: boolean;
}

interface PlayerActionsModalProps {
  isOpen: boolean;
  onClose: () => void;
  selectedPlayer: SelectedPlayerAction | null;
  isLoading: boolean;
  onRunConsoleAction: (command: string) => Promise<void>;
  onDeletePlayerData: () => Promise<void>;
}

export const PlayerActionsModal: React.FC<PlayerActionsModalProps> = ({
  isOpen,
  onClose,
  selectedPlayer,
  isLoading,
  onRunConsoleAction,
  onDeletePlayerData,
}) => {
  const canDeleteData = Boolean(selectedPlayer?.id?.trim());

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title="Player Actions"
      contentClassName="tw:max-w-[440px]!"
    >
      <div className="tw:flex tw:flex-col tw:gap-4">
        <p className="tw:m-0 tw:text-sm tw:text-text-muted">
          Select an action for{' '}
          <strong className="tw:text-text-main">
            {selectedPlayer?.name || 'player'}
          </strong>
          .
        </p>

        <div className="tw:flex tw:flex-col tw:gap-2">
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-text-main tw:transition-colors tw:hover:border-primary/40 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer?.isOnline}
            title={
              selectedPlayer?.isOnline === false
                ? 'Player is offline, cannot be kicked.'
                : undefined
            }
            onClick={async () => {
              if (!selectedPlayer) return;
              await onRunConsoleAction(`kick ${selectedPlayer.name}`);
              onClose();
            }}
          >
            <UserX size={16} className="tw:text-text-muted" />
            Kick Player
          </button>
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-text-main tw:transition-colors tw:hover:border-primary/40 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer}
            onClick={async () => {
              if (!selectedPlayer) return;
              await onRunConsoleAction(
                `${selectedPlayer.isOperator ? 'deop' : 'op'} ${selectedPlayer.name}`,
              );
              onClose();
            }}
          >
            <Shield size={16} className="tw:text-primary" />
            {selectedPlayer?.isOperator ? 'Remove Operator' : 'Make Operator'}
          </button>
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-text-main tw:transition-colors tw:hover:border-emerald-500/40 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer}
            onClick={async () => {
              if (!selectedPlayer) return;
              await onRunConsoleAction(
                `whitelist ${selectedPlayer.isWhitelisted ? 'remove' : 'add'} ${selectedPlayer.name}`,
              );
              onClose();
            }}
          >
            <ShieldCheck size={16} className="tw:text-emerald-400" />
            {selectedPlayer?.isWhitelisted
              ? 'Remove from Whitelist'
              : 'Add to Whitelist'}
          </button>
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-amber-500/30 tw:bg-amber-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-[var(--badge-amber-text)] tw:transition-colors tw:hover:bg-amber-500/20 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer}
            onClick={async () => {
              if (!selectedPlayer) return;
              await onRunConsoleAction(`ban ${selectedPlayer.name}`);
              onClose();
            }}
          >
            <Ban size={16} />
            Ban Player
          </button>
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-amber-500/30 tw:bg-amber-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-[var(--badge-amber-text)] tw:transition-colors tw:hover:bg-amber-500/20 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer}
            onClick={async () => {
              if (!selectedPlayer) return;
              await onRunConsoleAction(`ban-ip ${selectedPlayer.name}`);
              onClose();
            }}
          >
            <Globe size={16} />
            Ban IP Address
          </button>
          <button
            type="button"
            className="tw:flex tw:w-full tw:cursor-pointer tw:items-center tw:gap-2.5 tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:font-medium tw:text-[var(--badge-red-text)] tw:transition-colors tw:hover:bg-red-500/20 tw:disabled:cursor-not-allowed tw:disabled:opacity-50"
            disabled={isLoading || !selectedPlayer || !canDeleteData}
            onClick={onDeletePlayerData}
            title={
              canDeleteData
                ? undefined
                : 'Player UUID is required to delete playerdata.'
            }
          >
            <Trash2 size={16} />
            Delete Player Data
          </button>
        </div>
      </div>
    </Modal>
  );
};
