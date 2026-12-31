import { Plus, Terminal, Trash2 } from 'lucide-react';

import React, { useState } from 'react';

import { useTranslation } from '../../i18n';
import { api } from '../../services/api';
import type { UserSSHKey } from '../../types';
import { getApiErrorMessage } from '../../utils/apiError';
import ConfirmationModal from '../ConfirmationModal';
import { Alert } from '../ui/Alert';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';
import { formatSecurityDateTime } from './formatDateTime';

export interface SshKeysSectionProps {
  sshKeys: UserSSHKey[];
  onSshKeyAdded: (sshKey: UserSSHKey) => void;
  onSshKeyDeleted: (keyId: string) => void;
}

export const SshKeysSection: React.FC<SshKeysSectionProps> = ({
  sshKeys,
  onSshKeyAdded,
  onSshKeyDeleted,
}) => {
  const { t } = useTranslation();
  const [showAddSSHKeyForm, setShowAddSSHKeyForm] = useState(false);
  const [newSSHKeyName, setNewSSHKeyName] = useState('');
  const [newSSHPublicKey, setNewSSHPublicKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [sshKeyToDelete, setSshKeyToDelete] = useState<UserSSHKey | null>(null);

  const handleAddSSHKey = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const trimmedName = newSSHKeyName.trim();
    const trimmedPublicKey = newSSHPublicKey.trim();
    if (!trimmedName) {
      setError('SSH key name is required.');
      return;
    }
    if (!trimmedPublicKey) {
      setError('OpenSSH public key is required.');
      return;
    }

    setBusy(true);
    setError('');
    try {
      const response = await api.createSSHKey({
        name: trimmedName,
        public_key: trimmedPublicKey,
      });
      if (response.data?.ssh_key) {
        onSshKeyAdded(response.data.ssh_key);
      }
      setNewSSHKeyName('');
      setNewSSHPublicKey('');
      setShowAddSSHKeyForm(false);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to add SSH key.'));
    } finally {
      setBusy(false);
    }
  };

  const handleConfirmDeleteSSHKey = async () => {
    if (!sshKeyToDelete) return;
    setError('');
    try {
      await api.deleteSSHKey(sshKeyToDelete.id);
      onSshKeyDeleted(sshKeyToDelete.id);
    } catch (err) {
      setError(getApiErrorMessage(err, 'Failed to delete SSH key.'));
    } finally {
      setSshKeyToDelete(null);
    }
  };

  return (
    <>
      <Card as="section" aria-labelledby="security-ssh-keys-heading">
        <div className="tw:mb-3 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:flex tw:items-center tw:gap-2.5">
            <Terminal size={20} className="tw:shrink-0 tw:text-primary" />
            <h2
              id="security-ssh-keys-heading"
              className="tw:m-0 tw:text-lg tw:font-semibold"
            >
              {t('security.sshKeysTitle')}
            </h2>
          </div>
          {!showAddSSHKeyForm && (
            <Button
              onClick={() => {
                setShowAddSSHKeyForm(true);
                setError('');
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

        {error && (
          <Alert variant="error" className="tw:mb-3">
            {error}
          </Alert>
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
                  setError('');
                }}
              >
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? t('security.adding') : t('security.saveSshKey')}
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
                      {formatSecurityDateTime(sshKey.last_used_at)}
                    </td>
                    <td className="tw:whitespace-nowrap tw:text-xs tw:text-text-muted">
                      {formatSecurityDateTime(sshKey.created_at)}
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
      </Card>

      <ConfirmationModal
        isOpen={!!sshKeyToDelete}
        onClose={() => setSshKeyToDelete(null)}
        onConfirm={handleConfirmDeleteSSHKey}
        title="Delete SSH Key"
        message={`Delete SSH key "${sshKeyToDelete?.name}"? SFTP clients using this key will no longer be able to authenticate.`}
        confirmText="Delete SSH Key"
        isDangerous={true}
      />
    </>
  );
};
