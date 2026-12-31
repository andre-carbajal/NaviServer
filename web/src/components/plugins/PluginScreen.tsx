import { useCallback, useEffect, useRef, useState } from 'react';

import { useTheme } from '../../context/ThemeContext';
import { useTranslation } from '../../i18n';
import { pluginsApi } from '../../services/plugins';
import type { CreationDraft, UIContribution } from '../../types/plugins';
import { inlinePluginScreenAssets } from '../../utils/pluginScreenAssets';
import { generateUuid } from '../../utils/uuid';
import { Button } from '../ui/Button';
import { getPluginScreenTheme } from './pluginScreenTheme';

export function PluginScreen({
  pluginId,
  version,
  contribution,
  serverId,
  onDraft,
  disabled = false,
}: {
  pluginId: string;
  version: string;
  contribution: UIContribution;
  serverId?: string;
  onDraft?: (draft: CreationDraft, valid: boolean) => void;
  disabled?: boolean;
}) {
  const { resolvedTheme } = useTheme();
  const { locale } = useTranslation();
  const resolvedThemeRef = useRef(resolvedTheme);
  const localeRef = useRef(locale);
  const frame = useRef<HTMLIFrameElement>(null);
  const port = useRef<MessagePort | null>(null);
  const readyTimer = useRef<number | null>(null);
  const [error, setError] = useState('');
  const [retryCount, setRetryCount] = useState(0);
  const resourcesKey = JSON.stringify(contribution.resources ?? []);
  const assetKey = JSON.stringify([
    pluginId,
    version,
    contribution.id,
    contribution.path,
    resourcesKey,
    retryCount,
  ]);
  const [loadedHtml, setLoadedHtml] = useState<{
    key: string;
    value: string;
    resizeToken: string;
    initialTheme: 'dark' | 'light';
  } | null>(null);
  const activeHtml = loadedHtml?.key === assetKey ? loadedHtml : null;
  const html = activeHtml?.value ?? null;
  const resizeToken = activeHtml?.resizeToken ?? '';
  const initialTheme = activeHtml?.initialTheme ?? resolvedTheme;
  const [measuredHeight, setMeasuredHeight] = useState<{
    key: string;
    height: number;
  } | null>(null);
  const frameHeight =
    measuredHeight?.key === assetKey ? measuredHeight.height : null;
  useEffect(() => {
    resolvedThemeRef.current = resolvedTheme;
    if (resizeToken && frame.current?.contentWindow) {
      frame.current.contentWindow.postMessage(
        { type: 'naviserver:theme', token: resizeToken, theme: resolvedTheme },
        '*',
      );
    }
  }, [resolvedTheme, resizeToken]);
  useEffect(() => {
    localeRef.current = locale;
    port.current?.postMessage({ type: 'naviserver:locale', locale });
  }, [locale]);
  const draftCallback = useRef(onDraft);
  const disabledRef = useRef(disabled);
  const lastResizeRef = useRef<{ height: number; at: number } | null>(null);
  useEffect(() => {
    draftCallback.current = onDraft;
  }, [onDraft]);
  useEffect(() => {
    disabledRef.current = disabled;
    port.current?.postMessage({ type: 'naviserver:busy', busy: disabled });
  }, [disabled]);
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
    const resources = JSON.parse(resourcesKey) as string[];
    setError('');
    void pluginsApi
      .asset(pluginId, version, contribution.path)
      .then(async (response) => {
        const html = await inlinePluginScreenAssets(
          response.data,
          contribution.path,
          resources,
          async (path) => {
            const resource = await pluginsApi.assetResource(
              pluginId,
              version,
              path,
            );
            return resource.data;
          },
        );
        if (active) {
          const resizeToken = generateUuid();
          setLoadedHtml({
            key: assetKey,
            value: html,
            resizeToken,
            initialTheme: resolvedThemeRef.current,
          });
        }
      })
      .catch(() => {
        if (active) fail('Plugin screen could not be loaded.');
      });
    return () => {
      active = false;
    };
  }, [pluginId, version, contribution.path, resourcesKey, assetKey, fail]);
  useEffect(() => {
    if (!resizeToken) return;
    const onMessage = (event: MessageEvent) => {
      if (event.source !== frame.current?.contentWindow) return;
      const payload = event.data as {
        type?: unknown;
        token?: unknown;
        height?: unknown;
      } | null;
      if (
        !payload ||
        payload.type !== 'naviserver:resize' ||
        payload.token !== resizeToken ||
        typeof payload.height !== 'number' ||
        !Number.isFinite(payload.height) ||
        payload.height <= 0
      ) {
        return;
      }
      const min = contribution.scope === 'create' ? 120 : 300;
      const max = contribution.scope === 'create' ? 900 : 2000;
      const clamped = Math.min(
        max,
        Math.max(min, Math.ceil(payload.height) + 2),
      );
      const now = Date.now();
      setMeasuredHeight((previous) => {
        if (previous?.key === assetKey) {
          if (previous.height === clamped) return previous;
          // Dampen rapid <=4px shrink-bounce cycles caused by parent scrollbar or subpixel rounding.
          const last = lastResizeRef.current;
          if (
            last &&
            now - last.at < 250 &&
            Math.abs(previous.height - clamped) <= 4 &&
            clamped < previous.height
          ) {
            return previous;
          }
        }
        lastResizeRef.current = { height: clamped, at: now };
        return { key: assetKey, height: clamped };
      });
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [assetKey, contribution.scope, resizeToken]);
  useEffect(
    () => () => {
      port.current?.close();
      port.current = null;
      if (readyTimer.current !== null) window.clearTimeout(readyTimer.current);
    },
    [pluginId, version, contribution.id, serverId],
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
        active.postMessage({
          type: 'naviserver:locale',
          locale: localeRef.current,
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
        contributionId: contribution.id,
        locale: localeRef.current,
      },
      '*',
      [channel.port2],
    );
    if (resizeToken) {
      frame.current?.contentWindow?.postMessage(
        {
          type: 'naviserver:theme',
          token: resizeToken,
          theme: resolvedThemeRef.current,
        },
        '*',
      );
    }
  }
  return (
    <div className="tw:grid tw:gap-2">
      {error && (
        <div
          role="alert"
          className="tw:grid tw:gap-3 tw:rounded-xl tw:border tw:border-danger/40 tw:bg-danger/10 tw:p-4 tw:text-sm tw:text-[var(--badge-red-text)]"
        >
          <p className="tw:m-0">
            {error}{' '}
            {contribution.scope === 'create'
              ? 'This creation screen is required.'
              : 'Common server controls remain available.'}
          </p>
          <Button
            type="button"
            variant="secondary"
            className="tw:justify-self-start"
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
          title={contribution.titles?.[locale] || contribution.title}
          srcDoc={`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src data:; font-src data:; media-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'"><style id="naviserver-native-theme">${getPluginScreenTheme(initialTheme)}</style><script>(function(){var t=${JSON.stringify(resizeToken)},o=0,r=0,lh=0;function a(m){if(m==='light'||m==='dark'){document.documentElement.setAttribute('data-theme',m);document.documentElement.style.colorScheme=m;}}a(${JSON.stringify(initialTheme)});window.addEventListener('message',function(e){var d=e&&e.data;if(d&&d.type==='naviserver:theme'&&d.token===t)a(d.theme);});function m(){r=0;var b=document.body;if(!b)return;var h=Math.ceil(b.getBoundingClientRect().height);if(h>0&&h!==lh){lh=h;parent.postMessage({type:'naviserver:resize',token:t,height:h},'*');}}function s(){var b=document.body;if(!b)return;if(!o&&typeof ResizeObserver==='function'){o=1;new ResizeObserver(s).observe(b);}if(typeof requestAnimationFrame==='function'){if(!r)r=requestAnimationFrame(m);}else{m();}}window.addEventListener('DOMContentLoaded',s);window.addEventListener('load',s);s();})();</script>${html}`}
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
          className={`tw:w-full tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark ${contribution.scope !== 'create' && frameHeight === null ? 'tw:min-h-[500px]' : ''}`.trim()}
          style={
            frameHeight !== null
              ? { height: `${frameHeight}px` }
              : contribution.scope === 'create'
                ? { height: '280px' }
                : undefined
          }
          onLoad={connect}
          onError={() => fail('Plugin screen could not be loaded.')}
        />
      )}
      {html === null && !error && (
        <p
          role="status"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-dark/60 tw:p-4 tw:text-sm tw:text-text-muted"
        >
          Loading plugin screen…
        </p>
      )}
    </div>
  );
}
