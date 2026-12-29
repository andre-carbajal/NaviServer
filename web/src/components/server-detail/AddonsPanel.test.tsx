import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter } from 'react-router-dom';

import { api } from '../../services/api';
import type { Server } from '../../types';
import AddonsPanel from './AddonsPanel';

vi.mock('../../services/api', () => ({
  api: {
    listAddons: vi.fn(),
    syncAddons: vi.fn(),
    getServerVersionOptions: vi.fn(),
    getAddonCategories: vi.fn(),
    searchAddons: vi.fn(),
    getAddonVersions: vi.fn(),
    previewAddonInstall: vi.fn(),
    installAddon: vi.fn(),
    deleteAddon: vi.fn(),
    setAddonDisabled: vi.fn(),
    updateAddon: vi.fn(),
    updateAllAddons: vi.fn(),
  },
}));

const testServer: Server = {
  id: 'srv-fabric',
  name: 'Fabric Server',
  pluginId: 'minecraft-java',
  typeId: 'minecraft-java',
  version: '1.21.4',
  port: 25565,
  status: 'STOPPED',
};

describe('AddonsPanel install filters', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listAddons).mockResolvedValue({
      data: {
        addonType: 'mod',
        items: [
          {
            id: 'installed-1',
            name: 'Fabric API',
            fileName: 'fabric-api.jar',
            path: 'mods/fabric-api.jar',
            source: 'modrinth',
            type: 'mod',
            status: 'installed',
            projectId: 'P7dR8mSH',
            projectName: 'Fabric API',
            size: 1024,
            modifiedAt: '2026-04-01T00:00:00Z',
            disabled: false,
          },
        ],
      },
    } as never);
    vi.mocked(api.getServerVersionOptions).mockResolvedValue({
      data: { versions: ['1.21.5', '1.21.4', '1.20.4'] },
    } as never);
    vi.mocked(api.getAddonCategories).mockImplementation((_id, source) => {
      if (source === 'curseforge') {
        return Promise.resolve({
          data: {
            source: 'curseforge',
            categories: [
              { id: '406', name: 'World Gen', slug: 'world-gen' },
              { id: '407', name: 'Biomes', slug: 'biomes' },
            ],
          },
        }) as never;
      }
      return Promise.resolve({
        data: {
          source: 'modrinth',
          categories: [
            { id: 'worldgen', name: 'World Gen', slug: 'worldgen' },
            { id: 'optimization', name: 'Optimization', slug: 'optimization' },
          ],
        },
      }) as never;
    });
    vi.mocked(api.searchAddons).mockResolvedValue({
      data: {
        items: [
          {
            source: 'modrinth',
            projectId: 'P7dR8mSH',
            projectName: 'Fabric API',
            authorName: 'modmuss50',
          },
          {
            source: 'modrinth',
            projectId: 'gvQqBUqZ',
            projectName: 'Lithium',
            authorName: 'jellysquid3',
          },
        ],
        hasMore: false,
        nextOffset: 2,
      },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('defaults version to server version, applies version/release/category filters, hides installed items, and reloads categories per platform', async () => {
    render(
      <AddonsPanel
        server={testServer}
        canManage={true}
        confirmAction={vi.fn().mockResolvedValue(true)}
      />,
    );

    await screen.findByText('Installed Mods');
    fireEvent.click(screen.getByRole('button', { name: 'Install Mods' }));

    const dialog = await screen.findByRole('dialog');
    const versionSelect = within(dialog).getByLabelText(
      'Version',
    ) as HTMLSelectElement;
    expect(versionSelect.value).toBe('1.21.4');

    expect(await within(dialog).findByText('World Gen')).toBeTruthy();
    expect(within(dialog).getByText('Optimization')).toBeTruthy();
    expect(within(dialog).getByText('Lithium')).toBeTruthy();
    expect(within(dialog).getByText('Fabric API')).toBeTruthy();

    // Hide installed items removes Fabric API client-side immediately.
    fireEvent.click(within(dialog).getByLabelText('Hide installed items'));
    expect(within(dialog).queryByText('Fabric API')).toBeNull();
    expect(within(dialog).getByText('Lithium')).toBeTruthy();

    // Change version, release type, and category -> triggers searchAddons with filters.
    fireEvent.change(versionSelect, { target: { value: '1.20.4' } });
    fireEvent.click(within(dialog).getByLabelText('Beta'));
    fireEvent.click(within(dialog).getByLabelText('World Gen'));

    await waitFor(() => {
      expect(api.searchAddons).toHaveBeenLastCalledWith(
        'srv-fabric',
        expect.objectContaining({
          source: 'modrinth',
          gameVersion: '1.20.4',
          categories: ['worldgen'],
          releaseTypes: ['beta'],
        }),
      );
    });

    // Switch platform to CurseForge -> reloads CurseForge categories and clears Modrinth categories.
    fireEvent.change(within(dialog).getByLabelText('Platform'), {
      target: { value: 'curseforge' },
    });

    expect(await within(dialog).findByText('Biomes')).toBeTruthy();
    await waitFor(() => {
      expect(api.getAddonCategories).toHaveBeenCalledWith(
        'srv-fabric',
        'curseforge',
      );
      expect(api.searchAddons).toHaveBeenLastCalledWith(
        'srv-fabric',
        expect.objectContaining({
          source: 'curseforge',
          gameVersion: '1.20.4',
          releaseTypes: ['beta'],
        }),
      );
    });
  });

  it('clears stale results and shows an inline error banner with Plugins link when CurseForge search fails', async () => {
    vi.mocked(api.searchAddons).mockImplementation((_id, params) => {
      if (params.source === 'curseforge') {
        return Promise.reject({
          isAxiosError: true,
          response: {
            status: 424,
            data: { error: 'CurseForge API key is not configured' },
          },
        });
      }
      return Promise.resolve({
        data: {
          items: [
            {
              source: 'modrinth',
              projectId: 'gvQqBUqZ',
              projectName: 'Lithium',
              authorName: 'jellysquid3',
            },
          ],
          hasMore: false,
          nextOffset: 1,
        },
      }) as never;
    });

    render(
      <MemoryRouter>
        <AddonsPanel
          server={testServer}
          canManage={true}
          confirmAction={vi.fn().mockResolvedValue(true)}
        />
      </MemoryRouter>,
    );

    await screen.findByText('Installed Mods');
    fireEvent.click(screen.getByRole('button', { name: 'Install Mods' }));

    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Lithium')).toBeTruthy();

    fireEvent.change(within(dialog).getByLabelText('Platform'), {
      target: { value: 'curseforge' },
    });

    const alert = await within(dialog).findByRole('alert');
    expect(alert.textContent).toContain('CurseForge API key is not configured');
    expect(within(dialog).queryByText('Lithium')).toBeNull();
    const pluginsLink = within(alert).getByRole('link', { name: 'Plugins' });
    expect(pluginsLink.getAttribute('href')).toBe('/plugins');
  });
});
