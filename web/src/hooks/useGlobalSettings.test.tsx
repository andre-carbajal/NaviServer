import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../services/api';
import { useGlobalSettings } from './useGlobalSettings';

vi.mock('../services/api', () => ({
  api: {
    getPortRange: vi.fn(),
    updatePortRange: vi.fn(),
    getLogBufferSize: vi.fn(),
    getPublicIP: vi.fn(),
    getNetworkInterfaces: vi.fn(),
    getBackupStorage: vi.fn(),
    updateBackupStorage: vi.fn(),
    testBackupStorage: vi.fn(),
  },
}));

describe('useGlobalSettings', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.getPortRange).mockResolvedValue({
      data: { start: 25565, end: 25575 },
    } as never);
    vi.mocked(api.updatePortRange).mockResolvedValue({} as never);
    vi.mocked(api.getLogBufferSize).mockResolvedValue({
      data: { log_buffer_size: 1000 },
    } as never);
    vi.mocked(api.getPublicIP).mockResolvedValue({
      data: { public_ip: 'localhost' },
    } as never);
    vi.mocked(api.getNetworkInterfaces).mockResolvedValue({
      data: { interfaces: [] },
    } as never);
    vi.mocked(api.getBackupStorage).mockResolvedValue({
      data: {
        provider: 'local',
        endpoint: '',
        region: '',
        bucket: '',
        prefix: '',
        access_key_id: '',
        has_secret_key: false,
        use_path_style: false,
      },
    } as never);
    vi.mocked(api.updateBackupStorage).mockResolvedValue({
      data: {
        provider: 's3',
        endpoint: 'https://s3.example.com',
        region: 'us-east-1',
        bucket: 'backups',
        prefix: '',
        access_key_id: 'AKIA',
        has_secret_key: true,
        use_path_style: true,
      },
    } as never);
    vi.mocked(api.testBackupStorage).mockResolvedValue({
      data: { ok: true, message: 'S3 connection ok' },
    } as never);
  });

  it('validates negative console buffer values', async () => {
    const { result } = renderHook(() => useGlobalSettings(vi.fn(), vi.fn()));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.changeLogBuffer('-1'));
    expect(result.current.logBufferError).toBe('The value cannot be negative');
  });

  it('validates the shared port pool before saving', async () => {
    const { result } = renderHook(() => useGlobalSettings(vi.fn(), vi.fn()));
    await waitFor(() => expect(result.current.loading).toBe(false));

    act(() => result.current.setPortRange({ start: 0, end: 65536 }));
    expect(result.current.portRangeError).toBe(
      'Start port must be a whole number from 1 to 65535.',
    );
    act(() => result.current.setPortRange({ start: 1.5, end: 65535 }));
    expect(result.current.portRangeError).toBe(
      'Start port must be a whole number from 1 to 65535.',
    );
    act(() => result.current.setPortRange({ start: 1, end: 65536 }));
    expect(result.current.portRangeError).toBe(
      'End port must be a whole number from 1 to 65535.',
    );
    act(() => result.current.setPortRange({ start: 20, end: 10 }));
    expect(result.current.portRangeError).toBe(
      'Start port must be less than or equal to end port.',
    );

    await act(async () => result.current.savePorts());
    expect(api.updatePortRange).not.toHaveBeenCalled();
  });

  it('shows failed shared port pool saves', async () => {
    vi.mocked(api.updatePortRange).mockRejectedValueOnce(new Error('offline'));
    const logError = vi.spyOn(console, 'error').mockImplementation(() => {});
    const { result } = renderHook(() => useGlobalSettings(vi.fn(), vi.fn()));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.setPortRange({ start: 25570, end: 25580 }));
    await act(async () => result.current.savePorts());
    expect(result.current.portRangeSaveError).toBe(
      'Failed to save port range. Please try again.',
    );
    logError.mockRestore();
  });

  it('saves and tests S3 backup storage configuration', async () => {
    const { result } = renderHook(() => useGlobalSettings(vi.fn(), vi.fn()));
    await waitFor(() => expect(result.current.loading).toBe(false));

    act(() => {
      result.current.setBackupStorageField('provider', 's3');
      result.current.setBackupStorageField(
        'endpoint',
        'https://s3.example.com',
      );
      result.current.setBackupStorageField('region', 'us-east-1');
      result.current.setBackupStorageField('bucket', 'backups');
      result.current.setBackupStorageField('access_key_id', 'AKIA');
      result.current.setBackupStorageField('use_path_style', true);
      result.current.setBackupSecretAccessKey('secret-123');
    });

    await act(async () => result.current.saveBackupStorage());
    expect(api.updateBackupStorage).toHaveBeenCalledWith({
      provider: 's3',
      endpoint: 'https://s3.example.com',
      region: 'us-east-1',
      bucket: 'backups',
      prefix: '',
      access_key_id: 'AKIA',
      secret_access_key: 'secret-123',
      use_path_style: true,
    });
    expect(result.current.backupStorage.has_secret_key).toBe(true);
    expect(result.current.backupSecretAccessKey).toBe('');

    await act(async () => result.current.testBackupStorage());
    expect(api.testBackupStorage).toHaveBeenCalledOnce();
    expect(result.current.backupStorageTestResult).toEqual({
      ok: true,
      message: 'S3 connection ok',
    });
  });
});
