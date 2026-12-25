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
    getPlayitStatus: vi.fn(),
    installPlayitBinary: vi.fn(),
    startPlayitClaim: vi.fn(),
    pollPlayitClaim: vi.fn(),
  },
}));

const runningTunnel: Tunnel = {
  id: 'tun-1',
  name: 'Survival Playit',
  provider: 'playit',
  server_id: 'srv-1',
  local_port: 25565,
  hostname: 'play.gl.joinmc.link',
  args: ['--stdout'],
  enabled: true,
  auto_start: true,
  has_secret: true,
  status: 'running',
  public_address: 'play.gl.joinmc.link',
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
        logs: ['[playit] tunnel registered', '[playit] connected'],
      },
    } as never);
    vi.mocked(api.getPlayitStatus).mockResolvedValue({
      data: {
        installed: true,
        binary_path: '/opt/naviserver/bin/playitd',
        platform_supported: true,
        os: 'linux',
        arch: 'amd64',
      },
    } as never);
    vi.mocked(api.installPlayitBinary).mockResolvedValue({
      data: {
        installed: true,
        binary_path: '/opt/naviserver/bin/playitd',
      },
    } as never);
    vi.mocked(api.startPlayitClaim).mockResolvedValue({
      data: {
        code: 'abc123def0',
        claim_url: 'https://playit.gg/claim/abc123def0',
        status: 'WaitingForUserVisit',
      },
    } as never);
    vi.mocked(api.pollPlayitClaim).mockResolvedValue({
      data: {
        status: 'UserAccepted',
        linked: true,
        public_address: 'friends.gl.joinmc.link',
        tunnel: stoppedTunnel,
      },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('lists tunnels cleanly with live public address and handles start/logs', async () => {
    render(<TunnelsPanel />);

    expect(await screen.findByText('Survival Playit')).toBeTruthy();
    expect(screen.queryByText('Playit.gg')).toBeNull();
    expect(screen.queryByText('running')).toBeNull();
    expect(screen.queryByText('stopped')).toBeNull();
    expect(screen.queryByText('Auto with server')).toBeNull();
    expect(screen.queryByText('Secret')).toBeNull();
    expect(
      screen.getAllByText('play.gl.joinmc.link').length,
    ).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('Creative Playit')).toBeTruthy();

    fireEvent.click(
      screen.getByRole('button', { name: 'Start Creative Playit' }),
    );
    await waitFor(() => {
      expect(api.startTunnel).toHaveBeenCalledWith('tun-2');
    });
    expect(await screen.findByText('creative.playit.gg:12345')).toBeTruthy();

    expect(
      screen.queryByRole('button', { name: 'Disable Survival Playit' }),
    ).toBeNull();
    expect(
      screen.queryByRole('button', { name: 'Stop Survival Playit' }),
    ).toBeNull();

    fireEvent.click(
      screen.getByRole('button', { name: 'Logs for Survival Playit' }),
    );
    expect(
      await screen.findByText(/\[playit\] tunnel registered/i),
    ).toBeTruthy();
    expect(api.getTunnelLogs).toHaveBeenCalledWith('tun-1');
  });

  it('creates a new playit tunnel exclusively via Playit.gg browser linking using server name and port', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    render(<TunnelsPanel />);
    await screen.findByText('Survival Playit');

    fireEvent.click(screen.getByRole('button', { name: /Create Tunnel/i }));
    const dialog = screen.getByRole('dialog');

    expect(
      within(dialog).queryByLabelText('Secret / Token (Optional)'),
    ).toBeNull();
    expect(within(dialog).queryByLabelText('Hostname (Optional)')).toBeNull();
    expect(
      within(dialog).queryByRole('button', { name: 'Create Tunnel' }),
    ).toBeNull();

    // First server ("Survival", port 25565) is auto-selected; Server is required and no redundant summary or agent-ready pill is shown.
    expect(within(dialog).getByLabelText('Server')).toBeTruthy();
    expect(within(dialog).queryByText('None (Custom Port)')).toBeNull();
    expect(within(dialog).queryByText('Playit agent ready')).toBeNull();
    expect(within(dialog).queryByLabelText('Name')).toBeNull();
    expect(within(dialog).queryByLabelText('Local Port')).toBeNull();

    fireEvent.click(
      within(dialog).getByRole('button', { name: /Link Account via Browser/i }),
    );

    await waitFor(() => {
      expect(api.startPlayitClaim).toHaveBeenCalledTimes(1);
    });
    await waitFor(
      () => {
        expect(api.pollPlayitClaim).toHaveBeenCalledWith(
          expect.objectContaining({
            code: 'abc123def0',
            name: 'Survival',
            server_id: 'srv-1',
            local_port: 25565,
            auto_create_tunnel: true,
          }),
        );
      },
      { timeout: 3000 },
    );
    openSpy.mockRestore();
  });

  it('keeps edit modal minimal without advanced manual fields and supports delete', async () => {
    render(<TunnelsPanel />);
    await screen.findByText('Survival Playit');

    fireEvent.click(
      screen.getByRole('button', { name: 'Edit Survival Playit' }),
    );
    const editDialog = screen.getByRole('dialog');
    expect(
      within(editDialog).queryByLabelText('Secret / Token (Optional)'),
    ).toBeNull();
    expect(
      within(editDialog).queryByLabelText('Extra Arguments (Optional)'),
    ).toBeNull();
    expect(
      within(editDialog).queryByLabelText('Hostname (Optional)'),
    ).toBeNull();
    expect(
      within(editDialog).getByRole('button', {
        name: /Link Account via Browser/i,
      }),
    ).toBeTruthy();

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

  it('links a Playit.gg tunnel via browser claim and polling', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    render(<TunnelsPanel />);
    await screen.findByText('Creative Playit');

    fireEvent.click(
      screen.getByRole('button', { name: 'Link Playit for Creative Playit' }),
    );
    const dialog = screen.getByRole('dialog');

    await waitFor(() => {
      expect(api.startPlayitClaim).toHaveBeenCalledTimes(1);
    });
    expect(openSpy).toHaveBeenCalledWith(
      'https://playit.gg/claim/abc123def0',
      '_blank',
      'noopener,noreferrer',
    );
    expect(await within(dialog).findByText('abc123def0')).toBeTruthy();

    await waitFor(
      () => {
        expect(api.pollPlayitClaim).toHaveBeenCalledWith(
          expect.objectContaining({
            code: 'abc123def0',
            tunnel_id: 'tun-2',
            auto_create_tunnel: false,
          }),
        );
      },
      { timeout: 3000 },
    );

    expect(
      await screen.findByText(/Playit\.gg account linked successfully/i),
    ).toBeTruthy();
    openSpy.mockRestore();
  });
});
