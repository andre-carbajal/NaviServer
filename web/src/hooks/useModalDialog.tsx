import { AlertTriangle, CheckCircle2, Info } from 'lucide-react';

import { useCallback, useRef, useState } from 'react';
import type { ReactNode } from 'react';

import { Button } from '../components/ui/Button';
import { Modal } from '../components/ui/Modal';

type DialogVariant = 'default' | 'danger' | 'success';

export type AlertOptions = {
  title: string;
  message: ReactNode;
  confirmText?: string;
  variant?: DialogVariant;
};

export type ConfirmOptions = AlertOptions & {
  cancelText?: string;
};

type DialogState =
  ({ type: 'alert' } & AlertOptions) | ({ type: 'confirm' } & ConfirmOptions);

const getButtonVariant = (variant?: DialogVariant) => {
  if (variant === 'danger') return 'danger';
  return 'primary';
};

export const useModalDialog = () => {
  const [dialogState, setDialogState] = useState<DialogState | null>(null);
  const resolverRef = useRef<((result: boolean) => void) | null>(null);

  const closeDialog = useCallback((result: boolean) => {
    resolverRef.current?.(result);
    resolverRef.current = null;
    setDialogState(null);
  }, []);

  const showAlert = useCallback((options: AlertOptions) => {
    resolverRef.current?.(false);
    return new Promise<void>((resolve) => {
      resolverRef.current = () => resolve();
      setDialogState({ type: 'alert', ...options });
    });
  }, []);

  const showConfirm = useCallback((options: ConfirmOptions) => {
    resolverRef.current?.(false);
    return new Promise<boolean>((resolve) => {
      resolverRef.current = resolve;
      setDialogState({ type: 'confirm', ...options });
    });
  }, []);

  const modalDialog = dialogState ? (
    <Modal
      isOpen
      onClose={() => closeDialog(false)}
      title={dialogState.title}
      contentClassName="tw:max-w-[440px]!"
    >
      <div className="tw:flex tw:flex-col tw:gap-5">
        <div className="tw:flex tw:items-start tw:gap-3.5">
          <div
            className={`tw:flex tw:h-10 tw:w-10 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-xl tw:border ${
              dialogState.variant === 'danger'
                ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]'
                : dialogState.variant === 'success'
                  ? 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-[var(--badge-emerald-text)]'
                  : 'tw:border-primary/25 tw:bg-primary/10 tw:text-primary'
            }`}
          >
            {dialogState.variant === 'danger' ? (
              <AlertTriangle size={20} />
            ) : dialogState.variant === 'success' ? (
              <CheckCircle2 size={20} />
            ) : (
              <Info size={20} />
            )}
          </div>
          <div
            className={`tw:m-0 tw:text-sm tw:leading-relaxed ${
              dialogState.variant === 'danger'
                ? 'tw:text-[var(--badge-red-text)]'
                : 'tw:text-text-muted'
            }`}
          >
            {dialogState.message}
          </div>
        </div>

        <div className="tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
          {dialogState.type === 'confirm' && (
            <Button variant="secondary" onClick={() => closeDialog(false)}>
              {dialogState.cancelText || 'Cancel'}
            </Button>
          )}
          <Button
            variant={getButtonVariant(dialogState.variant)}
            onClick={() => closeDialog(true)}
          >
            {dialogState.confirmText || 'OK'}
          </Button>
        </div>
      </div>
    </Modal>
  ) : null;

  return { showAlert, showConfirm, modalDialog };
};
