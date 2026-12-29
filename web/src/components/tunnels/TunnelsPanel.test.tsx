import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../../services/api';
import type { PlayitAgent, Tunnel } from '../../types';
import { TunnelsPanel } from './TunnelsPanel';

vi.mock('../../services/api', () => ({
  api: {
    listPlayitAgents: vi.fn(),
    startPlayitAgentClaim: vi.fn(),
    pollPlayitAgentClaim: vi.fn(),
    getPlayitAgentLogs: vi.fn(),
    deletePlayitAgent: vi.fn(),
    getServers: vi.fn(),
    getPlayitStatus: vi.fn(),
    installPlayitBinary: vi.fn(),
  },
}));

const survivalTunnel: Tunnel = {
  id: 'tun-1',
  name: 'Survival Playit',
  provider: 'playit',
  server_id: 'srv-1',
  agent_id: 'agent-1',
  local_port: 25565,
  hostname: 'play.gl.joinmc.link',
  enabled: true,
  auto_start: true,
  has_secret: true,
  status: 'running',
  public_address: 'play.gl.joinmc.link',
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const activeAgent: PlayitAgent = {
  id: 'agent-1',
  name: 'Home Host Agent',
  playit_agent_id: 'pa-1',
  has_secret: true,
  status: 'running',
  tunnels: [survivalTunnel],
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const idleAgent: PlayitAgent = {
  id: 'agent-2',
  name: 'Secondary Agent',
  playit_agent_id: 'pa-2',
  has_secret: true,
  status: 'stopped',
  tunnels: [],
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
    vi.mocked(api.listPlayitAgents).mockResolvedValue({
      data: { agents: [activeAgent, idleAgent] },
    } as never);
    vi.mocked(api.getPlayitAgentLogs).mockResolvedValue({
      data: {
        logs: ['[playit] agent connected', '[playit] tunnel ready'],
      },
    } as never);
    vi.mocked(api.deletePlayitAgent).mockResolvedValue({
      data: { deleted: true },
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
    vi.mocked(api.startPlayitAgentClaim).mockResolvedValue({
      data: {
        code: 'abc123def0',
        claim_url: 'https://playit.gg/claim/abc123def0',
        status: 'WaitingForUserVisit',
      },
    } as never);
    vi.mocked(api.pollPlayitAgentClaim).mockResolvedValue({
      data: {
        status: 'UserAccepted',
        linked: true,
        agent: idleAgent,
      },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('lists Playit agents cleanly with assigned servers, copyable addresses, empty hints, and logs', async () => {
    render(<TunnelsPanel />);

    expect(await screen.findByText('Home Host Agent')).toBeTruthy();
    expect(screen.getByText('Secondary Agent')).toBeTruthy();

    // Clean header with no noisy status badges
    expect(screen.queryByText('running')).toBeNull();
    expect(screen.queryByText('stopped')).toBeNull();

    // Assigned server details and public address bar
    expect(screen.getByText('Survival')).toBeTruthy();
    expect(screen.getByText('localhost:25565')).toBeTruthy();
    expect(screen.getByText('play.gl.joinmc.link')).toBeTruthy();
    expect(
      screen.getByRole('button', {
        name: 'Copy public address for Survival',
      }),
    ).toBeTruthy();

    // Idle agent muted hint
    expect(
      screen.getByText(
        'No tunnels assigned yet. Click Add Tunnel to expose a server.',
      ),
    ).toBeTruthy();

    // Agent logs modal
    fireEvent.click(
      screen.getByRole('button', { name: 'Logs for Home Host Agent' }),
    );
    expect(await screen.findByText(/\[playit\] agent connected/i)).toBeTruthy();
    expect(api.getPlayitAgentLogs).toHaveBeenCalledWith('agent-1');
  });

  it('links a new Playit agent via browser claim and polling with optional custom name', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    render(<TunnelsPanel />);
    await screen.findByText('Home Host Agent');

    fireEvent.click(screen.getByRole('button', { name: /Link Playit Agent/i }));
    const dialog = screen.getByRole('dialog');

    // No "Playit agent ready" badge or install button when binary is installed
    expect(within(dialog).queryByText('Playit agent ready')).toBeNull();
    expect(
      within(dialog).queryByRole('button', { name: /Install Playit Agent/i }),
    ).toBeNull();

    const nameInput = within(dialog).getByLabelText('Agent Name (Optional)');
    fireEvent.change(nameInput, { target: { value: 'EU Node' } });

    fireEvent.click(
      within(dialog).getByRole('button', { name: /Link Account via Browser/i }),
    );

    await waitFor(() => {
      expect(api.startPlayitAgentClaim).toHaveBeenCalledTimes(1);
    });
    expect(openSpy).toHaveBeenCalledWith(
      'https://playit.gg/claim/abc123def0',
      '_blank',
      'noopener,noreferrer',
    );
    expect(await within(dialog).findByText('abc123def0')).toBeTruthy();

    await waitFor(
      () => {
        expect(api.pollPlayitAgentClaim).toHaveBeenCalledWith({
          code: 'abc123def0',
          name: 'EU Node',
        });
      },
      { timeout: 3000 },
    );

    expect(
      await screen.findByText(/Playit\.gg agent linked successfully/i),
    ).toBeTruthy();
    openSpy.mockRestore();
  });

  it('defaults agent name to Playit Agent when left blank and shows install button only if missing', async () => {
    vi.mocked(api.getPlayitStatus).mockResolvedValue({
      data: {
        installed: false,
        platform_supported: true,
        os: 'linux',
        arch: 'amd64',
      },
    } as never);
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
    render(<TunnelsPanel />);
    await screen.findByText('Home Host Agent');

    fireEvent.click(screen.getByRole('button', { name: /Link Playit Agent/i }));
    const dialog = screen.getByRole('dialog');

    const installBtn = await within(dialog).findByRole('button', {
      name: /Install Playit Agent/i,
    });
    fireEvent.click(installBtn);
    await waitFor(() => {
      expect(api.installPlayitBinary).toHaveBeenCalledTimes(1);
    });

    fireEvent.click(
      within(dialog).getByRole('button', { name: /Link Account via Browser/i }),
    );
    await waitFor(
      () => {
        expect(api.pollPlayitAgentClaim).toHaveBeenCalledWith({
          code: 'abc123def0',
          name: 'Playit Agent',
        });
      },
      { timeout: 3000 },
    );
    openSpy.mockRestore();
  });

  it('deletes a Playit agent after confirmation', async () => {
    render(<TunnelsPanel />);
    await screen.findByText('Secondary Agent');

    fireEvent.click(
      screen.getByRole('button', { name: 'Delete Secondary Agent' }),
    );
    const confirmDialog = screen.getByRole('dialog');
    fireEvent.click(
      within(confirmDialog).getByRole('button', { name: 'Delete' }),
    );

    await waitFor(() => {
      expect(api.deletePlayitAgent).toHaveBeenCalledWith('agent-2');
    });
    expect(
      await screen.findByText('Deleted agent "Secondary Agent".'),
    ).toBeTruthy();
  });

  it('shows empty state when no agents are linked', async () => {
    vi.mocked(api.listPlayitAgents).mockResolvedValue({
      data: { agents: [] },
    } as never);
    render(<TunnelsPanel />);

    expect(
      await screen.findByText(
        'No Playit agents linked yet. Link one to expose your servers.',
      ),
    ).toBeTruthy();
  });

  it('shows outdated playitd warning banner and triggers install endpoint on update', async () => {
    vi.mocked(api.getPlayitStatus)
      .mockResolvedValueOnce({
        data: {
          installed: true,
          binary_path: '/opt/naviserver/bin/playitd',
          platform_supported: true,
          os: 'linux',
          arch: 'amd64',
          version: '1.9.0',
          outdated: true,
        },
      } as never)
      .mockResolvedValueOnce({
        data: {
          installed: true,
          binary_path: '/opt/naviserver/bin/playitd',
          platform_supported: true,
          os: 'linux',
          arch: 'amd64',
          version: '2.0.3',
          outdated: false,
        },
      } as never);

    render(<TunnelsPanel />);

    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('1.9.0');
    expect(alert.textContent).toContain('2.0.3');

    const updateButton = screen.getByRole('button', {
      name: /Update Playit\.gg Agent/i,
    });
    fireEvent.click(updateButton);

    await waitFor(() => {
      expect(api.installPlayitBinary).toHaveBeenCalledTimes(1);
    });
    expect(
      await screen.findByText(/Playit\.gg agent updated successfully/i),
    ).toBeTruthy();
  });
});
