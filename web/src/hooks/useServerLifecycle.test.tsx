import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'bun:test';

import { api } from '../services/api';
import type { Server } from '../types';
import { useModalDialog } from './useModalDialog';
import { useServerLifecycle } from './useServerLifecycle';

vi.mock('../services/api', () => ({
  api: {
    startServer: vi.fn(),
    acceptConsent: vi.fn(),
    getPluginConsentRequirements: vi.fn(),
    stopServer: vi.fn(),
    restartServer: vi.fn(),
    killServer: vi.fn(),
  },
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(api.getPluginConsentRequirements).mockResolvedValue({
    data: [
      {
        id: 'minecraft-eula',
        title: 'Minecraft EULA',
        url: 'https://www.minecraft.net/en-us/eula',
        version: 'current',
      },
    ],
  } as never);
});

describe('useServerLifecycle', () => {
  it('updates the optimistic status after starting', async () => {
    const server = { id: 'one', status: 'STOPPED' } as Server;
    const setServer = vi.fn();
    const { result } = renderHook(() =>
      useServerLifecycle({
        server,
        refresh: vi.fn().mockResolvedValue(true),
        setServer,
        showAlert: vi.fn(),
        showConfirm: vi.fn(),
        closeMenu: vi.fn(),
      }),
    );

    await act(() => result.current.start());
    expect(api.startServer).toHaveBeenCalledWith('one');
    const updater = setServer.mock.calls[0][0] as (value: Server) => Server;
    expect(updater(server).status).toBe('STARTING');
  });

  it('requires an explicit confirmation before recording consent and retrying start', async () => {
    const server = {
      id: 'java-one',
      pluginId: 'minecraft-java',
      status: 'STOPPED',
    } as Server;
    const setServer = vi.fn();
    const showConfirm = vi.fn().mockResolvedValue(true);
    vi.mocked(api.startServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('Consent required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'consent_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptConsent).mockResolvedValueOnce({} as never);

    const { result } = renderHook(() =>
      useServerLifecycle({
        server,
        refresh: vi.fn().mockResolvedValue(true),
        setServer,
        showAlert: vi.fn(),
        showConfirm,
        closeMenu: vi.fn(),
      }),
    );

    await act(async () => result.current.start());

    expect(showConfirm).toHaveBeenCalledOnce();
    expect(api.acceptConsent).toHaveBeenCalledWith('java-one');
    expect(api.startServer).toHaveBeenCalledTimes(2);
    const updater = setServer.mock.calls[0][0] as (value: Server) => Server;
    expect(updater(server).status).toBe('STARTING');
  });

  it('renders the plugin consent prompt and only starts after the user accepts it', async () => {
    const server = {
      id: 'java-one',
      pluginId: 'minecraft-java',
      status: 'STOPPED',
    } as Server;
    vi.mocked(api.startServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('Consent required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'consent_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptConsent).mockResolvedValueOnce({} as never);

    const Harness = () => {
      const { modalDialog, showAlert, showConfirm } = useModalDialog();
      const { start } = useServerLifecycle({
        server,
        refresh: vi.fn().mockResolvedValue(true),
        setServer: vi.fn(),
        showAlert,
        showConfirm,
        closeMenu: vi.fn(),
      });

      return (
        <>
          {modalDialog}
          <button onClick={() => void start()}>Start Server</button>
        </>
      );
    };

    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Start Server' }));

    const dialog = await screen.findByRole('dialog');
    expect(dialog.textContent).toContain(
      'Review and accept the required terms before starting this server:',
    );
    const consentLink = screen.getByRole('link', { name: 'Minecraft EULA' });
    expect(consentLink.getAttribute('href')).toBe(
      'https://www.minecraft.net/en-us/eula',
    );
    expect(consentLink.getAttribute('target')).toBe('_blank');
    expect(consentLink.getAttribute('rel')).toBe('noreferrer');
    expect(api.acceptConsent).not.toHaveBeenCalled();
    expect(api.startServer).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('button', { name: 'Accept and start' }));
    await waitFor(() =>
      expect(api.acceptConsent).toHaveBeenCalledWith('java-one'),
    );
    await waitFor(() => expect(api.startServer).toHaveBeenCalledTimes(2));
  });

  it('does not record consent or retry when the user declines', async () => {
    const server = {
      id: 'java-one',
      pluginId: 'minecraft-java',
      status: 'STOPPED',
    } as Server;
    const showConfirm = vi.fn().mockResolvedValue(false);
    vi.mocked(api.startServer).mockRejectedValueOnce(
      Object.assign(new Error('Consent required'), {
        isAxiosError: true,
        response: { status: 409, data: { code: 'consent_required' } },
      }),
    );

    const { result } = renderHook(() =>
      useServerLifecycle({
        server,
        refresh: vi.fn().mockResolvedValue(true),
        setServer: vi.fn(),
        showAlert: vi.fn(),
        showConfirm,
        closeMenu: vi.fn(),
      }),
    );

    await act(async () => result.current.start());

    expect(showConfirm).toHaveBeenCalledOnce();
    expect(api.acceptConsent).not.toHaveBeenCalled();
    expect(api.startServer).toHaveBeenCalledOnce();
  });

  it('retries restart rather than converting it into a start after consent', async () => {
    const server = {
      id: 'java-one',
      pluginId: 'minecraft-java',
      status: 'RUNNING',
    } as Server;
    vi.mocked(api.restartServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('Consent required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'consent_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptConsent).mockResolvedValueOnce({} as never);

    const { result } = renderHook(() =>
      useServerLifecycle({
        server,
        refresh: vi.fn().mockResolvedValue(true),
        setServer: vi.fn(),
        showAlert: vi.fn(),
        showConfirm: vi.fn().mockResolvedValue(true),
        closeMenu: vi.fn(),
      }),
    );

    await act(async () => result.current.restart());

    expect(api.acceptConsent).toHaveBeenCalledWith('java-one');
    expect(api.restartServer).toHaveBeenCalledTimes(2);
    expect(api.startServer).not.toHaveBeenCalled();
  });
});
