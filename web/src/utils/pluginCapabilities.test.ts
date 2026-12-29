import { describe, expect, it } from 'bun:test';

import { supportsCapabilities } from './pluginCapabilities';

describe('supportsCapabilities', () => {
  const capabilities = {
    console: true,
    files: true,
    backups: true,
    players: true,
    addons: false,
    metrics: [{ id: 'ticks', name: 'Ticks', type: 'integer' }],
  };

  it('requires every declared capability', () => {
    expect(
      supportsCapabilities(capabilities, ['players', 'metric:ticks']),
    ).toBe(true);
    expect(supportsCapabilities(capabilities, ['players', 'addons'])).toBe(
      false,
    );
    expect(supportsCapabilities(capabilities, ['metric:unknown'])).toBe(false);
    expect(supportsCapabilities(undefined, ['players'])).toBe(false);
  });

  it('allows contributions without optional capability requirements', () => {
    expect(supportsCapabilities(undefined)).toBe(true);
  });
});
