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
  if (error) return <p role="alert">{error}</p>;
  if (!server) return <p role="status">Loading server…</p>;
  return server.pluginId && server.pluginId !== 'minecraft-java' ? (
    <PluginServerDetail initialServer={server} />
  ) : (
    <JavaServerDetail />
  );
}
