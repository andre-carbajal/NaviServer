import {
  Key,
  Lock,
  Search,
  Shield,
  ShieldCheck,
  Trash2,
  User as UserIcon,
  UserPlus,
  Users as UsersIcon,
} from 'lucide-react';

import React, { useCallback, useEffect, useMemo, useState } from 'react';

import ConfirmationModal from '../components/ConfirmationModal';
import { Button } from '../components/ui/Button';
import ChangePasswordModal from '../components/users/ChangePasswordModal';
import CreateUserModal from '../components/users/CreateUserModal';
import PermissionsModal from '../components/users/PermissionsModal';
import { useAuth } from '../context/AuthContext';
import { useModalDialog } from '../hooks/useModalDialog';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import type { User } from '../types';

type RoleFilter = 'all' | 'admin' | 'user';

const UsersPage: React.FC = () => {
  const { user: currentUser } = useAuth();
  const { t } = useTranslation();
  const { showAlert, modalDialog } = useModalDialog();
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [editingPermissionsUser, setEditingPermissionsUser] =
    useState<User | null>(null);
  const [changingPasswordUser, setChangingPasswordUser] = useState<User | null>(
    null,
  );
  const [userToDelete, setUserToDelete] = useState<User | null>(null);

  const fetchUsers = useCallback(async () => {
    try {
      const response = await api.listUsers();
      setUsers(response.data);
      setLoading(false);
    } catch {
      setError('Failed to fetch users');
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    fetchUsers();
  }, [fetchUsers]);

  const adminCount = useMemo(
    () => users.filter((u) => u.role === 'admin').length,
    [users],
  );

  const filteredUsers = useMemo(() => {
    const query = search.trim().toLowerCase();
    return users.filter((user) => {
      if (roleFilter === 'admin' && user.role !== 'admin') return false;
      if (roleFilter === 'user' && user.role === 'admin') return false;
      return !(query && !user.username.toLowerCase().includes(query));
    });
  }, [users, search, roleFilter]);

  const handleDelete = (user: User) => {
    setUserToDelete(user);
  };

  const confirmDelete = async () => {
    if (userToDelete) {
      try {
        await api.deleteUser(userToDelete.id);
        setUsers((prev) => prev.filter((u) => u.id !== userToDelete.id));
      } catch {
        await showAlert({
          title: t('users.deleteFailedTitle'),
          message: t('users.deleteFailedMessage'),
          variant: 'danger',
        });
      }
      setUserToDelete(null);
    }
  };

  const handleUserCreated = (newUser: User) => {
    setUsers((prev) => [...prev, newUser]);
    setShowCreateModal(false);
  };

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      {modalDialog}

      <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
        <div className="tw:min-w-0">
          <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2.5">
            <h1 className="tw:m-0">{t('users.title')}</h1>
            {!loading && (
              <span className="tw:inline-flex tw:items-center tw:gap-1.5 tw:rounded-full tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:py-0.5 tw:text-xs tw:font-medium tw:text-text-muted">
                <UsersIcon size={12} aria-hidden="true" />
                {users.length}
              </span>
            )}
          </div>
          <p className="tw:mt-1 tw:mb-0 tw:text-sm tw:text-text-muted">
            {t('users.subtitle')}
          </p>
        </div>

        <Button onClick={() => setShowCreateModal(true)}>
          <UserPlus size={18} />
          <span>{t('users.createUser')}</span>
        </Button>
      </div>

      {error && (
        <div className="tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-red-500/20 tw:bg-red-500/10 tw:p-4 tw:text-center tw:text-sm tw:text-[var(--badge-red-text)]">
          {error}
        </div>
      )}

      {!loading && users.length > 0 && (
        <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
          <div className="tw:relative tw:min-w-[220px] tw:flex-1 tw:sm:max-w-xs">
            <Search
              size={15}
              aria-hidden="true"
              className="tw:pointer-events-none tw:absolute tw:top-1/2 tw:left-3 tw:-translate-y-1/2 tw:text-text-muted"
            />
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t('users.searchPlaceholder')}
              aria-label={t('users.searchPlaceholder')}
              className="tw:box-border tw:w-full tw:rounded-lg tw:border tw:border-[var(--border-input)] tw:bg-[var(--bg-input)] tw:py-2 tw:pr-3 tw:pl-9 tw:text-sm tw:text-text-main tw:outline-none tw:transition-colors tw:placeholder:text-text-muted tw:focus:border-primary"
            />
          </div>

          <div className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-lg tw:border tw:border-border tw:bg-bg-card tw:p-1">
            {(
              [
                {
                  key: 'all',
                  label: t('users.filterAll'),
                  count: users.length,
                },
                {
                  key: 'admin',
                  label: t('users.filterAdmins'),
                  count: adminCount,
                },
                {
                  key: 'user',
                  label: t('users.filterUsers'),
                  count: users.length - adminCount,
                },
              ] as const
            ).map((tab) => {
              const active = roleFilter === tab.key;
              return (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => setRoleFilter(tab.key)}
                  className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-md tw:border-0 tw:px-2.5 tw:py-1 tw:text-xs tw:font-medium tw:transition-colors ${
                    active
                      ? 'tw:bg-primary/15 tw:text-primary'
                      : 'tw:bg-transparent tw:text-text-muted tw:hover:bg-[var(--bg-elevated)] tw:hover:text-text-main'
                  }`}
                >
                  <span>{tab.label}</span>
                  <span className="tw:font-mono tw:text-[0.7rem] tw:opacity-75">
                    {tab.count}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      )}

      {loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-8 tw:text-center tw:text-sm tw:text-text-muted">
          {t('common.loading')}
        </div>
      ) : filteredUsers.length === 0 ? (
        <div className="tw:flex tw:flex-col tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-dashed tw:border-border tw:bg-bg-card tw:p-10 tw:text-center">
          <UsersIcon size={28} className="tw:text-text-muted tw:opacity-60" />
          <p className="tw:m-0 tw:text-sm tw:text-text-muted">
            {t('users.empty')}
          </p>
        </div>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-2">
          {filteredUsers.map((user) => {
            const isAdmin = user.role === 'admin';
            const isSelf = currentUser?.id === user.id;

            return (
              <div
                key={user.id}
                className="tw:flex tw:flex-col tw:gap-3 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:px-4 tw:py-3 tw:transition-colors tw:duration-150 tw:hover:bg-[var(--bg-elevated)] tw:sm:flex-row tw:sm:items-center tw:sm:justify-between"
              >
                <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-3">
                  <div
                    className={`tw:flex tw:h-9 tw:w-9 tw:shrink-0 tw:items-center tw:justify-center tw:rounded-full tw:border tw:text-sm tw:font-semibold ${
                      isAdmin
                        ? 'tw:border-primary/30 tw:bg-primary/15 tw:text-primary'
                        : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted'
                    }`}
                  >
                    {user.username.charAt(0).toUpperCase()}
                  </div>

                  <div className="tw:flex tw:min-w-0 tw:flex-col tw:gap-1">
                    <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-2">
                      <span className="tw:truncate tw:text-[0.95rem] tw:font-semibold tw:text-text-main">
                        {user.username}
                      </span>

                      {isSelf && (
                        <span className="tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:text-[0.68rem] tw:font-medium tw:text-[var(--badge-emerald-text)]">
                          {t('users.you')}
                        </span>
                      )}

                      <span
                        className={`tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:px-2 tw:py-0.5 tw:text-[0.68rem] tw:font-semibold tw:uppercase ${
                          isAdmin
                            ? 'tw:border-primary/30 tw:bg-primary/10 tw:text-primary'
                            : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted'
                        }`}
                      >
                        {isAdmin ? (
                          <Shield size={11} aria-hidden="true" />
                        ) : (
                          <UserIcon size={11} aria-hidden="true" />
                        )}
                        {user.role}
                      </span>

                      {user.totp_enabled && (
                        <span className="tw:inline-flex tw:items-center tw:gap-1 tw:rounded-full tw:border tw:border-emerald-500/30 tw:bg-emerald-500/10 tw:px-2 tw:py-0.5 tw:text-[0.68rem] tw:font-medium tw:text-[var(--badge-emerald-text)]">
                          <ShieldCheck size={11} aria-hidden="true" />
                          2FA
                        </span>
                      )}
                    </div>
                  </div>
                </div>

                <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-end tw:gap-2 tw:border-t tw:border-border tw:pt-2.5 tw:sm:shrink-0 tw:sm:border-t-0 tw:sm:pt-0">
                  {isAdmin ? (
                    <span className="tw:mr-1 tw:text-xs tw:text-text-muted">
                      {t('users.fullAccess')}
                    </span>
                  ) : (
                    <>
                      <button
                        type="button"
                        className="tw:inline-flex tw:h-8 tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:text-xs tw:font-medium tw:text-text-main tw:transition-colors tw:hover:bg-[var(--bg-elevated-hover)]"
                        title={t('users.permissions')}
                        onClick={() => setEditingPermissionsUser(user)}
                      >
                        <Key size={14} aria-hidden="true" />
                        <span>{t('users.permissions')}</span>
                      </button>

                      <button
                        type="button"
                        className="tw:inline-flex tw:h-8 tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-2.5 tw:text-xs tw:font-medium tw:text-text-main tw:transition-colors tw:hover:bg-[var(--bg-elevated-hover)]"
                        title={t('users.changePassword')}
                        onClick={() => setChangingPasswordUser(user)}
                      >
                        <Lock size={14} aria-hidden="true" />
                        <span>{t('users.changePassword')}</span>
                      </button>
                    </>
                  )}

                  <button
                    type="button"
                    className={`tw:inline-flex tw:h-8 tw:w-8 tw:items-center tw:justify-center tw:rounded-lg tw:border tw:border-border tw:bg-transparent tw:p-0 tw:text-text-muted tw:transition-colors ${
                      isSelf
                        ? 'tw:cursor-not-allowed tw:opacity-40'
                        : 'tw:cursor-pointer tw:hover:border-red-500/35 tw:hover:bg-red-500/10 tw:hover:text-red-500'
                    }`}
                    title={t('common.delete')}
                    aria-label={`${t('common.delete')} ${user.username}`}
                    onClick={() => handleDelete(user)}
                    disabled={isSelf}
                  >
                    <Trash2 size={15} aria-hidden="true" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {showCreateModal && (
        <CreateUserModal
          onClose={() => setShowCreateModal(false)}
          onCreated={handleUserCreated}
        />
      )}

      {editingPermissionsUser && (
        <PermissionsModal
          user={editingPermissionsUser}
          onClose={() => setEditingPermissionsUser(null)}
        />
      )}

      {changingPasswordUser && (
        <ChangePasswordModal
          user={changingPasswordUser}
          onClose={() => setChangingPasswordUser(null)}
        />
      )}

      {userToDelete && (
        <ConfirmationModal
          isOpen={!!userToDelete}
          onClose={() => setUserToDelete(null)}
          onConfirm={confirmDelete}
          title={t('users.deleteTitle')}
          message={t('users.deleteMessage', {
            username: userToDelete.username,
          })}
          confirmText={t('users.deleteConfirm')}
          isDangerous={true}
        />
      )}
    </div>
  );
};

export default UsersPage;
