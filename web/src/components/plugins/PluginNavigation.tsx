import { Puzzle } from 'lucide-react';
import { NavLink, useParams } from 'react-router-dom';

import { useContributions } from '../../hooks/usePluginContributions';
import { PluginScreen } from './PluginScreen';

export function PluginNavigation({ onNavigate }: { onNavigate: () => void }) {
  const groups = useContributions();
  return (
    <>
      {groups.flatMap((group) =>
        group.ui
          .filter((ui) => ui.scope === 'global')
          .map((ui) => (
            <NavLink
              className={({ isActive }) =>
                `tw:flex tw:min-h-[38px] tw:items-center tw:justify-start tw:gap-2.5 tw:rounded-lg tw:px-3 tw:py-2 tw:text-sm tw:leading-snug tw:no-underline tw:transition-all tw:duration-200 tw:[&_svg]:shrink-0 ${
                  isActive
                    ? 'tw:bg-primary tw:text-white tw:hover:bg-primary-hover'
                    : 'tw:text-text-muted tw:hover:bg-primary/10 tw:hover:text-text-main'
                }`
              }
              key={`${group.pluginId}/${ui.id}`}
              to={`/extensions/${encodeURIComponent(group.pluginId)}/${encodeURIComponent(ui.id)}`}
              onClick={onNavigate}
            >
              <Puzzle size={18} />
              <span>{ui.title}</span>
            </NavLink>
          )),
      )}
    </>
  );
}
export function GlobalPluginScreen() {
  const { pluginId, contributionId } = useParams();
  const groups = useContributions();
  const group = groups.find((item) => item.pluginId === pluginId);
  const contribution = (group?.ui ?? []).find(
    (item) => item.id === contributionId && item.scope === 'global',
  );
  return (
    <section className="tw:flex tw:flex-col tw:gap-5">
      {group && contribution ? (
        <>
          <h1 className="tw:m-0">{contribution.title}</h1>
          <PluginScreen
            pluginId={group.pluginId}
            version={group.version}
            contribution={contribution}
          />
        </>
      ) : (
        <p
          role="status"
          className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5 tw:text-sm tw:text-text-muted"
        >
          Plugin screen unavailable or not authorized.
        </p>
      )}
    </section>
  );
}
