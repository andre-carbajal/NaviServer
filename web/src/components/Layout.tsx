import {
  AlertTriangle,
  DatabaseBackup,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  Puzzle,
  ScrollText,
  Settings,
  Shield,
  Users,
  Webhook,
  X,
} from 'lucide-react';
import { NavLink, Outlet } from 'react-router-dom';

import React, { useCallback, useEffect, useState } from 'react';

import appleTouchIcon from '../../public/apple-touch-icon.png';
import { useAuth } from '../context/AuthContext';
import { useTranslation } from '../i18n';
import { api } from '../services/api';
import { pluginsApi } from '../services/plugins';
import { PluginNavigation } from './plugins/PluginNavigation';

const Layout: React.FC = () => {
  const [updateAvailable, setUpdateAvailable] = useState(false);
  const [releaseUrl, setReleaseUrl] = useState('');
  const [version, setVersion] = useState('');
  const [pluginUpdatesCount, setPluginUpdatesCount] = useState(0);
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const { user, logout } = useAuth();
  const { t } = useTranslation();

  const closeMobileMenu = () => setIsMobileMenuOpen(false);
  const navLinkClass = ({ isActive }: { isActive: boolean }) =>
    `tw:flex tw:min-h-[38px] tw:items-center tw:justify-start tw:gap-2.5 tw:rounded-lg tw:px-3 tw:py-2 tw:text-sm tw:leading-snug tw:no-underline tw:transition-all tw:duration-200 tw:[&_svg]:shrink-0 ${
      isActive
        ? 'tw:bg-primary tw:text-white tw:hover:bg-primary-hover'
        : 'tw:text-text-muted tw:hover:bg-primary/10 tw:hover:text-text-main'
    }`;

  useEffect(() => {
    if (!isMobileMenuOpen) return;

    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        closeMobileMenu();
      }
    };

    document.addEventListener('keydown', closeOnEscape);
    return () => document.removeEventListener('keydown', closeOnEscape);
  }, [isMobileMenuOpen]);

  const refreshPluginUpdates = useCallback(() => {
    if (user?.role !== 'admin' || !pluginsApi?.updates) {
      setPluginUpdatesCount(0);
      return;
    }
    pluginsApi
      .updates()
      .then((response) => {
        const count = (response.data ?? []).filter(
          (item) => item.updateAvailable,
        ).length;
        setPluginUpdatesCount(count);
      })
      .catch(() => {});
  }, [user?.role]);

  useEffect(() => {
    refreshPluginUpdates();
    window.addEventListener(
      'naviserver:plugin-updates-changed',
      refreshPluginUpdates,
    );
    return () => {
      window.removeEventListener(
        'naviserver:plugin-updates-changed',
        refreshPluginUpdates,
      );
    };
  }, [refreshPluginUpdates]);

  useEffect(() => {
    api
      .checkUpdates()
      .then((response) => {
        if (response.data.update_available) {
          setUpdateAvailable(true);
          setReleaseUrl(response.data.release_url);
        }
      })
      .catch(console.error);

    api
      .getVersion()
      .then((response) => {
        setVersion(response.data.version);
      })
      .catch(console.error);
  }, []);

  return (
    <div className="tw:box-border tw:flex tw:h-full tw:w-full tw:min-w-0 tw:flex-col tw:pt-[50px] tw:min-[769px]:flex-row tw:min-[769px]:p-0">
      <header className="tw:fixed tw:inset-x-0 tw:top-0 tw:z-[100] tw:flex tw:h-[50px] tw:min-w-0 tw:items-center tw:gap-2 tw:border-b tw:border-border tw:bg-bg-sidebar tw:px-3 tw:min-[769px]:hidden">
        <button
          type="button"
          className="tw:flex tw:min-h-[44px] tw:min-w-[44px] tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-1.5 tw:text-text-main tw:transition-all tw:duration-200 tw:hover:bg-primary/10 tw:hover:text-text-main"
          onClick={() => setIsMobileMenuOpen((open) => !open)}
          aria-controls="mobile-navigation"
          aria-expanded={isMobileMenuOpen}
          aria-label={
            isMobileMenuOpen
              ? t('nav.closeNavigation')
              : t('nav.openNavigation')
          }
        >
          {isMobileMenuOpen ? <X size={20} /> : <Menu size={20} />}
        </button>
        <div className="tw:flex tw:min-w-0 tw:flex-1 tw:items-center tw:gap-2 tw:border-0 tw:p-0 tw:text-[1.1rem] tw:font-bold tw:text-primary tw:max-[481px]:text-base tw:max-[320px]:[&>span]:hidden">
          <img
            src={appleTouchIcon}
            alt="NaviServer"
            className="tw:h-6 tw:w-6 tw:shrink-0 tw:max-[481px]:h-5 tw:max-[481px]:w-5"
          />
          <span className="tw:truncate">NaviServer</span>
        </div>
        <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2 tw:text-text-muted tw:max-[320px]:max-w-[72px]">
          <span className="tw:min-w-0 tw:overflow-hidden tw:text-[0.9rem] tw:font-medium tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
            {user?.username}
          </span>
          <button
            type="button"
            className="tw:ml-auto tw:flex tw:min-h-[44px] tw:min-w-[44px] tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-1.5 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-primary/10 tw:hover:text-danger"
            title={t('nav.logout')}
            aria-label={t('nav.logout')}
            onClick={logout}
          >
            <LogOut size={18} />
          </button>
        </div>
      </header>
      {isMobileMenuOpen && (
        <button
          type="button"
          className="tw:fixed tw:inset-0 tw:z-[105] tw:cursor-default tw:border-0 tw:bg-black/50 tw:min-[769px]:hidden"
          aria-label={t('nav.closeNavigation')}
          onClick={closeMobileMenu}
        />
      )}
      <aside
        id="mobile-navigation"
        className={`tw:fixed tw:inset-y-0 tw:left-0 tw:z-[110] tw:box-border tw:flex tw:h-full tw:w-[240px] tw:max-w-[calc(100vw-24px)] tw:-translate-x-full tw:flex-col tw:overflow-x-hidden tw:overflow-y-auto tw:border-r tw:border-border tw:bg-bg-sidebar tw:shadow-[10px_0_30px_rgba(0,0,0,0.3)] tw:transition-transform tw:duration-200 tw:min-[769px]:static tw:min-[769px]:z-auto tw:min-[769px]:h-auto tw:min-[769px]:w-[250px] tw:min-[769px]:max-w-none tw:min-[769px]:translate-x-0 tw:min-[769px]:overflow-visible tw:min-[769px]:border-r ${isMobileMenuOpen ? 'tw:translate-x-0' : ''}`}
      >
        <div className="tw:flex tw:h-[60px] tw:shrink-0 tw:items-center tw:gap-3 tw:border-b tw:border-border tw:px-4 tw:text-[1.2rem] tw:font-bold tw:text-primary tw:min-[769px]:px-5">
          <img
            src={appleTouchIcon}
            alt="NaviServer"
            className="tw:h-6 tw:w-6"
          />
          <span>NaviServer</span>
          <button
            type="button"
            className="tw:ml-auto tw:flex tw:min-h-[44px] tw:min-w-[44px] tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-1.5 tw:text-text-muted tw:hover:bg-primary/10 tw:hover:text-text-main tw:min-[769px]:hidden"
            aria-label={t('nav.closeNavigation')}
            onClick={closeMobileMenu}
          >
            <X size={18} />
          </button>
        </div>
        <nav
          className="tw:box-border tw:flex tw:w-full tw:flex-1 tw:flex-col tw:gap-0.5 tw:overflow-y-auto tw:p-2.5 tw:min-[769px]:px-2.5 tw:min-[769px]:py-2.5"
          aria-label={t('nav.primaryAriaLabel')}
        >
          <div className="tw:px-3 tw:pt-0.5 tw:pb-0.5 tw:text-[10px] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
            {t('nav.sectionOperations')}
          </div>
          <NavLink to="/" onClick={closeMobileMenu} className={navLinkClass}>
            <LayoutDashboard size={18} />
            <span>{t('nav.dashboard')}</span>
          </NavLink>
          <NavLink
            to="/servers/backups/all"
            onClick={closeMobileMenu}
            className={navLinkClass}
          >
            <DatabaseBackup size={18} />
            <span>{t('nav.backups')}</span>
          </NavLink>

          {user?.role === 'admin' && (
            <>
              <div className="tw:mt-2 tw:px-3 tw:pb-0.5 tw:text-[10px] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                {t('nav.sectionPlatform')}
              </div>
              <NavLink
                to="/plugins"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <Puzzle size={18} />
                <span className="tw:flex-1">{t('nav.plugins')}</span>
                {pluginUpdatesCount > 0 && (
                  <span
                    aria-label={t('plugins.updatesFoundCount', {
                      count: pluginUpdatesCount,
                    })}
                    title={t('plugins.updatesFoundCount', {
                      count: pluginUpdatesCount,
                    })}
                    className="tw:inline-flex tw:min-w-[20px] tw:items-center tw:justify-center tw:rounded-full tw:bg-amber-500/20 tw:px-1.5 tw:py-0.5 tw:text-[0.7rem] tw:font-bold tw:text-[var(--badge-amber-text)]"
                  >
                    {pluginUpdatesCount}
                  </span>
                )}
              </NavLink>
              <NavLink
                to="/tunnels"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <Globe size={18} />
                <span>{t('nav.tunnels')}</span>
              </NavLink>
              <NavLink
                to="/webhooks"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <Webhook size={18} />
                <span>{t('nav.webhooks')}</span>
              </NavLink>
              <PluginNavigation onNavigate={closeMobileMenu} />

              <div className="tw:mt-2 tw:px-3 tw:pb-0.5 tw:text-[10px] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
                {t('nav.sectionAdmin')}
              </div>
              <NavLink
                to="/users"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <Users size={18} />
                <span>{t('nav.users')}</span>
              </NavLink>
              <NavLink
                to="/audit-logs"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <ScrollText size={18} />
                <span>{t('nav.auditLogs')}</span>
              </NavLink>
              <NavLink
                to="/settings"
                onClick={closeMobileMenu}
                className={navLinkClass}
              >
                <Settings size={18} />
                <span>{t('nav.settings')}</span>
              </NavLink>
            </>
          )}

          {user?.role !== 'admin' && (
            <PluginNavigation onNavigate={closeMobileMenu} />
          )}

          <div className="tw:mt-2 tw:px-3 tw:pb-0.5 tw:text-[10px] tw:font-semibold tw:tracking-wider tw:text-text-muted tw:uppercase">
            {t('nav.sectionAccount')}
          </div>
          <NavLink
            to="/security"
            onClick={closeMobileMenu}
            className={navLinkClass}
          >
            <Shield size={18} />
            <span>{t('nav.security')}</span>
          </NavLink>
        </nav>
        <div className="tw:mt-auto tw:shrink-0 tw:border-t tw:border-border tw:bg-bg-dark/60 tw:p-3">
          <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2.5 tw:text-text-muted">
            <div className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:gap-1">
              <div className="tw:flex tw:min-w-0 tw:items-center tw:gap-2">
                <span className="tw:min-w-0 tw:overflow-hidden tw:text-[0.875rem] tw:font-medium tw:text-ellipsis tw:whitespace-nowrap tw:text-text-main">
                  {user?.username}
                </span>
                <span className="tw:shrink-0 tw:rounded-sm tw:bg-primary/15 tw:px-1.5 tw:py-0.5 tw:text-[0.68rem] tw:font-semibold tw:text-primary tw:uppercase">
                  {user?.role}
                </span>
              </div>
              <div className="tw:flex tw:flex-wrap tw:items-center tw:gap-1.5 tw:text-[0.78rem] tw:text-text-muted">
                <span>{version}</span>
                {updateAvailable && (
                  <a
                    href={releaseUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    title={t('nav.updateAvailable')}
                    className="tw:ml-0.5 tw:inline-flex tw:min-h-[28px] tw:cursor-pointer tw:items-center tw:gap-1.5 tw:rounded-md tw:bg-amber-500/15 tw:px-2.5 tw:py-1 tw:text-[0.75rem] tw:font-semibold tw:text-[var(--badge-amber-text)] tw:no-underline tw:transition-colors tw:hover:bg-amber-500/25"
                  >
                    <AlertTriangle size={12} />
                    {t('nav.update')}
                  </a>
                )}
              </div>
            </div>
            <button
              type="button"
              onClick={logout}
              className="tw:ml-auto tw:flex tw:min-h-[40px] tw:min-w-[40px] tw:shrink-0 tw:cursor-pointer tw:items-center tw:justify-center tw:rounded-md tw:border-0 tw:bg-transparent tw:p-1.5 tw:text-text-muted tw:transition-all tw:duration-200 tw:hover:bg-primary/10 tw:hover:text-danger"
              title={t('nav.logout')}
              aria-label={t('nav.logout')}
            >
              <LogOut size={18} />
            </button>
          </div>
        </div>
      </aside>
      <main className="tw:flex tw:min-w-0 tw:flex-1 tw:flex-col tw:overflow-hidden">
        <div className="tw:min-w-0 tw:flex-1 tw:overflow-y-auto tw:p-4 tw:min-[769px]:p-[30px] tw:max-[481px]:p-3">
          <div className="tw:mx-auto tw:w-full tw:max-w-[1440px]">
            <Outlet />
          </div>
        </div>
      </main>
    </div>
  );
};

export default Layout;
