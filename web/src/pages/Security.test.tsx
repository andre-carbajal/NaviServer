import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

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
    fireEvent.click(within(sessionsSection).getByRole('button', { name: 'Revoke' }));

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
});
