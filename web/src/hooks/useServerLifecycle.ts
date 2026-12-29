import axios from 'axios';

import { createElement, useState } from 'react';
import type { Dispatch, SetStateAction } from 'react';

import { api } from '../services/api';
import type { Server } from '../types';
import type { ConsentRequirement } from '../types/plugins';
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
  onError?: (message: string) => void;
}

export const useServerLifecycle = ({
  server,
  refresh,
  setServer,
  showAlert,
  showConfirm,
  closeMenu,
  onError,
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
          axios.isAxiosError<{ code?: string; message?: string }>(error) &&
          error.response?.status === 409 &&
          error.response.data?.code === 'consent_required'
        ) {
          let requirements: ConsentRequirement[] = [];
          if (server.pluginId) {
            try {
              const res = await api.getPluginConsentRequirements(
                server.pluginId,
              );
              if (Array.isArray(res.data)) {
                requirements = res.data;
              }
            } catch {
              requirements = [];
            }
          }
          const messageNode =
            requirements.length > 0
              ? createElement(
                  'div',
                  { className: 'tw:space-y-2' },
                  createElement(
                    'p',
                    null,
                    'Review and accept the required terms before starting this server:',
                  ),
                  createElement(
                    'ul',
                    { className: 'tw:list-disc tw:pl-5 tw:space-y-1' },
                    ...requirements.map((req) =>
                      createElement(
                        'li',
                        { key: `${req.id}:${req.version}` },
                        createElement(
                          'a',
                          {
                            href: req.url,
                            target: '_blank',
                            rel: 'noreferrer',
                            className: 'tw:text-primary tw:underline',
                          },
                          req.title,
                        ),
                      ),
                    ),
                  ),
                )
              : error.response.data?.message ||
                'Accept the required terms before starting this server.';
          const accepted = await showConfirm({
            title:
              requirements.length === 1
                ? requirements[0].title
                : 'Consent Required',
            message: messageNode,
            confirmText: 'Accept and start',
            cancelText: 'Cancel',
          });
          if (!accepted) return;
          try {
            await api.acceptConsent(server.id);
            await request(server.id);
            setServer((current) =>
              current ? { ...current, status: 'STARTING' } : null,
            );
          } catch (acceptError) {
            await showAlert({
              title: 'Start Failed',
              message: getApiErrorMessage(
                acceptError,
                'Could not record consent acceptance.',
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
      } else {
        onError?.(getApiErrorMessage(error, 'Operation failed.'));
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
