import { X } from 'lucide-react';

import React, { useEffect, useId } from 'react';

interface ModalProps {
  isOpen: boolean;
  onClose: () => void;
  children: React.ReactNode;
  title: React.ReactNode;
  hideCloseButton?: boolean;
  contentClassName?: string;
}

export const Modal: React.FC<ModalProps> = ({
  isOpen,
  onClose,
  children,
  title,
  hideCloseButton,
  contentClassName,
}) => {
  const titleId = useId();

  useEffect(() => {
    if (!isOpen) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onClose();
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => document.removeEventListener('keydown', handleKeyDown);
  }, [isOpen, onClose]);

  if (!isOpen) return null;

  const hasCustomMaxWidth = /\bmax-w-/.test(contentClassName ?? '');
  const hasCustomMaxHeight = /\bmax-h-/.test(contentClassName ?? '');

  return (
    <dialog
      open
      className="tw:fixed tw:inset-0 tw:z-[1000] tw:m-0 tw:box-border tw:flex tw:h-full tw:max-h-none tw:w-full tw:max-w-none tw:items-center tw:justify-center tw:overflow-hidden tw:border-0 tw:bg-black/65 tw:p-4 tw:text-inherit tw:backdrop-blur-[2px] tw:backdrop:bg-transparent"
      aria-labelledby={titleId}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onClose();
        }
      }}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
    >
      <div
        className={`tw:box-border tw:flex tw:w-full tw:min-w-0 ${hasCustomMaxHeight ? '' : 'tw:max-h-[calc(100dvh-32px)]'} ${hasCustomMaxWidth ? '' : 'tw:max-w-[min(500px,calc(100vw-2rem))]'} tw:flex-col tw:overflow-hidden tw:rounded-2xl tw:border tw:border-border tw:bg-bg-card tw:shadow-[0_18px_50px_rgba(0,0,0,0.45)] ${contentClassName || ''}`.trim()}
      >
        <div className="tw:flex tw:shrink-0 tw:flex-row tw:items-center tw:justify-between tw:gap-3 tw:border-b tw:border-border/70 tw:px-6 tw:pt-5 tw:pb-4 tw:max-[640px]:px-4 tw:max-[640px]:pt-4">
          <h2
            id={titleId}
            className="tw:m-0 tw:text-lg tw:font-semibold tw:text-text-main"
          >
            {title}
          </h2>
          {!hideCloseButton && (
            <button
              className="tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-transparent tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-colors tw:hover:border-border tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main"
              onClick={onClose}
              type="button"
              aria-label="Close"
            >
              <X size={18} />
            </button>
          )}
        </div>
        <div className="tw:min-h-0 tw:flex-1 tw:overflow-y-auto tw:px-6 tw:pt-5 tw:pb-6 tw:[scrollbar-gutter:stable] tw:max-[640px]:px-4 tw:max-[640px]:pt-4 tw:max-[640px]:pb-4">
          {children}
        </div>
      </div>
    </dialog>
  );
};
