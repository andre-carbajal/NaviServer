import { Languages, Monitor, Moon, Sun } from 'lucide-react';

import React from 'react';

import { type ThemePreference } from '../../context/ThemeContext';
import { type Locale, useTranslation } from '../../i18n';
import { Card } from '../ui/Card';

export interface AppearanceCardProps {
  locale: Locale;
  onLocaleChange: (locale: Locale) => void;
  theme: ThemePreference;
  onThemeChange: (theme: ThemePreference) => void;
}

export const AppearanceCard: React.FC<AppearanceCardProps> = ({
  locale,
  onLocaleChange,
  theme,
  onThemeChange,
}) => {
  const { t } = useTranslation();

  return (
    <Card>
      <h2 className="tw:m-0 tw:mb-1.5 tw:text-lg tw:font-semibold">
        {t('settings.appearanceTitle')}
      </h2>
      <p className="tw:m-0 tw:mb-4 tw:text-sm tw:text-text-muted">
        {t('settings.appearanceDescription')}
      </p>

      <div className="tw:flex tw:flex-wrap tw:items-start tw:justify-start tw:gap-x-10 tw:gap-y-5">
        <div>
          <div className="tw:mb-2 tw:flex tw:items-center tw:gap-1.5 tw:text-[0.9rem] tw:text-text-muted">
            <Languages size={16} />
            <span>{t('language.label')}</span>
          </div>
          <div
            className="tw:flex tw:flex-wrap tw:gap-2"
            role="group"
            aria-label={t('language.label')}
          >
            {(
              [
                { code: 'en', label: t('language.en') },
                { code: 'es', label: t('language.es') },
              ] as { code: Locale; label: string }[]
            ).map((option) => (
              <button
                key={option.code}
                type="button"
                onClick={() => onLocaleChange(option.code)}
                aria-pressed={locale === option.code}
                className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-3.5 tw:py-2 tw:text-sm tw:font-medium tw:transition-colors ${
                  locale === option.code
                    ? 'tw:border-primary tw:bg-primary/15 tw:text-text-main'
                    : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:text-text-main'
                }`}
              >
                <span className="tw:font-semibold tw:uppercase">
                  {option.code}
                </span>
                <span>{option.label}</span>
              </button>
            ))}
          </div>
        </div>

        <div>
          <div className="tw:mb-2 tw:text-[0.9rem] tw:text-text-muted">
            {t('theme.label')}
          </div>
          <div
            className="tw:flex tw:flex-wrap tw:gap-2"
            role="group"
            aria-label={t('theme.label')}
          >
            {(
              [
                { value: 'dark', icon: Moon, label: t('theme.dark') },
                { value: 'light', icon: Sun, label: t('theme.light') },
                { value: 'system', icon: Monitor, label: t('theme.system') },
              ] as {
                value: ThemePreference;
                icon: typeof Moon;
                label: string;
              }[]
            ).map(({ value, icon: Icon, label }) => (
              <button
                key={value}
                type="button"
                onClick={() => onThemeChange(value)}
                aria-pressed={theme === value}
                className={`tw:inline-flex tw:cursor-pointer tw:items-center tw:gap-2 tw:rounded-lg tw:border tw:px-3.5 tw:py-2 tw:text-sm tw:font-medium tw:transition-colors ${
                  theme === value
                    ? 'tw:border-primary tw:bg-primary/15 tw:text-text-main'
                    : 'tw:border-border tw:bg-[var(--bg-elevated)] tw:text-text-muted tw:hover:text-text-main'
                }`}
              >
                <Icon size={15} />
                <span>{label}</span>
              </button>
            ))}
          </div>
        </div>
      </div>
    </Card>
  );
};
