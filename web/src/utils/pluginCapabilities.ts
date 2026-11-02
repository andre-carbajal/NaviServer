import type { Capabilities } from '../types/plugins';

export function supportsCapabilities(
  capabilities: Capabilities | undefined,
  required: string[] = [],
): boolean {
  return required.every((capability) => {
    if (capability === 'players') return capabilities?.players === true;
    if (capability === 'addons') return capabilities?.addons === true;
    const metricId = capability.startsWith('metric:')
      ? capability.slice('metric:'.length)
      : '';
    return Boolean(
      metricId &&
      capabilities?.metrics?.some((metric) => metric.id === metricId),
    );
  });
}
