import axios from 'axios';

import React, { useState } from 'react';

import { api } from '../../services/api';
import type { User } from '../../types';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';

interface Props {
  onClose: () => void;
  onCreated: (user: User) => void;
}

const CreateUserModal: React.FC<Props> = ({ onClose, onCreated }) => {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const usernameError = username.includes(' ')
    ? 'Username cannot contain spaces'
    : '';

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setError('');

    if (username.includes(' ')) {
      setError('Username cannot contain spaces');
      return;
    }

    setLoading(true);

    try {
      const response = await api.createUser({ username, password });
      onCreated(response.data);
    } catch (err) {
      if (axios.isAxiosError(err)) {
        setError(err.response?.data || 'Failed to create user');
      } else {
        setError('An unexpected error occurred');
      }
      setLoading(false);
    }
  };

  return (
    <Modal isOpen={true} onClose={onClose} title="Create New User">
      <div>
        {error && (
          <div className="tw:mb-4 tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-[var(--badge-red-text)]">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="tw:flex tw:flex-col tw:gap-4">
          <div>
            <label
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              htmlFor="create-user-username"
            >
              Username
            </label>
            <input
              id="create-user-username"
              type="text"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
            />
            {usernameError && (
              <div className="tw:mt-2 tw:rounded-lg tw:border tw:border-red-500/30 tw:bg-red-500/10 tw:px-3 tw:py-2 tw:text-xs tw:text-[var(--badge-red-text)]">
                {usernameError}
              </div>
            )}
          </div>
          <div>
            <label
              className="tw:mb-1.5 tw:block tw:text-xs tw:font-medium tw:text-text-muted"
              htmlFor="create-user-password"
            >
              Password
            </label>
            <input
              id="create-user-password"
              type="password"
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:px-3.5 tw:py-2.5 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </div>

          <div className="tw:mt-1 tw:flex tw:justify-end tw:gap-2.5 tw:border-t tw:border-border/60 tw:pt-4 tw:max-[640px]:flex-col tw:max-[640px]:[&_button]:w-full">
            <Button
              type="button"
              variant="secondary"
              onClick={onClose}
              disabled={loading}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={loading || !!usernameError}>
              {loading ? 'Creating...' : 'Create User'}
            </Button>
          </div>
        </form>
      </div>
    </Modal>
  );
};

export default CreateUserModal;
