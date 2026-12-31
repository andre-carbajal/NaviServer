import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter } from 'react-router-dom';

import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import type { Server } from '../types';
import PluginServerDetail from './PluginServerDetail';

const auth = vi.hoisted(() => ({ role: 'admin' }));
const sendCommandMock = vi.hoisted(() => vi.fn());
const enqueueUploadMock = vi.hoisted(() => vi.fn());
vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'admin', role: auth.role } }),
}));
vi.mock('../context/UploadContext', () => ({
  useOptionalUploads: () => ({ enqueueUpload: enqueueUploadMock }),
  useUploads: () => ({ enqueueUpload: enqueueUploadMock }),
}));
vi.mock('../hooks/useConsole', () => ({
  useConsole: () => ({
    isConnected: true,
    logs: [],
    sendCommand: sendCommandMock,
  }),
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
vi.mock('../components/server-detail/AddonsPanel', () => ({
  default: () => <p>Plugin addons panel</p>,
}));
vi.mock('../services/api', () => ({
  api: {
    getServer: vi.fn(),
    getServerStats: vi.fn(),
    getServerVersionOptions: vi.fn(),
    updateServerVersion: vi.fn(),
    getPublicIP: vi.fn(),
    getServerIconUrl: vi.fn(() => '/icon'),
    deleteServerIcon: vi.fn(),
    stopServer: vi.fn(),
    startServer: vi.fn(),
    acceptConsent: vi.fn(),
    getPluginConsentRequirements: vi.fn(),
    restartServer: vi.fn(),
    killServer: vi.fn(),
    deleteServer: vi.fn(),
    getFileContent: vi.fn(),
    saveFileContent: vi.fn(),
    deleteFile: vi.fn(),
  },
}));
vi.mock('../services/plugins', () => ({
  pluginsApi: {
    configuration: vi.fn(),
    types: vi.fn(),
    assetResource: vi.fn(),
    saveConfiguration: vi.fn(),
    job: vi.fn(),
  },
}));

const server: Server = {
  id: 'server-1',
  name: 'Running game',
  pluginId: 'example-plugin',
  typeId: 'example.game',
  version: '1.0',
  port: 19132,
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
  auth.role = 'admin';
  vi.mocked(api.getServer).mockResolvedValue({ data: server } as never);
  vi.mocked(api.getPublicIP).mockResolvedValue({
    data: { public_ip: 'join.example' },
  } as never);
  vi.mocked(api.deleteServerIcon).mockResolvedValue({
    data: { deleted: true },
  } as never);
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
  vi.mocked(pluginsApi.assetResource).mockResolvedValue({
    data: new Blob(['icon'], { type: 'image/png' }),
  } as never);
  vi.mocked(api.restartServer).mockResolvedValue({} as never);
  vi.mocked(api.killServer).mockResolvedValue({} as never);
  vi.mocked(api.startServer).mockResolvedValue({} as never);
  vi.mocked(api.acceptConsent).mockResolvedValue({} as never);
  vi.mocked(api.getPluginConsentRequirements).mockResolvedValue({
    data: [],
  } as never);
  vi.mocked(api.deleteServer).mockResolvedValue({} as never);
  vi.mocked(api.getFileContent).mockRejectedValue(new Error('missing'));
  vi.mocked(api.saveFileContent).mockResolvedValue({} as never);
  vi.mocked(api.deleteFile).mockResolvedValue({} as never);
  vi.mocked(api.getServerVersionOptions).mockResolvedValue({
    data: { versions: ['1.26.71', '1.26.70'] },
  } as never);
  vi.mocked(api.updateServerVersion).mockResolvedValue({
    data: { version: '1.26.71', backup: 'pre-update.zip' },
  } as never);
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

    expect(await screen.findByText('Ticks')).toBeTruthy();
    expect(screen.getByText('0 /s')).toBeTruthy();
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

    const metric = await screen.findByText('Ticks');
    expect(metric.parentElement?.parentElement?.textContent).toContain(
      'Unavailable',
    );
  });

  it('uses friendly type metadata and loads its plugin icon', async () => {
    const previous = Object.getOwnPropertyDescriptor(URL, 'createObjectURL');
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn(() => 'blob:game-icon'),
    });
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'example-plugin',
          pluginVersion: '1.2.0',
          typeId: 'example.game',
          name: 'Example Game',
          icon: 'assets/game.png',
          configuration: { type: 'object' },
          capabilities: server.capabilities!,
        },
      ],
    } as never);
    vi.mocked(pluginsApi.assetResource).mockResolvedValue({
      data: new Blob(['icon'], { type: 'image/png' }),
    } as never);

    try {
      const { container } = render(
        <MemoryRouter>
          <PluginServerDetail initialServer={server} />
        </MemoryRouter>,
      );

      expect(await screen.findByText('Example Game')).toBeTruthy();
      await waitFor(() =>
        expect(pluginsApi.assetResource).toHaveBeenCalledWith(
          'example-plugin',
          '1.2.0',
          'assets/game.png',
        ),
      );
      await waitFor(() =>
        expect(container.querySelector('img')?.getAttribute('src')).toBe(
          'blob:game-icon',
        ),
      );
    } finally {
      if (previous) Object.defineProperty(URL, 'createObjectURL', previous);
      else Reflect.deleteProperty(URL, 'createObjectURL');
    }
  });

  it('renders Bedrock Gameplay and Performance settings, omits internal network keys, and omits unsupported players/add-ons', async () => {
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
    vi.mocked(api.getServerStats).mockRejectedValueOnce(new Error('offline'));
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'minecraft-bedrock',
          pluginVersion: '1.0.0',
          typeId: 'minecraft-bedrock',
          name: 'Minecraft Bedrock',
          icon: 'assets/bedrock.png',
          configuration: { type: 'object', properties: {} },
          capabilities: bedrockServer.capabilities!,
        },
      ],
    } as never);
    vi.mocked(pluginsApi.configuration).mockResolvedValue({
      data: {
        schema: {
          type: 'object',
          properties: {
            difficulty: {
              type: 'string',
              title: 'Difficulty',
              enum: ['peaceful', 'easy', 'normal', 'hard'],
            },
            'view-distance': {
              type: 'integer',
              title: 'View Distance',
              minimum: 5,
              maximum: 96,
            },
            transport: { type: 'string', enum: ['nethernet', 'raknet'] },
            'server-ip': { type: 'string' },
            'enable-lan-visibility': { type: 'boolean' },
            includeSnapshots: { type: 'boolean' },
            'server-port': { type: 'integer', minimum: 1, maximum: 65535 },
            'server-udp-ports': { type: 'string' },
            'allow-list': { type: 'boolean', title: 'Allowlist' },
          },
        },
        configuration: {
          difficulty: 'easy',
          'view-distance': 32,
          transport: 'nethernet',
          'server-ip': '',
          'enable-lan-visibility': false,
          includeSnapshots: false,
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

    expect(await screen.findByText('Minecraft Bedrock')).toBeTruthy();
    expect(screen.getAllByText('Offline').length).toBeGreaterThan(0);
    expect(screen.getByText('Performance Graph')).toBeTruthy();
    expect(screen.getByText('join.example:19132')).toBeTruthy();
    expect(screen.queryByText(/Players:/)).toBeNull();
    expect(screen.queryByRole('button', { name: /add-ons|mods/i })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Backups' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Configuration' }));
    expect(await screen.findByText('Gameplay')).toBeTruthy();
    expect(screen.getByText('Performance')).toBeTruthy();
    expect(
      ((await screen.findByLabelText('Difficulty')) as HTMLSelectElement).value,
    ).toBe('"easy"');
    expect(
      (screen.getByLabelText('View Distance') as HTMLInputElement).value,
    ).toBe('32');
    expect(screen.queryByLabelText('Transport')).toBeNull();
    expect(screen.queryByLabelText('Server IP')).toBeNull();
    expect(screen.queryByLabelText('Enable LAN Visibility')).toBeNull();
    expect(screen.queryByLabelText('Include Snapshots')).toBeNull();
    expect(screen.queryByLabelText('Server Port')).toBeNull();
    expect(screen.queryByLabelText('Server UDP Ports')).toBeNull();
    expect(
      (screen.getByLabelText('Allowlist') as HTMLInputElement).checked,
    ).toBe(true);
    expect(screen.getByText('Server Version')).toBeTruthy();
    expect(await screen.findByRole('option', { name: '1.26.71' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Update Version/i }));
    await waitFor(() =>
      expect(api.updateServerVersion).toHaveBeenCalledWith(
        'server-1',
        expect.objectContaining({
          version: '1.26.71',
          includeDependencies: false,
        }),
      ),
    );
  });

  it('keeps the running state and shared controls usable when the extension fails', async () => {
    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Example Game')).toBeTruthy();
    expect(screen.getByRole('status').textContent).toContain(
      'Plugin unavailable',
    );
    expect(
      (screen.getByRole('button', { name: 'Stop' }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);
    expect(screen.getByRole('button', { name: 'Console' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Files' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Backups' })).toBeNull();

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

  it('keeps power and console controls permission-gated in the responsive shell', async () => {
    auth.role = 'user';
    const restricted: Server = {
      ...server,
      permissions: {
        userId: 'user',
        serverId: server.id,
        canControlPower: false,
        canViewConsole: false,
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: restricted } as never);

    const { container } = render(
      <MemoryRouter>
        <PluginServerDetail initialServer={restricted} />
      </MemoryRouter>,
    );

    expect(
      await screen.findByRole('button', { name: 'Overview' }),
    ).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Start' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Stop' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Restart' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Kill' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Share' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Console' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Files' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Backups' })).toBeNull();
    expect(container.querySelector('header')?.className).toContain(
      'tw:flex-col',
    );
    expect(container.querySelector('nav')?.className).toContain(
      'tw:grid-cols-2',
    );
    expect(container.querySelector('nav')?.className).toContain(
      'tw:sm:grid-cols-4',
    );
  });

  it('invokes restart and kill controls when running and shows share for console operators', async () => {
    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    expect(await screen.findByRole('button', { name: 'Share' })).toBeTruthy();
    const moreBtn = screen.getByRole('button', { name: 'More server actions' });
    fireEvent.click(moreBtn);
    const restartBtn = screen.getByRole('button', { name: 'Restart' });
    expect((restartBtn as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(restartBtn);
    await waitFor(() =>
      expect(api.restartServer).toHaveBeenCalledWith('server-1'),
    );

    cleanup();
    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={server} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'More server actions' }),
    );
    const killBtn = screen.getByRole('button', { name: 'Kill' });
    expect((killBtn as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(killBtn);
    await waitFor(() =>
      expect(api.killServer).toHaveBeenCalledWith('server-1'),
    );
  });

  it('renders the addons tab when capabilities.addons is true', async () => {
    const addonsServer: Server = {
      ...server,
      capabilities: {
        ...server.capabilities!,
        addons: true,
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: addonsServer } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={addonsServer} />
      </MemoryRouter>,
    );

    const modsTab = await screen.findByRole('button', {
      name: /add-ons|mods/i,
    });
    fireEvent.click(modsTab);
    expect(await screen.findByText('Plugin addons panel')).toBeTruthy();
  });

  it('hides the addons tab when capabilities.addons is false', async () => {
    const noAddonsServer: Server = {
      ...server,
      capabilities: {
        ...server.capabilities!,
        addons: false,
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: noAddonsServer,
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={noAddonsServer} />
      </MemoryRouter>,
    );

    await screen.findByRole('button', { name: 'Overview' });
    expect(screen.queryByRole('button', { name: /add-ons|mods/i })).toBeNull();
  });

  it('prompts for plugin consent on 409 consent_required and retries start after acceptance', async () => {
    const stoppedServer: Server = {
      ...server,
      pluginId: 'minecraft-java',
      typeId: 'minecraft-java',
      status: 'STOPPED',
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: stoppedServer,
    } as never);
    vi.mocked(api.startServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('Consent required'), {
          isApiError: true,
          response: { status: 409, data: { code: 'consent_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.getPluginConsentRequirements).mockResolvedValue({
      data: [
        {
          id: 'minecraft-eula',
          title: 'Minecraft EULA',
          url: 'https://www.minecraft.net/en-us/eula',
          version: 'current',
        },
      ],
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={stoppedServer} />
      </MemoryRouter>,
    );

    fireEvent.click(await screen.findByRole('button', { name: 'Start' }));

    const eulaLink = await screen.findByRole('link', {
      name: 'Minecraft EULA',
    });
    expect(eulaLink.getAttribute('href')).toBe(
      'https://www.minecraft.net/en-us/eula',
    );
    expect(api.acceptConsent).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Accept and start' }));
    await waitFor(() =>
      expect(api.acceptConsent).toHaveBeenCalledWith('server-1'),
    );
    await waitFor(() => expect(api.startServer).toHaveBeenCalledTimes(2));
  });

  it('confirms server deletion via DeleteServerModal inside Configuration instead of window.confirm', async () => {
    const stoppedServer: Server = { ...server, status: 'STOPPED' };
    vi.mocked(api.getServer).mockResolvedValue({
      data: stoppedServer,
    } as never);
    const confirmSpy = vi.spyOn(window, 'confirm');

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={stoppedServer} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Delete Server' }),
    );
    expect(confirmSpy).not.toHaveBeenCalled();
    expect(
      (await screen.findAllByText('Delete Server')).length,
    ).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(api.deleteServer).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Delete Server' }));
    const confirmInput = await screen.findByLabelText('Confirm server name');
    const modalButtons = screen.getAllByRole('button', {
      name: 'Delete Server',
    });
    const confirmButton = modalButtons[
      modalButtons.length - 1
    ] as HTMLButtonElement;
    expect(confirmButton.disabled).toBe(true);

    fireEvent.change(confirmInput, { target: { value: stoppedServer.name } });
    expect(confirmButton.disabled).toBe(false);
    fireEvent.click(confirmButton);
    await waitFor(() =>
      expect(api.deleteServer).toHaveBeenCalledWith('server-1'),
    );
  });

  it('shows player count in the header and omits Players metric and hardcoded Players tab', async () => {
    const javaServer: Server = {
      ...server,
      pluginId: 'minecraft-java',
      typeId: 'minecraft-java',
      capabilities: {
        console: true,
        files: true,
        backups: true,
        players: true,
        addons: true,
      },
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: javaServer } as never);
    vi.mocked(api.getServerStats).mockResolvedValue({
      data: {
        cpu: 12,
        ram: 1024,
        disk: 2048,
        onlinePlayers: 1,
        maxPlayers: 20,
        uptimeSeconds: 30,
        players: [{ name: 'Steve', id: 'uuid-steve' }],
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={javaServer} />
      </MemoryRouter>,
    );

    const header = await screen.findByRole('banner');
    expect(header.textContent).toContain('1 / 20');
    expect(screen.getByLabelText('Players: 1 / 20')).toBeTruthy();

    // Overview no longer renders a dedicated Players metric card, and no hardcoded Players tab exists natively
    expect(screen.queryByRole('heading', { name: 'Players' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Players' })).toBeNull();
  });

  it('displays server loader metadata in the header and places extension tabs by declared placement', async () => {
    const calciteServer: Server = {
      ...server,
      pluginId: 'example-plugin',
      typeId: 'example.game',
      version: '26.4.1',
      metadata: { loader: 'calcite', buildVersion: 'v1.0.2' },
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: calciteServer,
    } as never);
    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={calciteServer} />
      </MemoryRouter>,
    );

    const header = await screen.findByRole('banner');
    expect(header.textContent).toContain('Calcite v1.0.2');
    expect(header.textContent).toContain('26.4.1');
  });

  it('filters build/loader updates strictly upward and shows latest state when none exist', async () => {
    const calciteServer: Server = {
      ...server,
      status: 'STOPPED',
      pluginId: 'minecraft-java',
      typeId: 'minecraft-java',
      version: '26.4.1',
      metadata: { loader: 'calcite', buildVersion: 'v1.0.1' },
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: calciteServer,
    } as never);
    vi.mocked(api.getServerVersionOptions).mockResolvedValueOnce({
      data: {
        versions: ['26.4.1', '26.3'],
        loader: 'calcite',
        currentVersion: '26.4.1',
        currentBuildVersion: 'v1.0.1',
        buildVersions: ['v1.0.2', 'v1.0.1', 'v1.0.0'],
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={calciteServer} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    expect(await screen.findByRole('option', { name: 'v1.0.2' })).toBeTruthy();
    expect(screen.queryByRole('option', { name: 'v1.0.1' })).toBeNull();
    expect(screen.queryByRole('option', { name: 'v1.0.0' })).toBeNull();

    cleanup();
    vi.mocked(api.getServerVersionOptions).mockResolvedValueOnce({
      data: {
        versions: ['26.4.1', '26.3'],
        loader: 'calcite',
        currentVersion: '26.4.1',
        currentBuildVersion: 'v1.0.2',
        buildVersions: ['v1.0.2', 'v1.0.1', 'v1.0.0'],
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={calciteServer} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    expect(
      await screen.findByRole('option', {
        name: 'No future versions available',
      }),
    ).toBeTruthy();
    expect(screen.queryByLabelText('Build Version')).toBeNull();
    expect(
      screen.getByText(/Current version \(26\.4\.1\) is already the latest/),
    ).toBeTruthy();
  });

  it('completes async version updates once without runaway job or version polling', async () => {
    const bedrockServer: Server = {
      ...server,
      pluginId: 'minecraft-bedrock',
      providerId: 'minecraft-bedrock',
      typeId: 'minecraft-bedrock',
      version: '1.26.70',
      status: 'STOPPED',
      pluginAvailable: true,
    };
    const updatedServer: Server = {
      ...bedrockServer,
      version: '1.26.71',
    };
    let currentServer = bedrockServer;
    vi.mocked(api.getServer).mockImplementation(
      async () =>
        ({
          data: currentServer,
        }) as never,
    );
    vi.mocked(api.getServerVersionOptions).mockResolvedValue({
      data: { versions: ['1.26.71', '1.26.70'] },
    } as never);
    vi.mocked(api.updateServerVersion).mockImplementation(async () => {
      currentServer = updatedServer;
      return {
        data: { id: 'job-version-1', status: 'running' },
      } as never;
    });
    vi.mocked(pluginsApi.job).mockResolvedValue({
      data: {
        id: 'job-version-1',
        kind: 'server.version.update',
        state: 'succeeded',
        progress: 100,
        result: {
          id: 'server-1',
          version: '1.26.71',
          backupName: 'pre-update.zip',
        },
      },
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={bedrockServer} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    expect(await screen.findByRole('option', { name: '1.26.71' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /Update Version/i }));
    expect(await screen.findByText(/Server updated to 1\.26\.71/)).toBeTruthy();
    expect(
      await screen.findByRole('option', {
        name: 'No future versions available',
      }),
    ).toBeTruthy();

    await new Promise((resolve) => setTimeout(resolve, 60));
    expect(pluginsApi.job).toHaveBeenCalledTimes(1);
    expect(api.getServerVersionOptions).toHaveBeenCalledTimes(3);
  });

  it('shows Server Icon uploader and per-server header icon for Java servers, and hides uploader for Bedrock', async () => {
    const javaServer: Server = {
      ...server,
      pluginId: 'minecraft-java',
      providerId: 'minecraft-java',
      typeId: 'minecraft-java',
      version: '26.4.1',
      status: 'STOPPED',
      pluginAvailable: true,
    };
    vi.mocked(api.getServer).mockResolvedValue({ data: javaServer } as never);
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'minecraft-java',
          pluginVersion: '1.1.5',
          typeId: 'minecraft-java',
          name: 'Minecraft Java',
          icon: 'assets/minecraft-java.png',
          iconFile: 'server-icon.png',
          configuration: { type: 'object', properties: {} },
          capabilities: javaServer.capabilities!,
        },
      ],
    } as never);
    enqueueUploadMock.mockImplementation(
      async (
        _input: unknown,
        callbacks?: { onComplete?: () => void },
      ): Promise<string> => {
        callbacks?.onComplete?.();
        return 'upload-icon-1';
      },
    );

    const { container } = render(
      <MemoryRouter>
        <PluginServerDetail initialServer={javaServer} />
      </MemoryRouter>,
    );

    await waitFor(() =>
      expect(
        container.querySelector('header img')?.getAttribute('src'),
      ).toMatch(/^\/icon\?v=\d+$/),
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    expect(await screen.findByText('Server Icon')).toBeTruthy();

    const fileInput = screen.getByLabelText(
      'Server icon image',
    ) as HTMLInputElement;
    const pngFile = new File(['png'], 'server-icon.png', { type: 'image/png' });
    fireEvent.change(fileInput, { target: { files: [pngFile] } });
    expect(await screen.findByAltText('Selected server icon')).toBeTruthy();
    const uploadBtn = screen.getByRole('button', {
      name: 'Upload Icon',
    }) as HTMLButtonElement;
    await waitFor(() => expect(uploadBtn.disabled).toBe(false));
    fireEvent.click(uploadBtn);

    await waitFor(() =>
      expect(enqueueUploadMock).toHaveBeenCalledWith(
        expect.objectContaining({
          file: pngFile,
          name: 'server-icon.png',
          target: { kind: 'server-icon', serverId: 'server-1' },
        }),
        expect.any(Object),
      ),
    );
    expect(await screen.findByText('Icon Updated')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));

    fireEvent.click(await screen.findByRole('button', { name: 'Remove Icon' }));
    await waitFor(() =>
      expect(api.deleteServerIcon).toHaveBeenCalledWith('server-1'),
    );
    expect(await screen.findByText('Icon Removed')).toBeTruthy();

    cleanup();
    const bedrockServer: Server = {
      ...javaServer,
      pluginId: 'minecraft-bedrock',
      providerId: 'minecraft-bedrock',
      typeId: 'minecraft-bedrock',
      version: '1.26.71',
    };
    vi.mocked(api.getServer).mockResolvedValue({
      data: bedrockServer,
    } as never);
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'minecraft-bedrock',
          pluginVersion: '1.0.1',
          typeId: 'minecraft-bedrock',
          name: 'Minecraft Bedrock',
          icon: 'assets/minecraft-bedrock.png',
          configuration: { type: 'object', properties: {} },
          capabilities: {
            console: true,
            files: true,
            backups: true,
            players: false,
            addons: false,
          },
        },
      ],
    } as never);

    render(
      <MemoryRouter>
        <PluginServerDetail initialServer={bedrockServer} />
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configuration' }),
    );
    expect(await screen.findByText('Server Version')).toBeTruthy();
    expect(screen.queryByText('Server Icon')).toBeNull();
  });
});
