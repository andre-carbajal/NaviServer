import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import { AuditLogsViewer } from './AuditLogsViewer';

vi.mock('../../services/api', () => ({
  api: {
    listAuditLogs: vi.fn(),
    listServerAuditLogs: vi.fn(),
  },
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('AuditLogsViewer', () => {
  it('loads and filters global audit logs', async () => {
    vi.mocked(api.listAuditLogs).mockResolvedValue({
      data: {
        items: [
          {
            id: 'log-1',
            actor_username: 'admin',
            action: 'server.start',
            server_id: 'srv-1',
            ip_address: '10.0.0.5',
            details: 'Started Survival',
            created_at: '2026-01-01T12:00:00Z',
          },
        ],
        total: 1,
      },
    } as never);

    render(<AuditLogsViewer />);

    expect(await screen.findByText('server.start')).toBeTruthy();
    expect(screen.getByText('admin')).toBeTruthy();
    expect(screen.getByText('Started Survival')).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Action'), {
      target: { value: 'auth.login' },
    });
    fireEvent.change(screen.getByLabelText('Actor'), {
      target: { value: 'alice' },
    });
    fireEvent.change(screen.getByLabelText('Server ID'), {
      target: { value: 'srv-2' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Filter/i }));

    await vi.waitFor(() => {
      expect(api.listAuditLogs).toHaveBeenLastCalledWith({
        limit: 25,
        offset: 0,
        action: 'auth.login',
        actor: 'alice',
        server_id: 'srv-2',
      });
    });
  });

  it('loads server-scoped audit logs when serverId is provided', async () => {
    vi.mocked(api.listServerAuditLogs).mockResolvedValue({
      data: [
        {
          id: 'log-2',
          actor_username: 'operator',
          action: 'backup.create',
          server_id: 'srv-9',
          ip_address: '192.168.1.2',
          created_at: '2026-01-02T14:00:00Z',
        },
      ],
    } as never);

    render(<AuditLogsViewer serverId="srv-9" />);

    expect(await screen.findByText('backup.create')).toBeTruthy();
    expect(screen.queryByLabelText('Actor')).toBeNull();
    expect(screen.queryByLabelText('Server ID')).toBeNull();
    expect(api.listServerAuditLogs).toHaveBeenCalledWith('srv-9', {
      limit: 25,
      offset: 0,
    });
  });
});
