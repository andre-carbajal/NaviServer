import axios from 'axios';

import { createElement, useState } from 'react';
import type { Dispatch, SetStateAction } from 'react';

import { api } from '../services/api';
import type { Server } from '../types';
import { getApiErrorMessage } from '../utils/apiError';
import type { AlertOptions } from './useModalDialog';
import type { ConfirmOptions } from './useModalDialog';

type PowerAction = null | 'start' | 'stop' | 'restart' | 'kill';

interface UseServerLifecycleOptions {
  server: Server | null;
  refresh: () => Promise<boolean>;
  setServer: Dispatch<SetStateAction<Server | null>>;
  showAlert: (options: AlertOptions) => Promise<void>;
  showConfirm: (options: ConfirmOptions) => Promise<boolean>;
  closeMenu: () => void;
}

export const useServerLifecycle = ({
  server,
  refresh,
  setServer,
  showAlert,
  showConfirm,
  closeMenu,
}: UseServerLifecycleOptions) => {
  const [powerAction, setPowerAction] = useState<PowerAction>(null);

  const run = async (
    action: Exclude<PowerAction, null>,
    request: (id: string) => Promise<unknown>,
    status: Server['status'],
  ) => {
    if (!server) return;
    setPowerAction(action);
    try {
      await request(server.id);
      setServer((current) => (current ? { ...current, status } : null));
    } catch (error) {
      console.error(error);
      if (action === 'start' || action === 'restart') {
        await refresh();
        if (
          axios.isAxiosError<{ code?: string }>(error) &&
          error.response?.status === 409 &&
          error.response.data?.code === 'java_eula_required'
        ) {
          const accepted = await showConfirm({
            title: 'Minecraft EULA',
            message: createElement(
              'span',
              null,
              'Review the ',
              createElement(
                'a',
                {
                  href: 'https://www.minecraft.net/en-us/eula',
                  target: '_blank',
                  rel: 'noreferrer',
                  className: 'tw:text-primary tw:underline',
                },
                'Minecraft EULA',
              ),
              ' before continuing. Choose Accept only if you agree to its terms.',
            ),
            confirmText: 'Accept and start',
            cancelText: 'Cancel',
          });
          if (!accepted) return;
          try {
            await api.acceptJavaEULA(server.id);
            await request(server.id);
            setServer((current) =>
              current ? { ...current, status: 'STARTING' } : null,
            );
          } catch (acceptError) {
            await showAlert({
              title: 'Start Failed',
              message: getApiErrorMessage(
                acceptError,
                'Could not record Minecraft EULA acceptance.',
              ),
              variant: 'danger',
            });
          }
          return;
        }
      }
      if (action === 'start' || action === 'restart') {
        await showAlert({
          title: 'Start Failed',
          message: getApiErrorMessage(error, 'Failed to start server.'),
          variant: 'danger',
        });
      }
    } finally {
      setPowerAction(null);
      if (action !== 'start') closeMenu();
    }
  };

  return {
    powerAction,
    start: () => run('start', api.startServer, 'STARTING'),
    stop: () => run('stop', api.stopServer, 'STOPPING'),
    restart: () => run('restart', api.restartServer, 'STARTING'),
    kill: () => run('kill', api.killServer, 'STOPPED'),
  };
};
