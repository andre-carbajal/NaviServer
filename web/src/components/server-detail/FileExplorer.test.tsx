import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../../services/api';
import FileExplorer from './FileExplorer';

vi.mock('../../services/api', () => ({
  api: {
    listFiles: vi.fn(),
    getServerSFTPInfo: vi.fn(),
    deleteFile: vi.fn(),
    createDirectory: vi.fn(),
    downloadFile: vi.fn(),
  },
}));

vi.mock('../../context/UploadContext', () => ({
  useUploads: () => ({
    enqueueUploads: vi.fn(),
  }),
}));

describe('FileExplorer SFTP Connection Info', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listFiles).mockResolvedValue({
      data: [
        {
          name: 'server.properties',
          path: '/server.properties',
          isDirectory: false,
          size: 512,
          lastModified: '2026-04-01T00:00:00Z',
        },
      ],
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('hides SFTP connection button when SFTP is disabled', async () => {
    vi.mocked(api.getServerSFTPInfo).mockResolvedValue({
      data: {
        enabled: false,
        host: '127.0.0.1',
        port: 2022,
        username: 'admin.srv-1',
        can_write: false,
        host_fingerprint: '',
      },
    } as never);

    render(<FileExplorer serverId="srv-1" />);
    expect(await screen.findByText('server.properties')).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: /SFTP Connection/i }),
    ).toBeNull();
  });

  it('shows SFTP connection details, URI, Read/Write badge, and host fingerprint when enabled', async () => {
    vi.mocked(api.getServerSFTPInfo).mockResolvedValue({
      data: {
        enabled: true,
        host: 'mc.example.com',
        port: 2022,
        username: 'admin.srv-1',
        can_write: true,
        host_fingerprint: 'SHA256:sftphostkey',
      },
    } as never);

    render(<FileExplorer serverId="srv-1" />);

    const sftpBtn = await screen.findByRole('button', {
      name: /SFTP Connection/i,
    });
    fireEvent.click(sftpBtn);

    expect(screen.getByText('Read/Write')).toBeTruthy();
    expect(screen.getByText('mc.example.com')).toBeTruthy();
    expect(screen.getByText('2022')).toBeTruthy();
    expect(screen.getByText('admin.srv-1')).toBeTruthy();
    expect(
      screen.getByText('sftp://admin.srv-1@mc.example.com:2022'),
    ).toBeTruthy();
    expect(screen.getByText('SHA256:sftphostkey')).toBeTruthy();
  });

  it('shows Read-Only badge when can_write is false', async () => {
    vi.mocked(api.getServerSFTPInfo).mockResolvedValue({
      data: {
        enabled: true,
        host: '10.0.0.5',
        port: 2022,
        username: 'viewer.srv-2',
        can_write: false,
        host_fingerprint: 'SHA256:readonlykey',
      },
    } as never);

    render(<FileExplorer serverId="srv-2" />);

    const sftpBtn = await screen.findByRole('button', {
      name: /SFTP Connection/i,
    });
    fireEvent.click(sftpBtn);

    expect(screen.getByText('Read-Only')).toBeTruthy();
    expect(screen.getByText('sftp://viewer.srv-2@10.0.0.5:2022')).toBeTruthy();
  });
});
