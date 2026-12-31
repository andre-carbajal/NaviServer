import React from 'react';

import { BYTES_PER_LINE_ESTIMATE } from '../../hooks/useGlobalSettings';
import { useTranslation } from '../../i18n';
import { humanSize } from '../../utils/format';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { SETTINGS_INPUT_CLASS } from './styles';

export interface NetworkSettingsCardsProps {
  portRange: { start: number; end: number };
  onPortRangeChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  portRangeError: string | null;
  portRangeMessage: string | null;
  hasPortChanges: boolean;
  isSavingPorts: boolean;
  onSavePorts: () => void;
  publicIP: string;
  initialPublicIP: string;
  onPublicIPChange: (value: string) => void;
  networkInterfaces: string[];
  publicIPWarning: string | null;
  isSavingPublicIP: boolean;
  onSavePublicIP: () => void;
  logBufferSize: number;
  initialLogBufferSize: number;
  logBufferError: string | null;
  isSavingLogBuffer: boolean;
  onLogBufferChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  onSaveLogBuffer: () => void;
}

export const NetworkSettingsCards: React.FC<NetworkSettingsCardsProps> = ({
  portRange,
  onPortRangeChange,
  portRangeError,
  portRangeMessage,
  hasPortChanges,
  isSavingPorts,
  onSavePorts,
  publicIP,
  initialPublicIP,
  onPublicIPChange,
  networkInterfaces,
  publicIPWarning,
  isSavingPublicIP,
  onSavePublicIP,
  logBufferSize,
  initialLogBufferSize,
  logBufferError,
  isSavingLogBuffer,
  onLogBufferChange,
  onSaveLogBuffer,
}) => {
  const { t } = useTranslation();
  const estimatedBytes = logBufferSize * BYTES_PER_LINE_ESTIMATE;

  return (
    <>
      <Card>
        <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
          {t('settings.portPoolTitle')}
        </h2>
        <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
          {t('settings.portPoolDescription')}
        </p>

        <div className="tw:mb-[15px] tw:grid tw:grid-cols-1 tw:gap-4 tw:sm:grid-cols-2">
          <div>
            <label
              htmlFor="settings-start-port"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.startPort')}
            </label>
            <input
              id="settings-start-port"
              name="start"
              type="number"
              min={1}
              max={65535}
              step={1}
              required
              aria-invalid={!!portRangeError}
              aria-describedby={
                portRangeMessage ? 'settings-port-range-error' : undefined
              }
              className={SETTINGS_INPUT_CLASS}
              value={portRange.start}
              onChange={onPortRangeChange}
            />
          </div>
          <div>
            <label
              htmlFor="settings-end-port"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              {t('settings.endPort')}
            </label>
            <input
              id="settings-end-port"
              name="end"
              type="number"
              min={1}
              max={65535}
              step={1}
              required
              aria-invalid={!!portRangeError}
              aria-describedby={
                portRangeMessage ? 'settings-port-range-error' : undefined
              }
              className={SETTINGS_INPUT_CLASS}
              value={portRange.end}
              onChange={onPortRangeChange}
            />
          </div>
        </div>

        {portRangeMessage && (
          <p
            id="settings-port-range-error"
            role="alert"
            className="tw:mb-4 tw:text-danger"
          >
            {portRangeMessage}
          </p>
        )}

        <div>
          <Button
            onClick={onSavePorts}
            disabled={!hasPortChanges || !!portRangeError || isSavingPorts}
          >
            {isSavingPorts ? t('settings.saving') : t('settings.saveChanges')}
          </Button>
        </div>
      </Card>

      <Card>
        <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
          {t('settings.publicAddressTitle')}
        </h2>
        <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
          {t('settings.publicAddressDescription')}
        </p>

        {publicIPWarning && (
          <div className="tw:mb-4 tw:rounded-md tw:bg-amber-500/15 tw:px-3.5 tw:py-2.5 tw:text-[0.9rem] tw:text-[var(--badge-amber-text)]">
            ⚠️ {publicIPWarning}
          </div>
        )}

        <div className="tw:mb-[15px]">
          <label
            htmlFor="settings-public-address"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            {t('settings.publicAddressTitle')}
          </label>
          <select
            id="settings-public-address"
            className={SETTINGS_INPUT_CLASS}
            value={publicIP}
            onChange={(e) => onPublicIPChange(e.target.value)}
          >
            <option value="localhost">
              {t('settings.publicAddressDefault')}
            </option>
            {networkInterfaces.map((ip) => (
              <option key={ip} value={ip}>
                {ip}
              </option>
            ))}
            {publicIP !== 'localhost' &&
              !networkInterfaces.includes(publicIP) && (
                <option value={publicIP}>
                  {publicIP} ({t('settings.publicAddressUnavailable')})
                </option>
              )}
          </select>
        </div>
        <div>
          <Button
            onClick={onSavePublicIP}
            disabled={isSavingPublicIP || publicIP === initialPublicIP}
          >
            {isSavingPublicIP ? t('settings.saving') : t('settings.save')}
          </Button>
        </div>
      </Card>

      <Card>
        <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
          {t('settings.consoleLogBufferTitle')}
        </h2>
        <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
          {t('settings.consoleLogBufferDescription')}
        </p>
        <div className="tw:mb-[15px]">
          <label
            htmlFor="settings-log-buffer-size"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            {t('settings.linesToKeep')}{' '}
            <small className="tw:font-normal">
              {t('settings.useZeroToDisable')}
            </small>
          </label>
          <input
            id="settings-log-buffer-size"
            type="number"
            min={0}
            step={1}
            className={SETTINGS_INPUT_CLASS}
            value={logBufferSize || ''}
            onChange={onLogBufferChange}
          />
          {logBufferError && (
            <div className="tw:mt-1.5 tw:text-red-500">{logBufferError}</div>
          )}
          <div className="tw:mt-2 tw:text-text-muted">
            <strong>{t('settings.estimatedMemory')}</strong>{' '}
            {humanSize(estimatedBytes)}
            <div className="tw:mt-1 tw:text-xs">
              {t('settings.estimatedMemoryNote', {
                bytes: BYTES_PER_LINE_ESTIMATE,
              })}
            </div>
          </div>
        </div>
        <div>
          <Button
            onClick={onSaveLogBuffer}
            disabled={
              isSavingLogBuffer ||
              logBufferSize === initialLogBufferSize ||
              !!logBufferError
            }
          >
            {isSavingLogBuffer ? t('settings.saving') : t('settings.save')}
          </Button>
        </div>
      </Card>
    </>
  );
};
