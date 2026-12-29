import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'bun:test';

import { en } from './en';
import { es } from './es';
import { I18nProvider, LOCALE_STORAGE_KEY, useTranslation } from './index';

const Probe = () => {
  const { locale, setLocale, t } = useTranslation();
  return (
    <div>
      <span data-testid="locale">{locale}</span>
      <span data-testid="dashboard">{t('nav.dashboard')}</span>
      <span data-testid="settings">{t('settings.title')}</span>
      <button type="button" onClick={() => setLocale('es')}>
        Switch ES
      </button>
      <button type="button" onClick={() => setLocale('en')}>
        Switch EN
      </button>
    </div>
  );
};

describe('I18nProvider', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.spyOn(window.navigator, 'language', 'get').mockReturnValue('en-US');
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it('defaults to English, switches between en and es, and persists to localStorage', () => {
    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );

    expect(screen.getByTestId('locale').textContent).toBe('en');
    expect(screen.getByTestId('dashboard').textContent).toBe('Dashboard');
    expect(screen.getByTestId('settings').textContent).toBe('Settings');

    fireEvent.click(screen.getByRole('button', { name: 'Switch ES' }));
    expect(screen.getByTestId('locale').textContent).toBe('es');
    expect(screen.getByTestId('dashboard').textContent).toBe('Panel');
    expect(screen.getByTestId('settings').textContent).toBe('Configuración');
    expect(window.localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('es');

    fireEvent.click(screen.getByRole('button', { name: 'Switch EN' }));
    expect(screen.getByTestId('locale').textContent).toBe('en');
    expect(screen.getByTestId('dashboard').textContent).toBe('Dashboard');
    expect(window.localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en');
  });

  it('auto-detects Spanish from navigator.language when localStorage is empty', () => {
    vi.spyOn(window.navigator, 'language', 'get').mockReturnValue('es-ES');

    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );

    expect(screen.getByTestId('locale').textContent).toBe('es');
    expect(screen.getByTestId('dashboard').textContent).toBe('Panel');
  });

  it('restores persisted locale from localStorage over navigator.language', () => {
    window.localStorage.setItem(LOCALE_STORAGE_KEY, 'es');
    vi.spyOn(window.navigator, 'language', 'get').mockReturnValue('en-US');

    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );

    expect(screen.getByTestId('locale').textContent).toBe('es');
    expect(screen.getByTestId('settings').textContent).toBe('Configuración');
  });

  it('maintains exact 1:1 key parity between en and es translations', () => {
    const enKeys = Object.keys(en).sort();
    const esKeys = Object.keys(es).sort();

    expect(esKeys).toEqual(enKeys);

    for (const key of enKeys) {
      expect(en[key as keyof typeof en].trim().length).toBeGreaterThan(0);
      expect(es[key as keyof typeof es].trim().length).toBeGreaterThan(0);
    }
  });
});
