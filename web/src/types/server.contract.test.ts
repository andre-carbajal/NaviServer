import { describe, expect, it } from 'bun:test';

import type { Server } from './index';

describe('server DTO compatibility', () => {
  it('accepts plugin server responses with endpoints and configuration revisions', () => {
    const server: Server = {
      id: 'java-1',
      name: 'Java world',
      version: '1.21.1',
      port: 25565,
      status: 'STOPPED',
      pluginId: 'minecraft-java',
      typeId: 'minecraft-java',
      configurationRevision: 3,
      endpoints: [{ name: 'game', protocol: 'tcp', port: 25565 }],
    };

    expect(server.pluginId).toBe('minecraft-java');
    expect(server.endpoints?.[0].protocol).toBe('tcp');
    expect(server.configurationRevision).toBe(3);
  });
});
