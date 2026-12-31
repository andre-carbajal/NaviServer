import { useEffect, useState } from 'react';

import { pluginsApi } from '../../services/plugins';

export function PluginIcon({
  pluginId,
  version,
  icon,
  name,
  className = 'tw:h-12 tw:w-12',
}: {
  pluginId: string;
  version?: string;
  icon?: string;
  name: string;
  className?: string;
}) {
  const key = `${pluginId}\0${version ?? ''}\0${icon ?? ''}`;
  const [loaded, setLoaded] = useState<{ key: string; url: string }>();
  const [brokenKey, setBrokenKey] = useState('');
  const url = loaded?.key === key ? loaded.url : undefined;

  useEffect(() => {
    if (!icon || !version) return;
    let active = true;
    let objectUrl: string | undefined;
    void pluginsApi
      .assetResource(pluginId, version, icon)
      .then(({ data }) => {
        objectUrl = URL.createObjectURL(data);
        if (active) setLoaded({ key, url: objectUrl });
        else URL.revokeObjectURL(objectUrl);
      })
      .catch(() => {
        if (active) setBrokenKey(key);
      });
    return () => {
      active = false;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [icon, key, pluginId, version]);

  const initial = Array.from(name.trim())[0]?.toLocaleUpperCase() || '?';
  const broken = brokenKey === key;

  return (
    <span
      aria-hidden="true"
      className={`tw:flex tw:shrink-0 tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:font-semibold tw:text-text-muted ${className}`}
    >
      {url && !broken ? (
        <img
          src={url}
          alt=""
          className="tw:h-full tw:w-full tw:object-contain"
          onError={() => setBrokenKey(key)}
        />
      ) : (
        initial
      )}
    </span>
  );
}
