import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../services/api';
import Backups from './Backups';

const fixtures = vi.hoisted(() => ({ refreshServers: vi.fn() }));

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'admin', role: 'admin' } }),
}));
vi.mock('../context/UploadContext', () => ({
  useUploads: () => ({ enqueueUploads: vi.fn() }),
}));
vi.mock('../hooks/useServers', () => ({
  useServers: () => ({
    servers: [
      {
        id: 'bedrock-1',
        name: 'Bedrock target',
        pluginId: 'minecraft-bedrock',
        version: '1.26.52.3',
        loader: 'bedrock',
        port: 19132,
        ram: 4096,
        status: 'STOPPED',
      },
    ],
    refresh: fixtures.refreshServers,
  }),
}));
vi.mock('../components/backups/AutomaticBackupSettings', () => ({
  default: () => null,
}));
vi.mock('../services/api', () => ({
  WS_BASE_URL: 'ws://localhost',
  api: {
    listBackups: vi.fn(),
    listAllBackups: vi.fn(),
    getLoaders: vi.fn(),
    getLoaderVersions: vi.fn(),
    createBackup: vi.fn(),
    restoreBackup: vi.fn(),
    getServerIconUrl: vi.fn(() => '/icon'),
    getBackupDownloadUrl: vi.fn(() => '/backup'),
  },
}));

const backup = {
  name: 'bedrock-world.zip',
  size: 1024,
  createdAt: '2026-10-26T00:00:00Z',
  serverId: 'bedrock-1',
  serverName: 'Bedrock target',
};

const renderBackups = () =>
  render(
    <MemoryRouter initialEntries={['/servers/bedrock-1/backups']}>
      <Routes>
        <Route path="/servers/:id/backups" element={<Backups />} />
      </Routes>
    </MemoryRouter>,
  );

const chooseBedrockRestoreTarget = async () => {
  fireEvent.click(screen.getByRole('button', { name: /Select a server/ }));
  fireEvent.click(screen.getByRole('button', { name: /Bedrock target/ }));
  fireEvent.click(
    within(
      screen.getByRole('dialog', {
        name: 'Restore Backup: bedrock-world.zip',
      }),
    ).getByRole('button', { name: 'Restore' }),
  );
};

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  vi.mocked(api.listBackups).mockResolvedValue({ data: [backup] } as never);
  vi.mocked(api.getLoaders).mockResolvedValue({ data: ['vanilla'] } as never);
  vi.mocked(api.getLoaderVersions).mockResolvedValue({
    data: ['1.26.52.3'],
  } as never);
  vi.mocked(api.createBackup).mockResolvedValue({} as never);
  vi.mocked(api.restoreBackup).mockResolvedValue({} as never);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('Bedrock backup UI outcomes', () => {
  it('reports a failed backup request and removes its temporary row', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.mocked(api.createBackup).mockRejectedValueOnce(
      new Error('create failed'),
    );
    renderBackups();
    await screen.findByText('bedrock-world.zip');
    fireEvent.click(screen.getByRole('button', { name: 'Create Backup' }));
    await screen.findByRole('heading', { name: 'Create Backup' });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await screen.findByRole('heading', { name: 'Backup Failed' });
    expect(api.createBackup).toHaveBeenCalledWith(
      'bedrock-1',
      '',
      expect.any(String),
    );
    expect(screen.queryByText('Backup for Bedrock target')).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Create Backup' })).toBeNull();
  });

  it('confirms success and refreshes server state after restore', async () => {
    renderBackups();
    await screen.findByText('bedrock-world.zip');
    fireEvent.click(screen.getByRole('button', { name: 'Restore' }));
    await screen.findByRole('heading', {
      name: 'Restore Backup: bedrock-world.zip',
    });

    await chooseBedrockRestoreTarget();

    await screen.findByRole('heading', { name: 'Backup Restored' });
    expect(
      screen.queryByRole('heading', {
        name: 'Restore Backup: bedrock-world.zip',
      }),
    ).toBeNull();
    expect(api.restoreBackup).toHaveBeenCalledWith('bedrock-world.zip', {
      targetServerId: 'bedrock-1',
    });
    expect(fixtures.refreshServers).toHaveBeenCalledOnce();
  });

  it('keeps the restore dialog open and does not report success on failure', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    vi.mocked(api.restoreBackup).mockRejectedValueOnce(
      new Error('restore failed'),
    );
    renderBackups();
    await screen.findByText('bedrock-world.zip');
    fireEvent.click(screen.getByRole('button', { name: 'Restore' }));
    await screen.findByRole('heading', {
      name: 'Restore Backup: bedrock-world.zip',
    });

    await chooseBedrockRestoreTarget();

    await waitFor(() => expect(api.restoreBackup).toHaveBeenCalledOnce());
    expect(
      screen.getByRole('heading', {
        name: 'Restore Backup: bedrock-world.zip',
      }),
    ).toBeTruthy();
    expect(
      screen.queryByRole('heading', { name: 'Backup Restored' }),
    ).toBeNull();
    expect(fixtures.refreshServers).not.toHaveBeenCalled();
  });

  it('displays S3 and Local storage backend badges for backups', async () => {
    vi.mocked(api.listBackups).mockResolvedValueOnce({
      data: [
        { ...backup, name: 's3-world.zip', storage_backend: 's3' },
        { ...backup, name: 'local-world.zip', storage_backend: 'local' },
      ],
    } as never);

    renderBackups();
    await screen.findByText('s3-world.zip');
    expect(screen.getByText('S3')).toBeTruthy();
    expect(screen.getByText('Local')).toBeTruthy();
  });
});
