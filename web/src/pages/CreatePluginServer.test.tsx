import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';
import { MemoryRouter, useLocation } from 'react-router-dom';

import { apiInstance } from '../services/api';
import { pluginsApi } from '../services/plugins';
import CreatePluginServer from './CreatePluginServer';

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ user: { id: 'owner', role: 'admin' } }),
}));
vi.mock('../services/api', () => ({ apiInstance: { get: vi.fn() } }));
vi.mock('../services/plugins', () => ({
  pluginsApi: {
    contributions: vi.fn().mockResolvedValue({ data: [] }),
    recipeTerms: vi.fn().mockResolvedValue({ data: [] }),
    asset: vi.fn().mockResolvedValue({ data: '<p>Custom game form</p>' }),
    assetResource: vi.fn(),
    types: vi.fn(),
    create: vi.fn(),
    job: vi.fn(),
    cancelJob: vi.fn(),
  },
}));
vi.mock('../components/plugins/PluginScreen', () => ({
  PluginScreen: ({
    contribution,
    onDraft,
  }: {
    contribution: { title: string };
    onDraft?: (
      draft: {
        name: string;
        version: string;
        configuration: Record<string, unknown>;
      },
      valid: boolean,
    ) => void;
  }) => (
    <section>
      <p title={contribution.title}>{contribution.title}</p>
      <button
        type="button"
        onClick={() =>
          onDraft?.(
            {
              name: 'Test server',
              version: '1.0',
              configuration: { port: 25565 },
            },
            true,
          )
        }
      >
        Provide plugin draft
      </button>
      <button
        type="button"
        onClick={() =>
          onDraft?.({ name: '', version: '', configuration: {} }, false)
        }
      >
        Report invalid plugin draft
      </button>
    </section>
  ),
}));
function Location() {
  const location = useLocation();
  return (
    <output aria-label="Current route">
      {location.pathname}
      {location.search}
    </output>
  );
}
function mount(path = '/plugin-servers/new') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <CreatePluginServer />
      <Location />
    </MemoryRouter>,
  );
}
async function submit() {
  await screen.findByRole('option', { name: 'Fixture native' });
  fireEvent.change(screen.getByLabelText('Server type'), {
    target: { value: 'fixture/native' },
  });
  await screen.findByTitle('Fixture creation');
  fireEvent.click(screen.getByRole('button', { name: 'Provide plugin draft' }));
  await waitFor(() =>
    expect(
      (
        screen.getByRole('button', {
          name: 'Install server',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(false),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Install server' }));
}
beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(pluginsApi.contributions).mockResolvedValue({
    data: [
      {
        pluginId: 'fixture',
        version: '1.0.0',
        ui: [
          {
            id: 'create',
            title: 'Fixture creation',
            scope: 'create',
            typeId: 'native',
            path: 'create.html',
          },
        ],
      },
    ],
  } as never);
  vi.mocked(pluginsApi.types).mockResolvedValue({
    data: [
      {
        pluginId: 'fixture',
        pluginVersion: '1.0.0',
        typeId: 'native',
        name: 'Fixture native',
        configuration: { type: 'object' },
        capabilities: {},
      },
    ],
  } as never);
  vi.mocked(apiInstance.get).mockResolvedValue({ data: [] } as never);
  vi.mocked(pluginsApi.create).mockResolvedValue({
    data: { id: 'operation-1', status: 'running' },
  } as never);
  vi.mocked(pluginsApi.cancelJob).mockResolvedValue({
    data: { status: 'cancelling' },
  } as never);
});
afterEach(cleanup);
describe('asynchronous plugin server preparation', () => {
  it('keeps creation blocked until every required agreement is accepted', async () => {
    const terms = [
      {
        id: 'game-terms',
        title: 'Game terms',
        url: 'https://example.com/terms',
        version: 'current',
      },
    ];
    vi.mocked(apiInstance.get).mockResolvedValue({ data: terms } as never);
    mount();
    await screen.findByRole('option', { name: 'Fixture native' });
    fireEvent.change(screen.getByLabelText('Server type'), {
      target: { value: 'fixture/native' },
    });
    await screen.findByTitle('Fixture creation');
    fireEvent.click(
      screen.getByRole('button', { name: 'Provide plugin draft' }),
    );
    const consent = await screen.findByRole('checkbox');
    const submitButton = screen.getByRole('button', { name: 'Install server' });
    expect((submitButton as HTMLButtonElement).disabled).toBe(true);

    fireEvent.submit(submitButton.closest('form')!);
    expect(pluginsApi.create).not.toHaveBeenCalled();

    fireEvent.click(consent);
    await waitFor(() =>
      expect((submitButton as HTMLButtonElement).disabled).toBe(false),
    );
    fireEvent.submit(submitButton.closest('form')!);
    await waitFor(() => expect(pluginsApi.create).toHaveBeenCalledTimes(1));
    expect(pluginsApi.create).toHaveBeenCalledWith(
      expect.objectContaining({
        consent: terms.map(({ id, version }) => ({ id, version })),
      }),
    );
  });

  it('navigates only to the final server ID, not the operation ID', async () => {
    vi.mocked(pluginsApi.job).mockResolvedValue({
      data: {
        id: 'operation-1',
        kind: 'install',
        pluginId: 'fixture',
        state: 'succeeded',
        result: { id: 'actual-server' },
      },
    } as never);
    mount();
    await submit();
    await waitFor(() =>
      expect(screen.getByLabelText('Current route').textContent).toBe(
        '/servers/actual-server',
      ),
    );
    expect(pluginsApi.create).toHaveBeenCalledTimes(1);
    expect(pluginsApi.job).toHaveBeenCalledWith('operation-1');
  });
  it('creates servers without offering or sending an existing installation path', async () => {
    mount();
    expect(
      await screen.findByRole('heading', { name: 'Create server' }),
    ).toBeTruthy();
    await submit();
    expect(screen.queryByLabelText(/existing installation path/i)).toBeNull();
    expect(screen.queryByRole('button', { name: 'Import server' })).toBeNull();
    const request = vi.mocked(pluginsApi.create).mock.calls[0][0];
    expect(request).not.toHaveProperty('importPath');
  });
  it('shows port ownership and strips mapped port values from custom drafts', async () => {
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'fixture',
          pluginVersion: '1.0.0',
          typeId: 'native',
          name: 'Fixture native',
          configuration: {
            type: 'object',
            properties: { port: { type: 'integer', default: 25565 } },
          },
          capabilities: {},
          portAllocations: [
            { name: 'game', protocol: 'tcp', configKey: 'port' },
          ],
        },
      ],
    } as never);
    mount();
    fireEvent.change(await screen.findByLabelText('Server type'), {
      target: { value: 'fixture/native' },
    });
    await screen.findByTitle('Fixture creation');
    fireEvent.click(
      screen.getByRole('button', { name: 'Provide plugin draft' }),
    );
    await waitFor(() =>
      expect(
        (
          screen.getByRole('button', {
            name: 'Install server',
          }) as HTMLButtonElement
        ).disabled,
      ).toBe(false),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Install server' }));
    await waitFor(() => expect(pluginsApi.create).toHaveBeenCalledOnce());
    expect(
      vi.mocked(pluginsApi.create).mock.calls[0][0].configuration,
    ).not.toHaveProperty('port');
  });
  it('shows progress and sends a correlated cancellation without re-submitting', async () => {
    vi.mocked(pluginsApi.job).mockResolvedValue({
      data: {
        id: 'operation-1',
        state: 'running',
        progress: 42,
        message: 'Downloading',
      },
    } as never);
    mount();
    await submit();
    await screen.findByText(/Downloading/);
    expect((screen.getByRole('progressbar') as HTMLProgressElement).value).toBe(
      42,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel preparation' }));
    await waitFor(() =>
      expect(pluginsApi.cancelJob).toHaveBeenCalledWith('operation-1'),
    );
    expect(screen.getByLabelText('Current route').textContent).toContain(
      '?job=operation-1',
    );
    expect(pluginsApi.create).toHaveBeenCalledTimes(1);
  });
  it.each(['failed', 'interrupted', 'cancelled'] as const)(
    'renders terminal %s without automatic retry',
    async (state) => {
      vi.mocked(pluginsApi.job).mockResolvedValue({
        data: {
          id: 'operation-1',
          state,
          errorCode: 'PROVIDER_ERROR',
          error:
            'Operation failed; inspect plugin availability and existing data before retrying.',
        },
      } as never);
      mount();
      await submit();
      await screen.findByText(
        state === 'failed'
          ? /Server preparation failed/
          : state === 'interrupted'
            ? /Preparation interrupted\./
            : /Preparation cancelled\./,
      );
      expect(pluginsApi.create).toHaveBeenCalledTimes(1);
      expect(screen.queryByText('Operation details')).toBeNull();
      expect(screen.queryByText('PROVIDER_ERROR')).toBeNull();
      expect(screen.getByLabelText('Current route').textContent).not.toContain(
        '/servers/',
      );
    },
  );
  it('explains unsupported hosts without exposing the error code or plugin messages', async () => {
    vi.mocked(pluginsApi.job).mockResolvedValue({
      data: {
        id: 'operation-1',
        state: 'failed',
        errorCode: 'unsupported_host',
        error:
          'This plugin cannot install or run servers on the current operating system or architecture. Check the plugin supported platforms. No automatic retry.',
        message: 'raw plugin error details',
      },
    } as never);
    mount();
    await submit();

    expect(
      await screen.findByRole('heading', {
        name: 'This game server cannot run on this system',
      }),
    ).toBeTruthy();
    expect(
      screen.getByText(
        /This plugin cannot install or run servers on the current operating system or architecture\./,
      ),
    ).toBeTruthy();
    expect(screen.queryByText('unsupported_host')).toBeNull();
    expect(screen.queryByText('raw plugin error details')).toBeNull();
    expect(screen.queryByText('Operation details')).toBeNull();
    expect(screen.queryByRole('button', { name: /retry/i })).toBeNull();
  });
  it('resumes a job from its URL after refresh without replaying creation', async () => {
    vi.mocked(pluginsApi.job).mockResolvedValue({
      data: { id: 'resume', state: 'running', message: 'Preparing' },
    } as never);
    mount('/plugin-servers/new?job=resume');
    await screen.findByText(/Preparation running/);
    expect(pluginsApi.job).toHaveBeenCalledWith('resume');
    expect(pluginsApi.create).not.toHaveBeenCalled();
  });
});

describe('embedded game selection', () => {
  it('loads game icons from optional type metadata', async () => {
    vi.mocked(pluginsApi.assetResource).mockRejectedValueOnce(
      new Error('missing fixture icon'),
    );
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'fixture',
          pluginVersion: '2.0.0',
          typeId: 'native',
          name: 'Fixture native',
          icon: 'assets/native.png',
          configuration: { type: 'object' },
          capabilities: {},
        },
      ],
    } as never);

    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );

    expect(
      await screen.findByRole('button', { name: /Fixture native/ }),
    ).toBeTruthy();
    await waitFor(() =>
      expect(pluginsApi.assetResource).toHaveBeenCalledWith(
        'fixture',
        '2.0.0',
        'assets/native.png',
      ),
    );
  });

  it('asks for an available game type before showing configuration', async () => {
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Install server' })).toBeNull();
    fireEvent.click(
      await screen.findByRole('button', { name: /Fixture native/ }),
    );
    expect(await screen.findByTitle('Fixture creation')).toBeTruthy();
    expect(screen.queryByLabelText('Available games')).toBeNull();
    expect(screen.queryByLabelText(/existing installation path/i)).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Create server' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: /Change/ }));
    expect(await screen.findByLabelText('Available games')).toBeTruthy();
    expect(screen.queryByTitle('Fixture creation')).toBeNull();
  });
  it('blocks an executable plugin type with no declared create screen', async () => {
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'bedrock',
          pluginVersion: '1.0.0',
          typeId: 'bedrock',
          name: 'Bedrock',
          configuration: {
            type: 'object',
            properties: {
              port: { type: 'integer', title: 'Server port', default: 19132 },
            },
            required: ['port'],
          },
          capabilities: {},
        },
      ],
    } as never);
    vi.mocked(pluginsApi.contributions).mockResolvedValue({
      data: [],
    } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: /Bedrock/ }));

    expect(
      await screen.findByText(
        /Compatibility error: this plugin does not declare/,
      ),
    ).toBeTruthy();
    expect(screen.queryByLabelText('Server port *')).toBeNull();
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(screen.queryByTitle(/creation/i)).toBeNull();
    expect(
      (
        screen.getByRole('button', {
          name: 'Install server',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    fireEvent.submit(
      screen.getByRole('button', { name: 'Install server' }).closest('form')!,
    );
    expect(pluginsApi.create).not.toHaveBeenCalled();
  });
  it('blocks creation when lookup fails and still blocks after a retry finds no create screen', async () => {
    vi.mocked(pluginsApi.contributions)
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ data: [] } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: /Fixture native/ }),
    );

    expect(
      await screen.findByText(/Creation is blocked until they can be checked/),
    ).toBeTruthy();
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(
      (
        screen.getByRole('button', {
          name: 'Install server',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(
      await screen.findByText(
        /Compatibility error: this plugin does not declare/,
      ),
    ).toBeTruthy();
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(
      (
        screen.getByRole('button', {
          name: 'Install server',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    expect(pluginsApi.contributions).toHaveBeenCalledTimes(2);
    expect(
      screen.queryByRole('button', { name: /standard configuration/i }),
    ).toBeNull();
  });
  it('keeps a declared executable create screen authoritative after an invalid draft', async () => {
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'fixture',
          pluginVersion: '1.0.0',
          typeId: 'native',
          name: 'Fixture native',
          configuration: {
            type: 'object',
            properties: {
              port: { type: 'integer', title: 'Schema fallback port' },
            },
          },
          capabilities: {},
        },
      ],
    } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: /Fixture native/ }),
    );
    expect(await screen.findByTitle('Fixture creation')).toBeTruthy();
    fireEvent.click(
      screen.getByRole('button', { name: 'Report invalid plugin draft' }),
    );

    expect(screen.queryByLabelText('Schema fallback port')).toBeNull();
    expect(
      (
        screen.getByRole('button', {
          name: 'Install server',
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    fireEvent.submit(
      screen.getByRole('button', { name: 'Install server' }).closest('form')!,
    );
    expect(pluginsApi.create).not.toHaveBeenCalled();
  });
  it('creates a pinned recipe type with explicit terms despite unavailable plugin screens', async () => {
    const recipe = {
      id: 'example.dedicated',
      version: '1.0.0',
      digest: 'a'.repeat(64),
    };
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'game-recipes',
          typeId: 'recipe.example.dedicated',
          name: 'Example Dedicated Server',
          configuration: {
            type: 'object',
            properties: {
              gamePort: { type: 'integer', default: 25565 },
            },
            required: ['gamePort'],
          },
          portAllocations: [
            {
              name: 'game',
              protocol: 'tcp',
              configKey: 'gamePort',
              primary: true,
            },
          ],
          capabilities: {},
          recipe,
        },
      ],
    } as never);
    vi.mocked(pluginsApi.contributions).mockRejectedValueOnce(
      new Error('plugin screens unavailable'),
    );
    vi.mocked(pluginsApi.recipeTerms).mockResolvedValue({
      data: [
        {
          id: 'terms',
          title: 'Publisher terms',
          url: 'https://example.com/terms',
          version: '1',
        },
      ],
    } as never);
    vi.mocked(pluginsApi.create).mockRejectedValueOnce(
      new Error('connection lost after send'),
    );
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: /Example Dedicated Server/ }),
    );
    await screen.findByText(/Recipe revision 1.0.0/);
    expect(screen.queryByLabelText('Game port')).toBeNull();
    expect(await screen.findByText('Publisher terms')).toBeTruthy();
    expect(
      screen.queryByText(/Could not check plugin creation screens/),
    ).toBeNull();
    fireEvent.change(screen.getByLabelText('Name'), {
      target: { value: 'Reviewed recipe' },
    });
    fireEvent.click(screen.getByRole('checkbox'));
    const submitButton = screen.getByRole('button', {
      name: 'Prepare from recipe',
    });
    await waitFor(() =>
      expect((submitButton as HTMLButtonElement).disabled).toBe(false),
    );
    fireEvent.click(submitButton);
    expect(await screen.findByText('connection lost after send')).toBeTruthy();
    const firstRequestId = vi.mocked(pluginsApi.create).mock.calls[0][0]
      .requestId;
    fireEvent.click(submitButton);
    await waitFor(() => expect(pluginsApi.create).toHaveBeenCalledTimes(2));
    expect(pluginsApi.recipeTerms).toHaveBeenCalledWith(recipe);
    expect(vi.mocked(pluginsApi.create).mock.calls[1][0].requestId).toBe(
      firstRequestId,
    );
    expect(
      vi.mocked(pluginsApi.create).mock.calls[0][0].configuration,
    ).not.toHaveProperty('gamePort');
    expect(
      vi.mocked(pluginsApi.create).mock.calls[1][0].configuration,
    ).not.toHaveProperty('gamePort');
    expect(pluginsApi.create).toHaveBeenCalledWith(
      expect.objectContaining({
        pluginId: 'game-recipes',
        typeId: 'recipe.example.dedicated',
        recipe,
        consent: [{ id: 'terms', version: '1' }],
      }),
    );
  });
  it('uses an optional provider create screen only when its declared capability is present', async () => {
    const recipe = {
      id: 'example.dedicated',
      version: '2.0.0',
      digest: 'b'.repeat(64),
    };
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'game-recipes',
          providerId: 'recipe-tools',
          typeId: 'recipe.example.dedicated',
          name: 'Example Dedicated Server',
          configuration: { type: 'object' },
          capabilities: { players: true },
          recipe,
        },
      ],
    } as never);
    vi.mocked(pluginsApi.contributions).mockResolvedValue({
      data: [
        {
          pluginId: 'recipe-tools',
          version: '1.2.0',
          ui: [
            {
              id: 'recipe-create',
              title: 'Recipe creation',
              scope: 'create',
              typeId: 'recipe.example.dedicated',
              path: 'create.html',
              requiresCapabilities: ['players'],
            },
          ],
        },
      ],
    } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: /Example Dedicated Server/ }),
    );
    expect(await screen.findByTitle('Recipe creation')).toBeTruthy();
    expect(screen.queryByLabelText('Name')).toBeNull();
    expect(
      screen.queryByRole('button', { name: /standard configuration/i }),
    ).toBeNull();
  });
  it('omits a provider screen when the recipe does not advertise its capability', async () => {
    vi.mocked(pluginsApi.types).mockResolvedValue({
      data: [
        {
          pluginId: 'game-recipes',
          providerId: 'recipe-tools',
          typeId: 'recipe.example.dedicated',
          name: 'Example Dedicated Server',
          configuration: { type: 'object' },
          capabilities: { players: false },
          recipe: {
            id: 'example.dedicated',
            version: '2.0.0',
            digest: 'b'.repeat(64),
          },
        },
      ],
    } as never);
    vi.mocked(pluginsApi.contributions).mockResolvedValue({
      data: [
        {
          pluginId: 'recipe-tools',
          version: '1.2.0',
          ui: [
            {
              id: 'recipe-create',
              title: 'Recipe creation',
              scope: 'create',
              typeId: 'recipe.example.dedicated',
              path: 'create.html',
              requiresCapabilities: ['players'],
            },
          ],
        },
      ],
    } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: /Example Dedicated Server/ }),
    );
    expect(await screen.findByLabelText('Name')).toBeTruthy();
    expect(screen.queryByTitle('Recipe creation')).toBeNull();
  });
  it('does not invent games when no plugin types are available', async () => {
    vi.mocked(pluginsApi.types).mockResolvedValue({ data: [] } as never);
    render(
      <MemoryRouter>
        <CreatePluginServer embedded />
      </MemoryRouter>,
    );
    expect(
      await screen.findByText(/No server types are available/),
    ).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'Manage plugins' }).getAttribute('href'),
    ).toBe('/plugins');
    expect(screen.queryByLabelText('Name')).toBeNull();
  });
});

it('uses declared custom creation UI as the only form', async () => {
  vi.mocked(apiInstance.get).mockResolvedValue({
    data: [
      {
        id: 'terms',
        title: 'Game terms',
        url: 'https://example.com/terms',
        version: '1',
      },
    ],
  } as never);
  vi.mocked(pluginsApi.contributions).mockResolvedValue({
    data: [
      {
        pluginId: 'fixture',
        version: '1.0.0',
        ui: [
          {
            id: 'create',
            title: 'Native creation',
            scope: 'create',
            typeId: 'native',
            path: 'create.html',
          },
        ],
      },
    ],
  } as never);
  render(
    <MemoryRouter>
      <CreatePluginServer embedded />
    </MemoryRouter>,
  );
  fireEvent.click(
    await screen.findByRole('button', { name: /Fixture native/ }),
  );
  await screen.findByTitle('Native creation');
  expect(screen.queryByLabelText('Name')).toBeNull();
  const consent = await screen.findByRole('checkbox');
  expect((consent as HTMLInputElement).checked).toBe(false);
  expect(
    (
      screen.getByRole('button', {
        name: 'Install server',
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  expect(screen.queryByLabelText('Name')).toBeNull();
  expect(
    screen.queryByRole('button', { name: /standard configuration/i }),
  ).toBeNull();
});
