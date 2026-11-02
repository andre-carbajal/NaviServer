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
              className="tw:flex tw:items-center tw:rounded-lg tw:px-4 tw:py-3 tw:text-text-muted tw:no-underline tw:hover:bg-primary/10"
              key={`${group.pluginId}/${ui.id}`}
              to={`/extensions/${encodeURIComponent(group.pluginId)}/${encodeURIComponent(ui.id)}`}
              onClick={onNavigate}
            >
              {ui.title}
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
    <section className="tw:p-5">
      {group && contribution ? (
        <>
          <h1>{contribution.title}</h1>
          <PluginScreen
            pluginId={group.pluginId}
            version={group.version}
            contribution={contribution}
          />
        </>
      ) : (
        <p role="status">Plugin screen unavailable or not authorized.</p>
      )}
    </section>
  );
}
