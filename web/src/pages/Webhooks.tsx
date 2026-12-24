import React from 'react';

import { WebhooksPanel } from '../components/webhooks/WebhooksPanel';
import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';

const WebhooksPage: React.FC = () => {
  const { user } = useAuth();
  const { t } = useTranslation();

  if (user?.role !== 'admin') {
    return (
      <div className="tw:rounded-xl tw:border tw:border-border tw:bg-bg-card tw:p-6 tw:text-text-muted">
        {t('webhooks.adminRequired')}
      </div>
    );
  }

  return <WebhooksPanel />;
};

export default WebhooksPage;
