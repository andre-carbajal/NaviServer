import React, { useCallback, useEffect, useMemo, useState } from 'react';

import {
  I18nContext,
  type Locale,
  type TranslateFn,
  registerFallbackTranslator,
  useTranslation,
} from './context';
import { type TranslationKey, en } from './en';
import { es } from './es';

export type { Locale, TranslateFn, TranslationKey };
export { useTranslation };

export const LOCALE_STORAGE_KEY = 'naviserver_locale';

const dictionaries: Record<Locale, Record<TranslationKey, string>> = {
  en,
  es,
};

const isLocale = (value: unknown): value is Locale =>
  value === 'en' || value === 'es';

export const detectInitialLocale = (): Locale => {
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      const stored = window.localStorage.getItem(LOCALE_STORAGE_KEY);
      if (isLocale(stored)) {
        return stored;
      }
    }
  } catch {
    // Ignore storage access errors.
  }

  try {
    if (
      typeof navigator !== 'undefined' &&
      typeof navigator.language === 'string'
    ) {
      if (navigator.language.toLowerCase().startsWith('es')) {
        return 'es';
      }
    }
  } catch {
    // Ignore navigator access errors.
  }

  return 'en';
};

export const createTranslator =
  (locale: Locale): TranslateFn =>
  (key, vars) => {
    const template = dictionaries[locale]?.[key] ?? en[key] ?? key;
    if (!vars) return template;
    return template.replace(/\{(\w+)\}/g, (_, token: string) =>
      token in vars ? String(vars[token]) : `{${token}}`,
    );
  };

registerFallbackTranslator(createTranslator('en'));

export const I18nProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const [locale, setLocaleState] = useState<Locale>(detectInitialLocale);

  useEffect(() => {
    if (typeof document !== 'undefined') {
      document.documentElement.lang = locale;
    }
  }, [locale]);

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next);
    try {
      if (typeof window !== 'undefined' && window.localStorage) {
        window.localStorage.setItem(LOCALE_STORAGE_KEY, next);
      }
    } catch {
      // Ignore storage write errors.
    }
  }, []);

  const t = useMemo(() => createTranslator(locale), [locale]);

  const value = useMemo(
    () => ({ locale, setLocale, t }),
    [locale, setLocale, t],
  );

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
};
