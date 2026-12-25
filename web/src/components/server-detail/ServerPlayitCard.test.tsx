import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import type { PlayitAgent, Server, Tunnel } from '../../types';
import { ServerPlayitCard } from './ServerPlayitCard';

vi.mock('../../services/api', () => ({
  api: {
    listServerTunnels: vi.fn(),
    listPlayitAgents: vi.fn(),
    enableServerPlayit: vi.fn(),
    disableServerPlayit: vi.fn(),
  },
}));

const testServer: Server = {
  id: 'srv-1',
  name: 'Survival',
  version: '1.21',
  loader: 'paper',
  port: 25565,
  ram: 4096,
  status: 'RUNNING',
};

const agentOne: PlayitAgent = {
  id: 'agent-1',
  name: 'Primary Agent',
  playit_agent_id: 'pa-1',
  has_secret: true,
  status: 'running',
  tunnels: [],
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const agentTwo: PlayitAgent = {
  id: 'agent-2',
  name: 'Backup Agent',
  playit_agent_id: 'pa-2',
  has_secret: true,
  status: 'running',
  tunnels: [],
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const activeTunnel: Tunnel = {
  id: 'tun-1',
  name: 'Survival',
  provider: 'playit',
  server_id: 'srv-1',
  agent_id: 'agent-1',
  local_port: 25565,
  enabled: true,
  auto_start: true,
  has_secret: true,
  status: 'running',
  public_address: 'survival.gl.joinmc.link',
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

describe('ServerPlayitCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listServerTunnels).mockResolvedValue({
      data: { tunnels: [] },
    } as never);
    vi.mocked(api.listPlayitAgents).mockResolvedValue({
      data: { agents: [agentOne, agentTwo] },
    } as never);
    vi.mocked(api.enableServerPlayit).mockResolvedValue({
      data: { tunnel: activeTunnel },
    } as never);
    vi.mocked(api.disableServerPlayit).mockResolvedValue({
      data: { deleted: true },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('shows link to /tunnels when no Playit agents exist yet', async () => {
    vi.mocked(api.listPlayitAgents).mockResolvedValue({
      data: { agents: [] },
    } as never);

    render(
      <MemoryRouter>
        <ServerPlayitCard server={testServer} canManage />
      </MemoryRouter>,
    );

    expect(
      await screen.findByText('No Playit.gg agents linked yet.'),
    ).toBeTruthy();
    const link = screen.getByRole('link', { name: /Link a Playit Agent/i });
    expect(link.getAttribute('href')).toBe('/tunnels');
  });

  it('allows selecting an agent and enabling Playit.gg, calling onTunnelChange', async () => {
    const onTunnelChange = vi.fn();
    vi.mocked(api.listServerTunnels)
      .mockResolvedValueOnce({ data: { tunnels: [] } } as never)
      .mockResolvedValueOnce({ data: { tunnels: [activeTunnel] } } as never);

    render(
      <MemoryRouter>
        <ServerPlayitCard
          server={testServer}
          canManage
          onTunnelChange={onTunnelChange}
        />
      </MemoryRouter>,
    );

    const nameInput = await screen.findByLabelText('Tunnel Name');
    fireEvent.change(nameInput, { target: { value: 'Survival SMP' } });

    const select = await screen.findByLabelText('Playit Agent');
    fireEvent.change(select, { target: { value: 'agent-2' } });

    fireEvent.click(screen.getByRole('button', { name: /Enable Playit\.gg/i }));

    await waitFor(() => {
      expect(api.enableServerPlayit).toHaveBeenCalledWith(
        'srv-1',
        'agent-2',
        'Survival SMP',
      );
    });
    expect(onTunnelChange).toHaveBeenCalledTimes(1);
    expect(await screen.findByText('survival.gl.joinmc.link')).toBeTruthy();
  });

  it('shows active agent, copyable public address, and disables via confirmation modal', async () => {
    const onTunnelChange = vi.fn();
    vi.mocked(api.listServerTunnels)
      .mockResolvedValueOnce({ data: { tunnels: [activeTunnel] } } as never)
      .mockResolvedValueOnce({ data: { tunnels: [] } } as never);

    render(
      <MemoryRouter>
        <ServerPlayitCard
          server={testServer}
          canManage
          onTunnelChange={onTunnelChange}
        />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Primary Agent')).toBeTruthy();
    expect(screen.getByText('survival.gl.joinmc.link')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Copy public address for Survival' }),
    ).toBeTruthy();

    fireEvent.click(
      screen.getByRole('button', { name: /Disable Playit\.gg/i }),
    );
    const dialog = screen.getByRole('dialog');
    fireEvent.click(
      within(dialog).getByRole('button', { name: /Disable Playit\.gg/i }),
    );

    await waitFor(() => {
      expect(api.disableServerPlayit).toHaveBeenCalledWith('srv-1');
    });
    expect(onTunnelChange).toHaveBeenCalledTimes(1);
    expect(
      await screen.findByText('Playit.gg disabled for this server.'),
    ).toBeTruthy();
  });

  it('hides disable action when canManage is false', async () => {
    vi.mocked(api.listServerTunnels).mockResolvedValue({
      data: { tunnels: [activeTunnel] },
    } as never);

    render(
      <MemoryRouter>
        <ServerPlayitCard server={testServer} canManage={false} />
      </MemoryRouter>,
    );

    expect(await screen.findByText('survival.gl.joinmc.link')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: /Disable Playit\.gg/i }),
    ).toBeNull();
  });
});
