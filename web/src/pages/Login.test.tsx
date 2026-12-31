import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter } from 'react-router-dom';

import { api } from '../services/api';
import Login from './Login';

const mockLogin = vi.fn();
const mockNavigate = vi.fn();

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({
    login: mockLogin,
    logout: vi.fn(),
    user: null,
    token: null,
    loading: false,
    isAuthenticated: false,
  }),
}));

vi.mock('react-router-dom', async () => {
  const actual =
    await vi.importActual<typeof import('react-router-dom')>(
      'react-router-dom',
    );
  return {
    ...actual,
    useNavigate: () => mockNavigate,
  };
});

vi.mock('../services/api', () => ({
  api: {
    checkSetup: vi.fn(),
    login: vi.fn(),
    setup: vi.fn(),
    verify2FA: vi.fn(),
  },
}));

beforeEach(() => {
  vi.mocked(api.checkSetup).mockResolvedValue({
    data: { setup_needed: false },
  } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Login with 2FA flow', () => {
  it('completes normal login when 2FA is not required', async () => {
    vi.mocked(api.login).mockResolvedValue({
      data: { user: { id: 'u1', username: 'admin', role: 'admin' } },
    } as never);

    render(
      <MemoryRouter>
        <Login />
      </MemoryRouter>,
    );

    const usernameInput = await screen.findByLabelText('Username');
    const passwordInput = screen.getByLabelText('Password');

    fireEvent.change(usernameInput, { target: { value: 'admin' } });
    fireEvent.change(passwordInput, { target: { value: 'secret123' } });
    fireEvent.click(screen.getByRole('button', { name: 'Login' }));

    await vi.waitFor(() => {
      expect(mockLogin).toHaveBeenCalledWith('', {
        id: 'u1',
        username: 'admin',
        role: 'admin',
      });
      expect(mockNavigate).toHaveBeenCalledWith('/');
    });
  });

  it('transitions to 2FA verification step and verifies TOTP/recovery code', async () => {
    vi.mocked(api.login).mockResolvedValue({
      data: { requires_2fa: true, challenge_token: 'chal-xyz' },
    } as never);
    vi.mocked(api.verify2FA).mockResolvedValue({
      data: { user: { id: 'u1', username: 'admin', role: 'admin' } },
    } as never);

    render(
      <MemoryRouter>
        <Login />
      </MemoryRouter>,
    );

    fireEvent.change(await screen.findByLabelText('Username'), {
      target: { value: 'admin' },
    });
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'secret123' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Login' }));

    const codeInput = await screen.findByLabelText(
      'Authentication or Recovery Code',
    );
    expect(screen.getByText('Two-Factor Verification')).toBeTruthy();

    fireEvent.change(codeInput, { target: { value: '654321' } });
    fireEvent.click(screen.getByRole('button', { name: 'Verify' }));

    await vi.waitFor(() => {
      expect(api.verify2FA).toHaveBeenCalledWith('chal-xyz', '654321');
      expect(mockLogin).toHaveBeenCalledWith('', {
        id: 'u1',
        username: 'admin',
        role: 'admin',
      });
      expect(mockNavigate).toHaveBeenCalledWith('/');
    });
  });

  it('allows returning from 2FA step back to login form', async () => {
    vi.mocked(api.login).mockResolvedValue({
      data: { requires_2fa: true, challenge_token: 'chal-xyz' },
    } as never);

    render(
      <MemoryRouter>
        <Login />
      </MemoryRouter>,
    );

    fireEvent.change(await screen.findByLabelText('Username'), {
      target: { value: 'admin' },
    });
    fireEvent.change(screen.getByLabelText('Password'), {
      target: { value: 'secret123' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Login' }));

    await screen.findByText('Two-Factor Verification');
    fireEvent.click(screen.getByRole('button', { name: /Back to login/i }));

    expect(await screen.findByLabelText('Username')).toBeTruthy();
  });

  it('toggles password visibility on normal login', async () => {
    render(
      <MemoryRouter>
        <Login />
      </MemoryRouter>,
    );

    const passwordInput = (await screen.findByLabelText(
      'Password',
    )) as HTMLInputElement;
    expect(passwordInput.type).toBe('password');
    expect(screen.queryByLabelText('Confirm Password')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Show password' }));
    expect(passwordInput.type).toBe('text');

    fireEvent.click(screen.getByRole('button', { name: 'Hide password' }));
    expect(passwordInput.type).toBe('password');
  });
});

describe('Initial admin setup flow', () => {
  beforeEach(() => {
    vi.mocked(api.checkSetup).mockResolvedValue({
      data: { setup_needed: true },
    } as never);
  });

  it('shows confirm password, password visibility toggles, and live criteria checklist before allowing setup', async () => {
    vi.mocked(api.setup).mockResolvedValue({
      data: { user: { id: 'admin-1', username: 'owner', role: 'admin' } },
    } as never);

    render(
      <MemoryRouter>
        <Login />
      </MemoryRouter>,
    );

    const usernameInput = await screen.findByLabelText('Username');
    const passwordInput = screen.getByLabelText(
      'Password',
    ) as HTMLInputElement;
    const confirmInput = screen.getByLabelText(
      'Confirm Password',
    ) as HTMLInputElement;
    const submitButton = screen.getByRole('button', {
      name: 'Create Admin Account',
    }) as HTMLButtonElement;

    expect(submitButton.disabled).toBe(true);
    expect(screen.queryByText('Password requirements')).toBeNull();

    const showButtons = screen.getAllByRole('button', {
      name: 'Show password',
    });
    expect(showButtons).toHaveLength(2);
    fireEvent.click(showButtons[0]);
    fireEvent.click(showButtons[1]);
    expect(passwordInput.type).toBe('text');
    expect(confirmInput.type).toBe('text');

    fireEvent.change(usernameInput, { target: { value: 'owner' } });
    fireEvent.change(passwordInput, { target: { value: 'abc' } });

    expect(screen.getByText('Password requirements')).toBeTruthy();
    expect(screen.getByText('At least 8 characters')).toBeTruthy();
    expect(screen.getByText('At least one uppercase letter')).toBeTruthy();
    expect(screen.getByText('At least one lowercase letter')).toBeTruthy();
    expect(screen.getByText('At least one number')).toBeTruthy();
    expect(screen.getByText('At least one special character')).toBeTruthy();
    expect(submitButton.disabled).toBe(true);

    fireEvent.change(passwordInput, { target: { value: 'AdminPass1!' } });
    fireEvent.change(confirmInput, { target: { value: 'Mismatch1!' } });
    expect(screen.getByText('Passwords do not match')).toBeTruthy();
    expect(submitButton.disabled).toBe(true);

    fireEvent.change(confirmInput, { target: { value: 'AdminPass1!' } });
    expect(screen.queryByText('Passwords do not match')).toBeNull();
    expect(submitButton.disabled).toBe(false);

    fireEvent.click(submitButton);

    await vi.waitFor(() => {
      expect(api.setup).toHaveBeenCalledWith('owner', 'AdminPass1!');
      expect(mockLogin).toHaveBeenCalledWith('', {
        id: 'admin-1',
        username: 'owner',
        role: 'admin',
      });
      expect(mockNavigate).toHaveBeenCalledWith('/');
    });
  });
});
