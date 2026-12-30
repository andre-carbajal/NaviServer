import { existsSync, statSync } from 'node:fs';
import path from 'node:path';

import {
  createBackendProxyRoutes,
  parseCliArgs,
  readEnv,
  resolveBackendOrigin,
} from './serve-shared';

const distDir = path.resolve(import.meta.dir, 'dist');
const indexHtmlPath = path.join(distDir, 'index.html');

if (!existsSync(indexHtmlPath)) {
  console.error('Missing dist/index.html. Run `bun run build` first.');
  process.exit(1);
}

const cli = parseCliArgs(Bun.argv.slice(2));
const port = cli.port ?? (Number(process.env.PORT) || 4173);
const hostname = cli.host ?? (readEnv('HOST') || 'localhost');
const backendOrigin = resolveBackendOrigin();

const server = Bun.serve({
  port,
  hostname,
  routes: createBackendProxyRoutes(backendOrigin),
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
