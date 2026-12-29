import { existsSync, statSync } from 'node:fs';
import path from 'node:path';

const distDir = path.resolve(import.meta.dir, 'dist');
const indexHtmlPath = path.join(distDir, 'index.html');

if (!existsSync(indexHtmlPath)) {
  console.error('Missing dist/index.html. Run `bun run build` first.');
  process.exit(1);
}

const readEnv = (name: string): string | undefined => {
  const value = process.env[name]?.trim();
  return value ? value : undefined;
};

function parseCliArgs(args: string[]): { port?: number; host?: string } {
  const parsed: { port?: number; host?: string } = {};
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--port' && args[i + 1]) {
      const value = Number(args[++i]);
      if (Number.isFinite(value) && value > 0) parsed.port = value;
    } else if (arg.startsWith('--port=')) {
      const value = Number(arg.slice('--port='.length));
      if (Number.isFinite(value) && value > 0) parsed.port = value;
    } else if (arg === '--host' && args[i + 1]) {
      parsed.host = args[++i];
    } else if (arg.startsWith('--host=')) {
      parsed.host = arg.slice('--host='.length);
    }
  }
  return parsed;
}

const cli = parseCliArgs(Bun.argv.slice(2));
const port = cli.port ?? (Number(process.env.PORT) || 4173);
const hostname = cli.host ?? (readEnv('HOST') || 'localhost');

const backendPort =
  readEnv('BUN_PUBLIC_API_PORT') ?? readEnv('VITE_API_PORT') ?? '23009';
const backendOrigin = (
  readEnv('BUN_PUBLIC_API_BASE_URL') ??
  readEnv('VITE_API_BASE_URL') ??
  `http://localhost:${backendPort}`
).replace(/\/+$/, '');

const proxyToBackend = async (req: Request): Promise<Response> => {
  const url = new URL(req.url);
  const targetUrl = new URL(url.pathname + url.search, backendOrigin);
  const headers = new Headers(req.headers);
  headers.set('host', targetUrl.host);

  try {
    return await fetch(targetUrl.toString(), {
      method: req.method,
      headers,
      body:
        req.method === 'GET' || req.method === 'HEAD' ? undefined : req.body,
      redirect: 'manual',
    });
  } catch (error) {
    const message = error instanceof Error ? error.message : 'Bad Gateway';
    return new Response(`Proxy error (${backendOrigin}): ${message}`, {
      status: 502,
    });
  }
};

const server = Bun.serve({
  port,
  hostname,
  routes: {
    '/api/docs': proxyToBackend,
    '/api/docs/*': proxyToBackend,
    '/api/openapi.yaml': proxyToBackend,
    '/api/openapi.json': proxyToBackend,
  },
  fetch(req) {
    const url = new URL(req.url);
    let decodedPath: string;
    try {
      decodedPath = decodeURIComponent(url.pathname);
    } catch {
      return new Response('Bad Request', { status: 400 });
    }
    const candidate = path.resolve(distDir, `.${decodedPath}`);
    const isInsideDist =
      candidate === distDir || candidate.startsWith(`${distDir}${path.sep}`);

    if (isInsideDist && existsSync(candidate) && statSync(candidate).isFile()) {
      return new Response(Bun.file(candidate));
    }

    return new Response(Bun.file(indexHtmlPath));
  },
});

console.log(`NaviServer web preview running at ${server.url}`);
