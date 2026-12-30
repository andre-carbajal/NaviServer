import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'bun:test';

import { ThemeProvider, useTheme } from '../../context/ThemeContext';
import { I18nProvider, useTranslation } from '../../i18n';
import { pluginsApi } from '../../services/plugins';
import { PluginScreen } from './PluginScreen';

vi.mock('../../services/plugins', () => ({
  pluginsApi: {
    asset: vi.fn().mockResolvedValue({ data: '<h1>Screen</h1>' }),
    assetResource: vi.fn(),
    operation: vi.fn(),
  },
}));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});
describe('packaged extension screens', () => {
  it('uses an opaque sandbox without sharing credentials or host origin', async () => {
    render(
      <PluginScreen
        pluginId="test"
        version="1.0.0"
        contribution={{
          id: 'screen',
          title: 'Plugin screen',
          scope: 'global',
          path: 'screen.html',
        }}
      />,
    );
    const iframe = await screen.findByTitle('Plugin screen');
    expect(iframe.getAttribute('sandbox')).toBe('allow-scripts');
    expect(iframe.getAttribute('referrerpolicy')).toBe('no-referrer');
    expect(iframe.getAttribute('src')).toBeNull();
    expect(iframe.getAttribute('srcdoc')).toContain('<h1>Screen</h1>');
    expect(iframe.getAttribute('srcdoc')).toContain("connect-src 'none'");
  });
  it('injects native defaults before plugin CSS without relaxing iframe policy', async () => {
    vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
      data: '<style id="plugin-overrides">button { padding: 2rem; }</style>',
    } as never);
    render(
      <PluginScreen
        pluginId="test"
        version="1.0.0"
        contribution={{
          id: 'screen',
          title: 'Plugin screen',
          scope: 'global',
          path: 'screen.html',
        }}
      />,
    );

    const iframe = await screen.findByTitle('Plugin screen');
    const srcDoc = iframe.getAttribute('srcdoc') ?? '';
    expect(srcDoc.indexOf('id="naviserver-native-theme"')).toBeLessThan(
      srcDoc.indexOf('id="plugin-overrides"'),
    );
    expect(srcDoc).toContain('font: 400 1rem/1.5 Inter');
    expect(srcDoc).toContain('background: var(--bg-dark)');
    expect(srcDoc).toContain('padding: 0.5rem 0.75rem');
    expect(srcDoc).toContain('select, textarea):hover:not(:disabled)');
    expect(srcDoc).toContain('button:hover:not(:disabled)');
    expect(srcDoc).toContain('button:disabled');
    expect(srcDoc).toContain(':focus-visible');
    expect(srcDoc).toContain('outline: 3px solid var(--primary)');
    expect(srcDoc).toContain('--scrollbar-track');
    expect(srcDoc).toContain('scrollbar-width: thin');
    expect(srcDoc).toContain(':where(a)');
    expect(srcDoc).toContain("default-src 'none'");
    expect(iframe.getAttribute('sandbox')).toBe('allow-scripts');
  });
  it('embeds declared static resources in the opaque iframe document', async () => {
    vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
      data: '<img src="./logo.png">',
    } as never);
    vi.mocked(pluginsApi.assetResource).mockResolvedValueOnce({
      data: new Blob([new Uint8Array([1, 2])], { type: 'image/png' }),
    } as never);
    render(
      <PluginScreen
        pluginId="test"
        version="1.0.0"
        contribution={{
          id: 'screen',
          title: 'Plugin screen',
          scope: 'global',
          path: 'ui/screen.html',
          resources: ['ui/logo.png'],
        }}
      />,
    );

    const iframe = await screen.findByTitle('Plugin screen');
    expect(pluginsApi.assetResource).toHaveBeenCalledWith(
      'test',
      '1.0.0',
      'ui/logo.png',
    );
    expect(iframe.getAttribute('srcdoc')).toContain(
      'src="data:image/png;base64,',
    );
    expect(iframe.getAttribute('srcdoc')).toContain('img-src data:');
  });
  it('contains asset errors without replacing common controls', async () => {
    render(
      <PluginScreen
        pluginId="test"
        version="1.0.0"
        contribution={{
          id: 'screen',
          title: 'Plugin screen',
          scope: 'global',
          path: 'screen.html',
        }}
      />,
    );
    await screen.findByTitle('Plugin screen');
    vi.useFakeTimers();
    vi.stubGlobal(
      'MessageChannel',
      class {
        port1 = { postMessage: vi.fn(), close: vi.fn(), onmessage: null };
        port2 = {};
      },
    );
    fireEvent.load(screen.getByTitle('Plugin screen'));
    await import('@testing-library/react').then(({ act }) =>
      act(() => vi.advanceTimersByTime(10000)),
    );
    vi.useRealTimers();
    vi.unstubAllGlobals();
    expect(screen.getByRole('alert').textContent).toContain(
      'Common server controls remain available',
    );
  });
});

describe('creation message bridge', () => {
  async function setup(
    scope: 'create' | 'global' = 'create',
    disabled = false,
    recipe?: { id: string; version: string; digest: string },
  ) {
    const ports: {
      onmessage: ((event: { data: unknown }) => Promise<void>) | null;
      postMessage: ReturnType<typeof vi.fn>;
      close: ReturnType<typeof vi.fn>;
    }[] = [];
    vi.stubGlobal(
      'MessageChannel',
      class {
        port1 = { onmessage: null, postMessage: vi.fn(), close: vi.fn() };
        port2 = {};
        constructor() {
          ports.push(this.port1);
        }
      },
    );
    const onDraft = vi.fn();
    const props = {
      pluginId: 'test',
      version: '1.0.0',
      contribution: {
        id: 'creation',
        title: 'Creation',
        scope,
        path: 'create.html',
        operations: ['versions.list'],
      },
      onDraft,
      disabled,
      recipe,
    };
    const view = render(<PluginScreen {...props} />);
    const iframe = await screen.findByTitle('Creation');
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    const init = vi.spyOn(
      (iframe as HTMLIFrameElement).contentWindow!,
      'postMessage',
    );
    fireEvent.load(iframe);
    const port = ports[ports.length - 1];
    const send = async (data: unknown) => {
      await act(async () => {
        await port.onmessage!({ data });
      });
    };
    return { port, send, onDraft, props, view, init };
  }
  const draft = {
    type: 'naviserver:draft',
    valid: true,
    data: {
      name: 'Game',
      version: '1',
      configuration: { port: 19132 },
      importPath: '/managed/import',
      pluginId: 'evil',
      consent: ['accepted'],
    },
  };
  it('initializes without credentials, acknowledges ready and sends busy changes', async () => {
    const { send, port, props, view, init } = await setup();
    expect(init.mock.calls[0][0]).toEqual({
      type: 'naviserver:init',
      protocolMajor: 1,
      pluginId: 'test',
      version: '1.0.0',
      contributionId: 'creation',
      locale: 'en',
      serverId: undefined,
      recipe: undefined,
    });
    vi.useFakeTimers();
    await send({ type: 'naviserver:ready' });
    expect(port.postMessage).toHaveBeenCalledWith({
      type: 'naviserver:busy',
      busy: false,
    });
    expect(port.postMessage).toHaveBeenCalledWith({
      type: 'naviserver:locale',
      locale: 'en',
    });
    view.rerender(<PluginScreen {...props} disabled />);
    expect(port.postMessage).toHaveBeenCalledWith({
      type: 'naviserver:busy',
      busy: true,
    });
    await act(async () => vi.advanceTimersByTime(10000));
    expect(screen.queryByRole('alert')).toBeNull();
    view.unmount();
    expect(port.close).toHaveBeenCalled();
  });
  it('copies only allowed draft fields and reports invalid drafts without accepting consent', async () => {
    const { send, onDraft } = await setup();
    await send(draft);
    expect(onDraft).toHaveBeenCalledWith(
      {
        name: 'Game',
        version: '1',
        configuration: { port: 19132 },
      },
      true,
    );
    await send({ ...draft, valid: false });
    expect(onDraft.mock.calls[1][1]).toBe(false);
    await send({ ...draft, data: { ...draft.data, configuration: [] } });
    await send({ ...draft, valid: 'true' });
    expect(onDraft).toHaveBeenCalledTimes(4);
    expect(
      onDraft.mock.calls.slice(2).every(([, valid]) => valid === false),
    ).toBe(true);
  });
  it('invalidates a previously valid draft on screen error and retries the screen', async () => {
    const { send, onDraft } = await setup();
    await send(draft);
    await send({ ...draft, data: { ...draft.data, configuration: [] } });

    expect(onDraft.mock.calls.at(-1)).toEqual([
      { name: '', version: '', configuration: {} },
      false,
    ]);
    expect(screen.getByRole('alert').textContent).toContain(
      'This creation screen is required.',
    );
    fireEvent.click(
      screen.getByRole('button', { name: 'Retry plugin screen' }),
    );

    expect(screen.queryByTitle('Creation')).toBeNull();
    expect(await screen.findByTitle('Creation')).toBeTruthy();
    expect(pluginsApi.asset).toHaveBeenCalledTimes(2);
  });
  it.each([
    ['global', false],
    ['create', true],
  ] as const)('rejects draft scope=%s disabled=%s', async (scope, disabled) => {
    const { send, onDraft } = await setup(scope, disabled);
    await send(draft);
    expect(onDraft).not.toHaveBeenCalled();
  });
  it('rejects undeclared operations and binds allowed calls to the host identity', async () => {
    const { send, port } = await setup();
    await send({
      id: 'one',
      method: 'server.create',
      params: { pluginId: 'evil' },
    });
    expect(pluginsApi.operation).not.toHaveBeenCalled();
    expect(port.postMessage).toHaveBeenCalledWith({
      id: 'one',
      error: 'Operation not declared by this screen.',
    });
    vi.mocked(pluginsApi.operation).mockResolvedValue({
      data: ['1.0'],
    } as never);
    await send({
      id: 'two',
      method: 'versions.list',
      params: { pluginId: 'evil' },
    });
    expect(pluginsApi.operation).toHaveBeenCalledWith(
      'test',
      '1.0.0',
      'creation',
      'create.html',
      undefined,
      'versions.list',
      { pluginId: 'evil' },
      undefined,
    );
    expect(port.postMessage).toHaveBeenCalledWith({
      id: 'two',
      result: ['1.0'],
    });
  });
  it('sends provider version and pinned recipe identity with each bridge call', async () => {
    const recipe = {
      id: 'example.dedicated',
      version: '2.0.0',
      digest: 'b'.repeat(64),
    };
    const { send, init } = await setup('create', false, recipe);
    expect(init.mock.calls[0][0]).toEqual(
      expect.objectContaining({ version: '1.0.0', recipe }),
    );
    vi.mocked(pluginsApi.operation).mockResolvedValue({ data: [] } as never);
    await send({ id: 'request', method: 'versions.list', params: {} });
    expect(pluginsApi.operation).toHaveBeenCalledWith(
      'test',
      '1.0.0',
      'creation',
      'create.html',
      undefined,
      'versions.list',
      {},
      recipe,
    );
  });
});

it('never loads a previous plugin document under a new bridge identity', async () => {
  vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
    data: '<p>Plugin A private screen</p>',
  } as never);
  const view = render(
    <PluginScreen
      pluginId="a"
      version="1"
      contribution={{
        id: 'screen',
        title: 'A',
        scope: 'global',
        path: 'a.html',
      }}
    />,
  );
  expect((await screen.findByTitle('A')).getAttribute('srcdoc')).toContain(
    'Plugin A private screen',
  );
  let resolve!: (value: never) => void;
  vi.mocked(pluginsApi.asset).mockImplementationOnce(
    () =>
      new Promise((done) => {
        resolve = done;
      }),
  );
  view.rerender(
    <PluginScreen
      pluginId="b"
      version="2"
      contribution={{
        id: 'screen-b',
        title: 'B',
        scope: 'global',
        path: 'b.html',
      }}
    />,
  );
  expect(screen.queryByTitle('A')).toBeNull();
  expect(screen.queryByTitle('B')).toBeNull();
  expect(screen.getByRole('status').textContent).toContain(
    'Loading plugin screen',
  );
  await act(async () => resolve({ data: '<p>Plugin B screen</p>' } as never));
  const frame = await screen.findByTitle('B');
  expect(frame.getAttribute('srcdoc')).toContain('Plugin B screen');
  expect(frame.getAttribute('srcdoc')).not.toContain('Plugin A');
});

it('auto-resizes create-scope iframes from tokenized resize messages without forcing 500px height', async () => {
  vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
    data: '<form>Compact form</form>',
  } as never);
  render(
    <PluginScreen
      pluginId="java"
      version="1.0.0"
      contribution={{
        id: 'create-java',
        title: 'Minecraft Java',
        scope: 'create',
        typeId: 'minecraft-java',
        path: 'create.html',
      }}
    />,
  );

  const iframe = (await screen.findByTitle(
    'Minecraft Java',
  )) as HTMLIFrameElement;
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  expect(iframe.className).not.toContain('tw:min-h-[500px]');
  expect(iframe.style.height).toBe('280px');
  expect(iframe.contentWindow).toBeTruthy();

  const srcDoc = iframe.getAttribute('srcdoc') ?? '';
  const tokenMatch = srcDoc.match(/var t=("[^"]+")/);
  expect(tokenMatch).toBeTruthy();
  const token = JSON.parse(tokenMatch![1]) as string;

  act(() => {
    window.dispatchEvent(
      new MessageEvent('message', {
        source: iframe.contentWindow,
        data: { type: 'naviserver:resize', token: 'wrong-token', height: 420 },
      }),
    );
  });
  expect(iframe.style.height).toBe('280px');

  act(() => {
    window.dispatchEvent(
      new MessageEvent('message', {
        source: iframe.contentWindow,
        data: { type: 'naviserver:resize', token, height: 340 },
      }),
    );
  });
  expect(iframe.style.height).toBe('342px');
});

it('syncs active dark/light theme into sandboxed plugin iframes when toggled', async () => {
  vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
    data: '<p>Themed plugin</p>',
  } as never);

  const Harness = () => {
    const { setTheme } = useTheme();
    return (
      <>
        <button type="button" onClick={() => setTheme('light')}>
          Switch Light
        </button>
        <PluginScreen
          pluginId="theme-test"
          version="1.0.0"
          contribution={{
            id: 'themed',
            title: 'Themed screen',
            scope: 'global',
            path: 'screen.html',
          }}
        />
      </>
    );
  };

  render(
    <ThemeProvider>
      <Harness />
    </ThemeProvider>,
  );

  const iframe = (await screen.findByTitle(
    'Themed screen',
  )) as HTMLIFrameElement;
  const srcDoc = iframe.getAttribute('srcdoc') ?? '';
  expect(srcDoc).toContain(':root[data-theme="light"]');
  expect(srcDoc).toContain('naviserver:theme');

  const postSpy = vi.spyOn(iframe.contentWindow!, 'postMessage');
  fireEvent.click(screen.getByRole('button', { name: 'Switch Light' }));

  expect(postSpy).toHaveBeenCalledWith(
    expect.objectContaining({
      type: 'naviserver:theme',
      theme: 'light',
    }),
    '*',
  );
});

it('forwards locale in naviserver:init and notifies iframe when locale changes', async () => {
  vi.mocked(pluginsApi.asset).mockResolvedValueOnce({
    data: '<p>Localized plugin</p>',
  } as never);

  const Harness = () => {
    const { setLocale } = useTranslation();
    return (
      <>
        <button type="button" onClick={() => setLocale('es')}>
          Switch ES
        </button>
        <PluginScreen
          pluginId="locale-test"
          version="1.0.0"
          contribution={{
            id: 'localized',
            title: 'Players',
            titles: { en: 'Players', es: 'Jugadores' },
            scope: 'server',
            path: 'players.html',
          }}
          serverId="srv-1"
        />
      </>
    );
  };

  render(
    <I18nProvider>
      <ThemeProvider>
        <Harness />
      </ThemeProvider>
    </I18nProvider>,
  );

  const iframe = (await screen.findByTitle('Players')) as HTMLIFrameElement;
  const sentPorts: MessagePort[] = [];
  const postSpy = vi
    .spyOn(iframe.contentWindow!, 'postMessage')
    .mockImplementation(
      (
        _data: unknown,
        _origin?: string | WindowPostMessageOptions,
        transfer?: Transferable[],
      ) => {
        if (Array.isArray(transfer) && transfer[0]) {
          sentPorts.push(transfer[0] as MessagePort);
        }
      },
    );

  fireEvent.load(iframe);
  expect(postSpy).toHaveBeenCalledWith(
    expect.objectContaining({
      type: 'naviserver:init',
      locale: 'en',
      contributionId: 'localized',
      serverId: 'srv-1',
    }),
    '*',
    expect.any(Array),
  );
  const received: unknown[] = [];
  sentPorts[0].onmessage = (event) => {
    received.push(event.data);
  };
  fireEvent.click(screen.getByRole('button', { name: 'Switch ES' }));
  await waitFor(() =>
    expect(received).toContainEqual({
      type: 'naviserver:locale',
      locale: 'es',
    }),
  );
  expect(screen.getByTitle('Jugadores')).toBeTruthy();
});
