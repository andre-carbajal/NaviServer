import { KeyRound, Plus, Trash2 } from 'lucide-react';

import React, { useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { ApiKey } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import { ALL_PERMISSION_KEYS } from '../../utils/permissions';
import ConfirmationModal from '../ConfirmationModal';
import { Alert } from '../ui/Alert';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { CopyButton } from '../ui/CopyButton';
import { formatSecurityDateTime } from './formatDateTime';

const API_KEY_SCOPE_OPTIONS = [
  { value: '*', label: 'Full Access (*)' },
  ...ALL_PERMISSION_KEYS.map((key) => ({ value: key, label: key })),
];

const EXPIRATION_OPTIONS = [
  { value: '', label: 'Never expires' },
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
];

export interface ApiKeysSectionProps {
  apiKeys: ApiKey[];
  onApiKeyCreated: (apiKey: ApiKey) => void;
  onApiKeyRevoked: (keyId: string) => void;
}

export const ApiKeysSection: React.FC<ApiKeysSectionProps> = ({
  apiKeys,
  onApiKeyCreated,
  onApiKeyRevoked,
}) => {
  const { t } = useTranslation();
  const [showCreateKeyForm, setShowCreateKeyForm] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [newKeyScopes, setNewKeyScopes] = useState<string[]>([
    'console.read',
    'files.read',
  ]);
  const [newKeyExpiresDays, setNewKeyExpiresDays] = useState('90');
  const [createdPlaintextKey, setCreatedPlaintextKey] = useState<string | null>(
    null,
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [keyToRevoke, setKeyToRevoke] = useState<ApiKey | null>(null);

  const toggleKeyScope = (scope: string) => {
    setNewKeyScopes((prev) => {
      if (scope === '*') {
        return prev.includes('*') ? [] : ['*'];
      }
      const withoutWildcard = prev.filter((s) => s !== '*');
      return withoutWildcard.includes(scope)
        ? withoutWildcard.filter((s) => s !== scope)
        : [...withoutWildcard, scope];
    });
  };

  const handleCreateApiKey = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!newKeyName.trim()) {
      setError('API key name is required.');
      return;
    }
    if (newKeyScopes.length === 0) {
      setError('Select at least one scope.');
      return;
    }

    setBusy(true);
    setError('');
    try {
      const payload = {
        name: newKeyName.trim(),
        scopes: newKeyScopes,
        ...(newKeyExpiresDays
          ? { expires_in_days: Number(newKeyExpiresDays) }
          : {}),
      };
      const response = await api.createApiKey(payload);
      setCreatedPlaintextKey(response.data.key);
      if (response.data.api_key) {
        onApiKeyCreated(response.data.api_key);
      }
      setNewKeyName('');
      setShowCreateKeyForm(false);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to create API key.'));
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmRevokeKey = async () => {
    if (!keyToRevoke) return;
    setError('');
    try {
      await api.revokeApiKey(keyToRevoke.id);
      onApiKeyRevoked(keyToRevoke.id);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to revoke API key.'));
    } finally {
      setKeyToRevoke(null);
    }
  };

  return (
    <>
      <Card as="section" aria-labelledby="security-api-keys-heading">
        <div className="tw:mb-3 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:items-center tw:gap-2.5">
            <KeyRound size={20} className="tw:text-primary" />
            <h2 id="security-api-keys-heading" className="tw:m-0 tw:text-lg">
              {t('security.apiKeysTitle')}
            </h2>
          </div>
          {!showCreateKeyForm && (
            <Button
              onClick={() => {
                setShowCreateKeyForm(true);
                setError('');
              }}
            >
              <Plus size={16} />
              {t('security.createApiKey')}
            </Button>
          )}
        </div>

        {error && (
          <Alert variant="error" className="tw:mb-3">
            {error}
          </Alert>
        )}

        {createdPlaintextKey && (
          <div
            role="status"
            className="tw:mb-4 tw:rounded-xl tw:border tw:border-emerald-500/35 tw:bg-emerald-500/10 tw:p-4"
          >
            <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
              <strong className="tw:text-sm tw:text-emerald-200">
                New API Key Created — Copy It Now
              </strong>
              <Button
                variant="secondary"
                onClick={() => setCreatedPlaintextKey(null)}
                className="tw:px-2.5 tw:py-1 tw:text-xs"
              >
                Dismiss
              </Button>
            </div>
            <p className="tw:mt-1 tw:text-xs tw:text-emerald-100/80">
              For your security, this key will only be displayed once.
            </p>
            <div className="tw:mt-2.5 tw:flex tw:flex-wrap tw:items-center tw:gap-2">
              <code className="tw:max-w-full tw:overflow-x-auto tw:rounded-md tw:border tw:border-emerald-500/30 tw:bg-black/35 tw:px-3 tw:py-2 tw:font-mono tw:text-sm tw:text-white">
                {createdPlaintextKey}
              </code>
              <CopyButton text={createdPlaintextKey}>Copy Key</CopyButton>
            </div>
          </div>
        )}

        {showCreateKeyForm && (
          <form
            onSubmit={handleCreateApiKey}
            className="tw:mb-4 tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-black/25 tw:p-4"
          >
            <div className="tw:grid tw:grid-cols-2 tw:gap-3 tw:max-[640px]:grid-cols-1">
              <div>
                <label
                  htmlFor="api-key-name"
                  className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                >
                  Key Name
                </label>
                <input
                  id="api-key-name"
                  type="text"
                  placeholder="CI Deployments"
                  value={newKeyName}
                  onChange={(e) => setNewKeyName(e.target.value)}
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
                  required
                />
              </div>
              <div>
                <label
                  htmlFor="api-key-expiration"
                  className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                >
                  Expiration
                </label>
                <select
                  id="api-key-expiration"
                  value={newKeyExpiresDays}
                  onChange={(e) => setNewKeyExpiresDays(e.target.value)}
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
                >
                  {EXPIRATION_OPTIONS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div>
              <div className="tw:mb-2 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                Scopes
              </div>
              <div className="tw:flex tw:flex-wrap tw:gap-2">
                {API_KEY_SCOPE_OPTIONS.map((opt) => {
                  const selected = newKeyScopes.includes(opt.value);
                  return (
                    <button
                      key={opt.value}
                      type="button"
                      onClick={() => toggleKeyScope(opt.value)}
                      aria-pressed={selected}
                      className={`tw:cursor-pointer tw:rounded-md tw:border tw:px-2.5 tw:py-1 tw:font-mono tw:text-xs tw:transition-colors ${
                        selected
                          ? 'tw:border-primary tw:bg-primary/20 tw:text-white'
                          : 'tw:border-border tw:bg-bg-dark tw:text-text-muted tw:hover:text-white'
                      }`}
                    >
                      {opt.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="tw:flex tw:justify-end tw:gap-2">
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  setShowCreateKeyForm(false);
                  setError('');
                }}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? 'Creating...' : 'Generate Key'}
              </Button>
            </div>
          </form>
        )}

        {apiKeys.length === 0 ? (
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('security.noApiKeys')}
          </p>
        ) : (
          <div className="tw:overflow-x-auto">
            <table className="tw:w-full tw:table-auto tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-2.5 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:whitespace-nowrap tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-2.5 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>{t('common.name')}</th>
                  <th>{t('security.prefix')}</th>
                  <th>{t('security.scopes')}</th>
                  <th>{t('security.expires')}</th>
                  <th>{t('security.lastUsed')}</th>
                  <th className="tw:text-right">{t('common.action')}</th>
                </tr>
              </thead>
              <tbody>
                {apiKeys.map((apiKey) => (
                  <tr key={apiKey.id}>
                    <td className="tw:font-medium">{apiKey.name}</td>
                    <td className="tw:whitespace-nowrap">
                      <code className="tw:rounded tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-text-main">
                        {apiKey.prefix}...
                      </code>
                    </td>
                    <td>
                      <div className="tw:flex tw:flex-wrap tw:gap-1">
                        {(apiKey.scopes || []).map((scope) => (
                          <span
                            key={scope}
                            className="tw:rounded tw:bg-primary/15 tw:px-1.5 tw:py-0.5 tw:font-mono tw:text-[0.7rem] tw:text-primary"
                          >
                            {scope}
                          </span>
                        ))}
                      </div>
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatSecurityDateTime(apiKey.expires_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatSecurityDateTime(apiKey.last_used_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-right">
                      <button
                        type="button"
                        onClick={() => setKeyToRevoke(apiKey)}
                        className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1 tw:rounded-md tw:border tw:border-transparent tw:bg-transparent tw:px-2 tw:py-1 tw:text-xs tw:text-text-muted tw:transition-colors tw:hover:bg-red-500/15 tw:hover:text-danger"
                        title={`Revoke ${apiKey.name}`}
                      >
                        <Trash2 size={14} />
                        {t('security.revoke')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ConfirmationModal
        isOpen={!!keyToRevoke}
        onClose={() => setKeyToRevoke(null)}
        onConfirm={handleConfirmRevokeKey}
        title="Revoke API Key"
        message={`Revoke API key "${keyToRevoke?.name}"? Any scripts or integrations using it will stop working immediately.`}
        confirmText="Revoke Key"
        isDangerous={true}
      />
    </>
  );
};
