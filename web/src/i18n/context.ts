import { createContext, useContext } from 'react';

import type { TranslationKey } from './en';

export type Locale = 'en' | 'es';

export type TranslateFn = (
  key: TranslationKey,
  vars?: Record<string, string | number>,
) => string;

export interface I18nContextValue {
  locale: Locale;
  setLocale: (locale: Locale) => void;
  t: TranslateFn;
}

let fallbackTranslator: TranslateFn = (key) => key;

export const registerFallbackTranslator = (fn: TranslateFn): void => {
  fallbackTranslator = fn;
};

export const I18nContext = createContext<I18nContextValue | null>(null);

export const useTranslation = (): I18nContextValue => {
  const ctx = useContext(I18nContext);
  if (ctx) return ctx;
  return {
    locale: 'en',
    setLocale: () => {},
    t: fallbackTranslator,
  };
};
