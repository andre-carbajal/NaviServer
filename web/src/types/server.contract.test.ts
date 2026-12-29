import { describe, expect, it } from 'bun:test';

import type { Server } from './index';

describe('server DTO compatibility', () => {
  it('accepts plugin server responses without recipe metadata', () => {
    const server: Server = {
      id: 'java-1',
      name: 'Java world',
      version: '1.21.1',
      port: 25565,
      status: 'STOPPED',
      pluginId: 'minecraft-java',
      typeId: 'minecraft-java',
    };

    expect(server.recipeId).toBeUndefined();
    expect(server.pluginId).toBe('minecraft-java');
  });

  it('accepts additive recipe pins, endpoints and configuration revisions', () => {
    const server: Server = {
      id: 'recipe',
      name: 'Dedicated world',
      version: '2.0.0',
      port: 19132,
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
