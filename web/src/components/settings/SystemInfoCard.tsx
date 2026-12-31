import React from 'react';

import { useTranslation } from '../../i18n';
import { Button } from '../ui/Button';
import { Card } from '../ui/Card';

export interface SystemInfoCardProps {
  isRestarting: boolean;
  onRestart: () => void;
}

export const SystemInfoCard: React.FC<SystemInfoCardProps> = ({
  isRestarting,
  onRestart,
}) => {
  const { t } = useTranslation();

  return (
    <Card>
      <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
        {t('settings.systemTitle')}
      </h2>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.systemDescription')}
      </p>
      <div>
        <Button variant="danger" onClick={onRestart} disabled={isRestarting}>
          {isRestarting
            ? t('settings.restarting')
            : t('settings.restartDaemon')}
        </Button>
      </div>
    </Card>
  );
};
