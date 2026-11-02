const ASSET_ORIGIN = 'https://naviserver-assets.invalid';
const MAX_RESOURCE_COUNT = 128;
export const MAX_PLUGIN_SCREEN_RESOURCE_BYTES = 32 * 1024 * 1024;

const MIME_TYPES: Record<string, string> = {
  '.avif': 'image/avif',
  '.css': 'text/css',
  '.gif': 'image/gif',
  '.ico': 'image/x-icon',
  '.jpeg': 'image/jpeg',
  '.jpg': 'image/jpeg',
  '.js': 'text/javascript',
  '.mjs': 'text/javascript',
  '.mp3': 'audio/mpeg',
  '.mp4': 'video/mp4',
  '.ogg': 'audio/ogg',
  '.otf': 'font/otf',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.ttf': 'font/ttf',
  '.wav': 'audio/wav',
  '.webp': 'image/webp',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
};

type ResourceLoader = (path: string) => Promise<Blob>;

function resolveResourcePath(
  value: string,
  fromPath: string,
  resources: Set<string>,
): { path: string; fragment: string } | null {
  const reference = value.trim();
  if (
    !reference ||
    reference.startsWith('#') ||
    /^data:/i.test(reference) ||
    /^(?:[a-z][a-z\d+.-]*:|\/\/|\/)/i.test(reference)
  ) {
    return null;
  }

  let url: URL;
  try {
    url = new URL(reference, `${ASSET_ORIGIN}/${fromPath}`);
  } catch {
    throw new Error('Invalid plugin resource URL.');
  }
  if (url.origin !== ASSET_ORIGIN || url.search) {
    throw new Error('Plugin resource must be a relative packaged asset.');
  }

  let path: string;
  try {
    path = decodeURIComponent(url.pathname.slice(1));
  } catch {
    throw new Error('Invalid plugin resource path.');
  }
  if (!resources.has(path)) {
    throw new Error('Plugin resource is not declared by the contribution.');
  }
  return { path, fragment: url.hash };
}

async function replaceAsync(
  value: string,
  pattern: RegExp,
  replace: (match: RegExpMatchArray) => Promise<string>,
): Promise<string> {
  const matches = [...value.matchAll(pattern)];
  if (!matches.length) return value;

  let result = '';
  let offset = 0;
  for (const match of matches) {
    const index = match.index ?? offset;
    result += value.slice(offset, index);
    result += await replace(match);
    offset = index + match[0].length;
  }
  return result + value.slice(offset);
}

function mimeType(blob: Blob, path: string): string {
  const responseType = blob.type.trim();
  if (responseType && responseType !== 'application/octet-stream') {
    return responseType;
  }
  const extension = path.match(/\.[^./]+$/)?.[0].toLowerCase() ?? '';
  return MIME_TYPES[extension] ?? 'application/octet-stream';
}

async function dataUri(blob: Blob, type: string): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let binary = '';
  for (let offset = 0; offset < bytes.length; offset += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 0x8000));
  }
  return `data:${type};base64,${btoa(binary)}`;
}

function parseSrcset(value: string): { url: string; descriptor: string }[] {
  const candidates: { url: string; descriptor: string }[] = [];
  let offset = 0;
  while (offset < value.length) {
    while (offset < value.length && /[\s,]/.test(value[offset])) offset += 1;
    if (offset >= value.length) break;

    const start = offset;
    const isDataUri = value.slice(start, start + 5).toLowerCase() === 'data:';
    while (
      offset < value.length &&
      !/\s/.test(value[offset]) &&
      (isDataUri || value[offset] !== ',')
    ) {
      offset += 1;
    }
    const url = value.slice(start, offset).replace(/,+$/, '');
    while (offset < value.length && /\s/.test(value[offset])) offset += 1;

    const descriptorStart = offset;
    while (offset < value.length && value[offset] !== ',') offset += 1;
    const descriptor = value.slice(descriptorStart, offset).trim();
    candidates.push({ url, descriptor });
    if (value[offset] === ',') offset += 1;
  }
  return candidates;
}

export async function inlinePluginScreenAssets(
  html: string,
  entryPath: string,
  declaredResources: string[],
  loadResource: ResourceLoader,
): Promise<string> {
  const resources = new Set(declaredResources);
  const cache = new Map<string, Promise<string>>();
  let loadedBytes = 0;

  const loadAsset = async (
    path: string,
    stack: Set<string> = new Set(),
  ): Promise<string> => {
    if (stack.has(path)) throw new Error('Cyclic plugin CSS imports.');
    const cached = cache.get(path);
    if (cached) return cached;
    if (cache.size >= MAX_RESOURCE_COUNT) {
      throw new Error('Plugin screen uses too many packaged resources.');
    }

    const nextStack = new Set(stack).add(path);
    const pending = (async () => {
      const blob = await loadResource(path);
      if (!blob || typeof blob.arrayBuffer !== 'function') {
        throw new Error('Invalid plugin resource response.');
      }
      loadedBytes += blob.size;
      if (loadedBytes > MAX_PLUGIN_SCREEN_RESOURCE_BYTES) {
        throw new Error(
          'Plugin screen packaged resources exceed the size limit.',
        );
      }

      const type = mimeType(blob, path);
      if (type.split(';', 1)[0].trim().toLowerCase() !== 'text/css') {
        return dataUri(blob, type);
      }
      const css = await blob.text();
      const rewritten = await rewriteCss(css, path, nextStack);
      return dataUri(new Blob([rewritten], { type }), type);
    })();
    cache.set(path, pending);
    return pending;
  };

  const rewriteUrl = async (
    value: string,
    fromPath: string,
    stack: Set<string> = new Set(),
  ): Promise<string> => {
    const resource = resolveResourcePath(value, fromPath, resources);
    if (!resource) return value;
    return `${await loadAsset(resource.path, stack)}${resource.fragment}`;
  };

  const rewriteCss = async (
    css: string,
    fromPath: string,
    stack: Set<string>,
  ): Promise<string> => {
    const withoutComments = css.replace(/\/\*[\s\S]*?\*\//g, (comment) =>
      ' '.repeat(comment.length),
    );
    let rewritten = await replaceAsync(
      withoutComments,
      /url\(\s*(?:(['"])(.*?)\1|([^)]*?))\s*\)/gi,
      async (match) => {
        const raw = (match[2] ?? match[3] ?? '').trim();
        const asset = await rewriteUrl(raw, fromPath, stack);
        return `url("${asset.replace(/["\\]/g, '\\$&')}")`;
      },
    );
    rewritten = await replaceAsync(
      rewritten,
      /@import\s+(?!url\s*\()("([^"]*)"|'([^']*)')/gi,
      async (match) => {
        const raw = match[2] ?? match[3] ?? '';
        const asset = await rewriteUrl(raw, fromPath, stack);
        return `@import url("${asset.replace(/["\\]/g, '\\$&')}")`;
      },
    );
    return rewritten;
  };

  const template = document.createElement('template');
  template.innerHTML = html;
  const content = template.content;
  const pending: Promise<void>[] = [];

  for (const element of content.querySelectorAll(
    'script[src], img[src], source[src], audio[src], video[src], video[poster], track[src], input[type="image"][src], image[href], use[href], link[rel~="stylesheet"][href], link[rel~="icon"][href], link[rel~="preload"][href]',
  )) {
    for (const attribute of ['src', 'poster', 'href']) {
      const value = element.getAttribute(attribute);
      if (value === null) continue;
      pending.push(
        rewriteUrl(value, entryPath).then((rewritten) => {
          element.setAttribute(attribute, rewritten);
        }),
      );
    }
  }

  for (const element of content.querySelectorAll(
    'img[srcset], source[srcset]',
  )) {
    const value = element.getAttribute('srcset');
    if (value === null) continue;
    pending.push(
      Promise.all(
        parseSrcset(value).map(async ({ url, descriptor }) => {
          const rewritten = await rewriteUrl(url, entryPath);
          return `${rewritten}${descriptor ? ` ${descriptor}` : ''}`;
        }),
      ).then((candidates) => {
        element.setAttribute('srcset', candidates.join(', '));
      }),
    );
  }

  for (const element of content.querySelectorAll('[style]')) {
    const value = element.getAttribute('style');
    if (value === null) continue;
    pending.push(
      rewriteCss(value, entryPath, new Set()).then((rewritten) => {
        element.setAttribute('style', rewritten);
      }),
    );
  }

  for (const style of content.querySelectorAll('style')) {
    pending.push(
      rewriteCss(style.textContent ?? '', entryPath, new Set()).then(
        (rewritten) => {
          style.textContent = rewritten;
        },
      ),
    );
  }

  await Promise.all(pending);
  return template.innerHTML;
}
