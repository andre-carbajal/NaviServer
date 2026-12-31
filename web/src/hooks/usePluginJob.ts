import { useEffect, useRef, useState } from 'react';

import { pluginsApi } from '../services/plugins';
import type { PluginJob } from '../types/plugins';
import { getApiErrorMessage } from '../utils/apiError';

/** Poll a correlated job, never replay a provisioning request after failure or interruption. */
export function usePluginJob(
  id: string | null,
  onSucceeded?: (serverId: string) => void,
) {
  const [observed, setObserved] = useState<PluginJob | null>(null);
  const [failure, setFailure] = useState<{
    id: string;
    message: string;
  } | null>(null);
  const onSucceededRef = useRef(onSucceeded);
  onSucceededRef.current = onSucceeded;
  const handledSucceededJobIdRef = useRef<string | null>(null);

  useEffect(() => {
    if (!id) return;
    let active = true;
    let timer: number | undefined;
    async function poll() {
      try {
        const response = await pluginsApi.job(id!);
        if (!active) return;
        setObserved(response.data);
        setFailure(null);
        if (response.data.state === 'succeeded' && response.data.result?.id) {
          if (handledSucceededJobIdRef.current !== response.data.id) {
            handledSucceededJobIdRef.current = response.data.id;
            onSucceededRef.current?.(response.data.result.id);
          }
          return;
        }
        if (response.data.state !== 'running') return;
      } catch (error) {
        if (!active) return;
        setFailure({
          id: id!,
          message: getApiErrorMessage(
            error,
            'Progress unavailable. The operation may still be running; no automatic retry will be submitted.',
          ),
        });
      }
      timer = window.setTimeout(() => void poll(), 1000);
    }
    void poll();
    return () => {
      active = false;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [id]);
  return {
    job: observed?.id === id ? observed : null,
    pollError: failure?.id === id ? failure.message : '',
  };
}
