import { AlertTriangle, Download, ShieldCheck, ShieldOff } from 'lucide-react';
import QRCode from 'qrcode';

import React, { useEffect, useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { TwoFactorSetupResponse, TwoFactorStatus } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import { Alert } from '../ui/Alert';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { CopyButton } from '../ui/CopyButton';

export interface TwoFactorSectionProps {
  status: TwoFactorStatus | null;
  onStatusChange: (status: TwoFactorStatus) => void;
}

export const TwoFactorSection: React.FC<TwoFactorSectionProps> = ({
  status,
  onStatusChange,
}) => {
  const { t } = useTranslation();
  const [setupData, setSetupData] = useState<TwoFactorSetupResponse | null>(
    null,
  );
  const [setupQrDataUrl, setSetupQrDataUrl] = useState<string | null>(null);
  const [enableCode, setEnableCode] = useState('');
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [showDisableForm, setShowDisableForm] = useState(false);
  const [disablePassword, setDisablePassword] = useState('');
  const [disableCode, setDisableCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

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

  const handleStart2FASetup = async () => {
    setBusy(true);
    setError('');
    try {
      const response = await api.setup2FA();
      setSetupData(response.data);
      setEnableCode('');
      setRecoveryCodes(null);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to initialize 2FA setup.'));
    } finally {
      setBusy(false);
    }
  };

  const handleEnable2FA = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!enableCode.trim()) return;
    setBusy(true);
    setError('');
    try {
      const response = await api.enable2FA(enableCode.trim());
      setRecoveryCodes(response.data.recovery_codes || []);
      setSetupData(null);
      setEnableCode('');
      const statusRes = await api.get2FAStatus();
      onStatusChange(statusRes.data);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Invalid code. Could not enable 2FA.'));
    } finally {
      setBusy(false);
    }
  };

  const handleDisable2FA = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api.disable2FA(disablePassword, disableCode.trim());
      setShowDisableForm(false);
      setDisablePassword('');
      setDisableCode('');
      setRecoveryCodes(null);
      const statusRes = await api.get2FAStatus();
      onStatusChange(statusRes.data);
    } catch (err) {
      setError(
        getApiErrorMessage(err, 'Failed to disable 2FA. Check credentials.'),
      );
    } finally {
      setBusy(false);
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

  return (
    <Card as="section" aria-labelledby="security-2fa-heading">
      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
        <div className="tw:flex tw:items-center tw:gap-2.5">
          {status?.enabled ? (
            <ShieldCheck size={20} className="tw:text-emerald-400" />
          ) : (
            <ShieldOff size={20} className="tw:text-text-muted" />
          )}
          <h2 id="security-2fa-heading" className="tw:m-0 tw:text-lg">
            {t('security.twoFactorTitle')}
          </h2>
          <span
            className={`tw:rounded-full tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-semibold ${
              status?.enabled
                ? 'tw:bg-emerald-500/15 tw:text-[var(--badge-emerald-text)]'
                : 'tw:bg-[var(--bg-elevated)] tw:text-text-muted'
            }`}
          >
            {status?.enabled ? t('common.enabled') : t('common.disabled')}
          </span>
        </div>

        {!status?.enabled && !setupData && (
          <Button onClick={handleStart2FASetup} disabled={busy}>
            {t('security.enable2FA')}
          </Button>
        )}
        {status?.enabled && !showDisableForm && (
          <Button
            variant="danger"
            onClick={() => {
              setShowDisableForm(true);
              setError('');
            }}
          >
            {t('security.disable2FA')}
          </Button>
        )}
      </div>

      <p className="tw:mt-2 tw:text-sm tw:text-text-muted">
        {t('security.twoFactorDescription')}
        {status?.enabled && (
          <span className="tw:ml-2 tw:text-text-main">
            {t('security.recoveryCodesRemaining')}{' '}
            <strong>{status.recovery_codes_remaining}</strong>
          </span>
        )}
      </p>

      {error && (
        <Alert variant="error" className="tw:mt-3">
          {error}
        </Alert>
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
            <Button type="submit" disabled={busy || !enableCode.trim()}>
              {busy ? t('security.enabling') : t('security.verifyAndEnable')}
            </Button>
            <Button
              type="button"
              variant="secondary"
              onClick={() => {
                setSetupData(null);
                setEnableCode('');
                setError('');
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
            Each recovery code can only be used once. Store them in a safe place
            — they will not be shown again.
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
                setError('');
              }}
            >
              Cancel
            </Button>
            <Button type="submit" variant="danger" disabled={busy}>
              {busy ? 'Disabling...' : 'Confirm Disable 2FA'}
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
};
