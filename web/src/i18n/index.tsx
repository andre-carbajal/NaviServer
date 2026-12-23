import React, {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
} from 'react';

import { type TranslationKey, en } from './en';
import { es } from './es';

export type Locale = 'en' | 'es';
export type { TranslationKey };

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

export type TranslateFn = (
  key: TranslationKey,
  vars?: Record<string, string | number>,
) => string;

const createTranslator =
  (locale: Locale): TranslateFn =>
  (key, vars) => {
    const template = dictionaries[locale]?.[key] ?? en[key] ?? key;
    if (!vars) return template;
    return template.replace(/\{(\w+)\}/g, (_, token: string) =>
      token in vars ? String(vars[token]) : `{${token}}`,
    );
  };

interface I18nContextValue {
  locale: Locale;
  setLocale: (locale: Locale) => void;
  t: TranslateFn;
}

const I18nContext = createContext<I18nContextValue>({
  locale: 'en',
  setLocale: () => {},
  t: createTranslator('en'),
});

export const I18nProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const [locale, setLocaleState] = useState<Locale>(detectInitialLocale);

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

// eslint-disable-next-line react-refresh/only-export-components
export const useTranslation = () => useContext(I18nContext);
