import { Terminal } from 'lucide-react';

import React from 'react';

import { useTranslation } from '../../i18n';
import type { SFTPSettings, UpdateSFTPSettingsRequest } from '../../types';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { CopyButton } from '../ui/CopyButton';
import { SETTINGS_INPUT_CLASS } from './styles';

export interface SftpSettingsCardProps {
  sftpSettings: SFTPSettings;
  setSFTPField?: <K extends keyof UpdateSFTPSettingsRequest>(
    key: K,
    value: UpdateSFTPSettingsRequest[K],
  ) => void;
  sftpChanged: boolean;
  isSavingSFTP: boolean;
  sftpError: string | null;
  sftpSaved: boolean;
  saveSFTPSettings?: () => Promise<void> | void;
}

export const SftpSettingsCard: React.FC<SftpSettingsCardProps> = ({
  sftpSettings,
  setSFTPField,
  sftpChanged,
  isSavingSFTP,
  sftpError,
  sftpSaved,
  saveSFTPSettings,
}) => {
  const { t } = useTranslation();

  return (
    <Card>
      <div className="tw:mb-1.5 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
        <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
          <Terminal size={20} className="tw:shrink-0 tw:text-primary" />
          {t('settings.sftpTitle')}
        </h2>
        <span
          className={`tw:rounded-full tw:border tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold ${
            sftpSettings.running
              ? 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)]'
              : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted'
          }`}
        >
          {sftpSettings.running
            ? t('settings.sftpRunning')
            : t('settings.sftpStopped')}
        </span>
      </div>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.sftpDescription')}
      </p>

      <div className="tw:mb-4">
        <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
          <input
            id="settings-sftp-enabled"
            type="checkbox"
            checked={sftpSettings.enabled}
            onChange={(e) => setSFTPField?.('enabled', e.target.checked)}
          />
          <span>{t('settings.sftpEnable')}</span>
        </label>
      </div>

      <div className="tw:mb-4 tw:grid tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-2">
        <div>
          <label
            htmlFor="settings-sftp-bind-address"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            {t('settings.sftpBindAddress')}
          </label>
          <input
            id="settings-sftp-bind-address"
            type="text"
            className={SETTINGS_INPUT_CLASS}
            value={sftpSettings.bind_address}
            onChange={(e) => setSFTPField?.('bind_address', e.target.value)}
            placeholder="0.0.0.0"
          />
        </div>

        <div>
          <label
            htmlFor="settings-sftp-port"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            {t('settings.sftpPort')}
          </label>
          <input
            id="settings-sftp-port"
            type="number"
            min={1}
            max={65535}
            step={1}
            className={SETTINGS_INPUT_CLASS}
            value={Number.isNaN(sftpSettings.port) ? '' : sftpSettings.port}
            onChange={(e) =>
              setSFTPField?.(
                'port',
                e.target.value === '' ? Number.NaN : Number(e.target.value),
              )
            }
          />
        </div>
      </div>

      {sftpSettings.host_fingerprint && (
        <div className="tw:mb-4 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)]/60 tw:p-3">
          <div className="tw:mb-1.5 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
            {t('settings.sftpHostFingerprint')}
          </div>
          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
            <code className="tw:max-w-full tw:break-all tw:rounded tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-1 tw:font-mono tw:text-xs tw:text-text-main">
              {sftpSettings.host_fingerprint}
            </code>
            <CopyButton
              text={sftpSettings.host_fingerprint}
              className="tw:px-2.5 tw:py-1 tw:text-xs"
            >
              {t('settings.sftpCopyFingerprint')}
            </CopyButton>
          </div>
        </div>
      )}

      {sftpError && (
        <p role="alert" className="tw:mb-3 tw:text-sm tw:text-danger">
          {sftpError}
        </p>
      )}

      {sftpSaved && (
        <p
          role="status"
          className="tw:mb-3 tw:text-sm tw:text-[var(--badge-emerald-text)]"
        >
          {t('settings.sftpSaved')}
        </p>
      )}

      <div>
        <Button
          onClick={() => void saveSFTPSettings?.()}
          disabled={isSavingSFTP || !sftpChanged}
        >
          {isSavingSFTP ? t('settings.saving') : t('settings.sftpSave')}
        </Button>
      </div>
    </Card>
  );
};
