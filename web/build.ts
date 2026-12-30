import tailwind from 'bun-plugin-tailwind';
import { existsSync, rmSync } from 'node:fs';
import path from 'node:path';

import { readEnv } from './serve-shared';

const rootDir = import.meta.dir;
const distDir = path.resolve(rootDir, 'dist');
const publicDir = path.resolve(rootDir, 'public');
const entrypoint = path.resolve(rootDir, 'index.html');

rmSync(distDir, { recursive: true, force: true });

const apiBaseUrl = readEnv('BUN_PUBLIC_API_BASE_URL') ?? '';
const apiPort = readEnv('BUN_PUBLIC_API_PORT') ?? '';
const wsBaseUrl = readEnv('BUN_PUBLIC_WS_BASE_URL') ?? '';

const result = await Bun.build({
  entrypoints: [entrypoint],
  outdir: distDir,
  target: 'browser',
  publicPath: '/',
  splitting: true,
  minify: true,
  sourcemap: 'none',
  naming: {
    entry: '[name].[ext]',
    chunk: 'assets/[name]-[hash].[ext]',
    asset: 'assets/[name]-[hash].[ext]',
  },
  plugins: [tailwind],
  define: {
    'process.env.NODE_ENV': JSON.stringify('production'),
    'process.env.BUN_PUBLIC_API_BASE_URL': JSON.stringify(apiBaseUrl),
    'process.env.BUN_PUBLIC_API_PORT': JSON.stringify(apiPort),
    'process.env.BUN_PUBLIC_WS_BASE_URL': JSON.stringify(wsBaseUrl),
  },
});

if (!result.success) {
  for (const log of result.logs) {
    console.error(log);
  }
  process.exit(1);
}

if (existsSync(publicDir)) {
  const indexSource = await Bun.file(entrypoint).text();
  const bundledPublicAssets = new Set(
    Array.from(
      indexSource.matchAll(/["']\.\/public\/([^"']+)["']/g),
      (match) => match[1],
    ),
  );
  const glob = new Bun.Glob('**/*');
  for (const rel of glob.scanSync({ cwd: publicDir, onlyFiles: true })) {
    const normalizedRel = rel.split(path.sep).join('/');
    if (bundledPublicAssets.has(normalizedRel)) {
      continue;
    }
    const srcPath = path.join(publicDir, rel);
    const destPath = path.join(distDir, rel);
    await Bun.write(destPath, Bun.file(srcPath));
  }
}

console.log(
  `Built ${result.outputs.length} bundle outputs to ${path.relative(process.cwd(), distDir) || 'dist'}`,
);
