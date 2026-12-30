import { existsSync } from 'node:fs';
import path from 'node:path';

import {
  createBackendProxyRoutes,
  parseCliArgs,
  readEnv,
  resolveBackendOrigin,
} from './serve-shared';

function collectPublicRoutes(
  publicDir: string,
): Record<string, () => Response> {
  const routes: Record<string, () => Response> = {};
  if (!existsSync(publicDir)) return routes;

  const glob = new Bun.Glob('**/*');
  for (const rel of glob.scanSync({ cwd: publicDir, onlyFiles: true })) {
    const fullPath = path.join(publicDir, rel);
    const routePath = `/${rel.split(path.sep).join('/')}`;
    routes[routePath] = () => new Response(Bun.file(fullPath));
  }

  return routes;
}

const cli = parseCliArgs(Bun.argv.slice(2));
const port = cli.port ?? (Number(process.env.PORT) || 5173);
const hostname = cli.host ?? (readEnv('HOST') || 'localhost');
const backendOrigin = resolveBackendOrigin();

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
    ...createBackendProxyRoutes(backendOrigin),
    ...publicRoutes,
    '/*': indexHtml,
  },
});

console.log(`NaviServer web dev server running at ${server.url}`);
