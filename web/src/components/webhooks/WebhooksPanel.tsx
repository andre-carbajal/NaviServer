import {
  Edit,
  History,
  Lock,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  Webhook as WebhookIcon,
} from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { api } from '../../services/api';
import type {
  Webhook,
  WebhookDelivery,
  WebhookEvent,
  WebhookFormat,
  WebhookInput,
} from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';

export interface WebhookEventOption {
  id: WebhookEvent;
  label: string;
}

export const WEBHOOK_EVENTS: WebhookEventOption[] = [
  { id: 'server.started', label: 'Server Started' },
  { id: 'server.stopped', label: 'Server Stopped' },
  { id: 'server.crashed', label: 'Server Crashed' },
  { id: 'backup.completed', label: 'Backup Completed' },
  { id: 'backup.failed', label: 'Backup Failed' },
  { id: 'schedule.completed', label: 'Schedule Completed' },
  { id: 'schedule.failed', label: 'Schedule Failed' },
  { id: 'plugin.updated', label: 'Plugin Updated' },
  { id: 'auth.login_failed', label: 'Auth Login Failed' },
];

const INPUT_CLASS =
  'tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3 tw:py-2 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary';

const formatTimestamp = (value?: string): string => {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
};

interface WebhooksPanelProps {
  serverId?: string;
}

export const WebhooksPanel: React.FC<WebhooksPanelProps> = ({ serverId }) => {
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [statusNotice, setStatusNotice] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  const [isFormOpen, setIsFormOpen] = useState(false);
  const [editingWebhook, setEditingWebhook] = useState<Webhook | null>(null);
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [format, setFormat] = useState<WebhookFormat>('json');
  const [secret, setSecret] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [selectedEvents, setSelectedEvents] = useState<string[]>([
    'server.started',
    'server.stopped',
    'server.crashed',
  ]);
  const [formError, setFormError] = useState('');
  const [isSaving, setIsSaving] = useState(false);

  const [testingId, setTestingId] = useState<string | null>(null);
  const [togglingId, setTogglingId] = useState<string | null>(null);
  const [webhookToDelete, setWebhookToDelete] = useState<Webhook | null>(null);

  const [deliveriesWebhook, setDeliveriesWebhook] = useState<Webhook | null>(
    null,
  );
  const [deliveries, setDeliveries] = useState<WebhookDelivery[]>([]);
  const [loadingDeliveries, setLoadingDeliveries] = useState(false);
  const [deliveriesError, setDeliveriesError] = useState('');

  const fetchWebhooks = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const response = serverId
        ? await api.listServerWebhooks(serverId)
        : await api.listWebhooks();
      setWebhooks(response.data?.webhooks ?? []);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load webhooks.'));
    } finally {
      setLoading(false);
    }
  }, [serverId]);

  useEffect(() => {
    void fetchWebhooks();
  }, [fetchWebhooks]);

  const openCreateModal = () => {
    setEditingWebhook(null);
    setName('');
    setUrl('');
    setFormat('json');
    setSecret('');
    setEnabled(true);
    setSelectedEvents(['server.started', 'server.stopped', 'server.crashed']);
    setFormError('');
    setIsFormOpen(true);
  };

  const openEditModal = (webhook: Webhook) => {
    setEditingWebhook(webhook);
    setName(webhook.name);
    setUrl(webhook.url);
    setFormat(webhook.format);
    setSecret('');
    setEnabled(webhook.enabled);
    setSelectedEvents([...(webhook.events ?? [])]);
    setFormError('');
    setIsFormOpen(true);
  };

  const toggleEvent = (eventId: string) => {
    setSelectedEvents((prev) =>
      prev.includes(eventId)
        ? prev.filter((item) => item !== eventId)
        : [...prev, eventId],
    );
  };

  const handleSubmitForm = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const trimmedName = name.trim();
    const trimmedUrl = url.trim();

    if (!trimmedName) {
      setFormError('Webhook name is required.');
      return;
    }
    if (!trimmedUrl) {
      setFormError('Webhook URL is required.');
      return;
    }
    if (selectedEvents.length === 0) {
      setFormError('Select at least one event.');
      return;
    }

    const payload: WebhookInput = {
      name: trimmedName,
      url: trimmedUrl,
      format,
      events: selectedEvents,
      enabled,
      ...(secret.trim() ? { secret: secret.trim() } : {}),
    };

    setIsSaving(true);
    setFormError('');
    try {
      if (editingWebhook) {
        if (serverId) {
          await api.updateServerWebhook(serverId, editingWebhook.id, payload);
        } else {
          await api.updateWebhook(editingWebhook.id, payload);
        }
        setStatusNotice({
          type: 'success',
          message: `Updated webhook "${trimmedName}".`,
        });
      } else {
        if (serverId) {
          await api.createServerWebhook(serverId, payload);
        } else {
          await api.createWebhook(payload);
        }
        setStatusNotice({
          type: 'success',
          message: `Created webhook "${trimmedName}".`,
        });
      }
      setIsFormOpen(false);
      await fetchWebhooks();
    } catch (err) {
      setFormError(getApiErrorMessage(err, 'Failed to save webhook.'));
    } finally {
      setIsSaving(false);
    }
  };

  const handleToggleEnabled = async (webhook: Webhook) => {
    setTogglingId(webhook.id);
    setStatusNotice(null);
    const payload: WebhookInput = {
      name: webhook.name,
      url: webhook.url,
      format: webhook.format,
      events: webhook.events ?? [],
      enabled: !webhook.enabled,
    };
    try {
      if (serverId) {
        await api.updateServerWebhook(serverId, webhook.id, payload);
      } else {
        await api.updateWebhook(webhook.id, payload);
      }
      await fetchWebhooks();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to update webhook.'),
      });
    } finally {
      setTogglingId(null);
    }
  };

  const handleSendTest = async (webhook: Webhook) => {
    setTestingId(webhook.id);
    setStatusNotice(null);
    try {
      const response = serverId
        ? await api.testServerWebhook(serverId, webhook.id)
        : await api.testWebhook(webhook.id);
      const delivery = response.data?.delivery;
      if (delivery && !delivery.success) {
        setStatusNotice({
          type: 'error',
          message: `Test delivery to "${webhook.name}" failed (HTTP ${delivery.status_code || 0})${delivery.error_message ? `: ${delivery.error_message}` : ''}.`,
        });
      } else {
        setStatusNotice({
          type: 'success',
          message: `Test delivery to "${webhook.name}" succeeded${delivery?.status_code ? ` (HTTP ${delivery.status_code})` : ''}.`,
        });
      }
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to send test webhook.'),
      });
    } finally {
      setTestingId(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!webhookToDelete) return;
    const target = webhookToDelete;
    setWebhookToDelete(null);
    try {
      if (serverId) {
        await api.deleteServerWebhook(serverId, target.id);
      } else {
        await api.deleteWebhook(target.id);
      }
      setStatusNotice({
        type: 'success',
        message: `Deleted webhook "${target.name}".`,
      });
      await fetchWebhooks();
    } catch (err) {
      setStatusNotice({
        type: 'error',
        message: getApiErrorMessage(err, 'Failed to delete webhook.'),
      });
    }
  };

  const fetchDeliveries = useCallback(
    async (webhook: Webhook) => {
      setLoadingDeliveries(true);
      setDeliveriesError('');
      try {
        const response = serverId
          ? await api.listServerWebhookDeliveries(serverId, webhook.id)
          : await api.listWebhookDeliveries(webhook.id);
        setDeliveries(response.data?.deliveries ?? []);
      } catch (err) {
        setDeliveriesError(
          getApiErrorMessage(err, 'Failed to load delivery history.'),
        );
      } finally {
        setLoadingDeliveries(false);
      }
    },
    [serverId],
  );

  const openDeliveriesModal = (webhook: Webhook) => {
    setDeliveriesWebhook(webhook);
    setDeliveries([]);
    void fetchDeliveries(webhook);
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-4">
      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4">
        <div>
          <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
            <WebhookIcon size={18} className="tw:text-primary" />
            {serverId ? 'Server Webhooks' : 'Global Webhooks'}
          </h2>
          <p className="tw:mb-0 tw:mt-1 tw:text-sm tw:text-text-muted">
            {serverId
              ? 'Send HTTP JSON or Discord notifications for events on this server.'
              : 'Send HTTP JSON or Discord notifications across all servers and system events.'}
          </p>
        </div>
        <div className="tw:flex tw:items-center tw:gap-2">
          <Button
            variant="secondary"
            onClick={() => void fetchWebhooks()}
            aria-label="Refresh webhooks"
          >
            <RefreshCw size={15} />
          </Button>
          <Button onClick={openCreateModal}>
            <Plus size={16} />
            Create Webhook
          </Button>
        </div>
      </div>

      {statusNotice && (
        <div
          role={statusNotice.type === 'error' ? 'alert' : 'status'}
          className={`tw:rounded-xl tw:border tw:px-4 tw:py-3 tw:text-sm ${
            statusNotice.type === 'error'
              ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-red-300'
              : 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-emerald-300'
          }`}
        >
          {statusNotice.message}
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-red-300"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-center tw:text-sm tw:text-text-muted">
          Loading webhooks...
        </div>
      ) : webhooks.length === 0 ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center">
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            No webhooks configured yet.
          </p>
        </div>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-3">
          {webhooks.map((webhook) => (
            <div
              key={webhook.id}
              className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4"
            >
              <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-3">
                <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-1.5">
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                    <span className="tw:text-base tw:font-semibold tw:text-white">
                      {webhook.name}
                    </span>
                    <span className="tw:rounded-full tw:border tw:border-primary/35 tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium tw:uppercase tw:text-primary">
                      {webhook.format}
                    </span>
                    {webhook.has_secret && (
                      <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:text-xs tw:text-emerald-300">
                        <Lock size={11} />
                        HMAC
                      </span>
                    )}
                  </div>
                  <div
                    className="tw:truncate tw:font-mono tw:text-xs tw:text-text-muted"
                    title={webhook.url}
                  >
                    {webhook.url}
                  </div>
                  <div className="tw:flex tw:flex-wrap tw:gap-1.5 tw:pt-1">
                    {(webhook.events ?? []).map((eventName) => (
                      <code
                        key={eventName}
                        className="tw:rounded tw:bg-white/5 tw:px-2 tw:py-0.5 tw:font-mono tw:text-[0.72rem] tw:text-text-muted"
                      >
                        {eventName}
                      </code>
                    ))}
                  </div>
                </div>

                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                  <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-text-main">
                    <input
                      type="checkbox"
                      checked={webhook.enabled}
                      disabled={togglingId === webhook.id}
                      onChange={() => void handleToggleEnabled(webhook)}
                      aria-label={`Enable ${webhook.name}`}
                    />
                    <span>{webhook.enabled ? 'Enabled' : 'Disabled'}</span>
                  </label>
                  <Button
                    variant="secondary"
                    className="tw:px-3 tw:py-1.5 tw:text-xs"
                    disabled={testingId === webhook.id}
                    onClick={() => void handleSendTest(webhook)}
                  >
                    <Send size={14} />
                    {testingId === webhook.id ? 'Sending...' : 'Send Test'}
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:px-3 tw:py-1.5 tw:text-xs"
                    onClick={() => openDeliveriesModal(webhook)}
                  >
                    <History size={14} />
                    Deliveries
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:px-2.5 tw:py-1.5 tw:text-xs"
                    aria-label={`Edit ${webhook.name}`}
                    onClick={() => openEditModal(webhook)}
                  >
                    <Edit size={14} />
                  </Button>
                  <Button
                    variant="danger"
                    className="tw:px-2.5 tw:py-1.5 tw:text-xs"
                    aria-label={`Delete ${webhook.name}`}
                    onClick={() => setWebhookToDelete(webhook)}
                  >
                    <Trash2 size={14} />
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal
        isOpen={isFormOpen}
        onClose={() => setIsFormOpen(false)}
        title={editingWebhook ? 'Edit Webhook' : 'Create Webhook'}
        contentClassName="tw:max-w-[620px]"
      >
        <form onSubmit={handleSubmitForm} className="tw:flex tw:flex-col tw:gap-4">
          {formError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-red-300"
            >
              {formError}
            </div>
          )}

          <div>
            <label
              htmlFor="webhook-name"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              Name
            </label>
            <input
              id="webhook-name"
              type="text"
              className={INPUT_CLASS}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Discord Alerts"
              required
            />
          </div>

          <div>
            <label
              htmlFor="webhook-url"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              Endpoint URL
            </label>
            <input
              id="webhook-url"
              type="url"
              className={INPUT_CLASS}
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://discord.com/api/webhooks/..."
              required
            />
          </div>

          <div className="tw:grid tw:grid-cols-1 tw:gap-3 tw:sm:grid-cols-2">
            <div>
              <label
                htmlFor="webhook-format"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                Payload Format
              </label>
              <select
                id="webhook-format"
                className={INPUT_CLASS}
                value={format}
                onChange={(e) => setFormat(e.target.value as WebhookFormat)}
              >
                <option value="json">JSON (Generic)</option>
                <option value="discord">Discord Embed</option>
              </select>
            </div>

            <div>
              <label
                htmlFor="webhook-secret"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                HMAC Secret (Optional)
              </label>
              <input
                id="webhook-secret"
                type="password"
                className={INPUT_CLASS}
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder={
                  editingWebhook?.has_secret
                    ? 'Configured — leave blank to keep'
                    : 'Optional signing secret'
                }
              />
            </div>
          </div>

          <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-sm tw:text-text-main">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            <span>Enabled</span>
          </label>

          <div>
            <div className="tw:mb-2 tw:flex tw:items-center tw:justify-between">
              <span className="tw:text-xs tw:font-medium tw:text-text-muted">
                Subscribed Events
              </span>
              <div className="tw:flex tw:gap-2">
                <button
                  type="button"
                  onClick={() =>
                    setSelectedEvents(WEBHOOK_EVENTS.map((ev) => ev.id))
                  }
                  className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:text-primary tw:hover:underline"
                >
                  Select All
                </button>
                <button
                  type="button"
                  onClick={() => setSelectedEvents([])}
                  className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:text-text-muted tw:hover:text-white"
                >
                  Clear
                </button>
              </div>
            </div>

            <div className="tw:grid tw:grid-cols-1 tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark/60 tw:p-3 tw:sm:grid-cols-2">
              {WEBHOOK_EVENTS.map((ev) => (
                <label
                  key={ev.id}
                  className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:text-xs tw:text-text-main"
                >
                  <input
                    type="checkbox"
                    checked={selectedEvents.includes(ev.id)}
                    onChange={() => toggleEvent(ev.id)}
                  />
                  <span>
                    <strong className="tw:font-medium">{ev.label}</strong>{' '}
                    <code className="tw:text-[0.7rem] tw:text-text-muted">
                      ({ev.id})
                    </code>
                  </span>
                </label>
              ))}
            </div>
          </div>

          <div className="tw:mt-2 tw:flex tw:justify-end tw:gap-2.5">
            <Button
              type="button"
              variant="secondary"
              onClick={() => setIsFormOpen(false)}
              disabled={isSaving}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={isSaving}>
              {isSaving
                ? 'Saving...'
                : editingWebhook
                  ? 'Save Webhook'
                  : 'Create Webhook'}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        isOpen={!!deliveriesWebhook}
        onClose={() => setDeliveriesWebhook(null)}
        title={
          deliveriesWebhook
            ? `Deliveries: ${deliveriesWebhook.name}`
            : 'Delivery History'
        }
        contentClassName="tw:max-w-[740px]"
      >
        <div className="tw:flex tw:flex-col tw:gap-3">
          <div className="tw:flex tw:justify-end">
            <Button
              variant="secondary"
              className="tw:px-3 tw:py-1.5 tw:text-xs"
              disabled={loadingDeliveries || !deliveriesWebhook}
              onClick={() =>
                deliveriesWebhook && void fetchDeliveries(deliveriesWebhook)
              }
            >
              <RefreshCw size={14} />
              Refresh
            </Button>
          </div>

          {deliveriesError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-red-300"
            >
              {deliveriesError}
            </div>
          )}

          {loadingDeliveries ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              Loading deliveries...
            </div>
          ) : deliveries.length === 0 ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              No deliveries recorded yet.
            </div>
          ) : (
            <div className="tw:overflow-x-auto">
              <table className="tw:w-full tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-3 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-3 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
                <thead>
                  <tr>
                    <th>Time</th>
                    <th>Event</th>
                    <th>Status</th>
                    <th>Attempts</th>
                    <th>Error</th>
                  </tr>
                </thead>
                <tbody>
                  {deliveries.map((delivery) => (
                    <tr key={delivery.id}>
                      <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                        {formatTimestamp(delivery.created_at)}
                      </td>
                      <td>
                        <code className="tw:rounded tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-primary">
                          {delivery.event}
                        </code>
                      </td>
                      <td>
                        <span
                          className={`tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium ${
                            delivery.success
                              ? 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-emerald-300'
                              : 'tw:border-red-500/30 tw:bg-red-500/15 tw:text-red-300'
                          }`}
                        >
                          {delivery.success ? 'Success' : 'Failed'} (
                          {delivery.status_code || 0})
                        </span>
                      </td>
                      <td className="tw:text-xs">{delivery.attempts}</td>
                      <td className="tw:max-w-[220px] tw:truncate tw:text-xs tw:text-red-300">
                        {delivery.error_message || '-'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </Modal>

      <ConfirmationModal
        isOpen={!!webhookToDelete}
        onClose={() => setWebhookToDelete(null)}
        onConfirm={handleConfirmDelete}
        title="Delete Webhook"
        message={
          webhookToDelete
            ? `Are you sure you want to delete "${webhookToDelete.name}"?`
            : ''
        }
        confirmText="Delete"
        isDangerous
      />
    </div>
  );
};
