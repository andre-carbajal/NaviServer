import { Webhook } from 'lucide-react';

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

  return (
    <div className="tw:flex tw:flex-col tw:gap-5">
      <div className="tw:flex tw:items-center tw:gap-3">
        <Webhook size={26} className="tw:text-primary" />
        <h1 className="tw:m-0">{t('webhooks.title')}</h1>
      </div>
      <WebhooksPanel />
    </div>
  );
};

export default WebhooksPage;
