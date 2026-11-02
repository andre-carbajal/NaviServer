import { useEffect, useState } from 'react';

import { pluginsApi } from '../services/plugins';
import type { ContributionGroup } from '../types/plugins';

export function useContributions() {
  const [groups, setGroups] = useState<ContributionGroup[]>([]);
  useEffect(() => {
    let active = true;
    const load = () =>
      pluginsApi
        .contributions()
        .then((response) => {
          if (active)
            setGroups(
              (response.data ?? []).map((group) => ({
                ...group,
                ui: group.ui ?? [],
              })),
            );
        })
        .catch(() => {
          if (active) setGroups([]);
        });
    void load();
    const timer = window.setInterval(() => void load(), 10000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);
  return groups;
}
