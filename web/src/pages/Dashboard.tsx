import {
  Cpu,
  HardDrive,
  MemoryStick,
  Plus,
  Server as ServerIcon,
} from 'lucide-react';

import React, {
  Suspense,
  lazy,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from 'react';

import ServerListItem from '../components/dashboard/ServerListItem';
import { Button } from '../components/ui/Button';
import { Modal } from '../components/ui/Modal';
import { useAuth } from '../context/AuthContext';
import { useServers } from '../hooks/useServers';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import type { ServerStats } from '../types';
import { formatBytes } from '../utils/format';

const CreatePluginServer = lazy(() => import('./CreatePluginServer'));

const Dashboard: React.FC = () => {
  const { user } = useAuth();
  const { t } = useTranslation();
  const { servers, loading, startServer, stopServer } = useServers();
  const [createOpen, setCreateOpen] = useState(false);
  const closeCreateModal = useCallback(() => setCreateOpen(false), []);
  const handleCreateQueued = useCallback(() => setCreateOpen(false), []);
  const [allStats, setAllStats] = useState<Record<string, ServerStats>>({});

  useEffect(() => {
    const fetchStats = async () => {
      try {
        const res = await api.getAllServerStats();
        setAllStats(res.data);
      } catch (error) {
        console.error('Failed to fetch server stats', error);
      }
    };

    void fetchStats();
    const interval = setInterval(() => void fetchStats(), 2000);
    return () => clearInterval(interval);
  }, []);

  const systemStats = useMemo(() => {
    let totalCpu = 0;
    let totalRam = 0;
    let totalDisk = 0;

    servers.forEach((server) => {
      const stats = allStats[server.id];
      if (stats) {
        totalCpu += stats.cpu;
        totalRam += stats.ram;
        totalDisk += stats.disk;
      }
    });

    return { cpu: totalCpu, ram: totalRam, disk: totalDisk };
  }, [servers, allStats]);

  if (loading && servers.length === 0) {
    return <div>{t('dashboard.loading')}</div>;
  }

  return (
    <div className="tw:flex tw:flex-col">
      <Modal
        isOpen={createOpen}
        onClose={closeCreateModal}
        title={t('dashboard.createNewServer')}
        contentClassName="tw:max-w-[600px]!"
      >
        {createOpen && (
          <Suspense
            fallback={
              <p className="tw:m-0 tw:text-sm tw:text-text-muted">
                {t('common.loading')}
              </p>
            }
          >
            <CreatePluginServer embedded onQueued={handleCreateQueued} />
          </Suspense>
        )}
      </Modal>
      <div className="tw:mb-5 tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-3">
        <h1 className="tw:m-0">{t('dashboard.title')}</h1>
        <Button
          className="tw:shrink-0"
          onClick={() => setCreateOpen(true)}
          disabled={user?.role !== 'admin'}
        >
          <Plus size={20} /> {t('dashboard.createServer')}
        </Button>
      </div>

      <div className="tw:mb-[30px] tw:grid tw:grid-cols-[repeat(auto-fit,minmax(200px,1fr))] tw:gap-[15px]">
        <div className="tw:flex tw:items-center tw:gap-[15px] tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-[15px]">
          <div className="tw:rounded-lg tw:bg-blue-500/10 tw:p-2.5 tw:text-blue-500">
            <Cpu size={24} />
          </div>
          <div>
            <div className="tw:text-[0.85rem] tw:text-text-muted">
              {t('dashboard.totalCpu')}
            </div>
            <div className="tw:text-[1.2rem] tw:font-semibold">
              {systemStats.cpu.toFixed(1)}%
            </div>
          </div>
        </div>
        <div className="tw:flex tw:items-center tw:gap-[15px] tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-[15px]">
          <div className="tw:rounded-lg tw:bg-purple-500/10 tw:p-2.5 tw:text-purple-500">
            <MemoryStick size={24} />
          </div>
          <div>
            <div className="tw:text-[0.85rem] tw:text-text-muted">
              {t('dashboard.totalRam')}
            </div>
            <div className="tw:text-[1.2rem] tw:font-semibold">
              {formatBytes(systemStats.ram)}
            </div>
          </div>
        </div>
        <div className="tw:flex tw:items-center tw:gap-[15px] tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-[15px]">
          <div className="tw:rounded-lg tw:bg-yellow-500/10 tw:p-2.5 tw:text-yellow-500">
            <HardDrive size={24} />
          </div>
          <div>
            <div className="tw:text-[0.85rem] tw:text-text-muted">
              {t('dashboard.totalDisk')}
            </div>
            <div className="tw:text-[1.2rem] tw:font-semibold">
              {formatBytes(systemStats.disk)}
            </div>
          </div>
        </div>
      </div>

      <h2 className="tw:m-0 tw:mb-4 tw:text-lg tw:font-semibold">
        {t('dashboard.serverList')}
      </h2>

      {servers.length === 0 && !loading ? (
        <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-5">
          <ServerIcon size={48} className="tw:text-text-muted" />
          <p className="tw:m-0 tw:mt-2 tw:text-sm tw:text-text-muted">
            {t('dashboard.empty')}
          </p>
        </div>
      ) : (
        <div className="tw:flex tw:flex-col tw:gap-3">
          {servers.map((server) => (
            <ServerListItem
              key={server.id}
              server={server}
              stats={allStats[server.id]}
              onStart={startServer}
              onStop={stopServer}
            />
          ))}
        </div>
      )}
    </div>
  );
};

export default Dashboard;
