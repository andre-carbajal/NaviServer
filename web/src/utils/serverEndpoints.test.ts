import { describe, expect, it } from 'bun:test';

import type { Server } from '../types';
import { getDisplayServerEndpoints } from './serverEndpoints';

describe('getDisplayServerEndpoints', () => {
  it('advertises the configured host and keeps wildcard binds separate', () => {
    const server = {
      port: 19132,
      endpoints: [
        { name: 'signaling', protocol: 'tcp', host: '0.0.0.0', port: 19132 },
        {
          name: 'gameplay-0',
          protocol: 'udp',
          host: '::',
          port: 19133,
          portEnd: 19142,
        },
      ],
    } as Server;

    expect(getDisplayServerEndpoints(server, 'game.example')).toEqual([
      {
        id: 'signaling-tcp-19132',
        label: 'Signaling',
        protocol: 'tcp',
        address: 'game.example:19132',
        bind: 'All interfaces',
      },
      {
        id: 'gameplay-0-udp-19133',
        label: 'Gameplay',
        protocol: 'udp',
        address: 'game.example:19133-19142',
        bind: 'All interfaces',
      },
    ]);
  });

  it('brackets IPv6 public addresses and never advertises invalid ports or wildcard hosts', () => {
    const server = {
      port: 0,
      endpoints: [
        { name: 'ipv6', protocol: 'udp', host: '2001:db8::1', port: 19133 },
        { name: 'zero', protocol: 'tcp', port: 0 },
      ],
    } as Server;

    expect(getDisplayServerEndpoints(server, '::1')).toEqual([
      {
        id: 'ipv6-udp-19133',
        label: 'IPv6',
        protocol: 'udp',
        address: '[::1]:19133',
        bind: '2001:db8::1',
      },
    ]);
    expect(getDisplayServerEndpoints(server, '0.0.0.0')[0]?.address).toBe(
      'localhost:19133',
    );
    expect(
      getDisplayServerEndpoints(
        {
          port: 19132,
          endpoints: [
            { name: 'game', protocol: 'udp', host: '[::]', port: 19132 },
          ],
        } as Server,
        '0:0:0:0:0:0:0:0',
      )[0],
    ).toMatchObject({
      address: 'localhost:19132',
      bind: 'All interfaces',
    });
  });
});
