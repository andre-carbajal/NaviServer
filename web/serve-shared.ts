export const readEnv = (name: string): string | undefined => {
  const value = process.env[name]?.trim();
  return value ? value : undefined;
};

export function parseCliArgs(args: string[]): {
  port?: number;
  host?: string;
} {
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

export function resolveBackendOrigin(): string {
  const backendPort = readEnv('BUN_PUBLIC_API_PORT') ?? '23009';
  return (
    readEnv('BUN_PUBLIC_API_BASE_URL') ?? `http://localhost:${backendPort}`
  ).replace(/\/+$/, '');
}

export function createBackendProxyRoutes(backendOrigin: string) {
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

  return {
    '/api/docs': proxyToBackend,
    '/api/docs/*': proxyToBackend,
    '/api/openapi.yaml': proxyToBackend,
    '/api/openapi.json': proxyToBackend,
  };
}
