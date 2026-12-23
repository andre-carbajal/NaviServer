import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../../services/api';
import type { Server, User } from '../../types';
import PermissionsModal from './PermissionsModal';

vi.mock('../../services/api', () => ({
  api: {
    getServers: vi.fn(),
    getPermissions: vi.fn(),
    updatePermissions: vi.fn(),
  },
}));

const testUser: User = {
  id: 'user-2',
  username: 'operator',
  role: 'user',
};

const testServers: Server[] = [
  {
    id: 'srv-1',
    name: 'Survival',
    version: '1.21.4',
    loader: 'paper',
    port: 25565,
    ram: 4096,
    status: 'STOPPED',
  },
];

beforeEach(() => {
  vi.mocked(api.getServers).mockResolvedValue({ data: testServers } as never);
  vi.mocked(api.getPermissions).mockResolvedValue({
    data: [
      {
        userId: 'user-2',
        serverId: 'srv-1',
        canViewConsole: false,
        canControlPower: false,
        permissions: ['console.read'],
      },
    ],
  } as never);
  vi.mocked(api.updatePermissions).mockResolvedValue({ data: {} } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PermissionsModal granular RBAC matrix', () => {
  it('renders grouped permissions and applies quick presets before saving', async () => {
    const onClose = vi.fn();
    render(<PermissionsModal user={testUser} onClose={onClose} />);

    expect(await screen.findByText('Survival')).toBeTruthy();
    expect(screen.getByText('Console & Power')).toBeTruthy();
    expect(screen.getByText('Files & Backups')).toBeTruthy();
    expect(screen.getByText('Management')).toBeTruthy();

    const consoleReadBox = screen.getByLabelText(
      'Survival console.read',
    ) as HTMLInputElement;
    expect(consoleReadBox.checked).toBe(true);

    // Apply Viewer preset
    fireEvent.click(screen.getByRole('button', { name: 'Viewer' }));
    expect(
      (screen.getByLabelText('Survival files.read') as HTMLInputElement)
        .checked,
    ).toBe(true);
    expect(
      (screen.getByLabelText('Survival backups.read') as HTMLInputElement)
        .checked,
    ).toBe(true);
    expect(
      (screen.getByLabelText('Survival power.control') as HTMLInputElement)
        .checked,
    ).toBe(false);

    // Apply Operator preset
    fireEvent.click(screen.getByRole('button', { name: 'Operator' }));
    expect(
      (screen.getByLabelText('Survival power.control') as HTMLInputElement)
        .checked,
    ).toBe(true);
    expect(
      (screen.getByLabelText('Survival console.write') as HTMLInputElement)
        .checked,
    ).toBe(true);
    expect(
      (screen.getByLabelText('Survival settings.edit') as HTMLInputElement)
        .checked,
    ).toBe(false);

    // Save permissions
    fireEvent.click(screen.getByRole('button', { name: 'Save Permissions' }));

    await vi.waitFor(() => {
      expect(api.updatePermissions).toHaveBeenCalledWith([
        expect.objectContaining({
          userId: 'user-2',
          serverId: 'srv-1',
          canViewConsole: true,
          canControlPower: true,
          permissions: expect.arrayContaining([
            'console.read',
            'console.write',
            'power.control',
            'files.read',
            'files.write',
            'backups.read',
            'backups.manage',
            'addons.manage',
            'links.manage',
          ]),
        }),
      ]);
      expect(onClose).toHaveBeenCalled();
    });
  });

  it('auto-selects read permission when write permission is checked', async () => {
    render(<PermissionsModal user={testUser} onClose={vi.fn()} />);

    await screen.findByText('Survival');
    fireEvent.click(screen.getByRole('button', { name: 'None' }));

    const filesWrite = screen.getByLabelText(
      'Survival files.write',
    ) as HTMLInputElement;
    const filesRead = screen.getByLabelText(
      'Survival files.read',
    ) as HTMLInputElement;

    expect(filesRead.checked).toBe(false);
    fireEvent.click(filesWrite);
    expect(filesWrite.checked).toBe(true);
    expect(filesRead.checked).toBe(true);
  });
});
