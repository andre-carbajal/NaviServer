import { RefreshCw } from 'lucide-react';

import React from 'react';

import { useTranslation } from '../../i18n';
import type { PluginUpdateSettings } from '../../types';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { SETTINGS_INPUT_CLASS } from './styles';

export interface PluginUpdateSettingsCardProps {
  pluginUpdateSettings: PluginUpdateSettings;
  setPluginUpdateField?: <K extends keyof PluginUpdateSettings>(
    key: K,
    value: PluginUpdateSettings[K],
  ) => void;
  pluginUpdatesChanged: boolean;
  isSavingPluginUpdates: boolean;
  pluginUpdatesError: string | null;
  pluginUpdatesSaved: boolean;
  savePluginUpdateSettings?: () => Promise<void> | void;
}

export const PluginUpdateSettingsCard: React.FC<
  PluginUpdateSettingsCardProps
> = ({
  pluginUpdateSettings,
  setPluginUpdateField,
  pluginUpdatesChanged,
  isSavingPluginUpdates,
  pluginUpdatesError,
  pluginUpdatesSaved,
  savePluginUpdateSettings,
}) => {
  const { t } = useTranslation();

  return (
    <Card>
      <div className="tw:mb-1.5 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
        <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
          <RefreshCw size={20} className="tw:shrink-0 tw:text-primary" />
          {t('settings.pluginUpdatesTitle')}
        </h2>
      </div>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.pluginUpdatesDescription')}
      </p>

      <div className="tw:mb-4">
        <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
          <input
            id="settings-plugin-updates-enabled"
            type="checkbox"
            checked={pluginUpdateSettings.enabled}
            onChange={(e) =>
              setPluginUpdateField?.('enabled', e.target.checked)
            }
          />
          <span>{t('settings.pluginUpdatesEnable')}</span>
        </label>
      </div>

      <div className="tw:mb-4 tw:max-w-xs">
        <label
          htmlFor="settings-plugin-updates-interval"
          className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
        >
          {t('settings.pluginUpdatesInterval')}
        </label>
        <input
          id="settings-plugin-updates-interval"
          type="number"
          min={1}
          max={8760}
          step={1}
          className={SETTINGS_INPUT_CLASS}
          value={
            Number.isNaN(pluginUpdateSettings.interval_hours)
              ? ''
              : pluginUpdateSettings.interval_hours
          }
          onChange={(e) =>
            setPluginUpdateField?.(
              'interval_hours',
              e.target.value === '' ? Number.NaN : Number(e.target.value),
            )
          }
        />
      </div>

      {pluginUpdatesError && (
        <p role="alert" className="tw:mb-3 tw:text-sm tw:text-danger">
          {pluginUpdatesError}
        </p>
      )}

      {pluginUpdatesSaved && (
        <p
          role="status"
          className="tw:mb-3 tw:text-sm tw:text-[var(--badge-emerald-text)]"
        >
          {t('settings.pluginUpdatesSaved')}
        </p>
      )}

      <div>
        <Button
          onClick={() => void savePluginUpdateSettings?.()}
          disabled={isSavingPluginUpdates || !pluginUpdatesChanged}
        >
          {isSavingPluginUpdates
            ? t('settings.saving')
            : t('settings.pluginUpdatesSave')}
        </Button>
      </div>
    </Card>
  );
};
