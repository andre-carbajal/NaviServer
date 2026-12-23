import { Cloud, HardDrive, Terminal } from 'lucide-react';

import React from 'react';

import { Button } from '../components/ui/Button';
import { CopyButton } from '../components/ui/CopyButton';
import {
  BYTES_PER_LINE_ESTIMATE,
  DEFAULT_BACKUP_STORAGE,
  DEFAULT_SFTP_SETTINGS,
  useGlobalSettings,
} from '../hooks/useGlobalSettings';
import { useModalDialog } from '../hooks/useModalDialog';
import { humanSize } from '../utils/format';

const Settings: React.FC = () => {
  const { showAlert, showConfirm, modalDialog } = useModalDialog();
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
    isRestarting,
  } = settings;
  const portRangeMessage = portRangeError || portRangeSaveError;
  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) =>
    setPortRange({
      ...portRange,
      [e.target.name]:
        e.target.value === '' ? Number.NaN : Number(e.target.value),
    });
  const estimatedBytes = logBufferSize * BYTES_PER_LINE_ESTIMATE;
  const handleLogBufferChange = (e: React.ChangeEvent<HTMLInputElement>) =>
    settings.changeLogBuffer(e.target.value);
  const handleSave = settings.savePorts;
  const handleSaveLogBuffer = settings.saveLogBuffer;
  const handleSavePublicIP = settings.savePublicIP;
  const handleRestart = settings.restart;

  if (loading) return <div>Loading settings...</div>;

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      {modalDialog}
      <h1 className="tw:m-0">Settings</h1>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <h2>Global Port Pool (All Plugins)</h2>
        <p>
          NaviServer assigns ports automatically to servers from every plugin
          using this shared range. Ports must be whole numbers from 1 to 65535.
        </p>

        <div>
          <div className="tw:mb-[15px]">
            <label
              htmlFor="settings-start-port"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              Start Port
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
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
              value={portRange.start}
              onChange={handleChange}
            />
          </div>
          <div className="tw:mb-[15px]">
            <label
              htmlFor="settings-end-port"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              End Port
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
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
              value={portRange.end}
              onChange={handleChange}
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
            onClick={handleSave}
            disabled={!hasChanges || !!portRangeError || isSaving}
          >
            {isSaving ? 'Saving...' : 'Save Changes'}
          </Button>
        </div>
      </div>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <h2>Public Address</h2>
        <p>
          Configure the IP address or hostname displayed for server connections.
          This address is used in the server list and public share links,
          allowing users to connect using a specific network interface (e.g.,
          VPN, public IP).
        </p>

        {publicIPWarning && (
          <div className="tw:mb-4 tw:rounded-md tw:bg-yellow-500/15 tw:px-3.5 tw:py-2.5 tw:text-[0.9rem] tw:text-yellow-500">
            ⚠️ {publicIPWarning}
          </div>
        )}

        <div className="tw:mb-[15px]">
          <label
            htmlFor="settings-public-address"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            Public Address
          </label>
          <select
            id="settings-public-address"
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
            value={publicIP}
            onChange={(e) => setPublicIP(e.target.value)}
          >
            <option value="localhost">localhost (default)</option>
            {networkInterfaces.map((ip) => (
              <option key={ip} value={ip}>
                {ip}
              </option>
            ))}
            {publicIP !== 'localhost' &&
              !networkInterfaces.includes(publicIP) && (
                <option value={publicIP}>{publicIP} (unavailable)</option>
              )}
          </select>
        </div>
        <div>
          <Button
            onClick={handleSavePublicIP}
            disabled={isSavingPublicIP || publicIP === initialPublicIP}
          >
            {isSavingPublicIP ? 'Saving...' : 'Save'}
          </Button>
        </div>
      </div>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <h2>Console Log Buffer</h2>
        <p>
          Define how many lines of console logs should be kept in memory per
          server while it is running.
        </p>
        <div className="tw:mb-[15px]">
          <label
            htmlFor="settings-log-buffer-size"
            className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
          >
            Lines to keep in memory{' '}
            <small className="tw:font-normal">(use 0 to disable)</small>
          </label>
          <input
            id="settings-log-buffer-size"
            type="number"
            min={0}
            step={1}
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400 tw:max-[769px]:px-3 tw:max-[769px]:py-2.5 tw:max-[769px]:text-base"
            value={logBufferSize || ''}
            onChange={handleLogBufferChange}
          />
          {logBufferError && (
            <div className="tw:mt-1.5 tw:text-red-500">{logBufferError}</div>
          )}
          <div className="tw:mt-2 tw:text-[#555]">
            <strong>Estimated memory usage:</strong> {humanSize(estimatedBytes)}
            <div className="tw:mt-1 tw:text-xs">
              (Based on ~{BYTES_PER_LINE_ESTIMATE} bytes per line. This is an
              estimate and represents the memory used by the buffer in RAM while
              the server is running.)
            </div>
          </div>
        </div>
        <div>
          <Button
            onClick={handleSaveLogBuffer}
            disabled={
              isSavingLogBuffer ||
              logBufferSize === initialLogBufferSize ||
              !!logBufferError
            }
          >
            {isSavingLogBuffer ? 'Saving...' : 'Save'}
          </Button>
        </div>
      </div>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <h2>Backup Storage</h2>
        <p>
          Choose where NaviServer stores server backups. Store backups locally
          on disk or upload them to an S3-compatible object storage provider
          (AWS S3, Cloudflare R2, MinIO).
        </p>

        <div className="tw:mb-4 tw:flex tw:flex-wrap tw:gap-2.5">
          <button
            type="button"
            onClick={() => setBackupStorageField?.('provider', 'local')}
            aria-pressed={backupStorage.provider === 'local'}
            className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-4 tw:py-2.5 tw:text-sm tw:font-medium tw:transition-colors ${
              backupStorage.provider === 'local'
                ? 'tw:border-primary tw:bg-primary/15 tw:text-white'
                : 'tw:border-border tw:bg-bg-dark tw:text-text-muted tw:hover:text-white'
            }`}
          >
            <HardDrive size={16} />
            Local
          </button>
          <button
            type="button"
            onClick={() => setBackupStorageField?.('provider', 's3')}
            aria-pressed={backupStorage.provider === 's3'}
            className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-4 tw:py-2.5 tw:text-sm tw:font-medium tw:transition-colors ${
              backupStorage.provider === 's3'
                ? 'tw:border-primary tw:bg-primary/15 tw:text-white'
                : 'tw:border-border tw:bg-bg-dark tw:text-text-muted tw:hover:text-white'
            }`}
          >
            <Cloud size={16} />
            S3-Compatible
          </button>
        </div>

        {backupStorage.provider === 's3' && (
          <div className="tw:mb-4 tw:grid tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-2">
            <div>
              <label
                htmlFor="settings-backup-endpoint"
                className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
              >
                Endpoint URL
              </label>
              <input
                id="settings-backup-endpoint"
                type="text"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
                Region
              </label>
              <input
                id="settings-backup-region"
                type="text"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
                Bucket
              </label>
              <input
                id="settings-backup-bucket"
                type="text"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
                Key Prefix <small className="tw:font-normal">(Optional)</small>
              </label>
              <input
                id="settings-backup-prefix"
                type="text"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
                Access Key ID
              </label>
              <input
                id="settings-backup-access-key"
                type="text"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
                Secret Access Key
              </label>
              <input
                id="settings-backup-secret-key"
                type="password"
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
                value={backupSecretAccessKey}
                onChange={(e) => setBackupSecretAccessKey?.(e.target.value)}
                placeholder={
                  backupStorage.has_secret_key
                    ? 'Configured — leave blank to keep'
                    : 'Enter secret access key'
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
                <span>
                  Use path-style addressing (recommended for MinIO and
                  self-hosted S3 endpoints)
                </span>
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
          <p role="status" className="tw:mb-3 tw:text-sm tw:text-emerald-300">
            Backup storage settings saved.
          </p>
        )}

        {backupStorageTestResult && (
          <div
            role={backupStorageTestResult.ok ? 'status' : 'alert'}
            className={`tw:mb-3 tw:rounded-lg tw:border tw:px-3.5 tw:py-2.5 tw:text-sm ${
              backupStorageTestResult.ok
                ? 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-emerald-300'
                : 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-red-300'
            }`}
          >
            {backupStorageTestResult.message}
          </div>
        )}

        <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
          <Button
            onClick={() => void saveBackupStorage?.()}
            disabled={isSavingBackupStorage || !backupStorageChanged}
          >
            {isSavingBackupStorage ? 'Saving...' : 'Save Backup Storage'}
          </Button>
          {backupStorage.provider === 's3' && (
            <Button
              variant="secondary"
              onClick={() => void testBackupStorage?.()}
              disabled={isTestingBackupStorage}
            >
              {isTestingBackupStorage ? 'Testing...' : 'Test Connection'}
            </Button>
          )}
        </div>
      </div>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <div className="tw:mb-2 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
          <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2">
            <Terminal size={20} className="tw:text-primary" />
            Embedded SFTP Server
          </h2>
          <span
            className={`tw:rounded-full tw:border tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold ${
              sftpSettings.running
                ? 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-emerald-300'
                : 'tw:border-border tw:bg-white/5 tw:text-text-muted'
            }`}
          >
            {sftpSettings.running ? 'Running' : 'Stopped'}
          </span>
        </div>
        <p>
          Allow authorized users to browse and transfer server files over SFTP
          using their NaviServer credentials or SSH public keys.
        </p>

        <div className="tw:mb-4">
          <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
            <input
              id="settings-sftp-enabled"
              type="checkbox"
              checked={sftpSettings.enabled}
              onChange={(e) => setSFTPField?.('enabled', e.target.checked)}
            />
            <span>Enable embedded SFTP server</span>
          </label>
        </div>

        <div className="tw:mb-4 tw:grid tw:grid-cols-1 tw:gap-4 tw:md:grid-cols-2">
          <div>
            <label
              htmlFor="settings-sftp-bind-address"
              className="tw:mb-2 tw:block tw:text-[0.9rem] tw:text-text-muted"
            >
              Bind Address
            </label>
            <input
              id="settings-sftp-bind-address"
              type="text"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
              SFTP Port
            </label>
            <input
              id="settings-sftp-port"
              type="number"
              min={1}
              max={65535}
              step={1}
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[rgb(32,36,43)] tw:bg-bg-dark tw:px-4 tw:py-3 tw:text-[0.95rem] tw:text-gray-200 tw:outline-none tw:transition-all tw:duration-200 tw:ease-[ease] tw:focus:border-bg-dark tw:focus:shadow-[0_0_0_3px_rgba(59,130,246,0.1)] tw:placeholder:text-gray-400"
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
          <div className="tw:mb-4 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/70 tw:p-3">
            <div className="tw:mb-1.5 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
              Host Key Fingerprint
            </div>
            <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
              <code className="tw:max-w-full tw:overflow-x-auto tw:rounded tw:bg-black/30 tw:px-2.5 tw:py-1 tw:font-mono tw:text-xs tw:text-text-main">
                {sftpSettings.host_fingerprint}
              </code>
              <CopyButton
                text={sftpSettings.host_fingerprint}
                className="tw:px-2.5 tw:py-1 tw:text-xs"
              >
                Copy Fingerprint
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
          <p role="status" className="tw:mb-3 tw:text-sm tw:text-emerald-300">
            SFTP settings saved.
          </p>
        )}

        <div>
          <Button
            onClick={() => void saveSFTPSettings?.()}
            disabled={isSavingSFTP || !sftpChanged}
          >
            {isSavingSFTP ? 'Saving...' : 'Save SFTP Settings'}
          </Button>
        </div>
      </div>

      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
        <h2>System</h2>
        <p>Manage the NaviServer Daemon process.</p>
        <div>
          <Button
            variant="danger"
            onClick={handleRestart}
            disabled={isRestarting}
          >
            {isRestarting ? 'Restarting...' : 'Restart Daemon'}
          </Button>
        </div>
      </div>
    </div>
  );
};

export default Settings;
