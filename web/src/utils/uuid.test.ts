import { afterEach, describe, expect, it } from 'bun:test';

import { generateUuid } from './uuid';

const UUID_V4_REGEX =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

describe('generateUuid', () => {
  const originalRandomUuid = Object.getOwnPropertyDescriptor(
    crypto,
    'randomUUID',
  );

  afterEach(() => {
    if (originalRandomUuid) {
      Object.defineProperty(crypto, 'randomUUID', originalRandomUuid);
    }
  });

  it('uses crypto.randomUUID when available', () => {
    const id = generateUuid();
    expect(UUID_V4_REGEX.test(id)).toBe(true);
  });

  it('falls back to crypto.getRandomValues in non-secure contexts', () => {
    Object.defineProperty(crypto, 'randomUUID', {
      configurable: true,
      value: undefined,
    });

    const first = generateUuid();
    const second = generateUuid();

    expect(UUID_V4_REGEX.test(first)).toBe(true);
    expect(UUID_V4_REGEX.test(second)).toBe(true);
    expect(first).not.toBe(second);
  });
});
