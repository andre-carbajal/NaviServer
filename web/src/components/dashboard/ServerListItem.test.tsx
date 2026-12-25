import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import type { Server, ServerStats } from '../../types';
import ServerListItem from './ServerListItem';

vi.mock('../../services/api', () => ({
  api: {
    getPublicIP: vi.fn(),
    getServerIconUrl: vi.fn(() => '/icon'),
  },
}));

const server: Server = {
  id: 'server-1',
  name: 'Metrics server',
  typeId: 'example.game',
  version: '1.0',
  loader: 'none',
  port: 19132,
  ram: 1024,
  status: 'RUNNING',
  capabilities: {
    console: false,
    files: false,
    backups: false,
    players: false,
    addons: false,
    metrics: [{ id: 'ticks', name: 'Ticks', type: 'integer', unit: '/s' }],
  },
};

const stats: ServerStats = {
  cpu: 0,
  ram: 0,
  disk: 0,
  onlinePlayers: 0,
  maxPlayers: 0,
  uptimeSeconds: 0,
  players: [],
  additional: { ticks: 0 },
};

beforeEach(() => {
  vi.mocked(api.getPublicIP).mockResolvedValue({
    data: { public_ip: 'lan' },
  } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('dashboard plugin capabilities and metrics', () => {
  it('shows declared additional metric zero and omits unsupported players', () => {
    render(
      <MemoryRouter>
        <ServerListItem
          server={server}
          stats={stats}
          onStart={vi.fn()}
          onStop={vi.fn()}
        />
      </MemoryRouter>,
    );

    expect(screen.getByText('Ticks: 0 /s')).toBeTruthy();
    expect(screen.queryByText('Players')).toBeNull();
  });

  it('distinguishes missing running observations from zero values', () => {
    render(
      <MemoryRouter>
        <ServerListItem server={server} onStart={vi.fn()} onStop={vi.fn()} />
      </MemoryRouter>,
    );

    expect(screen.getAllByText('Unavailable').length).toBeGreaterThanOrEqual(2);
    expect(screen.getByText(/Unavailable \/ /)).toBeTruthy();
    expect(screen.getByText('Ticks: Unavailable')).toBeTruthy();
  });

  it('shows primary endpoint address without extra endpoint badge for multi-endpoint servers', async () => {
    render(
      <MemoryRouter>
        <ServerListItem
          server={{
            ...server,
            port: 19132,
            endpoints: [
              { name: 'signaling', protocol: 'tcp', port: 7551 },
              {
                name: 'gameplay',
                protocol: 'udp',
                port: 19132,
                portEnd: 19135,
              },
            ],
          }}
          stats={stats}
          onStart={vi.fn()}
          onStop={vi.fn()}
        />
      </MemoryRouter>,
    );

    expect(await screen.findByText('lan:7551')).toBeTruthy();
    expect(screen.queryByText('+1')).toBeNull();
  });

  it('shows No public endpoints for networkless servers instead of port 0', async () => {
    render(
      <MemoryRouter>
        <ServerListItem
          server={{
            ...server,
            port: 0,
            endpoints: [],
          }}
          stats={stats}
          onStart={vi.fn()}
          onStop={vi.fn()}
        />
      </MemoryRouter>,
    );

    expect(await screen.findByText('No public endpoints')).toBeTruthy();
    expect(screen.queryByText(/:0$/)).toBeNull();
  });
});
