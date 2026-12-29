import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { pluginsApi } from '../../services/plugins';
import { PluginIcon } from './PluginIcon';

vi.mock('../../services/plugins', () => ({
  pluginsApi: { assetResource: vi.fn() },
}));

const createObjectURL = vi.fn(() => 'blob:plugin-icon');
const revokeObjectURL = vi.fn();
let originalCreateObjectURL: PropertyDescriptor | undefined;
let originalRevokeObjectURL: PropertyDescriptor | undefined;

beforeEach(() => {
  vi.clearAllMocks();
  originalCreateObjectURL = Object.getOwnPropertyDescriptor(
    URL,
    'createObjectURL',
  );
  originalRevokeObjectURL = Object.getOwnPropertyDescriptor(
    URL,
    'revokeObjectURL',
  );
  Object.defineProperty(URL, 'createObjectURL', {
    configurable: true,
    value: createObjectURL,
  });
  Object.defineProperty(URL, 'revokeObjectURL', {
    configurable: true,
    value: revokeObjectURL,
  });
  vi.mocked(pluginsApi.assetResource).mockResolvedValue({
    data: new Blob(['icon'], { type: 'image/png' }),
  } as never);
});

afterEach(() => {
  cleanup();
  if (originalCreateObjectURL) {
    Object.defineProperty(URL, 'createObjectURL', originalCreateObjectURL);
  } else {
    Reflect.deleteProperty(URL, 'createObjectURL');
  }
  if (originalRevokeObjectURL) {
    Object.defineProperty(URL, 'revokeObjectURL', originalRevokeObjectURL);
  } else {
    Reflect.deleteProperty(URL, 'revokeObjectURL');
  }
  vi.restoreAllMocks();
});

describe('PluginIcon', () => {
  it('loads declared icons through the authenticated plugin asset API', async () => {
    const { container } = render(
      <PluginIcon
        pluginId="fixture-game"
        version="2.1.0"
        icon="assets/game.png"
        name="Fixture Game"
      />,
    );

    await waitFor(() =>
      expect(pluginsApi.assetResource).toHaveBeenCalledWith(
        'fixture-game',
        '2.1.0',
        'assets/game.png',
      ),
    );
    await waitFor(() =>
      expect(container.querySelector('img')?.getAttribute('src')).toBe(
        'blob:plugin-icon',
      ),
    );
    expect(container.querySelector('img')?.getAttribute('alt')).toBe('');
  });

  it('does not request missing icons and shows a generic fallback', () => {
    render(<PluginIcon pluginId="fixture" version="1" name="Fixture" />);

    expect(screen.getByText('F')).toBeTruthy();
    expect(pluginsApi.assetResource).not.toHaveBeenCalled();
  });

  it('falls back when the downloaded image cannot be decoded', async () => {
    const { container } = render(
      <PluginIcon
        pluginId="fixture"
        version="1"
        icon="assets/broken.png"
        name="Fixture"
      />,
    );
    const image = await waitFor(() => {
      const result = container.querySelector('img');
      expect(result).toBeTruthy();
      return result!;
    });

    fireEvent.error(image);

    expect(screen.getByText('F')).toBeTruthy();
  });

  it('falls back when the asset is unavailable', async () => {
    vi.mocked(pluginsApi.assetResource).mockRejectedValueOnce(
      new Error('not found'),
    );
    render(
      <PluginIcon
        pluginId="fixture"
        version="1"
        icon="assets/missing.png"
        name="Fixture"
      />,
    );

    expect(await screen.findByText('F')).toBeTruthy();
    expect(pluginsApi.assetResource).toHaveBeenCalledWith(
      'fixture',
      '1',
      'assets/missing.png',
    );
  });
});
