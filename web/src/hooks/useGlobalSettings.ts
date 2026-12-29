import { useEffect, useState } from 'react';

import { api } from '../services/api';
import type {
  BackupStorageConfig,
  BackupStorageTestResponse,
  PluginUpdateSettings,
  SFTPSettings,
  UpdateBackupStorageRequest,
  UpdateSFTPSettingsRequest,
} from '../types';
import { getApiErrorMessage } from '../utils/apiError';
import type { AlertOptions, ConfirmOptions } from './useModalDialog';

export const BYTES_PER_LINE_ESTIMATE = 200;

export const DEFAULT_BACKUP_STORAGE: BackupStorageConfig = {
  provider: 'local',
  endpoint: '',
  region: '',
  bucket: '',
  prefix: '',
  access_key_id: '',
  has_secret_key: false,
  use_path_style: false,
};

export const DEFAULT_SFTP_SETTINGS: SFTPSettings = {
  enabled: false,
  bind_address: '0.0.0.0',
  port: 2022,
  running: false,
  host_fingerprint: '',
};

export const DEFAULT_PLUGIN_UPDATE_SETTINGS: PluginUpdateSettings = {
  enabled: true,
  interval_hours: 24,
};

const validatePortRange = (range: { start: number; end: number }) => {
  if (!Number.isInteger(range.start) || range.start < 1 || range.start > 65535)
    return 'Start port must be a whole number from 1 to 65535.';
  if (!Number.isInteger(range.end) || range.end < 1 || range.end > 65535)
    return 'End port must be a whole number from 1 to 65535.';
  if (range.start > range.end)
    return 'Start port must be less than or equal to end port.';
  return null;
};

export const useGlobalSettings = (
  showAlert: (options: AlertOptions) => Promise<void>,
  showConfirm: (options: ConfirmOptions) => Promise<boolean>,
) => {
  const [portRange, setPortRange] = useState({ start: 0, end: 0 });
  const [initialPortRange, setInitialPortRange] = useState({
    start: 0,
    end: 0,
  });
  const [loading, setLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);
  const [portRangeSaveError, setPortRangeSaveError] = useState<string | null>(
    null,
  );
  const [isRestarting, setIsRestarting] = useState(false);
  const [logBufferSize, setLogBufferSize] = useState(1000);
  const [initialLogBufferSize, setInitialLogBufferSize] = useState(1000);
  const [isSavingLogBuffer, setIsSavingLogBuffer] = useState(false);
  const [logBufferError, setLogBufferError] = useState<string | null>(null);
  const [publicIP, setPublicIP] = useState('localhost');
  const [initialPublicIP, setInitialPublicIP] = useState('localhost');
  const [networkInterfaces, setNetworkInterfaces] = useState<string[]>([]);
  const [isSavingPublicIP, setIsSavingPublicIP] = useState(false);
  const [publicIPWarning, setPublicIPWarning] = useState<string | null>(null);
  const [backupStorage, setBackupStorage] = useState<BackupStorageConfig>(
    DEFAULT_BACKUP_STORAGE,
  );
  const [initialBackupStorage, setInitialBackupStorage] =
    useState<BackupStorageConfig>(DEFAULT_BACKUP_STORAGE);
  const [backupSecretAccessKey, setBackupSecretAccessKey] = useState('');
  const [isSavingBackupStorage, setIsSavingBackupStorage] = useState(false);
  const [backupStorageError, setBackupStorageError] = useState<string | null>(
    null,
  );
  const [backupStorageSaved, setBackupStorageSaved] = useState(false);
  const [isTestingBackupStorage, setIsTestingBackupStorage] = useState(false);
  const [backupStorageTestResult, setBackupStorageTestResult] =
    useState<BackupStorageTestResponse | null>(null);
  const [sftpSettings, setSftpSettings] = useState<SFTPSettings>(
    DEFAULT_SFTP_SETTINGS,
  );
  const [initialSftpSettings, setInitialSftpSettings] = useState<SFTPSettings>(
    DEFAULT_SFTP_SETTINGS,
  );
  const [isSavingSFTP, setIsSavingSFTP] = useState(false);
  const [sftpError, setSftpError] = useState<string | null>(null);
  const [sftpSaved, setSftpSaved] = useState(false);
  const [pluginUpdateSettings, setPluginUpdateSettings] =
    useState<PluginUpdateSettings>(DEFAULT_PLUGIN_UPDATE_SETTINGS);
  const [initialPluginUpdateSettings, setInitialPluginUpdateSettings] =
    useState<PluginUpdateSettings>(DEFAULT_PLUGIN_UPDATE_SETTINGS);
  const [isSavingPluginUpdates, setIsSavingPluginUpdates] = useState(false);
  const [pluginUpdatesError, setPluginUpdatesError] = useState<string | null>(
    null,
  );
  const [pluginUpdatesSaved, setPluginUpdatesSaved] = useState(false);
  useEffect(() => {
    const fetchSettings = async () => {
      try {
        const [
          ports,
          logs,
          publicAddress,
          interfaces,
          storageResult,
          sftpResult,
          pluginUpdateResult,
        ] = await Promise.all([
          api.getPortRange(),
          api.getLogBufferSize(),
          api.getPublicIP(),
          api.getNetworkInterfaces(),
          api.getBackupStorage
            ? api.getBackupStorage().catch(() => null)
            : Promise.resolve(null),
          api.getSFTPSettings
            ? api.getSFTPSettings().catch(() => null)
            : Promise.resolve(null),
          api.getPluginUpdateSettings
            ? api.getPluginUpdateSettings().catch(() => null)
            : Promise.resolve(null),
        ]);
        setPortRange(ports.data);
        setInitialPortRange(ports.data);
        const size = logs.data?.log_buffer_size ?? 1000;
        setLogBufferSize(size);
        setInitialLogBufferSize(size);
        const savedIP = publicAddress.data?.public_ip ?? 'localhost';
        const ifaces = interfaces.data?.interfaces ?? [];
        setPublicIP(savedIP);
        setInitialPublicIP(savedIP);
        setNetworkInterfaces(ifaces);
        if (savedIP !== 'localhost' && !ifaces.includes(savedIP))
          setPublicIPWarning(
            `The configured IP "${savedIP}" is not currently available on any network interface.`,
          );
        if (storageResult?.data) {
          const normalized: BackupStorageConfig = {
            ...DEFAULT_BACKUP_STORAGE,
            ...storageResult.data,
          };
          setBackupStorage(normalized);
          setInitialBackupStorage(normalized);
        }
        if (sftpResult?.data) {
          const normalizedSFTP: SFTPSettings = {
            ...DEFAULT_SFTP_SETTINGS,
            ...sftpResult.data,
          };
          setSftpSettings(normalizedSFTP);
          setInitialSftpSettings(normalizedSFTP);
        }
        if (pluginUpdateResult?.data) {
          const normalizedPluginUpdates: PluginUpdateSettings = {
            ...DEFAULT_PLUGIN_UPDATE_SETTINGS,
            ...pluginUpdateResult.data,
          };
          setPluginUpdateSettings(normalizedPluginUpdates);
          setInitialPluginUpdateSettings(normalizedPluginUpdates);
        }
      } catch (error) {
        console.error('Failed to fetch settings:', error);
      } finally {
        setLoading(false);
      }
    };
    void fetchSettings();
  }, []);

  const savePorts = async () => {
    if (validatePortRange(portRange)) return;
    setIsSaving(true);
    setPortRangeSaveError(null);
    try {
      await api.updatePortRange(portRange);
      setInitialPortRange(portRange);
    } catch (error) {
      console.error('Failed to save settings:', error);
      setPortRangeSaveError('Failed to save port range. Please try again.');
    } finally {
      setIsSaving(false);
    }
  };
  const updatePortRange = (range: { start: number; end: number }) => {
    setPortRange(range);
    setPortRangeSaveError(null);
  };
  const changeLogBuffer = (raw: string) => {
    const parsed = Number.parseInt(raw, 10);
    if (raw === '') {
      setLogBufferSize(0);
      setLogBufferError(null);
      return;
    }
    if (Number.isNaN(parsed)) {
      setLogBufferSize(0);
      setLogBufferError('The value must be an integer >= 0');
      return;
    }
    setLogBufferSize(parsed);
    setLogBufferError(parsed < 0 ? 'The value cannot be negative' : null);
  };
  const saveLogBuffer = async () => {
    if (logBufferSize < 0) {
      setLogBufferError('The value must be an integer >= 0');
      return;
    }
    setIsSavingLogBuffer(true);
    try {
      await api.updateLogBufferSize({ log_buffer_size: logBufferSize });
      setInitialLogBufferSize(logBufferSize);
    } catch (error) {
      console.error('Failed to save log buffer size:', error);
      setLogBufferError('The save operation failed. Please try again.');
    } finally {
      setIsSavingLogBuffer(false);
    }
  };
  const savePublicIP = async () => {
    setIsSavingPublicIP(true);
    try {
      await api.updatePublicIP({ public_ip: publicIP });
      setInitialPublicIP(publicIP);
      setPublicIPWarning(
        publicIP !== 'localhost' && !networkInterfaces.includes(publicIP)
          ? `The configured IP "${publicIP}" is not currently available on any network interface.`
          : null,
      );
    } catch (error) {
      console.error('Failed to save public IP:', error);
    } finally {
      setIsSavingPublicIP(false);
    }
  };
  const updateBackupStorageField = <K extends keyof BackupStorageConfig>(
    key: K,
    value: BackupStorageConfig[K],
  ) => {
    setBackupStorage((prev) => ({ ...prev, [key]: value }));
    setBackupStorageError(null);
    setBackupStorageSaved(false);
    setBackupStorageTestResult(null);
  };

  const buildBackupStoragePayload = (): UpdateBackupStorageRequest => ({
    provider: backupStorage.provider,
    endpoint: backupStorage.endpoint.trim(),
    region: backupStorage.region.trim(),
    bucket: backupStorage.bucket.trim(),
    prefix: backupStorage.prefix.trim(),
    access_key_id: backupStorage.access_key_id.trim(),
    use_path_style: backupStorage.use_path_style,
    ...(backupSecretAccessKey.trim()
      ? { secret_access_key: backupSecretAccessKey.trim() }
      : {}),
  });

  const saveBackupStorage = async () => {
    setIsSavingBackupStorage(true);
    setBackupStorageError(null);
    setBackupStorageSaved(false);
    try {
      const payload = buildBackupStoragePayload();
      const response = await api.updateBackupStorage(payload);
      const saved: BackupStorageConfig = response?.data
        ? { ...DEFAULT_BACKUP_STORAGE, ...response.data }
        : {
            ...backupStorage,
            has_secret_key:
              backupStorage.has_secret_key ||
              Boolean(payload.secret_access_key),
          };
      setBackupStorage(saved);
      setInitialBackupStorage(saved);
      setBackupSecretAccessKey('');
      setBackupStorageSaved(true);
    } catch (error) {
      console.error('Failed to save backup storage settings:', error);
      setBackupStorageError(
        getApiErrorMessage(
          error,
          'Failed to save backup storage settings. Please try again.',
        ),
      );
    } finally {
      setIsSavingBackupStorage(false);
    }
  };

  const testBackupStorage = async () => {
    setIsTestingBackupStorage(true);
    setBackupStorageTestResult(null);
    setBackupStorageError(null);
    try {
      const response = await api.testBackupStorage(buildBackupStoragePayload());
      setBackupStorageTestResult(
        response?.data ?? { ok: true, message: 'Connection succeeded.' },
      );
    } catch (error) {
      setBackupStorageTestResult({
        ok: false,
        message: getApiErrorMessage(
          error,
          'Failed to connect to backup storage.',
        ),
      });
    } finally {
      setIsTestingBackupStorage(false);
    }
  };

  const backupStorageChanged =
    JSON.stringify(backupStorage) !== JSON.stringify(initialBackupStorage) ||
    backupSecretAccessKey.trim() !== '';

  const updateSFTPField = <K extends keyof UpdateSFTPSettingsRequest>(
    key: K,
    value: UpdateSFTPSettingsRequest[K],
  ) => {
    setSftpSettings((prev) => ({ ...prev, [key]: value }));
    setSftpError(null);
    setSftpSaved(false);
  };

  const saveSFTPSettings = async () => {
    const bindAddress = sftpSettings.bind_address.trim();
    if (!bindAddress) {
      setSftpError('Bind address is required.');
      return;
    }
    if (
      !Number.isInteger(sftpSettings.port) ||
      sftpSettings.port < 1 ||
      sftpSettings.port > 65535
    ) {
      setSftpError('SFTP port must be a whole number from 1 to 65535.');
      return;
    }

    setIsSavingSFTP(true);
    setSftpError(null);
    setSftpSaved(false);
    try {
      const response = await api.updateSFTPSettings({
        enabled: sftpSettings.enabled,
        bind_address: bindAddress,
        port: sftpSettings.port,
      });
      const saved: SFTPSettings = response?.data
        ? { ...DEFAULT_SFTP_SETTINGS, ...response.data }
        : {
            ...sftpSettings,
            bind_address: bindAddress,
          };
      setSftpSettings(saved);
      setInitialSftpSettings(saved);
      setSftpSaved(true);
    } catch (error) {
      console.error('Failed to save SFTP settings:', error);
      setSftpError(
        getApiErrorMessage(
          error,
          'Failed to save SFTP settings. Please try again.',
        ),
      );
    } finally {
      setIsSavingSFTP(false);
    }
  };

  const sftpChanged =
    sftpSettings.enabled !== initialSftpSettings.enabled ||
    sftpSettings.bind_address !== initialSftpSettings.bind_address ||
    sftpSettings.port !== initialSftpSettings.port;

  const updatePluginUpdateField = <K extends keyof PluginUpdateSettings>(
    key: K,
    value: PluginUpdateSettings[K],
  ) => {
    setPluginUpdatesError(null);
    setPluginUpdatesSaved(false);
    setPluginUpdateSettings((prev) => ({ ...prev, [key]: value }));
  };

  const savePluginUpdateSettings = async () => {
    if (
      !Number.isInteger(pluginUpdateSettings.interval_hours) ||
      pluginUpdateSettings.interval_hours < 1 ||
      pluginUpdateSettings.interval_hours > 8760
    ) {
      setPluginUpdatesError(
        'Check interval must be a whole number from 1 to 8760 hours.',
      );
      return;
    }
    setIsSavingPluginUpdates(true);
    setPluginUpdatesError(null);
    setPluginUpdatesSaved(false);
    try {
      const response = await api.updatePluginUpdateSettings({
        enabled: pluginUpdateSettings.enabled,
        interval_hours: pluginUpdateSettings.interval_hours,
      });
      const saved: PluginUpdateSettings = response?.data
        ? { ...DEFAULT_PLUGIN_UPDATE_SETTINGS, ...response.data }
        : pluginUpdateSettings;
      setPluginUpdateSettings(saved);
      setInitialPluginUpdateSettings(saved);
      setPluginUpdatesSaved(true);
    } catch (error) {
      console.error('Failed to save plugin update settings:', error);
      setPluginUpdatesError(
        getApiErrorMessage(
          error,
          'Failed to save plugin update check settings. Please try again.',
        ),
      );
    } finally {
      setIsSavingPluginUpdates(false);
    }
  };

  const pluginUpdatesChanged =
    pluginUpdateSettings.enabled !== initialPluginUpdateSettings.enabled ||
    pluginUpdateSettings.interval_hours !==
      initialPluginUpdateSettings.interval_hours;

  const restart = async () => {
    if (
      !(await showConfirm({
        title: 'Restart Daemon',
        message:
          'Are you sure you want to restart the daemon? This will stop all running servers.',
        confirmText: 'Restart',
        variant: 'danger',
      }))
    )
      return;
    setIsRestarting(true);
    try {
      await api.restartDaemon();
      await showAlert({
        title: 'Restart Sent',
        message:
          'Daemon restart command sent. The page may lose connection briefly.',
      });
    } catch (error) {
      console.error('Failed to restart daemon:', error);
      await showAlert({
        title: 'Restart Failed',
        message: 'Failed to send daemon restart command. Please try again.',
        variant: 'danger',
      });
    } finally {
      setIsRestarting(false);
    }
  };

  return {
    loading,
    portRange,
    setPortRange: updatePortRange,
    portRangeError: validatePortRange(portRange),
    portRangeSaveError,
    portsChanged:
      JSON.stringify(portRange) !== JSON.stringify(initialPortRange),
    isSaving,
    savePorts,
    publicIP,
    setPublicIP,
    initialPublicIP,
    networkInterfaces,
    publicIPWarning,
    isSavingPublicIP,
    savePublicIP,
    logBufferSize,
    initialLogBufferSize,
    logBufferError,
    isSavingLogBuffer,
    changeLogBuffer,
    saveLogBuffer,
    backupStorage,
    setBackupStorageField: updateBackupStorageField,
    backupSecretAccessKey,
    setBackupSecretAccessKey: (value: string) => {
      setBackupSecretAccessKey(value);
      setBackupStorageError(null);
      setBackupStorageSaved(false);
      setBackupStorageTestResult(null);
    },
    backupStorageChanged,
    isSavingBackupStorage,
    backupStorageError,
    backupStorageSaved,
    saveBackupStorage,
    isTestingBackupStorage,
    backupStorageTestResult,
    testBackupStorage,
    sftpSettings,
    setSFTPField: updateSFTPField,
    sftpChanged,
    isSavingSFTP,
    sftpError,
    sftpSaved,
    saveSFTPSettings,
    pluginUpdateSettings,
    setPluginUpdateField: updatePluginUpdateField,
    pluginUpdatesChanged,
    isSavingPluginUpdates,
    pluginUpdatesError,
    pluginUpdatesSaved,
    savePluginUpdateSettings,
    isRestarting,
    restart,
  };
};
