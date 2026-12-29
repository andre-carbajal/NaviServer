import tailwind from 'bun-plugin-tailwind';
import { cpSync, existsSync, rmSync } from 'node:fs';
import path from 'node:path';

const rootDir = import.meta.dir;
const distDir = path.resolve(rootDir, 'dist');
const publicDir = path.resolve(rootDir, 'public');
const entrypoint = path.resolve(rootDir, 'index.html');

rmSync(distDir, { recursive: true, force: true });

const readEnv = (name: string): string | undefined => {
  const value = process.env[name]?.trim();
  return value ? value : undefined;
};

const apiBaseUrl =
  readEnv('BUN_PUBLIC_API_BASE_URL') ?? readEnv('VITE_API_BASE_URL') ?? '';
const apiPort =
  readEnv('BUN_PUBLIC_API_PORT') ?? readEnv('VITE_API_PORT') ?? '';
const wsBaseUrl =
  readEnv('BUN_PUBLIC_WS_BASE_URL') ?? readEnv('VITE_WS_BASE_URL') ?? '';

const clientEnv = {
  DEV: false,
  PROD: true,
  MODE: 'production',
  BASE_URL: '/',
  BUN_PUBLIC_API_BASE_URL: apiBaseUrl,
  BUN_PUBLIC_API_PORT: apiPort,
  BUN_PUBLIC_WS_BASE_URL: wsBaseUrl,
  VITE_API_BASE_URL: apiBaseUrl,
  VITE_API_PORT: apiPort,
  VITE_WS_BASE_URL: wsBaseUrl,
};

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
    'process.env.VITE_API_BASE_URL': JSON.stringify(apiBaseUrl),
    'process.env.VITE_API_PORT': JSON.stringify(apiPort),
    'process.env.VITE_WS_BASE_URL': JSON.stringify(wsBaseUrl),
    'import.meta.env': JSON.stringify(clientEnv),
  },
});

if (!result.success) {
  for (const log of result.logs) {
    console.error(log);
  }
  process.exit(1);
}

if (existsSync(publicDir)) {
  cpSync(publicDir, distDir, { recursive: true });
}

console.log(
  `Built ${result.outputs.length} bundle outputs to ${path.relative(process.cwd(), distDir) || 'dist'}`,
);
