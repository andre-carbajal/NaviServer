import type { Permission, PermissionKey } from '../types';

export interface PermissionDefinition {
  key: PermissionKey;
  label: string;
  description: string;
}

export interface PermissionGroup {
  id: string;
  label: string;
  permissions: PermissionDefinition[];
}

export const PERMISSION_GROUPS: PermissionGroup[] = [
  {
    id: 'console-power',
    label: 'Console & Power',
    permissions: [
      {
        key: 'console.read',
        label: 'Read Console',
        description: 'View live console output and server logs',
      },
      {
        key: 'console.write',
        label: 'Write Console',
        description: 'Send commands and moderate players',
      },
      {
        key: 'power.control',
        label: 'Power Control',
        description: 'Start, stop, restart, and kill server',
      },
    ],
  },
  {
    id: 'files-backups',
    label: 'Files & Backups',
    permissions: [
      {
        key: 'files.read',
        label: 'Read Files',
        description: 'Browse and download server files',
      },
      {
        key: 'files.write',
        label: 'Write Files',
        description: 'Upload, edit, create, and delete files',
      },
      {
        key: 'backups.read',
        label: 'Read Backups',
        description: 'View and download server backups',
      },
      {
        key: 'backups.manage',
        label: 'Manage Backups',
        description: 'Create, restore, and delete backups',
      },
    ],
  },
  {
    id: 'management',
    label: 'Management',
    permissions: [
      {
        key: 'addons.manage',
        label: 'Manage Addons',
        description: 'Install, update, toggle, and remove mods/plugins',
      },
      {
        key: 'settings.edit',
        label: 'Edit Settings',
        description: 'Modify server settings and configuration',
      },
      {
        key: 'schedules.manage',
        label: 'Manage Schedules',
        description: 'Create and edit scheduled tasks',
      },
      {
        key: 'links.manage',
        label: 'Manage Public Links',
        description: 'Create and revoke public share links',
      },
    ],
  },
];

export const ALL_PERMISSION_KEYS: PermissionKey[] = PERMISSION_GROUPS.flatMap(
  (group) => group.permissions.map((p) => p.key),
);

export type PermissionPresetId = 'none' | 'viewer' | 'operator' | 'full';

export interface PermissionPreset {
  id: PermissionPresetId;
  label: string;
  permissions: PermissionKey[];
}

export const PERMISSION_PRESETS: PermissionPreset[] = [
  {
    id: 'none',
    label: 'None',
    permissions: [],
  },
  {
    id: 'viewer',
    label: 'Viewer',
    permissions: ['console.read', 'files.read', 'backups.read'],
  },
  {
    id: 'operator',
    label: 'Operator',
    permissions: [
      'console.read',
      'console.write',
      'power.control',
      'files.read',
      'files.write',
      'backups.read',
      'backups.manage',
      'addons.manage',
      'links.manage',
    ],
  },
  {
    id: 'full',
    label: 'Full Access',
    permissions: [...ALL_PERMISSION_KEYS],
  },
];

const LEGACY_CONSOLE_PERMISSIONS: PermissionKey[] = [
  'console.read',
  'console.write',
  'files.read',
  'files.write',
  'addons.manage',
  'links.manage',
];

const LEGACY_POWER_PERMISSIONS: PermissionKey[] = [
  'power.control',
  'backups.read',
  'backups.manage',
];

const VALID_PERMISSION_SET = new Set<string>(ALL_PERMISSION_KEYS);

export function resolveServerPermissions(
  perm?: Permission | null,
  isAdmin = false,
): Set<PermissionKey> {
  if (isAdmin) {
    return new Set<PermissionKey>(ALL_PERMISSION_KEYS);
  }
  if (!perm) {
    return new Set<PermissionKey>();
  }
  if (Array.isArray(perm.permissions)) {
    return new Set<PermissionKey>(
      perm.permissions.filter((key): key is PermissionKey =>
        VALID_PERMISSION_SET.has(key),
      ),
    );
  }
  const derived = new Set<PermissionKey>();
  if (perm.canViewConsole) {
    for (const key of LEGACY_CONSOLE_PERMISSIONS) {
      derived.add(key);
    }
  }
  if (perm.canControlPower) {
    for (const key of LEGACY_POWER_PERMISSIONS) {
      derived.add(key);
    }
  }
  return derived;
}

export function hasServerPermission(
  perm: Permission | null | undefined,
  key: PermissionKey,
  isAdmin = false,
): boolean {
  if (isAdmin) return true;
  return resolveServerPermissions(perm, false).has(key);
}

export function hasAnyServerPermission(
  perm: Permission | null | undefined,
  keys: PermissionKey[],
  isAdmin = false,
): boolean {
  if (isAdmin) return true;
  const resolved = resolveServerPermissions(perm, false);
  return keys.some((key) => resolved.has(key));
}

export function buildPermissionPayload(
  userId: string,
  serverId: string,
  selected: Iterable<PermissionKey>,
): Permission {
  const unique = Array.from(new Set(selected)).filter((key) =>
    VALID_PERMISSION_SET.has(key),
  );
  const permSet = new Set(unique);
  return {
    userId,
    serverId,
    canViewConsole: permSet.has('console.read') || permSet.has('console.write'),
    canControlPower: permSet.has('power.control'),
    permissions: unique,
  };
}
