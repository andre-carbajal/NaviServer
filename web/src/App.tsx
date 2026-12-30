import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';

import { Suspense, lazy, useEffect, useState } from 'react';

import Layout from './components/Layout';
import PrivateRoute from './components/PrivateRoute';
import UploadTray from './components/uploads/UploadTray';
import { AuthProvider } from './context/AuthContext';
import { ServerProvider } from './context/ServerContext';
import { ThemeProvider } from './context/ThemeContext';
import { UploadProvider } from './context/UploadContext';
import { I18nProvider } from './i18n';

const AuditLogsPage = lazy(() => import('./pages/AuditLogs'));
const Backups = lazy(() => import('./pages/Backups'));
const CreatePluginServer = lazy(() => import('./pages/CreatePluginServer'));
const Dashboard = lazy(() => import('./pages/Dashboard'));
const Login = lazy(() => import('./pages/Login'));
const Plugins = lazy(() => import('./pages/Plugins'));
const PublicServer = lazy(() => import('./pages/PublicServer'));
const SecurityPage = lazy(() => import('./pages/Security'));
const ServerDetail = lazy(() => import('./pages/ServerDetail'));
const Settings = lazy(() => import('./pages/Settings'));
const TunnelsPage = lazy(() => import('./pages/Tunnels'));
const UsersPage = lazy(() => import('./pages/Users'));
const WebhooksPage = lazy(() => import('./pages/Webhooks'));
const GlobalPluginScreen = lazy(() =>
  import('./components/plugins/PluginNavigation').then((mod) => ({
    default: mod.GlobalPluginScreen,
  })),
);

const RouteFallback = () => (
  <output className="tw:block tw:p-6 tw:text-sm tw:text-text-muted">
    Loading...
  </output>
);

const App = () => {
  const [notification, setNotification] = useState<{
    message: string;
    visible: boolean;
    type: 'info' | 'error';
  }>({
    message: '',
    visible: false,
    type: 'info',
  });

  useEffect(() => {
    const handleNetworkError = (event: Event) => {
      const customEvent = event as CustomEvent<{ message?: string }>;
      setNotification({
        message:
          customEvent.detail?.message ??
          'Backend unavailable. Make sure NaviServer is running.',
        visible: true,
        type: 'error',
      });
    };
    const handleNetworkRecovered = () => {
      setNotification({
        message: 'Connection restored.',
        visible: true,
        type: 'info',
      });
    };

    window.addEventListener('network-error', handleNetworkError);
    window.addEventListener('network-recovered', handleNetworkRecovered);

    return () => {
      window.removeEventListener('network-error', handleNetworkError);
      window.removeEventListener('network-recovered', handleNetworkRecovered);
    };
  }, []);

  useEffect(() => {
    if (notification.visible && notification.type === 'info') {
      const timer = setTimeout(() => {
        setNotification((prev) => ({ ...prev, visible: false }));
      }, 3000);
      return () => clearTimeout(timer);
    }
  }, [notification.type, notification.visible]);

  return (
    <ThemeProvider>
      <I18nProvider>
        <AuthProvider>
          <UploadProvider>
            <ServerProvider>
              <BrowserRouter>
                {notification.visible && (
                  <div
                    className={`tw:fixed tw:right-5 tw:top-5 tw:z-[1000] tw:rounded-lg tw:px-5 tw:py-[15px] tw:text-white tw:shadow-[0_4px_8px_rgba(0,0,0,0.2)] tw:animate-[fadeIn_0.5s_0s_both,fadeOut_0.5s_4.5s_both] tw:max-[768px]:top-2.5 tw:max-[768px]:right-2.5 tw:max-[768px]:left-2.5 tw:max-[768px]:max-w-none ${notification.type === 'error' ? 'tw:bg-danger' : 'tw:bg-primary'}`}
                  >
                    {notification.message}
                  </div>
                )}
                <UploadTray />
                <Suspense fallback={<RouteFallback />}>
                  <Routes>
                    <Route path="/login" element={<Login />} />
                    <Route path="/public/:token" element={<PublicServer />} />
                    <Route
                      path="/backups"
                      element={<Navigate to="/servers/backups/all" replace />}
                    />
                    <Route element={<PrivateRoute />}>
                      <Route path="/" element={<Layout />}>
                        <Route index element={<Dashboard />} />
                        <Route
                          path="servers/backups/all"
                          element={<Backups />}
                        />
                        <Route path="servers/:id" element={<ServerDetail />} />
                        <Route
                          path="servers/:id/backups"
                          element={<Backups />}
                        />
                        <Route path="users" element={<UsersPage />} />
                        <Route path="security" element={<SecurityPage />} />
                        <Route path="audit-logs" element={<AuditLogsPage />} />
                        <Route path="webhooks" element={<WebhooksPage />} />
                        <Route path="tunnels" element={<TunnelsPage />} />
                        <Route path="settings" element={<Settings />} />
                        <Route path="plugins" element={<Plugins />} />
                        <Route
                          path="plugin-servers/new"
                          element={<CreatePluginServer />}
                        />
                        <Route
                          path="extensions/:pluginId/:contributionId"
                          element={<GlobalPluginScreen />}
                        />
                      </Route>
                    </Route>
                    <Route path="*" element={<Navigate to="/" replace />} />
                  </Routes>
                </Suspense>
              </BrowserRouter>
            </ServerProvider>
          </UploadProvider>
        </AuthProvider>
      </I18nProvider>
    </ThemeProvider>
  );
};

export default App;
