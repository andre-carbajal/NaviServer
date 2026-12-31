import type { Server, ServerMetadata } from '../types';

type ServerPowerAction = null | 'start' | 'stop' | 'restart' | 'kill';

const LOADER_NAMES: Record<string, string> = {
  vanilla: 'Vanilla',
  paper: 'Paper',
  fabric: 'Fabric',
  forge: 'Forge',
  neoforge: 'NeoForge',
  calcite: 'Calcite',
};

export const formatServerLoaderLabel = (
  metadata?: ServerMetadata,
): string | null => {
  const loader = metadata?.loader?.trim();
  if (!loader) return null;
  const base =
    LOADER_NAMES[loader.toLowerCase()] ??
    loader.charAt(0).toUpperCase() + loader.slice(1);
  const detail = metadata?.loaderVersion || metadata?.buildVersion;
  return detail ? `${base} ${detail}` : base;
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

const splitSubVersionSegments = (raw: string): number[] | null => {
  const cleaned = raw.trim().replace(/^v/i, '').split('-', 2)[0] ?? '';
  if (!cleaned) return null;
  const parts = cleaned.split('.');
  const out: number[] = [];
  for (const part of parts) {
    if (!/^\d+$/.test(part)) return null;
    out.push(Number(part));
  }
  return out;
};

export const isFutureSubVersion = (
  candidate: string,
  current: string,
  orderedCatalog: string[] = [],
): boolean => {
  const leftRaw = candidate.trim().replace(/^v/i, '');
  const rightRaw = current.trim().replace(/^v/i, '');
  if (
    !leftRaw ||
    !rightRaw ||
    leftRaw.toLowerCase() === rightRaw.toLowerCase()
  ) {
    return false;
  }

  const [leftMain, leftPre = ''] = leftRaw.split('-', 2);
  const [rightMain, rightPre = ''] = rightRaw.split('-', 2);
  const leftSegs = splitSubVersionSegments(leftMain);
  const rightSegs = splitSubVersionSegments(rightMain);
  if (leftSegs && rightSegs) {
    const maxLen = Math.max(leftSegs.length, rightSegs.length);
    for (let i = 0; i < maxLen; i += 1) {
      const lv = leftSegs[i] ?? 0;
      const rv = rightSegs[i] ?? 0;
      if (lv > rv) return true;
      if (lv < rv) return false;
    }
    if (!leftPre && rightPre) return true;
    if (leftPre && !rightPre) return false;
    return leftPre > rightPre;
  }

  const candidateIndex = orderedCatalog.indexOf(candidate);
  const currentIndex = orderedCatalog.indexOf(current);
  return (
    candidateIndex >= 0 && currentIndex >= 0 && candidateIndex < currentIndex
  );
};
