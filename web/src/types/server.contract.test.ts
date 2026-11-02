import { describe, expect, it } from 'vitest';

import type { Server } from './index';

describe('server DTO compatibility', () => {
  it('accepts legacy Java responses without recipe metadata', () => {
    const server: Server = {
      id: 'legacy',
      name: 'Java world',
      version: '1.21.1',
      loader: 'paper',
      port: 25565,
      ram: 4096,
      status: 'STOPPED',
    };

    expect(server.recipeId).toBeUndefined();
    expect(server.loader).toBe('paper');
  });

  it('accepts additive recipe pins, endpoints and configuration revisions', () => {
    const server: Server = {
      id: 'recipe',
      name: 'Dedicated world',
      version: '2.0.0',
      loader: '',
      port: 19132,
      ram: 2048,
      status: 'STOPPED',
      pluginId: 'game-recipes',
      providerId: 'recipe-tools',
      typeId: 'recipe.example',
      recipeId: 'example',
      recipeVersion: '2.0.0',
      recipeDigest: 'sha256',
      configurationRevision: 3,
      endpoints: [{ name: 'game', protocol: 'udp', port: 19132 }],
    };

    expect(server.recipeDigest).toBe('sha256');
    expect(server.endpoints?.[0].protocol).toBe('udp');
    expect(server.configurationRevision).toBe(3);
  });
});
