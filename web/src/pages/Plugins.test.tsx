import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { pluginsApi } from '../services/plugins';
import Plugins from './Plugins';

const auth = vi.hoisted(() => ({ role: 'admin' }));
vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'operator', role: auth.role } }),
}));
vi.mock('../services/plugins', () => ({
  pluginsApi: {
    list: vi.fn(),
    credentials: vi.fn(),
    install: vi.fn(),
    update: vi.fn(),
    remove: vi.fn(),
    policy: vi.fn(),
    setCredentials: vi.fn(),
    clearCredentials: vi.fn(),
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
  vi.mocked(pluginsApi.credentials).mockResolvedValue({
    data: { configured: false },
  } as never);
  vi.mocked(pluginsApi.policy).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.install).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.update).mockResolvedValue({} as never);
  vi.mocked(pluginsApi.remove).mockResolvedValue({} as never);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('plugin administrator management', () => {
  it('denies non-admin UI access without fetching inventory or credentials', () => {
    auth.role = 'user';
    render(<Plugins />);

    expect(screen.getByRole('alert').textContent).toContain(
      'requires an administrator',
    );
    expect(pluginsApi.list).not.toHaveBeenCalled();
    expect(pluginsApi.credentials).not.toHaveBeenCalled();
  });

  it('shows trust, source, compatibility and deferred-update state and saves policy', async () => {
    render(<Plugins />);

    expect(await screen.findByText(/Example Plugin/)).toBeTruthy();
    expect(screen.getByText(/daemon’s permissions/)).toBeTruthy();
    expect(
      screen.getByText(/https:\/\/github\.com\/example\/plugin/),
    ).toBeTruthy();
    expect(screen.getByText(/Supported hosts: linux\/amd64/)).toBeTruthy();
    expect(screen.getByText('Update deferred: server is running')).toBeTruthy();

    fireEvent.click(
      screen.getByLabelText('Automatic compatible stable updates'),
    );
    fireEvent.change(screen.getByLabelText(/Check interval/), {
      target: { value: '48' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save policy' }));

    await waitFor(() =>
      expect(pluginsApi.policy).toHaveBeenCalledWith(
        'example-plugin',
        true,
        48,
      ),
    );
    await screen.findByText('Operation completed.');
    fireEvent.change(
      screen.getByLabelText('Update version for Example Plugin'),
      { target: { value: '1.3.0' } },
    );
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    await waitFor(() =>
      expect(pluginsApi.update).toHaveBeenCalledWith('example-plugin', '1.3.0'),
    );
  });

  it('requires explicit trust before install and reports a blocked removal', async () => {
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
    expect(pluginsApi.install).not.toHaveBeenCalled();

    fireEvent.click(screen.getByLabelText(/I trust this plugin’s author/));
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
});
