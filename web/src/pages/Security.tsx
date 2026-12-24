import {
  AlertTriangle,
  Download,
  KeyRound,
  Laptop,
  Plus,
  Shield,
  ShieldCheck,
  ShieldOff,
  Terminal,
  Trash2,
} from 'lucide-react';
import QRCode from 'qrcode';

import React, { useCallback, useEffect, useState } from 'react';

import ConfirmationModal from '../components/ConfirmationModal';
import { Button } from '../components/ui/Button';
import { CopyButton } from '../components/ui/CopyButton';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import type {
  ActiveSession,
  ApiKey,
  TwoFactorSetupResponse,
  TwoFactorStatus,
  UserSSHKey,
} from '../types';
import { getApiErrorMessage } from '../utils/apiError';
import { ALL_PERMISSION_KEYS } from '../utils/permissions';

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

const formatDateTime = (value?: string | null) => {
  if (!value) return 'Never';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
};

const SecurityPage: React.FC = () => {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // 2FA state
  const [twoFactorStatus, setTwoFactorStatus] =
    useState<TwoFactorStatus | null>(null);
  const [setupData, setSetupData] = useState<TwoFactorSetupResponse | null>(
    null,
  );
  const [setupQrDataUrl, setSetupQrDataUrl] = useState<string | null>(null);
  const [enableCode, setEnableCode] = useState('');

  useEffect(() => {
    let cancelled = false;
    if (!setupData?.otpauth_url) {
      setSetupQrDataUrl(null);
      return;
    }
    QRCode.toDataURL(setupData.otpauth_url, {
      width: 176,
      margin: 2,
      color: { dark: '#0f172a', light: '#ffffff' },
    })
      .then((url) => {
        if (!cancelled) setSetupQrDataUrl(url);
      })
      .catch(() => {
        if (!cancelled) setSetupQrDataUrl(null);
      });
    return () => {
      cancelled = true;
    };
  }, [setupData?.otpauth_url]);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [showDisableForm, setShowDisableForm] = useState(false);
  const [disablePassword, setDisablePassword] = useState('');
  const [disableCode, setDisableCode] = useState('');
  const [twoFactorBusy, setTwoFactorBusy] = useState(false);
  const [twoFactorError, setTwoFactorError] = useState('');

  // Sessions state
  const [sessions, setSessions] = useState<ActiveSession[]>([]);
  const [sessionToRevoke, setSessionToRevoke] = useState<ActiveSession | null>(
    null,
  );
  const [sessionsError, setSessionsError] = useState('');

  // API Keys state
  const [apiKeys, setApiKeys] = useState<ApiKey[]>([]);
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
  const [apiKeyBusy, setApiKeyBusy] = useState(false);
  const [apiKeyError, setApiKeyError] = useState('');
  const [keyToRevoke, setKeyToRevoke] = useState<ApiKey | null>(null);

  // SSH Keys (for SFTP) state
  const [sshKeys, setSshKeys] = useState<UserSSHKey[]>([]);
  const [showAddSSHKeyForm, setShowAddSSHKeyForm] = useState(false);
  const [newSSHKeyName, setNewSSHKeyName] = useState('');
  const [newSSHPublicKey, setNewSSHPublicKey] = useState('');
  const [sshKeyBusy, setSshKeyBusy] = useState(false);
  const [sshKeyError, setSshKeyError] = useState('');
  const [sshKeyToDelete, setSshKeyToDelete] = useState<UserSSHKey | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [statusRes, sessionsRes, keysRes, sshKeysRes] = await Promise.all([
        api.get2FAStatus(),
        api.listSessions(),
        api.listApiKeys(),
        api.listSSHKeys
          ? api.listSSHKeys().catch(() => ({ data: { ssh_keys: [] } }))
          : Promise.resolve({ data: { ssh_keys: [] } }),
      ]);
      setTwoFactorStatus(statusRes.data);
      setSessions(Array.isArray(sessionsRes.data) ? sessionsRes.data : []);
      setApiKeys(Array.isArray(keysRes.data) ? keysRes.data : []);
      setSshKeys(
        Array.isArray(sshKeysRes.data?.ssh_keys)
          ? sshKeysRes.data.ssh_keys
          : [],
      );
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to load security settings.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleStart2FASetup = async () => {
    setTwoFactorBusy(true);
    setTwoFactorError('');
    try {
      const response = await api.setup2FA();
      setSetupData(response.data);
      setEnableCode('');
      setRecoveryCodes(null);
    } catch (err) {
      setTwoFactorError(
        getApiErrorMessage(err, 'Failed to initialize 2FA setup.'),
      );
    } finally {
      setTwoFactorBusy(false);
    }
  };

  const handleEnable2FA = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!enableCode.trim()) return;
    setTwoFactorBusy(true);
    setTwoFactorError('');
    try {
      const response = await api.enable2FA(enableCode.trim());
      setRecoveryCodes(response.data.recovery_codes || []);
      setSetupData(null);
      setEnableCode('');
      const statusRes = await api.get2FAStatus();
      setTwoFactorStatus(statusRes.data);
    } catch (err) {
      setTwoFactorError(
        getApiErrorMessage(err, 'Invalid code. Could not enable 2FA.'),
      );
    } finally {
      setTwoFactorBusy(false);
    }
  };

  const handleDisable2FA = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setTwoFactorBusy(true);
    setTwoFactorError('');
    try {
      await api.disable2FA(disablePassword, disableCode.trim());
      setShowDisableForm(false);
      setDisablePassword('');
      setDisableCode('');
      setRecoveryCodes(null);
      const statusRes = await api.get2FAStatus();
      setTwoFactorStatus(statusRes.data);
    } catch (err) {
      setTwoFactorError(
        getApiErrorMessage(err, 'Failed to disable 2FA. Check credentials.'),
      );
    } finally {
      setTwoFactorBusy(false);
    }
  };

  const handleConfirmRevokeSession = async () => {
    if (!sessionToRevoke) return;
    setSessionsError('');
    try {
      await api.revokeSession(sessionToRevoke.id);
      setSessions((prev) => prev.filter((s) => s.id !== sessionToRevoke.id));
    } catch (err) {
      setSessionsError(getApiErrorMessage(err, 'Failed to revoke session.'));
    } finally {
      setSessionToRevoke(null);
    }
  };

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
      setApiKeyError('API key name is required.');
      return;
    }
    if (newKeyScopes.length === 0) {
      setApiKeyError('Select at least one scope.');
      return;
    }

    setApiKeyBusy(true);
    setApiKeyError('');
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
        setApiKeys((prev) => [response.data.api_key, ...prev]);
      }
      setNewKeyName('');
      setShowCreateKeyForm(false);
    } catch (err) {
      setApiKeyError(getApiErrorMessage(err, 'Failed to create API key.'));
    } finally {
      setApiKeyBusy(false);
    }
  };

  const handleConfirmRevokeKey = async () => {
    if (!keyToRevoke) return;
    setApiKeyError('');
    try {
      await api.revokeApiKey(keyToRevoke.id);
      setApiKeys((prev) => prev.filter((k) => k.id !== keyToRevoke.id));
    } catch (err) {
      setApiKeyError(getApiErrorMessage(err, 'Failed to revoke API key.'));
    } finally {
      setKeyToRevoke(null);
    }
  };

  const handleAddSSHKey = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const trimmedName = newSSHKeyName.trim();
    const trimmedPublicKey = newSSHPublicKey.trim();
    if (!trimmedName) {
      setSshKeyError('SSH key name is required.');
      return;
    }
    if (!trimmedPublicKey) {
      setSshKeyError('OpenSSH public key is required.');
      return;
    }

    setSshKeyBusy(true);
    setSshKeyError('');
    try {
      const response = await api.createSSHKey({
        name: trimmedName,
        public_key: trimmedPublicKey,
      });
      if (response.data?.ssh_key) {
        setSshKeys((prev) => [response.data.ssh_key, ...prev]);
      }
      setNewSSHKeyName('');
      setNewSSHPublicKey('');
      setShowAddSSHKeyForm(false);
    } catch (err) {
      setSshKeyError(getApiErrorMessage(err, 'Failed to add SSH key.'));
    } finally {
      setSshKeyBusy(false);
    }
  };

  const handleConfirmDeleteSSHKey = async () => {
    if (!sshKeyToDelete) return;
    setSshKeyError('');
    try {
      await api.deleteSSHKey(sshKeyToDelete.id);
      setSshKeys((prev) => prev.filter((k) => k.id !== sshKeyToDelete.id));
    } catch (err) {
      setSshKeyError(getApiErrorMessage(err, 'Failed to delete SSH key.'));
    } finally {
      setSshKeyToDelete(null);
    }
  };

  const handleDownloadRecoveryCodes = () => {
    if (!recoveryCodes || recoveryCodes.length === 0) return;
    const content = [
      'NaviServer Two-Factor Authentication Recovery Codes',
      '===================================================',
      'Each code can only be used once. Keep this file in a safe place.',
      '',
      ...recoveryCodes,
      '',
    ].join('\n');
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'naviserver-recovery-codes.txt';
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  if (loading) {
    return <div>{t('security.loading')}</div>;
  }

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:items-center tw:gap-3">
        <Shield size={26} className="tw:text-primary" />
        <h1 className="tw:m-0">{t('security.title')}</h1>
      </div>

      {error && (
        <div
          role="alert"
          className="tw:rounded-xl tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-4 tw:text-sm tw:text-red-300"
        >
          {error}
        </div>
      )}

      {/* Two-Factor Authentication */}
      <section
        aria-labelledby="security-2fa-heading"
        className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
      >
        <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:items-center tw:gap-2.5">
            {twoFactorStatus?.enabled ? (
              <ShieldCheck size={20} className="tw:text-emerald-400" />
            ) : (
              <ShieldOff size={20} className="tw:text-text-muted" />
            )}
            <h2 id="security-2fa-heading" className="tw:m-0 tw:text-lg">
              {t('security.twoFactorTitle')}
            </h2>
            <span
              className={`tw:rounded-full tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold ${
                twoFactorStatus?.enabled
                  ? 'tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)]'
                  : 'tw:bg-[var(--bg-elevated)] tw:text-text-muted'
              }`}
            >
              {twoFactorStatus?.enabled
                ? t('common.enabled')
                : t('common.disabled')}
            </span>
          </div>

          {!twoFactorStatus?.enabled && !setupData && (
            <Button onClick={handleStart2FASetup} disabled={twoFactorBusy}>
              {t('security.enable2FA')}
            </Button>
          )}
          {twoFactorStatus?.enabled && !showDisableForm && (
            <Button
              variant="danger"
              onClick={() => {
                setShowDisableForm(true);
                setTwoFactorError('');
              }}
            >
              {t('security.disable2FA')}
            </Button>
          )}
        </div>

        <p className="tw:mt-2 tw:text-sm tw:text-text-muted">
          {t('security.twoFactorDescription')}
          {twoFactorStatus?.enabled && (
            <span className="tw:ml-2 tw:text-text-main">
              {t('security.recoveryCodesRemaining')}{' '}
              <strong>{twoFactorStatus.recovery_codes_remaining}</strong>
            </span>
          )}
        </p>

        {twoFactorError && (
          <div
            role="alert"
            className="tw:mt-3 tw:rounded-lg tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-3 tw:text-sm tw:text-red-300"
          >
            {twoFactorError}
          </div>
        )}

        {setupData && (
          <div className="tw:mt-4 tw:flex tw:flex-col tw:gap-4 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-4">
            <div className="tw:flex tw:flex-col tw:gap-4 tw:sm:flex-row tw:sm:items-start">
              {setupQrDataUrl && (
                <div className="tw:shrink-0 tw:self-start tw:rounded-xl tw:border tw:border-border tw:bg-white tw:p-2">
                  <img
                    src={setupQrDataUrl}
                    alt="2FA QR Code"
                    width={168}
                    height={168}
                    className="tw:block tw:h-[168px] tw:w-[168px]"
                  />
                </div>
              )}
              <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-3">
                <div>
                  <div className="tw:mb-1.5 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                    {t('security.stepAddSecret')}
                  </div>
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                    <code className="tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:font-mono tw:text-sm tw:text-text-main">
                      {setupData.secret}
                    </code>
                    <CopyButton text={setupData.secret}>
                      {t('security.copySecret')}
                    </CopyButton>
                  </div>
                </div>

                <div>
                  <div className="tw:mb-1.5 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                    {t('security.otpauthUri')}
                  </div>
                  <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                    <code className="tw:max-w-full tw:overflow-x-auto tw:rounded-md tw:border tw:border-border tw:bg-[var(--bg-input)] tw:px-3 tw:py-2 tw:font-mono tw:text-xs tw:text-text-muted">
                      {setupData.otpauth_url}
                    </code>
                    <CopyButton text={setupData.otpauth_url}>
                      {t('security.copyUri')}
                    </CopyButton>
                  </div>
                </div>
              </div>
            </div>

            <form
              onSubmit={handleEnable2FA}
              className="tw:flex tw:flex-wrap tw:items-end tw:gap-3"
            >
              <div className="tw:min-w-[220px] tw:flex-1">
                <label
                  htmlFor="security-2fa-verify-code"
                  className="tw:mb-1.5 tw:block tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase"
                >
                  {t('security.stepVerifyCode')}
                </label>
                <input
                  id="security-2fa-verify-code"
                  type="text"
                  inputMode="numeric"
                  placeholder="123456"
                  value={enableCode}
                  onChange={(e) => setEnableCode(e.target.value)}
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:font-mono tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary"
                  required
                />
              </div>
              <Button
                type="submit"
                disabled={twoFactorBusy || !enableCode.trim()}
              >
                {twoFactorBusy
                  ? t('security.enabling')
                  : t('security.verifyAndEnable')}
              </Button>
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  setSetupData(null);
                  setEnableCode('');
                  setTwoFactorError('');
                }}
              >
                {t('common.cancel')}
              </Button>
            </form>
          </div>
        )}

        {recoveryCodes && recoveryCodes.length > 0 && (
          <div
            role="status"
            className="tw:mt-4 tw:rounded-xl tw:border tw:border-amber-500/35 tw:bg-amber-500/10 tw:p-4"
          >
            <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-2">
              <div className="tw:flex tw:items-center tw:gap-2 tw:font-semibold tw:text-amber-200">
                <AlertTriangle size={18} />
                Save Your Recovery Codes
              </div>
              <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                <CopyButton text={recoveryCodes.join('\n')}>
                  {t('security.copyAll')}
                </CopyButton>
                <Button
                  type="button"
                  variant="secondary"
                  onClick={handleDownloadRecoveryCodes}
                >
                  <Download size={15} />
                  {t('security.downloadCodes')}
                </Button>
                <Button
                  variant="secondary"
                  onClick={() => setRecoveryCodes(null)}
                >
                  {t('common.done')}
                </Button>
              </div>
            </div>
            <p className="tw:mt-1.5 tw:text-xs tw:text-amber-100/80">
              Each recovery code can only be used once. Store them in a safe
              place — they will not be shown again.
            </p>
            <div className="tw:mt-3 tw:grid tw:grid-cols-2 tw:gap-2 tw:sm:grid-cols-4">
              {recoveryCodes.map((code) => (
                <code
                  key={code}
                  className="tw:rounded-md tw:border tw:border-amber-500/25 tw:bg-black/30 tw:px-2.5 tw:py-1.5 tw:text-center tw:font-mono tw:text-sm tw:text-white"
                >
                  {code}
                </code>
              ))}
            </div>
          </div>
        )}

        {showDisableForm && (
          <form
            onSubmit={handleDisable2FA}
            className="tw:mt-4 tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-red-500/25 tw:bg-black/25 tw:p-4"
          >
            <div className="tw:grid tw:grid-cols-2 tw:gap-3 tw:max-[640px]:grid-cols-1">
              <div>
                <label
                  htmlFor="disable-2fa-password"
                  className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                >
                  Current Password
                </label>
                <input
                  id="disable-2fa-password"
                  type="password"
                  value={disablePassword}
                  onChange={(e) => setDisablePassword(e.target.value)}
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
                  required
                />
              </div>
              <div>
                <label
                  htmlFor="disable-2fa-code"
                  className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
                >
                  6-digit TOTP or Recovery Code
                </label>
                <input
                  id="disable-2fa-code"
                  type="text"
                  value={disableCode}
                  onChange={(e) => setDisableCode(e.target.value)}
                  className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-border tw:bg-bg-dark tw:px-3.5 tw:py-2.5 tw:font-mono tw:text-sm tw:text-white tw:outline-none tw:focus:border-primary"
                  required
                />
              </div>
            </div>
            <div className="tw:flex tw:justify-end tw:gap-2">
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  setShowDisableForm(false);
                  setDisablePassword('');
                  setDisableCode('');
                  setTwoFactorError('');
                }}
              >
                Cancel
              </Button>
              <Button type="submit" variant="danger" disabled={twoFactorBusy}>
                {twoFactorBusy ? 'Disabling...' : 'Confirm Disable 2FA'}
              </Button>
            </div>
          </form>
        )}
      </section>

      {/* Active Sessions */}
      <section
        aria-labelledby="security-sessions-heading"
        className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
      >
        <div className="tw:mb-3 tw:flex tw:items-center tw:gap-2.5">
          <Laptop size={20} className="tw:text-primary" />
          <h2 id="security-sessions-heading" className="tw:m-0 tw:text-lg">
            {t('security.activeSessionsTitle')}
          </h2>
        </div>

        {sessionsError && (
          <div
            role="alert"
            className="tw:mb-3 tw:rounded-lg tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-3 tw:text-sm tw:text-red-300"
          >
            {sessionsError}
          </div>
        )}

        {sessions.length === 0 ? (
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('security.noActiveSessions')}
          </p>
        ) : (
          <div className="tw:overflow-x-auto">
            <table className="tw:w-full tw:table-auto tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-2.5 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:whitespace-nowrap tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-2.5 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>{t('security.deviceUserAgent')}</th>
                  <th>{t('security.ipAddress')}</th>
                  <th>{t('security.created')}</th>
                  <th>{t('security.lastUsed')}</th>
                  <th className="tw:text-right">{t('common.action')}</th>
                </tr>
              </thead>
              <tbody>
                {sessions.map((session) => (
                  <tr key={session.id}>
                    <td className="tw:max-w-[220px]">
                      <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                        <span
                          className="tw:min-w-0 tw:truncate"
                          title={
                            session.user_agent || t('security.unknownDevice')
                          }
                        >
                          {session.user_agent || t('security.unknownDevice')}
                        </span>
                        {session.current && (
                          <span className="tw:shrink-0 tw:rounded-full tw:bg-primary/20 tw:px-2 tw:py-0.5 tw:text-[0.7rem] tw:font-semibold tw:text-primary">
                            {t('security.current')}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="tw:whitespace-nowrap tw:font-mono tw:text-xs">
                      {session.ip_address || '-'}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatDateTime(session.created_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatDateTime(session.last_used_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-right">
                      {session.current ? (
                        <span className="tw:text-xs tw:text-text-muted">
                          {t('security.activeNow')}
                        </span>
                      ) : (
                        <Button
                          variant="danger"
                          onClick={() => setSessionToRevoke(session)}
                          className="tw:px-2.5 tw:py-1 tw:text-xs"
                        >
                          {t('security.revoke')}
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Personal API Keys */}
      <section
        aria-labelledby="security-api-keys-heading"
        className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
      >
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
                setApiKeyError('');
              }}
            >
              <Plus size={16} />
              {t('security.createApiKey')}
            </Button>
          )}
        </div>

        {apiKeyError && (
          <div
            role="alert"
            className="tw:mb-3 tw:rounded-lg tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-3 tw:text-sm tw:text-red-300"
          >
            {apiKeyError}
          </div>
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
                  setApiKeyError('');
                }}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={apiKeyBusy}>
                {apiKeyBusy ? 'Creating...' : 'Generate Key'}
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
                      {formatDateTime(apiKey.expires_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatDateTime(apiKey.last_used_at)}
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
      </section>

      {/* SSH Keys (for SFTP) */}
      <section
        aria-labelledby="security-ssh-keys-heading"
        className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5"
      >
        <div className="tw:mb-3 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:items-center tw:gap-2.5">
            <Terminal size={20} className="tw:text-primary" />
            <h2 id="security-ssh-keys-heading" className="tw:m-0 tw:text-lg">
              {t('security.sshKeysTitle')}
            </h2>
          </div>
          {!showAddSSHKeyForm && (
            <Button
              onClick={() => {
                setShowAddSSHKeyForm(true);
                setSshKeyError('');
              }}
            >
              <Plus size={16} />
              {t('security.addSshKey')}
            </Button>
          )}
        </div>

        <p className="tw:mt-0 tw:mb-3 tw:text-sm tw:text-text-muted">
          {t('security.sshKeysDescription')}
        </p>

        {sshKeyError && (
          <div
            role="alert"
            className="tw:mb-3 tw:rounded-lg tw:border tw:border-red-500/25 tw:bg-red-500/10 tw:p-3 tw:text-sm tw:text-[var(--badge-red-text)]"
          >
            {sshKeyError}
          </div>
        )}

        {showAddSSHKeyForm && (
          <form
            onSubmit={handleAddSSHKey}
            className="tw:mb-4 tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:p-4"
          >
            <div>
              <label
                htmlFor="ssh-key-name"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                {t('security.keyName')}
              </label>
              <input
                id="ssh-key-name"
                type="text"
                placeholder="Work Laptop"
                value={newSSHKeyName}
                onChange={(e) => setNewSSHKeyName(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main tw:outline-none tw:focus:border-primary"
                required
              />
            </div>

            <div>
              <label
                htmlFor="ssh-key-public-key"
                className="tw:mb-1 tw:block tw:text-xs tw:text-text-muted"
              >
                {t('security.openSshPublicKey')}
              </label>
              <textarea
                id="ssh-key-public-key"
                rows={3}
                placeholder="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA... user@host"
                value={newSSHPublicKey}
                onChange={(e) => setNewSSHPublicKey(e.target.value)}
                className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:font-mono tw:text-xs tw:text-text-main tw:outline-none tw:focus:border-primary"
                required
              />
            </div>

            <div className="tw:flex tw:justify-end tw:gap-2">
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  setShowAddSSHKeyForm(false);
                  setSshKeyError('');
                }}
              >
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={sshKeyBusy}>
                {sshKeyBusy ? t('security.adding') : t('security.saveSshKey')}
              </Button>
            </div>
          </form>
        )}

        {sshKeys.length === 0 ? (
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('security.noSshKeys')}
          </p>
        ) : (
          <div className="tw:overflow-x-auto">
            <table className="tw:w-full tw:table-auto tw:border-collapse tw:text-sm tw:[&_th]:border-b tw:[&_th]:border-border tw:[&_th]:px-2.5 tw:[&_th]:py-2 tw:[&_th]:text-left tw:[&_th]:text-xs tw:[&_th]:font-semibold tw:[&_th]:whitespace-nowrap tw:[&_th]:text-text-muted tw:[&_th]:uppercase tw:[&_td]:border-b tw:[&_td]:border-border tw:[&_td]:px-2.5 tw:[&_td]:py-2.5 tw:[&_tr:last-child_td]:border-b-0">
              <thead>
                <tr>
                  <th>{t('common.name')}</th>
                  <th>{t('security.fingerprint')}</th>
                  <th>{t('security.lastUsed')}</th>
                  <th>{t('security.added')}</th>
                  <th className="tw:text-right">{t('common.action')}</th>
                </tr>
              </thead>
              <tbody>
                {sshKeys.map((sshKey) => (
                  <tr key={sshKey.id}>
                    <td className="tw:max-w-[140px] tw:truncate tw:font-medium">
                      {sshKey.name}
                    </td>
                    <td className="tw:max-w-[260px]">
                      <code
                        className="tw:block tw:truncate tw:break-all tw:rounded tw:bg-[var(--bg-elevated)] tw:px-2 tw:py-0.5 tw:font-mono tw:text-xs tw:text-text-main"
                        title={sshKey.fingerprint}
                      >
                        {sshKey.fingerprint}
                      </code>
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatDateTime(sshKey.last_used_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatDateTime(sshKey.created_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-right">
                      <button
                        type="button"
                        onClick={() => setSshKeyToDelete(sshKey)}
                        className="tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1 tw:rounded-md tw:border tw:border-transparent tw:bg-transparent tw:px-2 tw:py-1 tw:text-xs tw:text-text-muted tw:transition-colors tw:hover:bg-red-500/15 tw:hover:text-danger"
                        title={`Delete ${sshKey.name}`}
                      >
                        <Trash2 size={14} />
                        {t('common.delete')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <ConfirmationModal
        isOpen={!!sessionToRevoke}
        onClose={() => setSessionToRevoke(null)}
        onConfirm={handleConfirmRevokeSession}
        title="Revoke Session"
        message={`Revoke the session from "${sessionToRevoke?.ip_address || 'unknown IP'}"? That device will be signed out immediately.`}
        confirmText="Revoke Session"
        isDangerous={true}
      />

      <ConfirmationModal
        isOpen={!!keyToRevoke}
        onClose={() => setKeyToRevoke(null)}
        onConfirm={handleConfirmRevokeKey}
        title="Revoke API Key"
        message={`Revoke API key "${keyToRevoke?.name}"? Any scripts or integrations using it will stop working immediately.`}
        confirmText="Revoke Key"
        isDangerous={true}
      />

      <ConfirmationModal
        isOpen={!!sshKeyToDelete}
        onClose={() => setSshKeyToDelete(null)}
        onConfirm={handleConfirmDeleteSSHKey}
        title="Delete SSH Key"
        message={`Delete SSH key "${sshKeyToDelete?.name}"? SFTP clients using this key will no longer be able to authenticate.`}
        confirmText="Delete SSH Key"
        isDangerous={true}
      />
    </div>
  );
};

export default SecurityPage;
