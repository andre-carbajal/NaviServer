import { existsSync, readdirSync } from 'node:fs';
import path from 'node:path';

const readEnv = (name: string): string | undefined => {
  const value = process.env[name]?.trim();
  return value ? value : undefined;
};

// Normalize legacy VITE_* env vars into BUN_PUBLIC_* in a child process when
// needed so Bun's static HTML bundler sees them in its initial environ snapshot.
const needsEnvBridge =
  (!readEnv('BUN_PUBLIC_API_BASE_URL') &&
    Boolean(readEnv('VITE_API_BASE_URL'))) ||
  (!readEnv('BUN_PUBLIC_API_PORT') && Boolean(readEnv('VITE_API_PORT'))) ||
  (!readEnv('BUN_PUBLIC_WS_BASE_URL') && Boolean(readEnv('VITE_WS_BASE_URL')));

if (needsEnvBridge && process.env.__NAVISERVER_ENV_BRIDGED !== '1') {
  const child = Bun.spawn([process.execPath, ...Bun.argv.slice(1)], {
    cwd: process.cwd(),
    stdin: 'inherit',
    stdout: 'inherit',
    stderr: 'inherit',
    env: {
      ...process.env,
      __NAVISERVER_ENV_BRIDGED: '1',
      BUN_PUBLIC_API_BASE_URL:
        readEnv('BUN_PUBLIC_API_BASE_URL') ??
        readEnv('VITE_API_BASE_URL') ??
        '',
      BUN_PUBLIC_API_PORT:
        readEnv('BUN_PUBLIC_API_PORT') ?? readEnv('VITE_API_PORT') ?? '',
      BUN_PUBLIC_WS_BASE_URL:
        readEnv('BUN_PUBLIC_WS_BASE_URL') ?? readEnv('VITE_WS_BASE_URL') ?? '',
    },
  });

  const forwardSignal = (signal: NodeJS.Signals) => {
    child.kill(signal);
  };
  process.on('SIGINT', forwardSignal);
  process.on('SIGTERM', forwardSignal);

  const code = await child.exited;
  process.exit(code);
}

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

function collectPublicRoutes(
  publicDir: string,
): Record<string, () => Response> {
  const routes: Record<string, () => Response> = {};
  if (!existsSync(publicDir)) return routes;

  const walk = (dir: string) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const fullPath = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(fullPath);
      } else if (entry.isFile()) {
        const rel = path
          .relative(publicDir, fullPath)
          .split(path.sep)
          .join('/');
        routes[`/${rel}`] = () => new Response(Bun.file(fullPath));
      }
    }
  };

  walk(publicDir);
  return routes;
}

const cli = parseCliArgs(Bun.argv.slice(2));
const port = cli.port ?? (Number(process.env.PORT) || 5173);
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

const { default: indexHtml } = await import('./index.html');
const publicRoutes = collectPublicRoutes(
  path.resolve(import.meta.dir, 'public'),
);

const server = Bun.serve({
  port,
  hostname,
  development: {
    hmr: true,
    console: true,
  },
  routes: {
    '/api/docs': proxyToBackend,
    '/api/docs/*': proxyToBackend,
    '/api/openapi.yaml': proxyToBackend,
    '/api/openapi.json': proxyToBackend,
    ...publicRoutes,
    '/*': indexHtml,
  },
});

console.log(`NaviServer web dev server running at ${server.url}`);
