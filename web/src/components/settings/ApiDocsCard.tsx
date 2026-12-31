import { BookOpen, ExternalLink } from 'lucide-react';

import React from 'react';

import { useTranslation } from '../../i18n';
import { API_BASE_URL } from '../../services/api';
import { Card } from '../ui/Card';

export const ApiDocsCard: React.FC = () => {
  const { t } = useTranslation();

  return (
    <Card>
      <h2 className="tw:m-0 tw:mb-1.5 tw:flex tw:items-center tw:gap-2 tw:text-lg tw:font-semibold">
        <BookOpen size={20} className="tw:shrink-0 tw:text-primary" />
        {t('settings.apiDocsTitle')}
      </h2>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.apiDocsDescription')}
      </p>
      <div>
        <a
          href={API_BASE_URL ? `${API_BASE_URL}/api/docs` : '/api/docs'}
          target="_blank"
          rel="noopener noreferrer"
          className="tw:inline-flex tw:items-center tw:gap-1.5 tw:rounded-lg tw:border tw:border-border tw:bg-[var(--bg-elevated)] tw:px-3.5 tw:py-2 tw:text-sm tw:font-semibold tw:text-primary tw:no-underline tw:transition-colors tw:hover:border-primary tw:hover:bg-primary/10"
        >
          <span>{t('nav.apiDocs')}</span>
          <ExternalLink size={14} />
        </a>
      </div>
    </Card>
  );
};
