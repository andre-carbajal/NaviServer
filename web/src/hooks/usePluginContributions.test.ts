import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

import { pluginsApi } from '../services/plugins';
import { useContributions } from './usePluginContributions';

vi.mock('../services/plugins', () => ({
  pluginsApi: { contributions: vi.fn() },
}));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
});
describe('plugin contribution inventory', () => {
  it('normalizes nil Go UI slices so an installed plugin with no screens cannot crash navigation', async () => {
    vi.mocked(pluginsApi.contributions).mockResolvedValue({
      data: [{ pluginId: 'bedrock', version: '1.0.0', ui: null }],
    } as never);
    const { result } = renderHook(useContributions);
    await waitFor(() => expect(result.current.length).toBe(1));
    expect(result.current[0].ui).toEqual([]);
  });
  it('accepts an empty inventory serialized as null', async () => {
    vi.mocked(pluginsApi.contributions).mockResolvedValue({
      data: null,
    } as never);
    const { result } = renderHook(useContributions);
    await waitFor(() => expect(pluginsApi.contributions).toHaveBeenCalled());
    expect(result.current).toEqual([]);
  });
  it('clears removed and disconnected contributions on inventory refresh', async () => {
    vi.useFakeTimers();
    vi.mocked(pluginsApi.contributions)
      .mockResolvedValueOnce({
        data: [
          { pluginId: 'example', version: '1.0.0', ui: [{ id: 'global' }] },
        ],
      } as never)
      .mockResolvedValueOnce({ data: [] } as never)
      .mockRejectedValueOnce(new Error('plugin unavailable'));
    const { result } = renderHook(useContributions);
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.map((group) => group.pluginId)).toEqual(['example']);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(result.current).toEqual([]);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(result.current).toEqual([]);
    expect(pluginsApi.contributions).toHaveBeenCalledTimes(3);
  });
});
