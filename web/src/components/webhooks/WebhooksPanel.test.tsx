import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../../services/api';
import type { Webhook, WebhookDelivery } from '../../types';
import { WebhooksPanel } from './WebhooksPanel';

vi.mock('../../services/api', () => ({
  api: {
    listWebhooks: vi.fn(),
    createWebhook: vi.fn(),
    updateWebhook: vi.fn(),
    deleteWebhook: vi.fn(),
    testWebhook: vi.fn(),
    listWebhookDeliveries: vi.fn(),
    listServerWebhooks: vi.fn(),
    createServerWebhook: vi.fn(),
    updateServerWebhook: vi.fn(),
    deleteServerWebhook: vi.fn(),
    testServerWebhook: vi.fn(),
    listServerWebhookDeliveries: vi.fn(),
  },
}));

const sampleWebhook: Webhook = {
  id: 'wh-1',
  name: 'Discord Ops',
  url: 'https://discord.com/api/webhooks/123/abc',
  format: 'discord',
  events: ['server.started', 'server.crashed'],
  enabled: true,
  has_secret: true,
  created_at: '2026-04-01T00:00:00Z',
  updated_at: '2026-04-01T00:00:00Z',
};

const sampleDelivery: WebhookDelivery = {
  id: 'del-1',
  webhook_id: 'wh-1',
  event: 'server.started',
  status_code: 204,
  success: true,
  attempts: 1,
  created_at: '2026-04-01T01:00:00Z',
};

describe('WebhooksPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listWebhooks).mockResolvedValue({
      data: { webhooks: [sampleWebhook] },
    } as never);
    vi.mocked(api.createWebhook).mockResolvedValue({
      data: { webhook: sampleWebhook },
    } as never);
    vi.mocked(api.updateWebhook).mockResolvedValue({
      data: { webhook: sampleWebhook },
    } as never);
    vi.mocked(api.deleteWebhook).mockResolvedValue({
      data: { deleted: true },
    } as never);
    vi.mocked(api.testWebhook).mockResolvedValue({
      data: { delivery: sampleDelivery },
    } as never);
    vi.mocked(api.listWebhookDeliveries).mockResolvedValue({
      data: { deliveries: [sampleDelivery] },
    } as never);

    vi.mocked(api.listServerWebhooks).mockResolvedValue({
      data: { webhooks: [{ ...sampleWebhook, server_id: 'srv-1' }] },
    } as never);
    vi.mocked(api.createServerWebhook).mockResolvedValue({
      data: { webhook: { ...sampleWebhook, server_id: 'srv-1' } },
    } as never);
    vi.mocked(api.testServerWebhook).mockResolvedValue({
      data: { delivery: sampleDelivery },
    } as never);
    vi.mocked(api.listServerWebhookDeliveries).mockResolvedValue({
      data: { deliveries: [sampleDelivery] },
    } as never);
    vi.mocked(api.deleteServerWebhook).mockResolvedValue({
      data: { deleted: true },
    } as never);
  });

  afterEach(() => {
    cleanup();
  });

  it('lists global webhooks, sends test delivery, and views delivery history', async () => {
    render(<WebhooksPanel />);

    expect(await screen.findByText('Discord Ops')).toBeTruthy();
    expect(screen.getByText('discord')).toBeTruthy();
    expect(screen.getByText('HMAC')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /Send Test/i }));
    await waitFor(() => {
      expect(api.testWebhook).toHaveBeenCalledWith('wh-1');
    });
    expect(
      await screen.findByText(
        /Test delivery to "Discord Ops" succeeded \(HTTP 204\)/i,
      ),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /Deliveries/i }));
    expect(await screen.findByText('Success (204)')).toBeTruthy();
    expect(api.listWebhookDeliveries).toHaveBeenCalledWith('wh-1');
  });

  it('creates a global webhook with custom events, format, and HMAC secret', async () => {
    render(<WebhooksPanel />);
    await screen.findByText('Discord Ops');

    fireEvent.click(screen.getByRole('button', { name: /Create Webhook/i }));
    const dialog = screen.getByRole('dialog');

    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'Backup Alerts' },
    });
    fireEvent.change(within(dialog).getByLabelText('Endpoint URL'), {
      target: { value: 'https://hooks.example.com/naviserver' },
    });
    fireEvent.change(within(dialog).getByLabelText('Payload Format'), {
      target: { value: 'discord' },
    });
    fireEvent.change(within(dialog).getByLabelText('HMAC Secret (Optional)'), {
      target: { value: 'super-secret' },
    });

    fireEvent.click(within(dialog).getByRole('button', { name: 'Clear' }));
    fireEvent.click(within(dialog).getByLabelText(/Backup Failed/i));
    fireEvent.click(within(dialog).getByLabelText(/Auth Login Failed/i));

    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create Webhook' }),
    );

    await waitFor(() => {
      expect(api.createWebhook).toHaveBeenCalledWith({
        name: 'Backup Alerts',
        url: 'https://hooks.example.com/naviserver',
        format: 'discord',
        events: ['backup.failed', 'auth.login_failed'],
        enabled: true,
        secret: 'super-secret',
      });
    });
  });

  it('shows configured secret placeholder when editing a webhook with has_secret', async () => {
    render(<WebhooksPanel />);
    await screen.findByText('Discord Ops');

    fireEvent.click(screen.getByRole('button', { name: 'Edit Discord Ops' }));
    const dialog = screen.getByRole('dialog');
    const secretInput = within(dialog).getByLabelText(
      'HMAC Secret (Optional)',
    ) as HTMLInputElement;
    expect(secretInput.placeholder).toBe('Configured — leave blank to keep');
  });

  it('uses server-scoped webhook endpoints when serverId is provided', async () => {
    render(<WebhooksPanel serverId="srv-1" />);

    expect(await screen.findByText('Server Webhooks')).toBeTruthy();
    expect(api.listServerWebhooks).toHaveBeenCalledWith('srv-1');

    fireEvent.click(screen.getByRole('button', { name: /Send Test/i }));
    await waitFor(() => {
      expect(api.testServerWebhook).toHaveBeenCalledWith('srv-1', 'wh-1');
    });

    fireEvent.click(screen.getByRole('button', { name: 'Delete Discord Ops' }));
    const confirmDialog = screen.getByRole('dialog');
    fireEvent.click(
      within(confirmDialog).getByRole('button', { name: 'Delete' }),
    );
    await waitFor(() => {
      expect(api.deleteServerWebhook).toHaveBeenCalledWith('srv-1', 'wh-1');
    });
  });
});
