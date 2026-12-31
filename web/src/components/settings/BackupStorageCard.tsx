import { Cloud, HardDrive } from 'lucide-react';

import React from 'react';

import { useTranslation } from '../../i18n';
import type {
  BackupStorageConfig,
  BackupStorageTestResponse,
} from '../../types';
import { Alert } from '../ui/Alert';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { SETTINGS_INPUT_CLASS } from './styles';

export interface BackupStorageCardProps {
  backupStorage: BackupStorageConfig;
  setBackupStorageField?: <K extends keyof BackupStorageConfig>(
    key: K,
    value: BackupStorageConfig[K],
  ) => void;
  backupSecretAccessKey: string;
  setBackupSecretAccessKey?: (value: string) => void;
  backupStorageChanged: boolean;
  isSavingBackupStorage: boolean;
  backupStorageError: string | null;
  backupStorageSaved: boolean;
  saveBackupStorage?: () => Promise<void> | void;
  isTestingBackupStorage: boolean;
  backupStorageTestResult: BackupStorageTestResponse | null;
  testBackupStorage?: () => Promise<void> | void;
}

export const BackupStorageCard: React.FC<BackupStorageCardProps> = ({
  backupStorage,
  setBackupStorageField,
  backupSecretAccessKey,
  setBackupSecretAccessKey,
  backupStorageChanged,
  isSavingBackupStorage,
  backupStorageError,
  backupStorageSaved,
  saveBackupStorage,
  isTestingBackupStorage,
  backupStorageTestResult,
  testBackupStorage,
}) => {
  const { t } = useTranslation();

  return (
    <Card>
      <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
        {t('settings.backupStorageTitle')}
      </h2>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.backupStorageDescription')}
      </p>

      <div className="tw:mb-4 tw:flex tw:flex-wrap tw:gap-2.5">
        <button
          type="button"
          onClick={() => setBackupStorageField?.('provider', 'local')}
          aria-pressed={backupStorage.provider === 'local'}
          className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-4 tw:py-2.5 tw:text-sm tw:font-medium tw:transition-colors ${
            backupStorage.provider === 'local'
              ? 'tw:border-primary tw:bg-primary/15 tw:text-text-main'
              : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:text-text-main'
          }`}
        >
          <HardDrive size={16} />
          {t('settings.backupLocal')}
        </button>
        <button
          type="button"
          onClick={() => setBackupStorageField?.('provider', 's3')}
          aria-pressed={backupStorage.provider === 's3'}
          className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-4 tw:py-2.5 tw:text-sm tw:font-medium tw:transition-colors ${
            backupStorage.provider === 's3'
              ? 'tw:border-primary tw:bg-primary/15 tw:text-text-main'
              : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:text-text-main'
          }`}
        >
          <Cloud size={16} />
          {t('settings.backupS3')}
        </button>
      </div>

      {backupStorage.provider === 's3' && (
        <div className="tw:mb-4 tw:grid tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-2">
          <div>
            <label
              htmlFor="settings-backup-endpoint"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupEndpointUrl')}
            </label>
            <input
              id="settings-backup-endpoint"
              type="text"
              className={SETTINGS_INPUT_CLASS}
              value={backupStorage.endpoint}
              onChange={(e) =>
                setBackupStorageField?.('endpoint', e.target.value)
              }
              placeholder="https://s3.amazonaws.com"
            />
          </div>

          <div>
            <label
              htmlFor="settings-backup-region"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupRegion')}
            </label>
            <input
              id="settings-backup-region"
              type="text"
              className={SETTINGS_INPUT_CLASS}
              value={backupStorage.region}
              onChange={(e) =>
                setBackupStorageField?.('region', e.target.value)
              }
              placeholder="us-east-1"
            />
          </div>

          <div>
            <label
              htmlFor="settings-backup-bucket"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupBucket')}
            </label>
            <input
              id="settings-backup-bucket"
              type="text"
              className={SETTINGS_INPUT_CLASS}
              value={backupStorage.bucket}
              onChange={(e) =>
                setBackupStorageField?.('bucket', e.target.value)
              }
              placeholder="naviserver-backups"
            />
          </div>

          <div>
            <label
              htmlFor="settings-backup-prefix"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupKeyPrefix')}{' '}
              <small className="tw:font-normal">{t('common.optional')}</small>
            </label>
            <input
              id="settings-backup-prefix"
              type="text"
              className={SETTINGS_INPUT_CLASS}
              value={backupStorage.prefix}
              onChange={(e) =>
                setBackupStorageField?.('prefix', e.target.value)
              }
              placeholder="backups/"
            />
          </div>

          <div>
            <label
              htmlFor="settings-backup-access-key"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupAccessKeyId')}
            </label>
            <input
              id="settings-backup-access-key"
              type="text"
              className={SETTINGS_INPUT_CLASS}
              value={backupStorage.access_key_id}
              onChange={(e) =>
                setBackupStorageField?.('access_key_id', e.target.value)
              }
              placeholder="AKIA..."
            />
          </div>

          <div>
            <label
              htmlFor="settings-backup-secret-key"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.backupSecretAccessKey')}
            </label>
            <input
              id="settings-backup-secret-key"
              type="password"
              className={SETTINGS_INPUT_CLASS}
              value={backupSecretAccessKey}
              onChange={(e) => setBackupSecretAccessKey?.(e.target.value)}
              placeholder={
                backupStorage.has_secret_key
                  ? t('settings.backupSecretConfigured')
                  : t('settings.backupSecretPlaceholder')
              }
            />
          </div>

          <div className="tw:md:col-span-2">
            <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
              <input
                id="settings-backup-path-style"
                type="checkbox"
                checked={backupStorage.use_path_style}
                onChange={(e) =>
                  setBackupStorageField?.('use_path_style', e.target.checked)
                }
              />
              <span>{t('settings.backupPathStyle')}</span>
            </label>
          </div>
        </div>
      )}

      {backupStorageError && (
        <p role="alert" className="tw:mb-3 tw:text-sm tw:text-danger">
          {backupStorageError}
        </p>
      )}

      {backupStorageSaved && (
        <p
          role="status"
          className="tw:mb-3 tw:text-sm tw:text-[var(--badge-emerald-text)]"
        >
          {t('settings.backupSaved')}
        </p>
      )}

      {backupStorageTestResult && (
        <Alert
          variant={backupStorageTestResult.ok ? 'success' : 'error'}
          className="tw:mb-3"
        >
          {backupStorageTestResult.message}
        </Alert>
      )}

      <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
        <Button
          onClick={() => void saveBackupStorage?.()}
          disabled={isSavingBackupStorage || !backupStorageChanged}
        >
          {isSavingBackupStorage
            ? t('settings.saving')
            : t('settings.backupSave')}
        </Button>
        {backupStorage.provider === 's3' && (
          <Button
            variant="secondary"
            onClick={() => void testBackupStorage?.()}
            disabled={isTestingBackupStorage}
          >
            {isTestingBackupStorage
              ? t('settings.backupTesting')
              : t('settings.backupTest')}
          </Button>
        )}
      </div>
    </Card>
  );
};
