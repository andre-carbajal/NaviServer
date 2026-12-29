import React from 'react';

import { ApiDocsCard } from '../components/settings/ApiDocsCard';
import { AppearanceCard } from '../components/settings/AppearanceCard';
import { BackupStorageCard } from '../components/settings/BackupStorageCard';
import { NetworkSettingsCards } from '../components/settings/NetworkSettingsCards';
import { PluginUpdateSettingsCard } from '../components/settings/PluginUpdateSettingsCard';
import { SftpSettingsCard } from '../components/settings/SftpSettingsCard';
import { SystemInfoCard } from '../components/settings/SystemInfoCard';
import { useTheme } from '../context/ThemeContext';
import {
  DEFAULT_BACKUP_STORAGE,
  DEFAULT_PLUGIN_UPDATE_SETTINGS,
  DEFAULT_SFTP_SETTINGS,
  useGlobalSettings,
} from '../hooks/useGlobalSettings';
import { useModalDialog } from '../hooks/useModalDialog';
import { useTranslation } from '../i18n';

const Settings: React.FC = () => {
  const { showAlert, showConfirm, modalDialog } = useModalDialog();
  const { theme, setTheme } = useTheme();
  const { locale, setLocale, t } = useTranslation();
  const settings = useGlobalSettings(showAlert, showConfirm);
  const {
    loading,
    portRange,
    setPortRange,
    portRangeError,
    portRangeSaveError,
    portsChanged: hasChanges,
    isSaving,
    publicIP,
    setPublicIP,
    initialPublicIP,
    networkInterfaces,
    publicIPWarning,
    isSavingPublicIP,
    logBufferSize,
    initialLogBufferSize,
    logBufferError,
    isSavingLogBuffer,
    backupStorage = DEFAULT_BACKUP_STORAGE,
    setBackupStorageField,
    backupSecretAccessKey = '',
    setBackupSecretAccessKey,
    backupStorageChanged = false,
    isSavingBackupStorage = false,
    backupStorageError = null,
    backupStorageSaved = false,
    saveBackupStorage,
    isTestingBackupStorage = false,
    backupStorageTestResult = null,
    testBackupStorage,
    sftpSettings = DEFAULT_SFTP_SETTINGS,
    setSFTPField,
    sftpChanged = false,
    isSavingSFTP = false,
    sftpError = null,
    sftpSaved = false,
    saveSFTPSettings,
    pluginUpdateSettings = DEFAULT_PLUGIN_UPDATE_SETTINGS,
    setPluginUpdateField,
    pluginUpdatesChanged = false,
    isSavingPluginUpdates = false,
    pluginUpdatesError = null,
    pluginUpdatesSaved = false,
    savePluginUpdateSettings,
    isRestarting,
  } = settings;

  const portRangeMessage = portRangeError || portRangeSaveError;
  const handlePortRangeChange = (e: React.ChangeEvent<HTMLInputElement>) =>
    setPortRange({
      ...portRange,
      [e.target.name]:
        e.target.value === '' ? Number.NaN : Number(e.target.value),
    });
  const handleLogBufferChange = (e: React.ChangeEvent<HTMLInputElement>) =>
    settings.changeLogBuffer(e.target.value);

  if (loading) return <div>{t('settings.loading')}</div>;

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      {modalDialog}
      <h1 className="tw:m-0">{t('settings.title')}</h1>

      <ApiDocsCard />

      <AppearanceCard
        locale={locale}
        onLocaleChange={setLocale}
        theme={theme}
        onThemeChange={setTheme}
      />

      <NetworkSettingsCards
        portRange={portRange}
        onPortRangeChange={handlePortRangeChange}
        portRangeError={portRangeError}
        portRangeMessage={portRangeMessage}
        hasPortChanges={hasChanges}
        isSavingPorts={isSaving}
        onSavePorts={settings.savePorts}
        publicIP={publicIP}
        initialPublicIP={initialPublicIP}
        onPublicIPChange={setPublicIP}
        networkInterfaces={networkInterfaces}
        publicIPWarning={publicIPWarning}
        isSavingPublicIP={isSavingPublicIP}
        onSavePublicIP={settings.savePublicIP}
        logBufferSize={logBufferSize}
        initialLogBufferSize={initialLogBufferSize}
        logBufferError={logBufferError}
        isSavingLogBuffer={isSavingLogBuffer}
        onLogBufferChange={handleLogBufferChange}
        onSaveLogBuffer={settings.saveLogBuffer}
      />

      <BackupStorageCard
        backupStorage={backupStorage}
        setBackupStorageField={setBackupStorageField}
        backupSecretAccessKey={backupSecretAccessKey}
        setBackupSecretAccessKey={setBackupSecretAccessKey}
        backupStorageChanged={backupStorageChanged}
        isSavingBackupStorage={isSavingBackupStorage}
        backupStorageError={backupStorageError}
        backupStorageSaved={backupStorageSaved}
        saveBackupStorage={saveBackupStorage}
        isTestingBackupStorage={isTestingBackupStorage}
        backupStorageTestResult={backupStorageTestResult}
        testBackupStorage={testBackupStorage}
      />

      <SftpSettingsCard
        sftpSettings={sftpSettings}
        setSFTPField={setSFTPField}
        sftpChanged={sftpChanged}
        isSavingSFTP={isSavingSFTP}
        sftpError={sftpError}
        sftpSaved={sftpSaved}
        saveSFTPSettings={saveSFTPSettings}
      />

      <PluginUpdateSettingsCard
        pluginUpdateSettings={pluginUpdateSettings}
        setPluginUpdateField={setPluginUpdateField}
        pluginUpdatesChanged={pluginUpdatesChanged}
        isSavingPluginUpdates={isSavingPluginUpdates}
        pluginUpdatesError={pluginUpdatesError}
        pluginUpdatesSaved={pluginUpdatesSaved}
        savePluginUpdateSettings={savePluginUpdateSettings}
      />

      <SystemInfoCard
        isRestarting={isRestarting}
        onRestart={settings.restart}
      />
    </div>
  );
};

export default Settings;
