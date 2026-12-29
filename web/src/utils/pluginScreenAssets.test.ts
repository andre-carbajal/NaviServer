import { describe, expect, it, vi } from 'bun:test';

import {
  MAX_PLUGIN_SCREEN_RESOURCE_BYTES,
  inlinePluginScreenAssets,
} from './pluginScreenAssets';

function cssTextFromDataUri(value: string): string {
  const encoded = value.split(',', 2)[1];
  return new TextDecoder().decode(
    Uint8Array.from(atob(encoded), (character) => character.charCodeAt(0)),
  );
}

describe('inlinePluginScreenAssets', () => {
  it('loads only declared relative resources and rewrites nested CSS assets', async () => {
    const assets: Record<string, Blob> = {
      'ui/styles/main.css': new Blob(
        [
          '@import "./theme.css"; /* url(ignored.png) */ .banner { background: url("../images/bg.webp") }',
        ],
        { type: 'text/css' },
      ),
      'ui/styles/theme.css': new Blob(['.title { color: green }'], {
        type: 'text/css',
      }),
      'ui/images/bg.webp': new Blob([new Uint8Array([2, 3])], {
        type: 'image/webp',
      }),
      'ui/images/logo.png': new Blob([new Uint8Array([1, 2])], {
        type: 'image/png',
      }),
    };
    const loadResource = vi.fn(async (path: string) => {
      const asset = assets[path];
      if (!asset) throw new Error(`Unexpected asset request: ${path}`);
      return asset;
    });

    const html = await inlinePluginScreenAssets(
      '<link rel="stylesheet" href="./styles/main.css"><img src="./images/logo.png">',
      'ui/index.html',
      Object.keys(assets),
      loadResource,
    );
    const document = new DOMParser().parseFromString(html, 'text/html');
    const stylesheet =
      document.querySelector('link')?.getAttribute('href') ?? '';
    const image = document.querySelector('img')?.getAttribute('src') ?? '';

    expect(stylesheet).toMatch(/^data:text\/css;base64,/);
    expect(image).toMatch(/^data:image\/png;base64,/);
    expect(cssTextFromDataUri(stylesheet)).toContain('data:text/css;base64,');
    expect(cssTextFromDataUri(stylesheet)).toContain('data:image/webp;base64,');
    expect(loadResource.mock.calls.map(([path]) => path).sort()).toEqual(
      Object.keys(assets).sort(),
    );
    expect(html).not.toContain('ignored.png');
  });

  it('does not fetch remote URLs from packaged HTML or CSS', async () => {
    const loadResource = vi.fn();
    const html = await inlinePluginScreenAssets(
      '<img src="https://example.invalid/image.png"><style>.a{background:url(https://example.invalid/bg.png)}</style>',
      'ui/index.html',
      [],
      loadResource,
    );

    expect(loadResource).not.toHaveBeenCalled();
    expect(html).toContain('https://example.invalid/image.png');
  });

  it('fails closed when a relative asset is not declared', async () => {
    const loadResource = vi.fn();
    await expect(
      inlinePluginScreenAssets(
        '<img src="./private.png">',
        'ui/index.html',
        [],
        loadResource,
      ),
    ).rejects.toThrow('not declared');
    expect(loadResource).not.toHaveBeenCalled();
  });

  it('rejects cyclic CSS imports and resource sets beyond the byte limit', async () => {
    const cyclic: Record<string, Blob> = {
      'ui/a.css': new Blob(['@import "./b.css";'], { type: 'text/css' }),
      'ui/b.css': new Blob(['@import "./a.css";'], { type: 'text/css' }),
    };
    await expect(
      inlinePluginScreenAssets(
        '<link rel="stylesheet" href="./a.css">',
        'ui/index.html',
        Object.keys(cyclic),
        async (path) => cyclic[path],
      ),
    ).rejects.toThrow('Cyclic');

    const tooLarge = {
      size: MAX_PLUGIN_SCREEN_RESOURCE_BYTES + 1,
      type: 'image/png',
      arrayBuffer: vi.fn(),
    } as unknown as Blob;
    await expect(
      inlinePluginScreenAssets(
        '<img src="./large.png">',
        'ui/index.html',
        ['ui/large.png'],
        async () => tooLarge,
      ),
    ).rejects.toThrow('size limit');
    expect(tooLarge.arrayBuffer).not.toHaveBeenCalled();
  });

  it('caps the number of resources materialized for one contribution', async () => {
    const paths = Array.from({ length: 129 }, (_, index) => `ui/${index}.png`);
    const html = paths
      .map((path) => `<img src="./${path.slice('ui/'.length)}">`)
      .join('');
    const loadResource = vi.fn(
      async () => new Blob([new Uint8Array([1])], { type: 'image/png' }),
    );

    await expect(
      inlinePluginScreenAssets(html, 'ui/index.html', paths, loadResource),
    ).rejects.toThrow('too many packaged resources');
    expect(loadResource).toHaveBeenCalledTimes(128);
  });
});
