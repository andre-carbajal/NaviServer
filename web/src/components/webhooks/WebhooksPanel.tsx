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

import { useTranslation } from '../../i18n';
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
import { INPUT_CLASS } from '../ui/FormField';
import { Modal } from '../ui/Modal';

interface WebhookEventOption {
  id: WebhookEvent;
  label: string;
}

const WEBHOOK_EVENTS: WebhookEventOption[] = [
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
  const { t } = useTranslation();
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
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div
        className={
          serverId
            ? 'tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between'
            : 'tw:flex tw:flex-col tw:gap-3 tw:sm:flex-row tw:sm:items-center tw:sm:justify-between'
        }
      >
        <div className="tw:min-w-0 tw:flex-1">
          {serverId ? (
            <h2 className="tw:m-0 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
              <WebhookIcon size={18} className="tw:shrink-0 tw:text-primary" />
              <span>{t('webhooks.serverTitle')}</span>
            </h2>
          ) : (
            <h1 className="tw:m-0">{t('webhooks.title')}</h1>
          )}
          <p className="tw:mb-0 tw:mt-1 tw:text-sm tw:text-text-muted">
            {serverId
              ? t('webhooks.serverDescription')
              : t('webhooks.globalDescription')}
          </p>
        </div>
        <div className="tw:flex tw:shrink-0 tw:flex-wrap tw:items-center tw:gap-2">
          <Button
            variant="secondary"
            className="tw:min-w-[39px] tw:px-2.5"
            onClick={() => void fetchWebhooks()}
            aria-label={t('webhooks.refreshAriaLabel')}
          >
            <RefreshCw size={15} />
          </Button>
          <Button onClick={openCreateModal}>
            <Plus size={16} />
            {t('webhooks.createWebhook')}
          </Button>
        </div>
      </div>

      {statusNotice && (
        <div
          role={statusNotice.type === 'error' ? 'alert' : 'status'}
          className={`tw:rounded-xl tw:border tw:px-4 tw:py-3 tw:text-sm ${
            statusNotice.type === 'error'
              ? 'tw:border-red-500/30 tw:bg-red-500/10 tw:text-[var(--badge-red-text)]'
              : 'tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:text-[var(--badge-emerald-text)]'
          }`}
        >
          {statusNotice.message}
        </div>
      )}

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-center tw:text-sm tw:text-text-muted">
          {t('webhooks.loading')}
        </div>
      ) : webhooks.length === 0 ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center">
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('webhooks.empty')}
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
                    <span className="tw:text-base tw:font-semibold tw:text-text-main">
                      {webhook.name}
                    </span>
                    <span className="tw:rounded-full tw:border tw:border-primary/35 tw:bg-primary/15 tw:px-2 tw:py-0.5 tw:text-xs tw:font-medium tw:uppercase tw:text-primary">
                      {webhook.format}
                    </span>
                    {webhook.has_secret && (
                      <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:text-xs tw:text-[var(--badge-emerald-text)]">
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
                        className="tw:rounded tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:font-mono tw:text-[0.72rem] tw:text-text-muted"
                      >
                        {eventName}
                      </code>
                    ))}
                  </div>
                </div>

                <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                  <label className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-1.5 tw:text-xs tw:text-text-main">
                    <input
                      type="checkbox"
                      checked={webhook.enabled}
                      disabled={togglingId === webhook.id}
                      onChange={() => void handleToggleEnabled(webhook)}
                      aria-label={`Enable ${webhook.name}`}
                    />
                    <span>
                      {webhook.enabled
                        ? t('common.enabled')
                        : t('common.disabled')}
                    </span>
                  </label>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:px-3 tw:py-1.5 tw:text-xs"
                    disabled={testingId === webhook.id}
                    onClick={() => void handleSendTest(webhook)}
                  >
                    <Send size={14} />
                    {testingId === webhook.id
                      ? t('webhooks.sending')
                      : t('webhooks.sendTest')}
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:px-3 tw:py-1.5 tw:text-xs"
                    onClick={() => openDeliveriesModal(webhook)}
                  >
                    <History size={14} />
                    {t('webhooks.deliveries')}
                  </Button>
                  <Button
                    variant="secondary"
                    className="tw:min-h-[32px] tw:min-w-[32px] tw:px-2.5 tw:py-1.5 tw:text-xs"
                    aria-label={`Edit ${webhook.name}`}
                    onClick={() => openEditModal(webhook)}
                  >
                    <Edit size={14} />
                  </Button>
                  <Button
                    variant="danger"
                    className="tw:min-h-[32px] tw:min-w-[32px] tw:px-2.5 tw:py-1.5 tw:text-xs"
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
        title={
          editingWebhook
            ? t('webhooks.editWebhook')
            : t('webhooks.createWebhook')
        }
        contentClassName="tw:max-w-[620px]"
      >
        <form
          onSubmit={handleSubmitForm}
          className="tw:flex tw:flex-col tw:gap-4"
        >
          {formError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {formError}
            </div>
          )}

          <div>
            <label
              htmlFor="webhook-name"
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            >
              {t('common.name')}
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
              {t('webhooks.endpointUrl')}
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
                {t('webhooks.payloadFormat')}
              </label>
              <select
                id="webhook-format"
                className={INPUT_CLASS}
                value={format}
                onChange={(e) => setFormat(e.target.value as WebhookFormat)}
              >
                <option value="json">{t('webhooks.formatJson')}</option>
                <option value="discord">{t('webhooks.formatDiscord')}</option>
              </select>
            </div>

            <div>
              <label
                htmlFor="webhook-secret"
                className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              >
                {t('webhooks.hmacSecret')}
              </label>
              <input
                id="webhook-secret"
                type="password"
                className={INPUT_CLASS}
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder={
                  editingWebhook?.has_secret
                    ? t('settings.backupSecretConfigured')
                    : t('webhooks.hmacSecretPlaceholder')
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
            <span>{t('common.enabled')}</span>
          </label>

          <div>
            <div className="tw:mb-2 tw:flex tw:items-center tw:justify-between">
              <span className="tw:text-xs tw:font-medium tw:text-text-muted">
                {t('webhooks.subscribedEvents')}
              </span>
              <div className="tw:flex tw:gap-2">
                <button
                  type="button"
                  onClick={() =>
                    setSelectedEvents(WEBHOOK_EVENTS.map((ev) => ev.id))
                  }
                  className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:text-primary tw:hover:underline"
                >
                  {t('webhooks.selectAll')}
                </button>
                <button
                  type="button"
                  onClick={() => setSelectedEvents([])}
                  className="tw:cursor-pointer tw:border-0 tw:bg-transparent tw:p-0 tw:text-xs tw:text-text-muted tw:hover:text-text-main"
                >
                  {t('webhooks.clear')}
                </button>
              </div>
            </div>

            <div className="tw:grid tw:grid-cols-1 tw:gap-2 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)]/60 tw:p-3 tw:sm:grid-cols-2">
              {WEBHOOK_EVENTS.map((ev) => (
                <label
                  key={ev.id}
                  className="tw:inline-flex tw:cursor-pointer tw:items-start tw:gap-2 tw:text-xs tw:text-text-main"
                >
                  <input
                    type="checkbox"
                    className="tw:mt-0.5 tw:shrink-0"
                    checked={selectedEvents.includes(ev.id)}
                    onChange={() => toggleEvent(ev.id)}
                  />
                  <span className="tw:leading-snug">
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
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={isSaving}>
              {isSaving
                ? t('common.saving')
                : editingWebhook
                  ? t('webhooks.saveWebhook')
                  : t('webhooks.createWebhook')}
            </Button>
          </div>
        </form>
      </Modal>

      <Modal
        isOpen={!!deliveriesWebhook}
        onClose={() => setDeliveriesWebhook(null)}
        title={
          deliveriesWebhook
            ? `${t('webhooks.deliveries')}: ${deliveriesWebhook.name}`
            : t('webhooks.deliveryHistory')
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
              {t('common.refresh')}
            </Button>
          </div>

          {deliveriesError && (
            <div
              role="alert"
              className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-sm tw:text-[var(--badge-red-text)]"
            >
              {deliveriesError}
            </div>
          )}

          {loadingDeliveries ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              {t('webhooks.loadingDeliveries')}
            </div>
          ) : deliveries.length === 0 ? (
            <div className="tw:py-6 tw:text-center tw:text-sm tw:text-text-muted">
              {t('webhooks.noDeliveries')}
            </div>
          ) : (
            <div className="tw:overflow-x-auto">
              <table className="tw:w-full tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-3 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-3 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
                <thead>
                  <tr>
                    <th>{t('auditLogs.time')}</th>
                    <th>{t('webhooks.event')}</th>
                    <th>{t('common.status')}</th>
                    <th>{t('webhooks.attempts')}</th>
                    <th>{t('webhooks.error')}</th>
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
                              ? 'tw:border-emerald-500/30 tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)]'
                              : 'tw:border-red-500/30 tw:bg-red-500/15 tw:text-[var(--badge-red-text)]'
                          }`}
                        >
                          {delivery.success
                            ? t('webhooks.success')
                            : t('webhooks.failed')}{' '}
                          ({delivery.status_code || 0})
                        </span>
                      </td>
                      <td className="tw:text-xs">{delivery.attempts}</td>
                      <td className="tw:max-w-[220px] tw:truncate tw:text-xs tw:text-[var(--badge-red-text)]">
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
        title={t('webhooks.deleteTitle')}
        message={
          webhookToDelete
            ? t('webhooks.deleteMessage', { name: webhookToDelete.name })
            : ''
        }
        confirmText={t('common.delete')}
        isDangerous
      />
    </div>
  );
};
