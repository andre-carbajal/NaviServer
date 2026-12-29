import { describe, expect, it } from 'bun:test';

import {
  compareMinecraftVersions,
  getPowerControlState,
  isFutureMinecraftVersion,
} from './serverDetail';

describe('server detail utilities', () => {
  it('keeps Kill available while a server is stopping', () => {
    expect(getPowerControlState('STOPPING', null)).toEqual({
      stopDisabled: true,
      moreDisabled: false,
      restartDisabled: true,
      killDisabled: false,
    });
    expect(getPowerControlState('STARTING', null).moreDisabled).toBe(true);
  });

  it('parses and compares Minecraft versions safely', () => {
    expect(compareMinecraftVersions('1.21.1', '1.21.2')).toBe(-1);
    expect(compareMinecraftVersions('v1.21.2', '1.21.2')).toBe(0);
    expect(compareMinecraftVersions('1.21.10', '1.21.2')).toBe(1);
    expect(compareMinecraftVersions('latest', '1.21.2')).toBeNull();
  });

  it('detects future versions relative to the current one', () => {
    expect(isFutureMinecraftVersion('1.21.3', '1.21.2')).toBe(true);
    expect(isFutureMinecraftVersion('1.21.2', '1.21.2')).toBe(false);
    expect(isFutureMinecraftVersion('latest', '1.21.2')).toBe(false);
  });
});
