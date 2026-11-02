import { useCallback, useEffect, useRef, useState } from 'react';

import { pluginsApi } from '../../services/plugins';
import type {
  CreationDraft,
  RecipeRef,
  UIContribution,
} from '../../types/plugins';
import { inlinePluginScreenAssets } from '../../utils/pluginScreenAssets';
import { Button } from '../ui/Button';
import { pluginScreenTheme } from './pluginScreenTheme';

export function PluginScreen({
  pluginId,
  version,
  contribution,
  serverId,
  recipe,
  onDraft,
  disabled = false,
}: {
  pluginId: string;
  version: string;
  contribution: UIContribution;
  serverId?: string;
  recipe?: RecipeRef;
  onDraft?: (draft: CreationDraft, valid: boolean) => void;
  disabled?: boolean;
}) {
  const frame = useRef<HTMLIFrameElement>(null);
  const port = useRef<MessagePort | null>(null);
  const readyTimer = useRef<number | null>(null);
  const [error, setError] = useState('');
  const [retryCount, setRetryCount] = useState(0);
  const assetKey = JSON.stringify([
    pluginId,
    version,
    contribution.id,
    contribution.path,
    contribution.resources ?? [],
    recipe?.id,
    recipe?.version,
    recipe?.digest,
    retryCount,
  ]);
  const [loadedHtml, setLoadedHtml] = useState<{
    key: string;
    value: string;
  } | null>(null);
  const html = loadedHtml?.key === assetKey ? loadedHtml.value : null;
  const draftCallback = useRef(onDraft);
  const disabledRef = useRef(disabled);
  useEffect(() => {
    draftCallback.current = onDraft;
    disabledRef.current = disabled;
    port.current?.postMessage({ type: 'naviserver:busy', busy: disabled });
  }, [onDraft, disabled]);
  const fail = useCallback(
    (message: string) => {
      setError(message);
      if (contribution.scope === 'create')
        draftCallback.current?.(
          { name: '', version: '', configuration: {} },
          false,
        );
    },
    [contribution.scope],
  );
  useEffect(() => {
    let active = true;
    setError('');
    void pluginsApi
      .asset(pluginId, version, contribution.path)
      .then(async (response) => {
        const html = await inlinePluginScreenAssets(
          response.data,
          contribution.path,
          contribution.resources ?? [],
          async (path) => {
            const resource = await pluginsApi.assetResource(
              pluginId,
              version,
              path,
            );
            return resource.data;
          },
        );
        if (active) setLoadedHtml({ key: assetKey, value: html });
      })
      .catch(() => {
        if (active) fail('Plugin screen could not be loaded.');
      });
    return () => {
      active = false;
    };
  }, [pluginId, version, contribution.path, assetKey, fail]);
  useEffect(
    () => () => {
      port.current?.close();
      port.current = null;
      if (readyTimer.current !== null) window.clearTimeout(readyTimer.current);
    },
    [
      pluginId,
      version,
      contribution.id,
      serverId,
      recipe?.id,
      recipe?.version,
      recipe?.digest,
    ],
  );
  function connect() {
    port.current?.close();
    if (readyTimer.current !== null) window.clearTimeout(readyTimer.current);
    readyTimer.current = window.setTimeout(
      () => fail('Plugin screen did not acknowledge its bridge.'),
      10000,
    );
    const channel = new MessageChannel();
    port.current = channel.port1;
    const active = channel.port1;
    active.onmessage = async (event) => {
      const message = event.data as {
        type?: unknown;
        id?: unknown;
        method?: unknown;
        params?: unknown;
        data?: unknown;
        valid?: unknown;
      };
      if (message?.type === 'naviserver:draft') {
        if (
          disabledRef.current ||
          contribution.scope !== 'create' ||
          !draftCallback.current
        )
          return;
        const data = message.data as Partial<CreationDraft> | null;
        if (
          !data ||
          typeof data.name !== 'string' ||
          typeof data.version !== 'string' ||
          !data.configuration ||
          typeof data.configuration !== 'object' ||
          Array.isArray(data.configuration) ||
          typeof message.valid !== 'boolean'
        ) {
          fail('Plugin screen sent an invalid creation draft.');
          return;
        }
        draftCallback.current(
          {
            name: data.name,
            version: data.version,
            configuration: data.configuration,
          },
          message.valid,
        );
        return;
      }
      if (message?.type === 'naviserver:ready') {
        if (readyTimer.current !== null)
          window.clearTimeout(readyTimer.current);
        setError('');
        active.postMessage({
          type: 'naviserver:busy',
          busy: disabledRef.current,
        });
        return;
      }
      if (
        !message ||
        typeof message.id !== 'string' ||
        message.id.length > 128 ||
        typeof message.method !== 'string'
      )
        return;
      if (!contribution.operations?.includes(message.method)) {
        active.postMessage({
          id: message.id,
          error: 'Operation not declared by this screen.',
        });
        return;
      }
      try {
        const response = await pluginsApi.operation(
          pluginId,
          version,
          contribution.id,
          contribution.path,
          serverId,
          message.method,
          message.params,
          recipe,
        );
        if (port.current === active)
          active.postMessage({ id: message.id, result: response.data });
      } catch {
        if (port.current === active)
          active.postMessage({
            id: message.id,
            error: 'Operation unavailable or not authorized.',
          });
      }
    };
    frame.current?.contentWindow?.postMessage(
      {
        type: 'naviserver:init',
        protocolMajor: 1,
        pluginId,
        version,
        serverId,
        recipe,
        contributionId: contribution.id,
      },
      '*',
      [channel.port2],
    );
  }
  return (
    <div className="tw:grid tw:gap-2">
      {error && (
        <div role="alert">
          <p>
            {error}{' '}
            {contribution.scope === 'create'
              ? 'This creation screen is required.'
              : 'Common server controls remain available.'}
          </p>
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              port.current?.close();
              port.current = null;
              if (readyTimer.current !== null)
                window.clearTimeout(readyTimer.current);
              readyTimer.current = null;
              setError('');
              setRetryCount((attempt) => attempt + 1);
            }}
          >
            Retry plugin screen
          </Button>
        </div>
      )}
      {html !== null && (
        <iframe
          key={assetKey}
          ref={frame}
          title={contribution.title}
          srcDoc={`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src data:; font-src data:; media-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'"><style id="naviserver-native-theme">${pluginScreenTheme}</style>${html}`}
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
          className="tw:min-h-[500px] tw:w-full tw:rounded tw:border tw:border-border"
          onLoad={connect}
          onError={() => fail('Plugin screen could not be loaded.')}
        />
      )}
      {html === null && !error && <p role="status">Loading plugin screen…</p>}
    </div>
  );
}
