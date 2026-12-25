import { Trash2 } from 'lucide-react';

import React from 'react';

import { Button } from '../../ui/Button';
import { Input } from '../../ui/FormField';
import { Modal } from '../../ui/Modal';

interface DeleteServerModalProps {
  isOpen: boolean;
  onClose: () => void;
  serverName: string;
  confirmName: string;
  onConfirmNameChange: (value: string) => void;
  isDeleting: boolean;
  onConfirmDelete: () => Promise<void>;
}

export const DeleteServerModal: React.FC<DeleteServerModalProps> = ({
  isOpen,
  onClose,
  serverName,
  confirmName,
  onConfirmNameChange,
  isDeleting,
  onConfirmDelete,
}) => {
  const isDeleteNameMatch =
    confirmName.trim() !== '' && confirmName.trim() === serverName;

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title="Delete Server"
      contentClassName="tw:max-w-[460px]!"
    >
      <div className="tw:flex tw:flex-col tw:gap-4">
        <div className="tw:flex tw:items-start tw:gap-3.5 tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-3.5">
          <div className="tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/15 tw:text-[var(--badge-red-text)]">
            <Trash2 size={18} />
          </div>
          <div className="tw:min-w-0 tw:text-sm tw:leading-relaxed">
            <p className="tw:m-0 tw:font-medium tw:text-text-main">
              Delete server <strong>{serverName}</strong>?
            </p>
            <p className="tw:m-0 tw:mt-1 tw:text-xs tw:text-[var(--badge-red-text)]">
              This action cannot be undone. All worlds, configurations, and
              related files will be permanently removed.
            </p>
          </div>
        </div>

        <label className="tw:flex tw:flex-col tw:gap-1.5">
          <span className="tw:text-xs tw:font-medium tw:text-text-muted">
            Type <strong className="tw:text-text-main">{serverName}</strong> to
            confirm deletion
          </span>
          <Input
            aria-label="Confirm server name"
            value={confirmName}
            onChange={(e) => onConfirmNameChange(e.target.value)}
            placeholder="Type the server name"
          />
        </label>

        <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
          <Button
            type="button"
            variant="secondary"
            onClick={onClose}
            disabled={isDeleting}
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant="danger"
            onClick={() => void onConfirmDelete()}
            disabled={!isDeleteNameMatch || isDeleting}
          >
            <Trash2 size={15} />
            {isDeleting ? 'Deleting...' : 'Delete Server'}
          </Button>
        </div>
      </div>
    </Modal>
  );
};
