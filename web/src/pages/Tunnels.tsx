import { Globe } from 'lucide-react';

import React from 'react';

import { TunnelsPanel } from '../components/tunnels/TunnelsPanel';
import { useAuth } from '../context/AuthContext';

const TunnelsPage: React.FC = () => {
  const { user } = useAuth();

  if (user?.role !== 'admin') {
    return (
      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-text-muted">
        Administrator access is required to manage tunnels.
      </div>
    );
  }

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:items-center tw:gap-3">
        <Globe size={26} className="tw:text-primary" />
        <h1 className="tw:m-0">Tunnels</h1>
      </div>
      <TunnelsPanel />
    </div>
  );
};

export default TunnelsPage;
