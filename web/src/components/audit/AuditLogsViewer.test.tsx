import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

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
  it('loads and filters global audit logs using backend logs envelope', async () => {
    vi.mocked(api.listAuditLogs).mockResolvedValue({
      data: {
        logs: [
          {
            id: 'log-1',
            timestamp: '2026-01-01T12:00:00Z',
            actor_user_id: 'u-1',
            actor_username: 'admin',
            actor_ip: '10.0.0.5',
            action: 'server.start',
            resource_type: 'server',
            resource_id: 'srv-1',
            server_id: 'srv-1',
            metadata: { server_name: 'Survival' },
          },
        ],
        total: 1,
        limit: 25,
        offset: 0,
      },
    } as never);

    render(<AuditLogsViewer />);

    expect(await screen.findByText('server.start')).toBeTruthy();
    expect(screen.getByText('admin')).toBeTruthy();
    expect(screen.getByText('10.0.0.5')).toBeTruthy();
    expect(screen.getByText('{"server_name":"Survival"}')).toBeTruthy();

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
      data: {
        logs: [
          {
            id: 'log-2',
            timestamp: '2026-01-02T14:00:00Z',
            actor_user_id: 'u-2',
            actor_username: 'operator',
            actor_ip: '192.168.1.2',
            action: 'backup.create',
            resource_type: 'backup',
            resource_id: 'b-1',
            server_id: 'srv-9',
          },
        ],
        total: 1,
        limit: 25,
        offset: 0,
      },
    } as never);

    render(<AuditLogsViewer serverId="srv-9" />);

    expect(await screen.findByText('backup.create')).toBeTruthy();
    expect(screen.getByText('192.168.1.2')).toBeTruthy();
    expect(screen.queryByLabelText('Actor')).toBeNull();
    expect(screen.queryByLabelText('Server ID')).toBeNull();
    expect(api.listServerAuditLogs).toHaveBeenCalledWith('srv-9', {
      limit: 25,
      offset: 0,
    });
  });
});
