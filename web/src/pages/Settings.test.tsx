import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import Settings from './Settings';

const { mockUseGlobalSettings, mockUseModalDialog } = vi.hoisted(() => ({
  mockUseGlobalSettings: vi.fn(),
  mockUseModalDialog: vi.fn(),
}));

vi.mock('../hooks/useGlobalSettings', () => ({
  BYTES_PER_LINE_ESTIMATE: 200,
  DEFAULT_BACKUP_STORAGE: {
    provider: 'local',
    endpoint: '',
    region: '',
    bucket: '',
    prefix: '',
    access_key_id: '',
    has_secret_key: false,
    use_path_style: false,
  },
  DEFAULT_SFTP_SETTINGS: {
    enabled: false,
    bind_address: '0.0.0.0',
    port: 2022,
    running: false,
    host_fingerprint: '',
  },
  DEFAULT_PLUGIN_UPDATE_SETTINGS: {
    enabled: true,
    interval_hours: 24,
  },
  useGlobalSettings: mockUseGlobalSettings,
}));
vi.mock('../hooks/useModalDialog', () => ({
  useModalDialog: mockUseModalDialog,
}));

describe('Settings port pool', () => {
  beforeEach(() => {
    mockUseModalDialog.mockReturnValue({
      showAlert: vi.fn(),
      showConfirm: vi.fn(),
      modalDialog: null,
    });
    mockUseGlobalSettings.mockReturnValue({
      loading: false,
      portRange: { start: 1, end: 65535 },
      setPortRange: vi.fn(),
      portRangeError: 'Start port must be less than or equal to end port.',
      portsChanged: true,
      isSaving: false,
      savePorts: vi.fn(),
      publicIP: 'localhost',
      setPublicIP: vi.fn(),
      initialPublicIP: 'localhost',
      networkInterfaces: [],
      publicIPWarning: null,
      isSavingPublicIP: false,
      savePublicIP: vi.fn(),
      logBufferSize: 1000,
      initialLogBufferSize: 1000,
      logBufferError: null,
      isSavingLogBuffer: false,
      changeLogBuffer: vi.fn(),
      saveLogBuffer: vi.fn(),
      isRestarting: false,
      restart: vi.fn(),
    });
  });

  afterEach(() => {
    cleanup();
  });

  it('labels the global pool and exposes bounds and validation errors', () => {
    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Global Port Pool (All Plugins)' }),
    ).toBeTruthy();
    expect(
      screen.getByText(/from every plugin using this shared range/i),
    ).toBeTruthy();
    for (const label of ['Start Port', 'End Port']) {
      const input = screen.getByLabelText(label) as HTMLInputElement;
      expect(input.min).toBe('1');
      expect(input.max).toBe('65535');
      expect(input.step).toBe('1');
      expect(input.required).toBe(true);
      expect(input.getAttribute('aria-invalid')).toBe('true');
    }
    expect(screen.getByRole('alert').textContent).toBe(
      'Start port must be less than or equal to end port.',
    );
    expect(
      (
        screen.getByRole('button', {
          name: 'Save Changes',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
  });

  it('renders S3 backup storage fields, secret placeholder, and test connection actions', () => {
    const setBackupStorageField = vi.fn();
    const saveBackupStorage = vi.fn();
    const testBackupStorage = vi.fn();

    mockUseGlobalSettings.mockReturnValue({
      loading: false,
      portRange: { start: 25565, end: 25575 },
      setPortRange: vi.fn(),
      portRangeError: null,
      portsChanged: false,
      isSaving: false,
      savePorts: vi.fn(),
      publicIP: 'localhost',
      setPublicIP: vi.fn(),
      initialPublicIP: 'localhost',
      networkInterfaces: [],
      publicIPWarning: null,
      isSavingPublicIP: false,
      savePublicIP: vi.fn(),
      logBufferSize: 1000,
      initialLogBufferSize: 1000,
      logBufferError: null,
      isSavingLogBuffer: false,
      changeLogBuffer: vi.fn(),
      saveLogBuffer: vi.fn(),
      backupStorage: {
        provider: 's3',
        endpoint: 'https://r2.example.com',
        region: 'auto',
        bucket: 'mc-backups',
        prefix: 'prod/',
        access_key_id: 'AKIA123',
        has_secret_key: true,
        use_path_style: true,
      },
      setBackupStorageField,
      backupSecretAccessKey: '',
      setBackupSecretAccessKey: vi.fn(),
      backupStorageChanged: true,
      isSavingBackupStorage: false,
      backupStorageError: null,
      backupStorageSaved: false,
      saveBackupStorage,
      isTestingBackupStorage: false,
      backupStorageTestResult: {
        ok: true,
        message: 'Connected to bucket mc-backups.',
      },
      testBackupStorage,
      isRestarting: false,
      restart: vi.fn(),
    });

    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Backup Storage' }),
    ).toBeTruthy();
    expect(
      (screen.getByLabelText('Endpoint URL') as HTMLInputElement).value,
    ).toBe('https://r2.example.com');
    expect(
      (screen.getByLabelText('Secret Access Key') as HTMLInputElement)
        .placeholder,
    ).toBe('Configured — leave blank to keep');
    expect(screen.getByText('Connected to bucket mc-backups.')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Local' }));
    expect(setBackupStorageField).toHaveBeenCalledWith('provider', 'local');

    fireEvent.click(
      screen.getByRole('button', { name: 'Save Backup Storage' }),
    );
    expect(saveBackupStorage).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('button', { name: 'Test Connection' }));
    expect(testBackupStorage).toHaveBeenCalledOnce();
  });

  it('renders embedded SFTP server settings, live status badge, fingerprint, and save action', () => {
    const setSFTPField = vi.fn();
    const saveSFTPSettings = vi.fn();

    mockUseGlobalSettings.mockReturnValue({
      loading: false,
      portRange: { start: 25565, end: 25575 },
      setPortRange: vi.fn(),
      portRangeError: null,
      portsChanged: false,
      isSaving: false,
      savePorts: vi.fn(),
      publicIP: 'localhost',
      setPublicIP: vi.fn(),
      initialPublicIP: 'localhost',
      networkInterfaces: [],
      publicIPWarning: null,
      isSavingPublicIP: false,
      savePublicIP: vi.fn(),
      logBufferSize: 1000,
      initialLogBufferSize: 1000,
      logBufferError: null,
      isSavingLogBuffer: false,
      changeLogBuffer: vi.fn(),
      saveLogBuffer: vi.fn(),
      sftpSettings: {
        enabled: true,
        bind_address: '0.0.0.0',
        port: 2022,
        running: true,
        host_fingerprint: 'SHA256:hostkeyfingerprint123',
      },
      setSFTPField,
      sftpChanged: true,
      isSavingSFTP: false,
      sftpError: null,
      sftpSaved: false,
      saveSFTPSettings,
      isRestarting: false,
      restart: vi.fn(),
    });

    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Embedded SFTP Server' }),
    ).toBeTruthy();
    expect(screen.getByText('Running')).toBeTruthy();
    expect(screen.getByText('SHA256:hostkeyfingerprint123')).toBeTruthy();
    expect(
      (screen.getByLabelText('Bind Address') as HTMLInputElement).value,
    ).toBe('0.0.0.0');
    expect((screen.getByLabelText('SFTP Port') as HTMLInputElement).value).toBe(
      '2022',
    );

    fireEvent.click(screen.getByLabelText('Enable embedded SFTP server'));
    expect(setSFTPField).toHaveBeenCalledWith('enabled', false);

    fireEvent.change(screen.getByLabelText('SFTP Port'), {
      target: { value: '2222' },
    });
    expect(setSFTPField).toHaveBeenCalledWith('port', 2222);

    fireEvent.click(screen.getByRole('button', { name: 'Save SFTP Settings' }));
    expect(saveSFTPSettings).toHaveBeenCalledOnce();
  });

  it('renders Appearance & Preferences controls and OpenAPI docs link', () => {
    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Appearance & Preferences' }),
    ).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Language' })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Theme' })).toBeTruthy();

    const apiDocsLink = screen.getByRole('link', {
      name: 'API Docs (OpenAPI)',
    }) as HTMLAnchorElement;
    expect(apiDocsLink.getAttribute('href')).toMatch(/\/api\/docs$/);
  });

  it('renders plugin update checking settings and triggers save handler', () => {
    const setPluginUpdateField = vi.fn();
    const savePluginUpdateSettings = vi.fn();

    mockUseGlobalSettings.mockReturnValue({
      loading: false,
      portRange: { start: 25565, end: 25575 },
      setPortRange: vi.fn(),
      portRangeError: null,
      portsChanged: false,
      isSaving: false,
      savePorts: vi.fn(),
      publicIP: 'localhost',
      setPublicIP: vi.fn(),
      initialPublicIP: 'localhost',
      networkInterfaces: [],
      publicIPWarning: null,
      isSavingPublicIP: false,
      savePublicIP: vi.fn(),
      logBufferSize: 1000,
      initialLogBufferSize: 1000,
      logBufferError: null,
      isSavingLogBuffer: false,
      changeLogBuffer: vi.fn(),
      saveLogBuffer: vi.fn(),
      pluginUpdateSettings: {
        enabled: true,
        interval_hours: 24,
      },
      setPluginUpdateField,
      pluginUpdatesChanged: true,
      isSavingPluginUpdates: false,
      pluginUpdatesError: null,
      pluginUpdatesSaved: false,
      savePluginUpdateSettings,
      isRestarting: false,
      restart: vi.fn(),
    });

    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Plugin Update Checking' }),
    ).toBeTruthy();
    const toggle = screen.getByLabelText(
      'Enable automatic plugin update checks',
    ) as HTMLInputElement;
    expect(toggle.checked).toBe(true);
    const interval = screen.getByLabelText(
      'Check interval (hours)',
    ) as HTMLInputElement;
    expect(interval.value).toBe('24');

    fireEvent.click(toggle);
    expect(setPluginUpdateField).toHaveBeenCalledWith('enabled', false);

    fireEvent.change(interval, { target: { value: '12' } });
    expect(setPluginUpdateField).toHaveBeenCalledWith('interval_hours', 12);

    fireEvent.click(
      screen.getByRole('button', { name: 'Save Plugin Update Settings' }),
    );
    expect(savePluginUpdateSettings).toHaveBeenCalledOnce();
  });
});
