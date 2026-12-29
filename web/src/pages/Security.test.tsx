import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../services/api';
import SecurityPage from './Security';

vi.mock('../services/api', () => ({
  api: {
    get2FAStatus: vi.fn(),
    setup2FA: vi.fn(),
    enable2FA: vi.fn(),
    disable2FA: vi.fn(),
    listSessions: vi.fn(),
    revokeSession: vi.fn(),
    listApiKeys: vi.fn(),
    createApiKey: vi.fn(),
    revokeApiKey: vi.fn(),
    listSSHKeys: vi.fn(),
    createSSHKey: vi.fn(),
    deleteSSHKey: vi.fn(),
  },
}));

beforeEach(() => {
  vi.mocked(api.get2FAStatus).mockResolvedValue({
    data: { enabled: false, recovery_codes_remaining: 0 },
  } as never);
  vi.mocked(api.listSessions).mockResolvedValue({
    data: [
      {
        id: 'sess-current',
        user_agent: 'Chrome/130 macOS',
        ip_address: '127.0.0.1',
        created_at: '2026-01-01T10:00:00Z',
        last_used_at: '2026-01-01T10:30:00Z',
        current: true,
      },
      {
        id: 'sess-other',
        user_agent: 'Firefox/132 Linux',
        ip_address: '192.168.1.50',
        created_at: '2026-01-01T08:00:00Z',
        last_used_at: '2026-01-01T09:00:00Z',
        current: false,
      },
    ],
  } as never);
  vi.mocked(api.listApiKeys).mockResolvedValue({
    data: [
      {
        id: 'key-1',
        name: 'Existing Bot',
        prefix: 'nvs_abc123',
        scopes: ['console.read'],
        created_at: '2026-01-01T00:00:00Z',
        expires_at: null,
        last_used_at: null,
      },
    ],
  } as never);
  vi.mocked(api.listSSHKeys).mockResolvedValue({
    data: {
      ssh_keys: [
        {
          id: 'ssh-1',
          user_id: 'user-1',
          name: 'MacBook Pro',
          public_key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey user@mac',
          fingerprint: 'SHA256:abcdef1234567890',
          last_used_at: '2026-02-01T12:00:00Z',
          created_at: '2026-01-15T08:00:00Z',
        },
      ],
    },
  } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SecurityPage (2FA, Active Sessions, API Keys)', () => {
  it('enables 2FA and shows one-time recovery codes', async () => {
    vi.mocked(api.setup2FA).mockResolvedValue({
      data: {
        secret: 'JBSWY3DPEHPK3PXP',
        otpauth_url:
          'otpauth://totp/NaviServer:admin?secret=JBSWY3DPEHPK3PXP&issuer=NaviServer',
      },
    } as never);
    vi.mocked(api.enable2FA).mockResolvedValue({
      data: { recovery_codes: ['AAAA-1111', 'BBBB-2222'] },
    } as never);
    vi.mocked(api.get2FAStatus)
      .mockResolvedValueOnce({
        data: { enabled: false, recovery_codes_remaining: 0 },
      } as never)
      .mockResolvedValueOnce({
        data: { enabled: true, recovery_codes_remaining: 2 },
      } as never);

    render(<SecurityPage />);

    const enableBtn = await screen.findByRole('button', { name: 'Enable 2FA' });
    fireEvent.click(enableBtn);

    expect(await screen.findByText('JBSWY3DPEHPK3PXP')).toBeTruthy();
    fireEvent.change(
      screen.getByLabelText('2. Enter 6-digit verification code'),
      { target: { value: '123456' } },
    );
    fireEvent.click(screen.getByRole('button', { name: 'Verify & Enable' }));

    expect(await screen.findByText('Save Your Recovery Codes')).toBeTruthy();
    expect(screen.getByText('AAAA-1111')).toBeTruthy();
    expect(screen.getByText('BBBB-2222')).toBeTruthy();
  });

  it('revokes a non-current active session', async () => {
    vi.mocked(api.revokeSession).mockResolvedValue({ data: {} } as never);

    render(<SecurityPage />);

    expect(await screen.findByText('Firefox/132 Linux')).toBeTruthy();
    const sessionsSection = screen.getByRole('region', {
      name: 'Active Sessions',
    });
    fireEvent.click(
      within(sessionsSection).getByRole('button', { name: 'Revoke' }),
    );

    const confirmBtn = await screen.findByRole('button', {
      name: 'Revoke Session',
    });
    fireEvent.click(confirmBtn);

    await vi.waitFor(() => {
      expect(api.revokeSession).toHaveBeenCalledWith('sess-other');
      expect(screen.queryByText('Firefox/132 Linux')).toBeNull();
    });
  });

  it('creates a personal API key and displays plaintext key once', async () => {
    vi.mocked(api.createApiKey).mockResolvedValue({
      data: {
        api_key: {
          id: 'key-2',
          name: 'CI Runner',
          prefix: 'nvs_ci999',
          scopes: ['console.read', 'files.read'],
          created_at: '2026-01-02T00:00:00Z',
          expires_at: '2026-04-02T00:00:00Z',
          last_used_at: null,
        },
        key: 'nvs_ci999_secret_plaintext_value',
      },
    } as never);

    render(<SecurityPage />);

    fireEvent.click(
      await screen.findByRole('button', { name: /Create API Key/i }),
    );
    fireEvent.change(screen.getByLabelText('Key Name'), {
      target: { value: 'CI Runner' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Generate Key' }));

    expect(
      await screen.findByText('nvs_ci999_secret_plaintext_value'),
    ).toBeTruthy();
    expect(api.createApiKey).toHaveBeenCalledWith({
      name: 'CI Runner',
      scopes: ['console.read', 'files.read'],
      expires_in_days: 90,
    });
  });

  it('lists, adds, and deletes SSH keys for SFTP', async () => {
    vi.mocked(api.createSSHKey).mockResolvedValue({
      data: {
        ssh_key: {
          id: 'ssh-2',
          user_id: 'user-1',
          name: 'Work Desktop',
          public_key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINewKey dev@work',
          fingerprint: 'SHA256:newhash999',
          last_used_at: null,
          created_at: '2026-02-02T10:00:00Z',
        },
      },
    } as never);
    vi.mocked(api.deleteSSHKey).mockResolvedValue({
      data: { deleted: true },
    } as never);

    render(<SecurityPage />);

    const sshSection = await screen.findByRole('region', {
      name: 'SSH Keys (for SFTP)',
    });
    expect(within(sshSection).getByText('MacBook Pro')).toBeTruthy();
    expect(
      within(sshSection).getByText('SHA256:abcdef1234567890'),
    ).toBeTruthy();

    fireEvent.click(
      within(sshSection).getByRole('button', { name: /Add SSH Key/i }),
    );
    fireEvent.change(within(sshSection).getByLabelText('Key Name'), {
      target: { value: 'Work Desktop' },
    });
    fireEvent.change(within(sshSection).getByLabelText('OpenSSH Public Key'), {
      target: {
        value: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINewKey dev@work',
      },
    });
    fireEvent.click(
      within(sshSection).getByRole('button', { name: 'Save SSH Key' }),
    );

    expect(await within(sshSection).findByText('Work Desktop')).toBeTruthy();
    expect(within(sshSection).getByText('SHA256:newhash999')).toBeTruthy();
    expect(api.createSSHKey).toHaveBeenCalledWith({
      name: 'Work Desktop',
      public_key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAINewKey dev@work',
    });

    fireEvent.click(within(sshSection).getByTitle('Delete MacBook Pro'));
    const confirmBtn = await screen.findByRole('button', {
      name: 'Delete SSH Key',
    });
    fireEvent.click(confirmBtn);

    await vi.waitFor(() => {
      expect(api.deleteSSHKey).toHaveBeenCalledWith('ssh-1');
      expect(within(sshSection).queryByText('MacBook Pro')).toBeNull();
    });
  });
});
