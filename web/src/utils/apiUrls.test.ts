import { describe, expect, it } from 'bun:test';

import {
  type ApiUrlEnv,
  type BrowserLocationLike,
  getClientEnv,
  normalizeBaseUrl,
  resolveApiBaseUrl,
  resolveWsBaseUrl,
} from './apiUrls';

const baseLocation: BrowserLocationLike = {
  host: 'panel.example.com',
  hostname: 'panel.example.com',
  protocol: 'https:',
};

const makeEnv = (overrides: Partial<ApiUrlEnv> = {}): ApiUrlEnv => ({
  DEV: false,
  ...overrides,
});

describe('api url helpers', () => {
  it('normalizes trailing slashes', () => {
    expect(normalizeBaseUrl('https://api.example.com/')).toBe(
      'https://api.example.com',
    );
  });

  it('prefers explicit API base URL from BUN_PUBLIC or VITE env', () => {
    expect(
      resolveApiBaseUrl(
        makeEnv({ BUN_PUBLIC_API_BASE_URL: 'https://bun.example.com/' }),
        baseLocation,
      ),
    ).toBe('https://bun.example.com');

    expect(
      resolveApiBaseUrl(
        makeEnv({ VITE_API_BASE_URL: 'https://api.example.com/' }),
        baseLocation,
      ),
    ).toBe('https://api.example.com');
  });

  it('uses a configured API port when provided', () => {
    expect(
      resolveApiBaseUrl(
        makeEnv({ BUN_PUBLIC_API_PORT: '25000' }),
        baseLocation,
      ),
    ).toBe('https://panel.example.com:25000');

    expect(
      resolveApiBaseUrl(makeEnv({ VITE_API_PORT: '24000' }), baseLocation),
    ).toBe('https://panel.example.com:24000');
  });

  it('falls back to the dev API port in development', () => {
    expect(resolveApiBaseUrl(makeEnv({ DEV: true }), baseLocation)).toBe(
      'https://panel.example.com:23009',
    );
  });

  it('uses the browser origin in production when no env overrides exist', () => {
    expect(resolveApiBaseUrl(makeEnv(), baseLocation)).toBe(
      'https://panel.example.com',
    );
  });

  it('derives websocket URLs from the resolved API URL', () => {
    expect(resolveWsBaseUrl('https://api.example.com')).toBe(
      'wss://api.example.com',
    );
    expect(resolveWsBaseUrl('http://localhost:23009')).toBe(
      'ws://localhost:23009',
    );
  });

  it('prefers an explicit websocket base URL when provided', () => {
    expect(
      resolveWsBaseUrl('https://api.example.com', {
        ...makeEnv(),
        BUN_PUBLIC_WS_BASE_URL: 'wss://bun-socket.example.com/',
      }),
    ).toBe('wss://bun-socket.example.com');

    expect(
      resolveWsBaseUrl('https://api.example.com', {
        ...makeEnv(),
        VITE_WS_BASE_URL: 'wss://socket.example.com/',
      }),
    ).toBe('wss://socket.example.com');
  });

  it('reads BUN_PUBLIC and legacy VITE variables in getClientEnv', () => {
    const prevBunBase = process.env.BUN_PUBLIC_API_BASE_URL;
    const prevVitePort = process.env.VITE_API_PORT;

    try {
      process.env.BUN_PUBLIC_API_BASE_URL = ' https://bun.example.com ';
      process.env.VITE_API_PORT = '24001';

      const env = getClientEnv();
      expect(env.BUN_PUBLIC_API_BASE_URL).toBe('https://bun.example.com');
      expect(env.VITE_API_PORT).toBe('24001');
    } finally {
      if (prevBunBase === undefined) {
        delete process.env.BUN_PUBLIC_API_BASE_URL;
      } else {
        process.env.BUN_PUBLIC_API_BASE_URL = prevBunBase;
      }

      if (prevVitePort === undefined) {
        delete process.env.VITE_API_PORT;
      } else {
        process.env.VITE_API_PORT = prevVitePort;
      }
    }
  });
});
