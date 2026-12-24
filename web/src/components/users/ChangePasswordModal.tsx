import axios from 'axios';
import { Lock } from 'lucide-react';

import React, { useState } from 'react';

import { api } from '../../services/api';
import type { User } from '../../types';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';

interface Props {
  user: User;
  onClose: () => void;
}

const ChangePasswordModal: React.FC<Props> = ({ user, onClose }) => {
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    if (!password) {
      setError('Password cannot be empty');
      return;
    }
    if (password !== confirmPassword) {
      setError('Passwords do not match');
      return;
    }

    setSaving(true);
    setError('');

    try {
      await api.updatePassword(user.id, password);
      onClose();
    } catch (err) {
      if (axios.isAxiosError(err)) {
        setError(err.response?.data || 'Failed to update password');
      } else {
        setError('An unexpected error occurred');
      }
      setSaving(false);
    }
  };

  return (
    <Modal
      isOpen
      onClose={onClose}
      contentClassName="tw:max-w-[440px]!"
      title={
        <span className="tw:flex tw:items-center tw:gap-2.5">
          <Lock size={18} className="tw:text-primary" />
          <span>Change Password</span>
        </span>
      }
    >
      <div className="tw:flex tw:flex-col tw:gap-4">
        <p className="tw:m-0 tw:text-sm tw:text-text-muted">
          Changing password for{' '}
          <strong className="tw:text-text-main">{user.username}</strong>
        </p>

        {error && (
          <div className="tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-[var(--badge-red-text)]">
            {error}
          </div>
        )}

        <div>
          <label
            className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            htmlFor="change-password-new"
          >
            New Password
          </label>
          <input
            id="change-password-new"
            type="password"
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Enter new password"
          />
        </div>

        <div>
          <label
            className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
            htmlFor="change-password-confirm"
          >
            Confirm Password
          </label>
          <input
            id="change-password-confirm"
            type="password"
            className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            placeholder="Confirm new password"
          />
        </div>
        <div className="tw:mt-1 tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
          <Button variant="secondary" onClick={onClose} disabled={saving}>
            Cancel
          </Button>
          <Button onClick={handleSave} disabled={saving}>
            {saving ? 'Updating...' : 'Update Password'}
          </Button>
        </div>
      </div>
    </Modal>
  );
};

export default ChangePasswordModal;
