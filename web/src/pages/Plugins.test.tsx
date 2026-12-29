import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { pluginsApi } from '../services/plugins';
import type {
  ConfigurationResult,
  OfficialPlugin,
  Schema,
} from '../types/plugins';
import Plugins from './Plugins';

const auth = vi.hoisted(() => ({ role: 'admin' }));
vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'operator', role: auth.role } }),
}));
vi.mock('../services/plugins', () => ({
  pluginsApi: {
    list: vi.fn(),
    listOfficial: vi.fn(),
    updates: vi.fn(),
    checkUpdates: vi.fn(),
    assetResource: vi.fn(),
    install: vi.fn(),
    pluginConfiguration: vi.fn(),
    savePluginConfiguration: vi.fn(),
    update: vi.fn(),
    remove: vi.fn(),
    policy: vi.fn(),
  },
}));

const plugin = {
  manifest: {
    id: 'example-plugin',
    name: 'Example Plugin',
    version: '1.2.3',
    platforms: [{ os: 'linux', arch: 'amd64' }],
    types: [],
  },
  source: 'https://github.com/example/plugin',
  version: '1.2.3',
  status: 'active',
  deferred: 'server is running',
  updatePolicy: { automatic: false, intervalHours: 24 },
};

beforeEach(() => {
  vi.clearAllMocks();
  auth.role = 'admin';
  vi.mocked(pluginsApi.list).mockResolvedValue({ data: [plugin] } as never);
  vi.mocked(pluginsApi.listOfficial).mockResolvedValue({ data: [] } as never);
  vi.mocked(pluginsApi.updates).mockResolvedValue({ data: [] } as never);
  vi.mocked(pluginsApi.checkUpdates).mockResolvedValue({ data: [] } as never);
  vi.mocked(pluginsApi.policy).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.install).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.update).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.remove).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.savePluginConfiguration).mockResolvedValue({} as never);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('plugin administrator management', () => {
  it('loads the declared plugin icon for the management card', async () => {
    vi.mocked(pluginsApi.list).mockResolvedValue({
      data: [
        {
          ...plugin,
          manifest: { ...plugin.manifest, icon: 'assets/plugin.png' },
        },
      ],
    } as never);
    vi.mocked(pluginsApi.assetResource).mockRejectedValueOnce(
      new Error('missing fixture icon'),
    );

    render(<Plugins />);

    expect(await screen.findByText(/Example Plugin/)).toBeTruthy();
    await waitFor(() =>
      expect(pluginsApi.assetResource).toHaveBeenCalledWith(
        'example-plugin',
        '1.2.3',
        'assets/plugin.png',
      ),
    );
  });

  it('denies non-admin UI access without fetching inventory or credentials', () => {
    auth.role = 'user';
    render(<Plugins />);

    expect(screen.getByRole('alert').textContent).toContain(
      'requires an administrator',
    );
    expect(pluginsApi.list).not.toHaveBeenCalled();
    expect(pluginsApi.listOfficial).not.toHaveBeenCalled();
    expect(pluginsApi.pluginConfiguration).not.toHaveBeenCalled();
  });

  it('shows source, compatibility, deferred-update state, and manual update without auto-update policy form', async () => {
    render(<Plugins />);

    expect(await screen.findByText(/Example Plugin/)).toBeTruthy();
    expect(screen.queryByText(/Private GitHub access/)).toBeNull();
    expect(
      screen.getByText(/https:\/\/github\.com\/example\/plugin/),
    ).toBeTruthy();
    expect(screen.getByLabelText('linux/amd64')).toBeTruthy();
    expect(screen.getByText('Update deferred: server is running')).toBeTruthy();
    expect(
      screen.queryByLabelText('Automatic compatible stable updates'),
    ).toBeNull();
    expect(screen.queryByRole('button', { name: 'Save policy' })).toBeNull();

    fireEvent.change(
      screen.getByLabelText('Update version for Example Plugin'),
      { target: { value: '1.3.0' } },
    );
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    await waitFor(() =>
      expect(pluginsApi.update).toHaveBeenCalledWith('example-plugin', '1.3.0'),
    );
  });

  it('hides removal for required bundled plugins', async () => {
    vi.mocked(pluginsApi.list).mockResolvedValue({
      data: [
        {
          ...plugin,
          manifest: {
            ...plugin.manifest,
            id: 'minecraft-java',
            name: 'Minecraft Java',
          },
          source: '',
          required: true,
          deferred: undefined,
        },
      ],
    } as never);
    render(<Plugins />);

    expect(await screen.findByText('Minecraft Java')).toBeTruthy();
    expect(screen.getByText('Required')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull();
  });

  it('installs a plugin from GitHub and reports a blocked removal', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const blockedRemoval = Object.assign(new Error('request failed'), {
      isAxiosError: true,
      response: { data: { error: 'Associated servers must be removed first' } },
    });
    vi.mocked(pluginsApi.remove).mockRejectedValueOnce(blockedRemoval);
    render(<Plugins />);

    fireEvent.change(screen.getByLabelText('Repository URL'), {
      target: { value: 'https://github.com/example/plugin' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Install plugin' }));
    await waitFor(() =>
      expect(pluginsApi.install).toHaveBeenCalledWith(
        'https://github.com/example/plugin',
        '',
      ),
    );
    await screen.findByText('Operation completed.');

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    await waitFor(() =>
      expect(pluginsApi.remove).toHaveBeenCalledWith('example-plugin'),
    );
    expect(
      await screen.findByText('Associated servers must be removed first'),
    ).toBeTruthy();
  });

  it('renders declared plugin configuration and preserves hidden secrets on save', async () => {
    const schema: Schema = {
      type: 'object',
      title: 'Java settings',
      properties: {
        curseforgeKey: {
          type: 'string',
          title: 'CurseForge API key',
          secret: true,
        },
        useModrinth: { type: 'boolean', default: true },
      },
    };
    const result: ConfigurationResult = {
      schema,
      revision: 5,
      configuration: { curseforgeKey: '[REDACTED]', useModrinth: true },
    };
    vi.mocked(pluginsApi.list).mockResolvedValue({
      data: [
        {
          ...plugin,
          manifest: { ...plugin.manifest, pluginConfiguration: schema },
        },
      ],
    } as never);
    vi.mocked(pluginsApi.pluginConfiguration).mockResolvedValue({
      data: result,
    } as never);

    render(<Plugins />);

    fireEvent.click(
      await screen.findByRole('button', { name: 'Configure plugin' }),
    );
    const secret = (await screen.findByLabelText(
      'CurseForge API key',
    )) as HTMLInputElement;
    expect(secret.type).toBe('password');
    expect(secret.value).toBe('');
    expect(secret.placeholder).toContain('Unchanged');
    expect(screen.queryByDisplayValue('[REDACTED]')).toBeNull();

    fireEvent.click(screen.getByLabelText('Use Modrinth'));
    fireEvent.click(screen.getByRole('button', { name: 'Save configuration' }));
    await waitFor(() =>
      expect(pluginsApi.savePluginConfiguration).toHaveBeenCalledWith(
        'example-plugin',
        { curseforgeKey: '[REDACTED]', useModrinth: false },
        5,
      ),
    );
    expect(pluginsApi.pluginConfiguration).toHaveBeenCalledWith(
      'example-plugin',
    );
  });

  it('renders unified plugin list without a separate Official Plugins section, supports filtering and update checks', async () => {
    const officialCatalog: OfficialPlugin[] = [
      {
        id: 'minecraft-java',
        name: 'Minecraft Java',
        description: 'Official Minecraft Java Edition server support.',
        repository: 'https://github.com/naviserver/plugin-minecraft-java',
        required: true,
        platforms: [
          { os: 'linux', arch: 'amd64' },
          { os: 'darwin', arch: 'arm64' },
        ],
        compatible: true,
        installed: true,
        installedVersion: '1.0.0',
      },
      {
        id: 'hytale',
        name: 'Hytale',
        description: 'Official Hytale server support.',
        repository: 'https://github.com/naviserver/plugin-hytale',
        required: false,
        platforms: [{ os: 'linux', arch: 'amd64' }],
        compatible: true,
        installed: false,
      },
      {
        id: 'bedrock-win',
        name: 'Bedrock Windows',
        description: 'Windows-only plugin.',
        repository: 'https://github.com/naviserver/plugin-bedrock-win',
        required: false,
        platforms: [{ os: 'windows', arch: 'amd64' }],
        compatible: false,
        installed: false,
      },
    ];
    vi.mocked(pluginsApi.list).mockResolvedValue({
      data: [
        {
          ...plugin,
          manifest: {
            ...plugin.manifest,
            id: 'minecraft-java',
            name: 'Minecraft Java',
            version: '1.0.0',
            // Packaged release manifests narrow platforms to the host target;
            // the card should still display all platforms from the catalog.
            platforms: [{ os: 'linux', arch: 'amd64' }],
          },
          source: 'https://github.com/naviserver/plugin-minecraft-java',
          version: '1.0.0',
          required: true,
          deferred: undefined,
        },
      ],
    } as never);
    vi.mocked(pluginsApi.listOfficial).mockResolvedValue({
      data: officialCatalog,
    } as never);
    vi.mocked(pluginsApi.checkUpdates).mockResolvedValue({
      data: [
        {
          pluginId: 'minecraft-java',
          currentVersion: '1.0.0',
          latestVersion: 'v1.1.0',
          updateAvailable: true,
        },
      ],
    } as never);

    render(<Plugins />);

    expect(await screen.findByText('Minecraft Java')).toBeTruthy();
    expect(screen.queryByText('Official Plugins')).toBeNull();
    expect(
      screen.getByText('Official Minecraft Java Edition server support.'),
    ).toBeTruthy();
    expect(screen.getByLabelText('darwin/arm64')).toBeTruthy();
    expect(screen.getByText('Required')).toBeTruthy();

    // Filter by search query
    fireEvent.change(
      screen.getByPlaceholderText(
        'Filter plugins by name, description, or repository...',
      ),
      { target: { value: 'Hytale' } },
    );
    expect(screen.getByText('Hytale')).toBeTruthy();
    expect(screen.queryByText('Minecraft Java')).toBeNull();

    // Clear search and filter by Available
    fireEvent.change(
      screen.getByPlaceholderText(
        'Filter plugins by name, description, or repository...',
      ),
      { target: { value: '' } },
    );
    fireEvent.click(screen.getByRole('button', { name: 'Available' }));
    expect(screen.getByText('Hytale')).toBeTruthy();
    expect(screen.getByText('Bedrock Windows')).toBeTruthy();
    expect(screen.queryByText('Minecraft Java')).toBeNull();

    const unsupportedBtn = screen.getByRole('button', {
      name: 'Install Bedrock Windows',
    }) as HTMLButtonElement;
    expect(unsupportedBtn.disabled).toBe(true);

    const hytaleBtn = screen.getByRole('button', {
      name: 'Install Hytale',
    }) as HTMLButtonElement;
    expect(hytaleBtn.disabled).toBe(false);
    fireEvent.click(hytaleBtn);

    await waitFor(() =>
      expect(pluginsApi.install).toHaveBeenCalledWith(
        'https://github.com/naviserver/plugin-hytale',
        '',
      ),
    );
    await screen.findByText('Operation completed.');

    // Switch back to All and check for updates
    fireEvent.click(screen.getByRole('button', { name: 'All' }));
    fireEvent.click(screen.getByRole('button', { name: 'Check for updates' }));
    await waitFor(() => expect(pluginsApi.checkUpdates).toHaveBeenCalled());
    expect(await screen.findByText('v1.1.0')).toBeTruthy();
  });
});
