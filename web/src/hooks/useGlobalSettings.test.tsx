import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../services/api';
import { useGlobalSettings } from './useGlobalSettings';

vi.mock('../services/api', () => ({
  api: {
    getPortRange: vi.fn(),
    updatePortRange: vi.fn(),
    getLogBufferSize: vi.fn(),
    getPublicIP: vi.fn(),
    getNetworkInterfaces: vi.fn(),
  },
}));

describe('useGlobalSettings', () => {
  beforeEach(() => {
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
});
