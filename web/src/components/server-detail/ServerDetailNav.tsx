import {
  BarChart3,
  HardDrive,
  Package,
  Settings2,
  Terminal,
  Users,
} from 'lucide-react';

import { ServerDetailNavigation } from './ServerDetailNavigation';

export type DetailTab =
  'performance' | 'console' | 'players' | 'files' | 'addons' | 'settings';

interface ServerDetailNavProps {
  activeTab: DetailTab;
  addonsLabel: string;
  supportsAddons: boolean;
  onSelect: (tab: DetailTab) => void;
}

const items = [
  ['performance', 'Performance', BarChart3],
  ['console', 'Console', Terminal],
  ['players', 'Players', Users],
  ['files', 'Files', HardDrive],
] as const;

export const ServerDetailNav = ({
  activeTab,
  addonsLabel,
  supportsAddons,
  onSelect,
}: ServerDetailNavProps) => {
  return (
    <ServerDetailNavigation
      active={activeTab}
      items={[
        ...items.map(([value, label, Icon]) => ({
          value,
          label,
          icon: <Icon size={16} />,
        })),
        ...(supportsAddons
          ? [
              {
                value: 'addons',
                label: addonsLabel,
                icon: <Package size={16} />,
              },
            ]
          : []),
        { value: 'settings', label: 'Settings', icon: <Settings2 size={16} /> },
      ]}
      onSelect={(value) => onSelect(value as DetailTab)}
    />
  );
};
