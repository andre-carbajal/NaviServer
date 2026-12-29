export type ApiUrlEnv = {
  DEV: boolean;
  BUN_PUBLIC_API_BASE_URL?: string;
  BUN_PUBLIC_API_PORT?: number | string;
  BUN_PUBLIC_WS_BASE_URL?: string;
  VITE_API_BASE_URL?: string;
  VITE_API_PORT?: number | string;
  VITE_WS_BASE_URL?: string;
};

export type BrowserLocationLike = {
  host: string;
  hostname: string;
  protocol: string;
};

const DEV_API_PORT = 23009;

const readEnvString = (getter: () => unknown): string | undefined => {
  try {
    const value = getter();
    if (typeof value === 'number') {
      return String(value);
    }
    if (typeof value === 'string' && value.trim() !== '') {
      return value.trim();
    }
    return undefined;
  } catch {
    return undefined;
  }
};

export const getClientEnv = (): ApiUrlEnv => {
  const rawDev = (() => {
    try {
      const dev = import.meta.env?.DEV as unknown;
      if (typeof dev === 'boolean') return dev;
      if (typeof dev === 'string') return dev === 'true' || dev === '1';
      return false;
    } catch {
      return false;
    }
  })();

  const apiBaseUrl =
    readEnvString(() => process.env.BUN_PUBLIC_API_BASE_URL) ??
    readEnvString(() => process.env.VITE_API_BASE_URL) ??
    readEnvString(() => import.meta.env?.BUN_PUBLIC_API_BASE_URL) ??
    readEnvString(() => import.meta.env?.VITE_API_BASE_URL);

  const apiPort =
    readEnvString(() => process.env.BUN_PUBLIC_API_PORT) ??
    readEnvString(() => process.env.VITE_API_PORT) ??
    readEnvString(() => import.meta.env?.BUN_PUBLIC_API_PORT) ??
    readEnvString(() => import.meta.env?.VITE_API_PORT);

  const wsBaseUrl =
    readEnvString(() => process.env.BUN_PUBLIC_WS_BASE_URL) ??
    readEnvString(() => process.env.VITE_WS_BASE_URL) ??
    readEnvString(() => import.meta.env?.BUN_PUBLIC_WS_BASE_URL) ??
    readEnvString(() => import.meta.env?.VITE_WS_BASE_URL);

  return {
    DEV: rawDev,
    BUN_PUBLIC_API_BASE_URL: apiBaseUrl,
    BUN_PUBLIC_API_PORT: apiPort,
    BUN_PUBLIC_WS_BASE_URL: wsBaseUrl,
    VITE_API_BASE_URL: apiBaseUrl,
    VITE_API_PORT: apiPort,
    VITE_WS_BASE_URL: wsBaseUrl,
  };
};

export const normalizeBaseUrl = (value: string) =>
  value.endsWith('/') ? value.slice(0, -1) : value;

export const resolveApiBaseUrl = (
  env: ApiUrlEnv,
  location: BrowserLocationLike,
) => {
  const envBaseUrl = env.BUN_PUBLIC_API_BASE_URL ?? env.VITE_API_BASE_URL;
  if (typeof envBaseUrl === 'string' && envBaseUrl.trim() !== '') {
    return normalizeBaseUrl(envBaseUrl.trim());
  }

  const envApiPort = env.BUN_PUBLIC_API_PORT ?? env.VITE_API_PORT;
  let resolvedEnvApiPort = '';
  if (typeof envApiPort === 'number') {
    resolvedEnvApiPort = String(envApiPort);
  } else if (typeof envApiPort === 'string') {
    resolvedEnvApiPort = envApiPort;
  }

  if (resolvedEnvApiPort.trim() !== '') {
    return `${location.protocol}//${location.hostname}:${resolvedEnvApiPort.trim()}`;
  }

  if (env.DEV) {
    return `${location.protocol}//${location.hostname}:${DEV_API_PORT}`;
  }

  return normalizeBaseUrl(`${location.protocol}//${location.host}`);
};

export const resolveWsBaseUrl = (apiBaseUrl: string, env?: ApiUrlEnv) => {
  const envWsBaseUrl = env?.BUN_PUBLIC_WS_BASE_URL ?? env?.VITE_WS_BASE_URL;
  if (typeof envWsBaseUrl === 'string' && envWsBaseUrl.trim() !== '') {
    return normalizeBaseUrl(envWsBaseUrl.trim());
  }

  if (apiBaseUrl.startsWith('https://')) {
    return `wss://${apiBaseUrl.slice('https://'.length)}`;
  }
  if (apiBaseUrl.startsWith('http://')) {
    return `ws://${apiBaseUrl.slice('http://'.length)}`;
  }

  return apiBaseUrl;
};
