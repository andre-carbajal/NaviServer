import { describe, expect, it } from 'bun:test';

import {
  ALL_PERMISSION_KEYS,
  buildPermissionPayload,
  hasAnyServerPermission,
  hasServerPermission,
  resolveServerPermissions,
} from './permissions';

describe('granular RBAC permission helpers', () => {
  it('grants all permissions to admins regardless of server permission object', () => {
    const resolved = resolveServerPermissions(undefined, true);
    expect(resolved.size).toBe(ALL_PERMISSION_KEYS.length);
    expect(hasServerPermission(undefined, 'settings.edit', true)).toBe(true);
  });

  it('uses explicit permissions array when provided, including empty array', () => {
    const empty = resolveServerPermissions({
      userId: 'u1',
      serverId: 's1',
      canViewConsole: true,
      canControlPower: true,
      permissions: [],
    });
    expect(empty.size).toBe(0);

    const specific = resolveServerPermissions({
      userId: 'u1',
      serverId: 's1',
      canViewConsole: false,
      canControlPower: false,
      permissions: ['console.read', 'backups.read'],
    });
    expect(specific.has('console.read')).toBe(true);
    expect(specific.has('backups.read')).toBe(true);
    expect(specific.has('console.write')).toBe(false);
    expect(specific.has('power.control')).toBe(false);
  });

  it('derives legacy permissions when permissions array is omitted', () => {
    const legacyConsole = resolveServerPermissions({
      userId: 'u1',
      serverId: 's1',
      canViewConsole: true,
      canControlPower: false,
    });
    expect(legacyConsole.has('console.read')).toBe(true);
    expect(legacyConsole.has('console.write')).toBe(true);
    expect(legacyConsole.has('files.read')).toBe(true);
    expect(legacyConsole.has('files.write')).toBe(true);
    expect(legacyConsole.has('addons.manage')).toBe(true);
    expect(legacyConsole.has('links.manage')).toBe(true);
    expect(legacyConsole.has('power.control')).toBe(false);

    const legacyPower = resolveServerPermissions({
      userId: 'u1',
      serverId: 's1',
      canViewConsole: false,
      canControlPower: true,
    });
    expect(legacyPower.has('power.control')).toBe(true);
    expect(legacyPower.has('backups.read')).toBe(true);
    expect(legacyPower.has('backups.manage')).toBe(true);
    expect(legacyPower.has('console.read')).toBe(false);
  });

  it('builds synced permission payload with legacy flags', () => {
    const payload = buildPermissionPayload('u1', 's1', [
      'console.read',
      'power.control',
      'files.read',
    ]);
    expect(payload).toEqual({
      userId: 'u1',
      serverId: 's1',
      canViewConsole: true,
      canControlPower: true,
      permissions: ['console.read', 'power.control', 'files.read'],
    });
  });

  it('checks any server permission accurately', () => {
    const perm = {
      userId: 'u1',
      serverId: 's1',
      canViewConsole: false,
      canControlPower: false,
      permissions: ['files.read' as const],
    };
    expect(
      hasAnyServerPermission(perm, ['console.read', 'files.read'], false),
    ).toBe(true);
    expect(
      hasAnyServerPermission(perm, ['console.read', 'power.control'], false),
    ).toBe(false);
  });
});
