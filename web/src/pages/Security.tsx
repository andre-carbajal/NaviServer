import { Shield } from 'lucide-react';

import React, { useCallback, useEffect, useState } from 'react';

import { ActiveSessionsSection } from '../components/security/ActiveSessionsSection';
import { ApiKeysSection } from '../components/security/ApiKeysSection';
import { SshKeysSection } from '../components/security/SshKeysSection';
import { TwoFactorSection } from '../components/security/TwoFactorSection';
import { Alert } from '../components/ui/Alert';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import type {
  ActiveSession,
  ApiKey,
  TwoFactorStatus,
  UserSSHKey,
} from '../types';
import { getApiErrorMessage } from '../utils/apiError';

const SecurityPage: React.FC = () => {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [twoFactorStatus, setTwoFactorStatus] =
    useState<TwoFactorStatus | null>(null);
  const [sessions, setSessions] = useState<ActiveSession[]>([]);
  const [apiKeys, setApiKeys] = useState<ApiKey[]>([]);
  const [sshKeys, setSshKeys] = useState<UserSSHKey[]>([]);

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
        <Alert variant="error" className="tw:rounded-xl tw:p-4">
          {error}
        </Alert>
      )}

      <TwoFactorSection
        status={twoFactorStatus}
        onStatusChange={setTwoFactorStatus}
      />

      <ActiveSessionsSection
        sessions={sessions}
        onSessionRevoked={(sessionId) =>
          setSessions((prev) => prev.filter((s) => s.id !== sessionId))
        }
      />

      <ApiKeysSection
        apiKeys={apiKeys}
        onApiKeyCreated={(apiKey) => setApiKeys((prev) => [apiKey, ...prev])}
        onApiKeyRevoked={(keyId) =>
          setApiKeys((prev) => prev.filter((k) => k.id !== keyId))
        }
      />

      <SshKeysSection
        sshKeys={sshKeys}
        onSshKeyAdded={(sshKey) => setSshKeys((prev) => [sshKey, ...prev])}
        onSshKeyDeleted={(keyId) =>
          setSshKeys((prev) => prev.filter((k) => k.id !== keyId))
        }
      />
    </div>
  );
};

export default SecurityPage;
