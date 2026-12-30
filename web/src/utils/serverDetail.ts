import type { Server } from '../types';

const MINEATAR_BASE_URL = 'https://api.mineatar.io/head';
const STEVE_UUID = '8667ba71-b85a-4004-af54-457a9734eed7';

type ServerPowerAction = null | 'start' | 'stop' | 'restart' | 'kill';

export const getAvatarUrl = (uuid?: string) =>
  `${MINEATAR_BASE_URL}/${encodeURIComponent(uuid || STEVE_UUID)}?scale=8&overlay=true`;

export const upsertPropertyLine = (
  content: string,
  key: string,
  value: string,
) => {
  const normalized = content.replaceAll('\r\n', '\n');
  const lines = normalized.split('\n');
  let updated = false;
  const nextLines = lines.map((line) => {
    const trimmed = line.trim();
    if (trimmed === '' || trimmed.startsWith('#') || !line.includes('=')) {
      return line;
    }

    const [rawKey] = line.split('=', 1);
    if (rawKey.trim() !== key) {
      return line;
    }

    updated = true;
    return `${key}=${value}`;
  });

  if (!updated) {
    if (nextLines.length > 0 && nextLines.at(-1) !== '') {
      nextLines.push('');
    }
    nextLines.push(`${key}=${value}`);
  }

  return nextLines.join('\n');
};

export const getPowerControlState = (
  status: Server['status'],
  powerAction: ServerPowerAction,
) => ({
  stopDisabled:
    status === 'STARTING' || status === 'STOPPING' || powerAction !== null,
  moreDisabled: status === 'STARTING' || powerAction !== null,
  restartDisabled: status === 'STOPPING' || powerAction !== null,
  killDisabled: powerAction !== null,
});

const parseMinecraftVersionParts = (value: string): number[] | null => {
  const normalized = value.trim().toLowerCase().replace(/^v/, '');
  if (normalized === '') return null;

  const parts = normalized.split('.');
  const parsed: number[] = [];

  for (const part of parts) {
    const digits = /^\d+/.exec(part)?.[0];
    if (!digits) return null;
    parsed.push(Number(digits));
  }

  return parsed;
};

export const compareMinecraftVersions = (
  a: string,
  b: string,
): number | null => {
  const left = parseMinecraftVersionParts(a);
  const right = parseMinecraftVersionParts(b);
  if (!left || !right) return null;

  const maxLen = Math.max(left.length, right.length);
  for (let i = 0; i < maxLen; i += 1) {
    const lv = left[i] ?? 0;
    const rv = right[i] ?? 0;
    if (lv > rv) return 1;
    if (lv < rv) return -1;
  }
  return 0;
};

export const isFutureMinecraftVersion = (
  candidate: string,
  current: string,
) => {
  const comparison = compareMinecraftVersions(candidate, current);
  return comparison !== null && comparison > 0;
};
