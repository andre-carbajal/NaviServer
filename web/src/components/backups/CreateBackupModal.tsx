import React, { useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import type { Server } from '../../types';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';
import ServerIconSelect from './ServerIconSelect';

interface CreateBackupModalProps {
  isOpen: boolean;
  onClose: () => void;
  onCreate: (serverId: string, name: string) => Promise<void>;
  servers: Server[];
  defaultServerId?: string;
}

const CreateBackupModal: React.FC<CreateBackupModalProps> = ({
  isOpen,
  onClose,
  onCreate,
  servers,
  defaultServerId,
}) => {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [selectedServer, setSelectedServer] = useState(defaultServerId || '');
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (!isOpen) return;

    const resetTimer = window.setTimeout(() => {
      setName('');
      setSelectedServer(
        defaultServerId || (servers.length > 0 ? servers[0].id : ''),
      );
      setIsSubmitting(false);
    }, 0);

    return () => window.clearTimeout(resetTimer);
  }, [isOpen, defaultServerId, servers]);

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!selectedServer) return;

    setIsSubmitting(true);
    try {
      await onCreate(selectedServer, name);
      onClose();
    } catch (error) {
      console.error('Failed to create backup:', error);
    } finally {
      setIsSubmitting(false);
    }
  };

  const showServerSelect = !defaultServerId;
  const targetServer = servers.find((s) => s.id === selectedServer);
  const isTargetRunning = targetServer?.status === 'RUNNING';

  return (
    <Modal isOpen={isOpen} onClose={onClose} title={t('backups.createBackup')}>
      <form onSubmit={handleSubmit}>
        {showServerSelect && (
          <ServerIconSelect
            label={t('common.server')}
            value={selectedServer}
            onChange={setSelectedServer}
            servers={servers}
          />
        )}

        {isTargetRunning && (
          <div className="tw:mb-3.5 tw:rounded-lg tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-3.5 tw:py-2.5 tw:text-xs tw:text-[var(--badge-emerald-text)]">
            {t('backups.onlineBackupNotice')}
          </div>
        )}

        <div className="tw:mb-[15px] tw:max-[769px]:mb-3">
          <label
            htmlFor="create-backup-name"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted tw:max-[769px]:mb-1.5 tw:max-[769px]:text-[0.85rem]"
          >
            {t('backups.backupName')}{' '}
            <span className="tw:text-[0.8em] tw:text-text-muted">
              {t('common.optional')}
            </span>
          </label>
          <input
            id="create-backup-name"
            type="text"
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-text-main tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-primary tw:focus:shadow-[0_0_0_3px_rgba(79,70,229,0.18)] tw:placeholder:text-text-muted tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('backups.backupNamePlaceholder')}
          />
        </div>

        <div className="tw:mt-[25px] tw:flex tw:justify-end tw:gap-2.5 tw:max-[769px]:flex-col tw:max-[769px]:gap-2 tw:max-[769px]:[&_button]:w-full">
          <Button
            type="button"
            variant="secondary"
            onClick={onClose}
            disabled={isSubmitting}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" disabled={isSubmitting || !selectedServer}>
            {isSubmitting ? t('common.creating') : t('common.create')}
          </Button>
        </div>
      </form>
    </Modal>
  );
};

export default CreateBackupModal;
