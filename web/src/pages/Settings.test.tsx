import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import Settings from './Settings';

const { mockUseGlobalSettings, mockUseModalDialog } = vi.hoisted(() => ({
  mockUseGlobalSettings: vi.fn(),
  mockUseModalDialog: vi.fn(),
}));

vi.mock('../hooks/useGlobalSettings', () => ({
  BYTES_PER_LINE_ESTIMATE: 200,
  useGlobalSettings: mockUseGlobalSettings,
}));
vi.mock('../hooks/useModalDialog', () => ({
  useModalDialog: mockUseModalDialog,
}));

describe('Settings port pool', () => {
  beforeEach(() => {
    mockUseModalDialog.mockReturnValue({
      showAlert: vi.fn(),
      showConfirm: vi.fn(),
      modalDialog: null,
    });
    mockUseGlobalSettings.mockReturnValue({
      loading: false,
      portRange: { start: 1, end: 65535 },
      setPortRange: vi.fn(),
      portRangeError: 'Start port must be less than or equal to end port.',
      portsChanged: true,
      isSaving: false,
      savePorts: vi.fn(),
      publicIP: 'localhost',
      setPublicIP: vi.fn(),
      initialPublicIP: 'localhost',
      networkInterfaces: [],
      publicIPWarning: null,
      isSavingPublicIP: false,
      savePublicIP: vi.fn(),
      logBufferSize: 1000,
      initialLogBufferSize: 1000,
      logBufferError: null,
      isSavingLogBuffer: false,
      changeLogBuffer: vi.fn(),
      saveLogBuffer: vi.fn(),
      isRestarting: false,
      restart: vi.fn(),
    });
  });

  it('labels the global pool and exposes bounds and validation errors', () => {
    render(<Settings />);

    expect(
      screen.getByRole('heading', { name: 'Global Port Pool (All Plugins)' }),
    ).toBeTruthy();
    expect(
      screen.getByText(/from every plugin using this shared range/i),
    ).toBeTruthy();
    for (const label of ['Start Port', 'End Port']) {
      const input = screen.getByLabelText(label) as HTMLInputElement;
      expect(input.min).toBe('1');
      expect(input.max).toBe('65535');
      expect(input.step).toBe('1');
      expect(input.required).toBe(true);
      expect(input.getAttribute('aria-invalid')).toBe('true');
    }
    expect(screen.getByRole('alert').textContent).toBe(
      'Start port must be less than or equal to end port.',
    );
    expect(
      (
        screen.getByRole('button', {
          name: 'Save Changes',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
  });
});
