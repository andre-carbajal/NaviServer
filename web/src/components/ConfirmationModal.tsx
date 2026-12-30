import { AlertTriangle, Info } from 'lucide-react';

import React from 'react';

import { Button } from './ui/Button';
import { Modal } from './ui/Modal';

interface ConfirmationModalProps {
  isOpen: boolean;
  onClose: () => void;
  onConfirm: () => void;
  title: string;
  message: string;
  confirmText?: string;
  cancelText?: string;
  isDangerous?: boolean;
}

const ConfirmationModal: React.FC<ConfirmationModalProps> = ({
  isOpen,
  onClose,
  onConfirm,
  title,
  message,
  confirmText = 'Confirm',
  cancelText = 'Cancel',
  isDangerous = false,
}) => {
  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title={title}
      contentClassName="tw:max-w-[440px]!"
    >
      <div className="tw:flex tw:flex-col tw:gap-5">
        <div className="tw:flex tw:items-start tw:gap-3.5">
          <div
            className={`tw:flex tw:h-10 tw:w-10 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border ${
              isDangerous
                ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]'
                : 'tw:border-primary/25 tw:bg-primary/10 tw:text-primary'
            }`}
          >
            {isDangerous ? <AlertTriangle size={20} /> : <Info size={20} />}
          </div>
          <div className="tw:m-0 tw:text-sm tw:leading-relaxed tw:text-text-muted">
            {message}
          </div>
        </div>

        <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
          <Button variant="secondary" onClick={onClose}>
            {cancelText}
          </Button>
          <Button
            variant={isDangerous ? 'danger' : 'primary'}
            onClick={() => {
              onConfirm();
              onClose();
            }}
          >
            {confirmText}
          </Button>
        </div>
      </div>
    </Modal>
  );
};

export default ConfirmationModal;
