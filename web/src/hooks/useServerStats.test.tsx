import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../services/api';
import { useServerStats } from './useServerStats';

vi.mock('../services/api', () => ({
  api: {
    getServerStats: vi.fn(),
    getServerStatsHistory: vi.fn(),
  },
}));

const Probe = ({
  serverId,
  isRunning,
}: {
  serverId: string;
  isRunning: boolean;
}) => {
  const { stats, history, loading, isOffline } = useServerStats(
    serverId,
    isRunning,
  );
  return (
    <div>
      <span data-testid="loading">{String(loading)}</span>
      <span data-testid="offline">{String(isOffline)}</span>
      <span data-testid="cpu">{stats.cpu}</span>
      <span data-testid="history-count">{history.length}</span>
      <span data-testid="first-sample-cpu">
        {history[0]?.cpu_percent ?? 'none'}
      </span>
    </div>
  );
};

describe('useServerStats', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('preloads metrics history samples on mount alongside live stats', async () => {
    vi.mocked(api.getServerStatsHistory).mockResolvedValue({
      data: {
        samples: [
          {
            timestamp: '2026-12-23T22:55:00Z',
            cpu_percent: 12.5,
            memory_bytes: 512 * 1024 * 1024,
            disk_bytes: 1024 * 1024 * 1024,
            players_online: 3,
            players_max: 20,
          },
          {
            timestamp: '2026-12-23T22:56:00Z',
            cpu_percent: 18.2,
            memory_bytes: 600 * 1024 * 1024,
            disk_bytes: 1024 * 1024 * 1024,
            players_online: 4,
            players_max: 20,
          },
        ],
      },
    } as never);
    vi.mocked(api.getServerStats).mockResolvedValue({
      data: {
        cpu: 24.5,
        ram: 700 * 1024 * 1024,
        disk: 1024 * 1024 * 1024,
        onlinePlayers: 4,
        maxPlayers: 20,
        uptimeSeconds: 3600,
        players: [],
      },
    } as never);

    render(<Probe serverId="srv-1" isRunning={true} />);

    await waitFor(() => {
      expect(screen.getByTestId('history-count').textContent).toBe('2');
      expect(screen.getByTestId('first-sample-cpu').textContent).toBe('12.5');
      expect(screen.getByTestId('cpu').textContent).toBe('24.5');
      expect(screen.getByTestId('offline').textContent).toBe('false');
    });

    expect(api.getServerStatsHistory).toHaveBeenCalledWith('srv-1');
    expect(api.getServerStats).toHaveBeenCalledWith('srv-1');
  });

  it('gracefully ignores 404 or errors from history preload without breaking live stats', async () => {
    vi.mocked(api.getServerStatsHistory).mockRejectedValue({
      response: { status: 404 },
    });
    vi.mocked(api.getServerStats).mockResolvedValue({
      data: {
        cpu: 9.1,
        ram: 256 * 1024 * 1024,
        disk: 500 * 1024 * 1024,
        onlinePlayers: 1,
        maxPlayers: 10,
        uptimeSeconds: 120,
        players: [],
      },
    } as never);

    render(<Probe serverId="srv-2" isRunning={true} />);

    await waitFor(() => {
      expect(screen.getByTestId('cpu').textContent).toBe('9.1');
      expect(screen.getByTestId('history-count').textContent).toBe('0');
      expect(screen.getByTestId('offline').textContent).toBe('false');
    });
  });
});
