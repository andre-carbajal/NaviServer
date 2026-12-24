import React from 'react';

import { TunnelsPanel } from '../components/tunnels/TunnelsPanel';
import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';

const TunnelsPage: React.FC = () => {
  const { user } = useAuth();
  const { t } = useTranslation();

  if (user?.role !== 'admin') {
    return (
      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-text-muted">
        {t('tunnels.adminRequired')}
      </div>
    );
  }

  return <TunnelsPanel />;
};

export default TunnelsPage;
