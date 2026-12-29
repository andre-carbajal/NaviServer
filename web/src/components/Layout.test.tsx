import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter } from 'react-router-dom';

import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import Layout from './Layout';

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({
    user: { id: 'admin-1', username: 'admin', role: 'admin' },
    logout: vi.fn(),
  }),
}));

vi.mock('../services/api', () => ({
  api: {
    checkUpdates: vi.fn(),
    getVersion: vi.fn(),
  },
}));

vi.mock('../services/plugins', () => ({
  pluginsApi: {
    updates: vi.fn(),
  },
}));

vi.mock('./plugins/PluginNavigation', () => ({
  PluginNavigation: () => null,
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(api.checkUpdates).mockResolvedValue({
    data: { update_available: false },
  } as never);
  vi.mocked(api.getVersion).mockResolvedValue({
    data: { version: 'v3.0.0' },
  } as never);
  vi.mocked(pluginsApi.updates).mockResolvedValue({
    data: [
      {
        pluginId: 'minecraft-java',
        currentVersion: '1.0.0',
        latestVersion: 'v1.1.0',
        updateAvailable: true,
      },
    ],
  } as never);
});

afterEach(() => {
  cleanup();
});

describe('Layout plugin update indicator', () => {
  it('shows the plugin updates count badge next to Plugins in the sidebar', async () => {
    render(
      <MemoryRouter>
        <Layout />
      </MemoryRouter>,
    );

    expect(
      await screen.findByLabelText('1 plugin update(s) available'),
    ).toBeTruthy();
  });
});
