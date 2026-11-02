import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { Server } from '../types';
import PluginServerDetail from './PluginServerDetail';

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'admin', role: 'admin' } }),
}));
vi.mock('../hooks/useConsole', () => ({
  useConsole: () => ({ isConnected: true, logs: [], sendCommand: vi.fn() }),
}));
vi.mock('../hooks/usePluginContributions', () => ({
  useContributions: () => [
    {
      pluginId: 'example-plugin',
      version: '1.0.0',
      ui: [
        {
          id: 'settings',
          title: 'Game settings',
          scope: 'server',
          typeId: 'example.game',
          path: 'ui/settings.html',
        },
      ],
    },
  ],
}));
vi.mock('../components/plugins/PluginScreen', () => ({
  PluginScreen: () => <p role="alert">Extension failed to load.</p>,
}));
vi.mock('../components/server-detail/ConsolePanel', () => ({
  ConsolePanel: () => <p>Common console interactive</p>,
}));
vi.mock('../services/api', () => ({
  api: {
    getServer: vi.fn(),
    getServerStats: vi.fn(),
    getPublicIP: vi.fn(),
    getServerIconUrl: vi.fn(() => '/icon'),
    stopServer: vi.fn(),
    startServer: vi.fn(),
    deleteServer: vi.fn(),
  },
}));
vi.mock('../services/plugins', () => ({
  pluginsApi: {
    configuration: vi.fn(),
    types: vi.fn(),
    saveConfiguration: vi.fn(),
  },
}));

const server: Server = {
  id: 'server-1',
  name: 'Running game',
  pluginId: 'example-plugin',
  typeId: 'example.game',
  version: '1.0',
  loader: 'none',
  port: 19132,
  ram: 1024,
  status: 'RUNNING',
  pluginAvailable: false,
  capabilities: {
    console: true,
    files: true,
    backups: true,
    players: true,
    addons: false,
  },
  permissions: {
    userId: 'admin',
    serverId: 'server-1',
    canViewConsole: true,
    canControlPower: true,
  },
};

beforeEach(() => {
  vi.mocked(api.getServer).mockResolvedValue({ data: server } as never);
  vi.mocked(api.getServerStats).mockResolvedValue({
    data: {
      cpu: 0,
      ram: 0,
      disk: 0,
      onlinePlayers: 0,
      maxPlayers: 10,
      uptimeSeconds: 0,
      players: [],
    },
  } as never);
  vi.mocked(pluginsApi.configuration).mockResolvedValue({
    data: {
      schema: { type: 'object', properties: {} },
      configuration: {},
      revision: 0,
    },
  } as never);
  vi.mocked(pluginsApi.types).mockResolvedValue({ data: [] } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('plugin server common controls', () => {
  it('renders declared metrics including zero and omits unsupported players', async () => {
    const metricServer: Server = {
      ...server,
      capabilities: {
        ...server.capabilities!,
        players: false,
        metrics: [{ id: 'ticks', name: 'Ticks', type: 'integer', unit: '/s' }],
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: metricServer } as never);
    vi.mocked(api.getServerStats).mockResolvedValue({
      data: {
        cpu: 0,
        ram: 0,
        disk: 0,
        onlinePlayers: 0,
        maxPlayers: 10,
        uptimeSeconds: 0,
        players: [],
        additional: { ticks: 0 },
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    expect((await screen.findByText(/Ticks:/)).textContent).toBe('Ticks: 0 /s');
    expect(screen.queryByText(/Players:/)).toBeNull();
    expect(screen.queryByRole('button', { name: /add-ons|mods/i })).toBeNull();
  });

  it('shows a missing metric observation as unavailable, not zero', async () => {
    const metricServer: Server = {
      ...server,
      capabilities: {
        ...server.capabilities!,
        metrics: [{ id: 'ticks', name: 'Ticks', type: 'integer', unit: '/s' }],
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: metricServer } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    expect((await screen.findByText(/Ticks:/)).textContent).toContain(
      'Ticks: Unavailable',
    );
  });

  it('renders Bedrock transport settings and omits unsupported players/add-ons', async () => {
    const bedrockServer: Server = {
      ...server,
      pluginId: 'minecraft-bedrock',
      providerId: 'minecraft-bedrock',
      typeId: 'minecraft-bedrock',
      status: 'STOPPED',
      pluginAvailable: true,
      capabilities: {
        console: true,
        files: true,
        backups: true,
        players: false,
        addons: false,
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: bedrockServer,
    } as never);
    vi.mocked(pluginsApi.configuration).mockResolvedValue({
      data: {
        schema: {
          type: 'object',
          properties: {
            transport: { type: 'string', enum: ['nethernet', 'raknet'] },
            'server-port': { type: 'integer', minimum: 1, maximum: 65535 },
            'server-udp-ports': { type: 'string' },
            'allow-list': { type: 'boolean' },
          },
        },
        configuration: {
          transport: 'nethernet',
          'server-port': 19132,
          'server-udp-ports': '19132',
          'allow-list': true,
        },
        revision: 0,
        portAllocations: [
          { name: 'signaling', protocol: 'tcp', configKey: 'server-port' },
          {
            name: 'gameplay',
            protocol: 'udp',
            configKey: 'server-udp-ports',
            countConfigKey: 'max-players',
          },
        ],
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={bedrockServer} />
      </MemoryRouter>,
    );

    expect(
      await screen.findByText(/minecraft-bedrock · 1\.0 · STOPPED/),
    ).toBeTruthy();
    expect(screen.queryByText(/Players:/)).toBeNull();
    expect(screen.queryByRole('button', { name: /add-ons|mods/i })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Configuration' }));
    expect(
      ((await screen.findByLabelText('transport')) as HTMLSelectElement).value,
    ).toBe('"nethernet"');
    expect(screen.queryByLabelText('server-port')).toBeNull();
    expect(screen.queryByLabelText('server-udp-ports')).toBeNull();
    expect(
      screen.getByText(/NaviServer manages this server type's declared ports/),
    ).toBeTruthy();
    expect(
      (screen.getByLabelText('allow-list') as HTMLInputElement).checked,
    ).toBe(true);
    expect(screen.getByRole('link', { name: 'Backups' })).toBeTruthy();
  });

  it('keeps the running state and shared controls usable when the extension fails', async () => {
    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    expect(
      await screen.findByText(/example\.game · 1\.0 · RUNNING/),
    ).toBeTruthy();
    expect(screen.getByRole('status').textContent).toContain(
      'Plugin unavailable',
    );
    expect(
      (screen.getByRole('button', { name: 'Stop' }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);
    expect(screen.getByRole('button', { name: 'Console' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Files' })).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'Backups' }).getAttribute('href'),
    ).toBe('/servers/server-1/backups');

    fireEvent.click(screen.getByRole('button', { name: 'Game settings' }));
    expect(await screen.findByText('Extension failed to load.')).toBeTruthy();
    expect((await screen.findByRole('alert')).textContent).toContain(
      'Extension failed to load.',
    );
    expect(
      (screen.getByRole('button', { name: 'Stop' }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);

    fireEvent.click(screen.getByRole('button', { name: 'Console' }));
    expect(screen.getByText(/Common console/)).toBeTruthy();
  });
});
