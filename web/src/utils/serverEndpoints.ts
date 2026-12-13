import type { Server, ServerEndpoint } from '../types';

export interface DisplayServerEndpoint {
  id: string;
  label: string;
  protocol: 'tcp' | 'udp';
  address: string;
  bind: string;
}

const unbracket = (host: string) => host.trim().replace(/^\[(.*)\]$/, '$1');
const isWildcard = (host: string) =>
  host === '0.0.0.0' || host === '::' || /^(?:0+:){7}0+$/.test(host);

const usablePublicHost = (host: string) => {
  const value = unbracket(host);
  return value && !isWildcard(value) ? value : 'localhost';
};

const formatHostPort = (host: string, port: string) =>
  host.includes(':') ? `[${host}]:${port}` : `${host}:${port}`;

const endpointLabel = (name: string) => {
  const lower = name.toLowerCase();
  const family = lower.includes('ipv4')
    ? 'IPv4'
    : lower.includes('ipv6')
      ? 'IPv6'
      : '';
  if (lower.includes('signaling')) return 'Signaling';
  if (lower.startsWith('gameplay') || lower.startsWith('game-')) {
    return family ? `Gameplay ${family}` : 'Gameplay';
  }
  if (lower.startsWith('lan-')) return family ? `LAN ${family}` : 'LAN';
  return name
    .replace(/[-_]+/g, ' ')
    .replace(/ipv([46])/gi, (_, family: string) => `IPv${family}`)
    .replace(/\b\w/g, (character) => character.toUpperCase());
};

const endpointBind = (host?: string) => {
  const value = host ? unbracket(host) : '';
  if (!value || isWildcard(value)) return 'All interfaces';
  return value;
};

export function getDisplayServerEndpoints(
  server: Pick<Server, 'endpoints' | 'port'>,
  publicIP: string,
): DisplayServerEndpoint[] {
  const endpoints: ServerEndpoint[] = server.endpoints?.length
    ? server.endpoints
    : [{ name: 'game', protocol: 'tcp', port: server.port }];
  const publicHost = usablePublicHost(publicIP);

  return endpoints.flatMap((endpoint, index) => {
    if (
      !Number.isInteger(endpoint.port) ||
      endpoint.port < 1 ||
      endpoint.port > 65535
    ) {
      return [];
    }
    const end = endpoint.portEnd;
    const port =
      Number.isInteger(end) && end! > endpoint.port && end! <= 65535
        ? `${endpoint.port}-${end}`
        : String(endpoint.port);
    const name = endpoint.name?.trim() || `Endpoint ${index + 1}`;
    return [
      {
        id: `${name}-${endpoint.protocol}-${endpoint.port}`,
        label: endpointLabel(name),
        protocol: endpoint.protocol,
        address: formatHostPort(publicHost, port),
        bind: endpointBind(endpoint.host),
      },
    ];
  });
}
