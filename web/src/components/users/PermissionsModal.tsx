import { ChevronDown, ChevronRight, Key, Shield } from 'lucide-react';

import React, { useEffect, useState } from 'react';

import { api } from '../../services/api';
import type { Permission, PermissionKey, Server, User } from '../../types';
import {
  PERMISSION_GROUPS,
  PERMISSION_PRESETS,
  type PermissionPresetId,
  buildPermissionPayload,
  resolveServerPermissions,
} from '../../utils/permissions';
import { Button } from '../ui/Button';
import { Modal } from '../ui/Modal';

interface Props {
  user: User;
  onClose: () => void;
}

const PermissionsModal: React.FC<Props> = ({ user, onClose }) => {
  const [servers, setServers] = useState<Server[]>([]);
  const [selectedByServer, setSelectedByServer] = useState<
    Record<string, PermissionKey[]>
  >({});
  const [expandedServers, setExpandedServers] = useState<
    Record<string, boolean>
  >({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const fetchData = async () => {
      try {
        const [serversRes, permsRes] = await Promise.all([
          api.getServers(),
          api.getPermissions(user.id),
        ]);
        if (!active) return;

        const fetchedServers: Server[] = serversRes.data || [];
        setServers(fetchedServers);

        const permsMap: Record<string, PermissionKey[]> = {};
        const expandedMap: Record<string, boolean> = {};
        const byServerId = new Map<string, Permission>();
        (permsRes.data || []).forEach((p: Permission) => {
          byServerId.set(p.serverId, p);
        });

        fetchedServers.forEach((srv, idx) => {
          const resolved = Array.from(
            resolveServerPermissions(byServerId.get(srv.id), false),
          );
          permsMap[srv.id] = resolved;
          expandedMap[srv.id] = idx === 0;
        });

        setSelectedByServer(permsMap);
        setExpandedServers(expandedMap);
        setLoading(false);
      } catch {
        if (!active) return;
        setError('Failed to fetch permissions data.');
        setLoading(false);
      }
    };
    void fetchData();
    return () => {
      active = false;
    };
  }, [user.id]);

  const togglePermission = (
    serverId: string,
    key: PermissionKey,
    checked: boolean,
  ) => {
    setSelectedByServer((prev) => {
      const nextSet = new Set<PermissionKey>(prev[serverId] || []);
      if (checked) {
        nextSet.add(key);
        if (key === 'console.write') nextSet.add('console.read');
        if (key === 'files.write') nextSet.add('files.read');
        if (key === 'backups.manage') nextSet.add('backups.read');
      } else {
        nextSet.delete(key);
        if (key === 'console.read') nextSet.delete('console.write');
        if (key === 'files.read') nextSet.delete('files.write');
        if (key === 'backups.read') nextSet.delete('backups.manage');
      }
      return {
        ...prev,
        [serverId]: Array.from(nextSet),
      };
    });
  };

  const applyPreset = (serverId: string, presetId: PermissionPresetId) => {
    const preset = PERMISSION_PRESETS.find((p) => p.id === presetId);
    if (!preset) return;
    setSelectedByServer((prev) => ({
      ...prev,
      [serverId]: [...preset.permissions],
    }));
  };

  const toggleExpanded = (serverId: string) => {
    setExpandedServers((prev) => ({
      ...prev,
      [serverId]: !prev[serverId],
    }));
  };

  const getActivePreset = (
    keys: PermissionKey[],
  ): PermissionPresetId | null => {
    const set = new Set(keys);
    for (const preset of PERMISSION_PRESETS) {
      if (
        preset.permissions.length === set.size &&
        preset.permissions.every((k) => set.has(k))
      ) {
        return preset.id;
      }
    }
    return null;
  };

  const handleSave = async () => {
    setSaving(true);
    setError('');
    try {
      const permsArray = servers.map((server) =>
        buildPermissionPayload(
          user.id,
          server.id,
          selectedByServer[server.id] || [],
        ),
      );
      await api.updatePermissions(permsArray);
      onClose();
    } catch {
      setError('Failed to save permissions');
      setSaving(false);
    }
  };

  return (
    <Modal
      isOpen
      onClose={onClose}
      contentClassName="tw:max-w-[820px]!"
      title={
        <span className="tw:flex tw:items-center tw:gap-3">
          <Key size={22} className="tw:text-primary" />
          Permissions for {user.username}
        </span>
      }
    >
      {error && (
        <div
          role="alert"
          className="tw:mb-5 tw:flex tw:items-center tw:justify-center tw:gap-2 tw:rounded-xl tw:border tw:border-red-600/20 tw:bg-red-600/10 tw:p-3.5 tw:text-center tw:text-[0.9rem] tw:text-red-400"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="tw:py-6 tw:text-center tw:text-text-muted">
          Loading permissions...
        </div>
      ) : servers.length === 0 ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-black/20 tw:p-6 tw:text-center tw:text-text-muted">
          No servers available to configure permissions for.
        </div>
      ) : (
        <div className="tw:flex tw:max-h-[62vh] tw:flex-col tw:gap-3 tw:overflow-y-auto tw:pr-1">
          {servers.map((server) => {
            const selected = selectedByServer[server.id] || [];
            const selectedSet = new Set(selected);
            const activePreset = getActivePreset(selected);
            const isExpanded = Boolean(expandedServers[server.id]);

            return (
              <div
                key={server.id}
                className="tw:rounded-xl tw:border tw:border-border tw:bg-black/20"
              >
                <div className="tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3 tw:p-3.5">
                  <button
                    type="button"
                    onClick={() => toggleExpanded(server.id)}
                    aria-expanded={isExpanded}
                    className="tw:flex tw:cursor-pointer tw:items-center tw:gap-2 tw:border-0 tw:bg-transparent tw:p-0 tw:text-left tw:text-text-main"
                  >
                    {isExpanded ? (
                      <ChevronDown size={16} className="tw:text-text-muted" />
                    ) : (
                      <ChevronRight size={16} className="tw:text-text-muted" />
                    )}
                    <span className="tw:font-semibold">{server.name}</span>
                    <span className="tw:rounded-md tw:bg-white/6 tw:px-2 tw:py-0.5 tw:text-xs tw:text-text-muted">
                      {selected.length} / 11
                    </span>
                  </button>

                  <div
                    className="tw:flex tw:flex-wrap tw:items-center tw:gap-1.5"
                    role="group"
                    aria-label={`${server.name} permission presets`}
                  >
                    {PERMISSION_PRESETS.map((preset) => {
                      const isActive = activePreset === preset.id;
                      return (
                        <button
                          key={preset.id}
                          type="button"
                          onClick={() => applyPreset(server.id, preset.id)}
                          aria-pressed={isActive}
                          className={`tw:cursor-pointer tw:rounded-md tw:border tw:px-2.5 tw:py-1 tw:text-xs tw:font-medium tw:transition-colors ${
                            isActive
                              ? 'tw:border-primary tw:bg-primary/20 tw:text-white'
                              : 'tw:border-border tw:bg-bg-dark tw:text-text-muted tw:hover:border-white/25 tw:hover:text-white'
                          }`}
                        >
                          {preset.label}
                        </button>
                      );
                    })}
                  </div>
                </div>

                {isExpanded && (
                  <div className="tw:grid tw:grid-cols-3 tw:gap-3 tw:border-t tw:border-border tw:p-3.5 tw:max-[768px]:grid-cols-1">
                    {PERMISSION_GROUPS.map((group) => (
                      <div
                        key={group.id}
                        className="tw:rounded-lg tw:border tw:border-border/80 tw:bg-bg-card/60 tw:p-3"
                      >
                        <div className="tw:mb-2.5 tw:flex tw:items-center tw:gap-1.5 tw:text-xs tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                          <Shield size={13} className="tw:text-primary" />
                          <span>{group.label}</span>
                        </div>
                        <div className="tw:flex tw:flex-col tw:gap-2">
                          {group.permissions.map((perm) => {
                            const checked = selectedSet.has(perm.key);
                            return (
                              <label
                                key={perm.key}
                                className="tw:flex tw:cursor-pointer tw:items-start tw:gap-2.5 tw:text-sm"
                              >
                                <input
                                  type="checkbox"
                                  className="tw:mt-0.5 tw:grid tw:h-4 tw:w-4 tw:shrink-0 tw:cursor-pointer tw:appearance-none tw:place-content-center tw:rounded tw:border tw:border-white/25 tw:bg-bg-dark tw:p-0 tw:before:block tw:before:h-[0.65em] tw:before:w-[0.65em] tw:before:scale-0 tw:before:origin-center tw:before:content-['✓'] tw:before:text-[10px] tw:before:font-bold tw:before:text-white tw:checked:border-primary tw:checked:bg-primary tw:checked:before:scale-100"
                                  aria-label={`${server.name} ${perm.key}`}
                                  checked={checked}
                                  onChange={(e) =>
                                    togglePermission(
                                      server.id,
                                      perm.key,
                                      e.target.checked,
                                    )
                                  }
                                />
                                <span className="tw:flex tw:min-w-0 tw:flex-col">
                                  <span className="tw:text-[0.85rem] tw:font-medium tw:text-text-main">
                                    {perm.label}
                                  </span>
                                  <span className="tw:text-[0.72rem] tw:text-text-muted">
                                    {perm.key}
                                  </span>
                                </span>
                              </label>
                            );
                          })}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <div className="tw:mt-6 tw:flex tw:justify-end tw:gap-2.5 tw:max-[769px]:flex-col tw:max-[769px]:gap-2 tw:max-[769px]:[&_button]:w-full">
        <Button variant="secondary" onClick={onClose} disabled={saving}>
          Cancel
        </Button>
        <Button onClick={handleSave} disabled={saving || loading}>
          {saving ? 'Saving...' : 'Save Permissions'}
        </Button>
      </div>
    </Modal>
  );
};

export default PermissionsModal;
