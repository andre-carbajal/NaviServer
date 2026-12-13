import { useParams } from 'react-router-dom';

import { useEffect, useState } from 'react';

import { api } from '../services/api';
import type { Server } from '../types';
import JavaServerDetail from './JavaServerDetail';
import PluginServerDetail from './PluginServerDetail';

export default function ServerDetail() {
  const { id } = useParams();
  const [server, setServer] = useState<Server | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    if (id)
      void api
        .getServer(id)
        .then((response) => {
          if (active) setServer(response.data);
        })
        .catch(() => {
          if (active) setError('Server unavailable or not authorized.');
        });
    return () => {
      active = false;
    };
  }, [id]);
  if (error)
    return (
      <p
        role="alert"
        className="tw:m-0 tw:rounded-xl tw:border tw:border-danger/40 tw:bg-danger/10 tw:p-4 tw:text-sm tw:text-red-200"
      >
        {error}
      </p>
    );
  if (!server)
    return (
      <p
        role="status"
        className="tw:m-0 tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-4 tw:text-sm tw:text-text-muted"
      >
        Loading server…
      </p>
    );
  return server.pluginId && server.pluginId !== 'minecraft-java' ? (
    <PluginServerDetail initialServer={server} />
  ) : (
    <JavaServerDetail />
  );
}
