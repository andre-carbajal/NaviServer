import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { api } from '../services/api';
import type { Server } from '../types';
import { useModalDialog } from './useModalDialog';
import { useServerLifecycle } from './useServerLifecycle';

vi.mock('../services/api', () => ({
  api: {
    startServer: vi.fn(),
    acceptJavaEULA: vi.fn(),
    stopServer: vi.fn(),
    restartServer: vi.fn(),
    killServer: vi.fn(),
  },
}));

beforeEach(() => vi.clearAllMocks());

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

  it('requires an explicit confirmation before recording EULA and retrying start', async () => {
    const server = { id: 'java-one', status: 'STOPPED' } as Server;
    const setServer = vi.fn();
    const showConfirm = vi.fn().mockResolvedValue(true);
    vi.mocked(api.startServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('EULA required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'java_eula_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptJavaEULA).mockResolvedValueOnce({} as never);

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
    expect(api.acceptJavaEULA).toHaveBeenCalledWith('java-one');
    expect(api.startServer).toHaveBeenCalledTimes(2);
    const updater = setServer.mock.calls[0][0] as (value: Server) => Server;
    expect(updater(server).status).toBe('STARTING');
  });

  it('renders the EULA consent prompt and only starts after the user accepts it', async () => {
    const server = { id: 'java-one', status: 'STOPPED' } as Server;
    vi.mocked(api.startServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('EULA required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'java_eula_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptJavaEULA).mockResolvedValueOnce({} as never);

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
          <button onClick={() => void start()}>Start Java</button>
        </>
      );
    };

    render(<Harness />);
    fireEvent.click(screen.getByRole('button', { name: 'Start Java' }));

    const dialog = await screen.findByRole('dialog');
    expect(dialog.textContent).toContain(
      'Review the Minecraft EULA before continuing. Choose Accept only if you agree to its terms.',
    );
    const eulaLink = screen.getByRole('link', { name: 'Minecraft EULA' });
    expect(eulaLink.getAttribute('href')).toBe(
      'https://www.minecraft.net/en-us/eula',
    );
    expect(eulaLink.getAttribute('target')).toBe('_blank');
    expect(eulaLink.getAttribute('rel')).toBe('noreferrer');
    expect(api.acceptJavaEULA).not.toHaveBeenCalled();
    expect(api.startServer).toHaveBeenCalledOnce();

    fireEvent.click(screen.getByRole('button', { name: 'Accept and start' }));
    await waitFor(() =>
      expect(api.acceptJavaEULA).toHaveBeenCalledWith('java-one'),
    );
    await waitFor(() => expect(api.startServer).toHaveBeenCalledTimes(2));
  });

  it('does not record EULA consent or retry when the user declines', async () => {
    const server = { id: 'java-one', status: 'STOPPED' } as Server;
    const showConfirm = vi.fn().mockResolvedValue(false);
    vi.mocked(api.startServer).mockRejectedValueOnce(
      Object.assign(new Error('EULA required'), {
        isAxiosError: true,
        response: { status: 409, data: { code: 'java_eula_required' } },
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
    expect(api.acceptJavaEULA).not.toHaveBeenCalled();
    expect(api.startServer).toHaveBeenCalledOnce();
  });

  it('retries restart rather than converting it into a start after consent', async () => {
    const server = { id: 'java-one', status: 'RUNNING' } as Server;
    vi.mocked(api.restartServer)
      .mockRejectedValueOnce(
        Object.assign(new Error('EULA required'), {
          isAxiosError: true,
          response: { status: 409, data: { code: 'java_eula_required' } },
        }),
      )
      .mockResolvedValueOnce({} as never);
    vi.mocked(api.acceptJavaEULA).mockResolvedValueOnce({} as never);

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

    expect(api.acceptJavaEULA).toHaveBeenCalledWith('java-one');
    expect(api.restartServer).toHaveBeenCalledTimes(2);
    expect(api.startServer).not.toHaveBeenCalled();
  });
});
