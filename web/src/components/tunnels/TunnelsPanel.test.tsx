import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import type { Tunnel } from '../../types';
import { TunnelsPanel } from './TunnelsPanel';

vi.mock('../../services/api', () => ({
  api: {
    listTunnels: vi.fn(),
    listServerTunnels: vi.fn(),
    createTunnel: vi.fn(),
    updateTunnel: vi.fn(),
    deleteTunnel: vi.fn(),
    startTunnel: vi.fn(),
    stopTunnel: vi.fn(),
    getTunnelLogs: vi.fn(),
    getServers: vi.fn(),
  },
}));

const runningTunnel: Tunnel = {
  id: 'tun-1',
  name: 'Survival Cloudflare',
  provider: 'cloudflared',
  server_id: 'srv-1',
  local_port: 25565,
  hostname: 'play.example.com',
  args: ['--protocol', 'quic'],
  enabled: true,
  auto_start: true,
  has_secret: true,
  status: 'running',
  public_address: 'play.example.com:25565',
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const stoppedTunnel: Tunnel = {
  id: 'tun-2',
  name: 'Creative Playit',
  provider: 'playit',
  local_port: 25566,
  enabled: true,
  auto_start: false,
  has_secret: false,
  status: 'stopped',
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

describe('TunnelsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.getServers).mockResolvedValue({
      data: [
        {
          id: 'srv-1',
          name: 'Survival',
          version: '1.21',
          loader: 'paper',
          port: 25565,
          ram: 4096,
          status: 'RUNNING',
        },
      ],
    } as never);
    vi.mocked(api.listTunnels).mockResolvedValue({
      data: { tunnels: [runningTunnel, stoppedTunnel] },
    } as never);
    vi.mocked(api.listServerTunnels).mockResolvedValue({
      data: { tunnels: [runningTunnel] },
    } as never);
    vi.mocked(api.createTunnel).mockResolvedValue({
      data: { tunnel: stoppedTunnel },
    } as never);
    vi.mocked(api.updateTunnel).mockResolvedValue({
      data: { tunnel: runningTunnel },
    } as never);
    vi.mocked(api.deleteTunnel).mockResolvedValue({
      data: { deleted: true },
    } as never);
    vi.mocked(api.startTunnel).mockResolvedValue({
      data: {
        tunnel: {
          ...stoppedTunnel,
          status: 'running',
          public_address: 'creative.playit.gg:12345',
        },
      },
    } as never);
    vi.mocked(api.stopTunnel).mockResolvedValue({
      data: {
        tunnel: {
          ...runningTunnel,
          status: 'stopped',
          public_address: '',
        },
      },
    } as never);
    vi.mocked(api.getTunnelLogs).mockResolvedValue({
      data: {
        logs: ['[cloudflared] tunnel registered', '[cloudflared] connected'],
      },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('lists tunnels with provider/status badges, live public address, and handles start/stop/logs', async () => {
    render(<TunnelsPanel />);

    expect(await screen.findByText('Survival Cloudflare')).toBeTruthy();
    expect(screen.getByText('Cloudflared')).toBeTruthy();
    expect(screen.getByText('running')).toBeTruthy();
    expect(screen.getByText('play.example.com:25565')).toBeTruthy();
    expect(screen.getByText('Creative Playit')).toBeTruthy();
    expect(screen.getByText('Playit.gg')).toBeTruthy();

    fireEvent.click(
      screen.getByRole('button', { name: 'Start Creative Playit' }),
    );
    await waitFor(() => {
      expect(api.startTunnel).toHaveBeenCalledWith('tun-2');
    });
    expect(await screen.findByText('creative.playit.gg:12345')).toBeTruthy();

    fireEvent.click(
      screen.getByRole('button', { name: 'Stop Survival Cloudflare' }),
    );
    await waitFor(() => {
      expect(api.stopTunnel).toHaveBeenCalledWith('tun-1');
    });

    fireEvent.click(
      screen.getByRole('button', { name: 'Logs for Survival Cloudflare' }),
    );
    expect(
      await screen.findByText(/\[cloudflared\] tunnel registered/i),
    ).toBeTruthy();
    expect(api.getTunnelLogs).toHaveBeenCalledWith('tun-1');
  });

  it('creates a new tunnel via modal', async () => {
    render(<TunnelsPanel />);
    await screen.findByText('Survival Cloudflare');

    fireEvent.click(screen.getByRole('button', { name: /Create Tunnel/i }));
    const dialog = screen.getByRole('dialog');

    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'FRP Proxy' },
    });
    fireEvent.change(within(dialog).getByLabelText('Provider'), {
      target: { value: 'frp' },
    });
    fireEvent.change(within(dialog).getByLabelText('Local Port'), {
      target: { value: '25570' },
    });
    fireEvent.change(
      within(dialog).getByLabelText('Extra Arguments (Optional)'),
      {
        target: { value: '--protocol quic --loglevel debug' },
      },
    );
    fireEvent.change(
      within(dialog).getByLabelText('Secret / Token (Optional)'),
      {
        target: { value: 'frp-token-123' },
      },
    );
    fireEvent.click(within(dialog).getByLabelText('Auto-start on boot'));

    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create Tunnel' }),
    );

    await waitFor(() => {
      expect(api.createTunnel).toHaveBeenCalledWith({
        name: 'FRP Proxy',
        provider: 'frp',
        local_port: 25570,
        args: ['--protocol', 'quic', '--loglevel', 'debug'],
        enabled: true,
        auto_start: true,
        secret: 'frp-token-123',
      });
    });
  });

  it('shows configured secret placeholder when editing a tunnel with has_secret and supports delete', async () => {
    render(<TunnelsPanel />);
    await screen.findByText('Survival Cloudflare');

    fireEvent.click(
      screen.getByRole('button', { name: 'Edit Survival Cloudflare' }),
    );
    const editDialog = screen.getByRole('dialog');
    const secretInput = within(editDialog).getByLabelText(
      'Secret / Token (Optional)',
    ) as HTMLInputElement;
    expect(secretInput.placeholder).toBe('Configured — leave blank to keep');
    const argsInput = within(editDialog).getByLabelText(
      'Extra Arguments (Optional)',
    ) as HTMLInputElement;
    expect(argsInput.value).toBe('--protocol quic');

    fireEvent.click(within(editDialog).getByRole('button', { name: 'Cancel' }));

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete Creative Playit' }),
    );
    const confirmDialog = screen.getByRole('dialog');
    fireEvent.click(
      within(confirmDialog).getByRole('button', { name: 'Delete' }),
    );
    await waitFor(() => {
      expect(api.deleteTunnel).toHaveBeenCalledWith('tun-2');
    });
  });
});
