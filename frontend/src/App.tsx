import { useEffect, type ReactNode } from 'react';
import { useAuth, type AuthState } from './auth/AuthProvider';
import { HostsProvider } from './hosts/HostsProvider';
import { useI18n } from './i18n/I18nProvider';
import { BootScreen } from './pages/BootScreen';
import { AuditPage } from './pages/AuditPage';
import { HomePage } from './pages/HomePage';
import { HostWorkspacePage } from './pages/HostWorkspacePage';
import { KeysPage } from './pages/KeysPage';
import { NotFoundPage } from './pages/NotFoundPage';
import { QuickConnectPage } from './pages/QuickConnectPage';
import { ServersPage } from './pages/ServersPage';
import { SettingsPage } from './pages/SettingsPage';
import { LoginPage } from './pages/auth/LoginPage';
import { SetupPage } from './pages/auth/SetupPage';
import { TotpPage } from './pages/auth/TotpPage';
import { rememberReturnPath, resolveGuard, type AccessState } from './router/guards';
import { matchRoute, navigate, useRouter, type Route } from './router/router';

function accessFromAuth(authState: AuthState): AccessState | null {
  switch (authState.status) {
    case 'setup':
      return 'setup';
    case 'unauthenticated':
      return 'unauthenticated';
    case 'authenticated':
      return 'authenticated';
    default:
      return null;
  }
}

function renderRoute(route: Route): ReactNode {
  switch (route.name) {
    case 'login':
      return <LoginPage />;
    case 'setup':
      return <SetupPage />;
    case 'totp':
      return <TotpPage />;
    case 'hosts':
      return <HomePage />;
    case 'servers':
      return <ServersPage />;
    case 'keys':
      return <KeysPage />;
    case 'audit':
      return <AuditPage />;
    case 'settings':
      return <SettingsPage />;
    case 'quick':
      return <QuickConnectPage />;
    case 'host':
      return <HostWorkspacePage hostId={route.hostId} view={route.view} />;
    case 'not-found':
      return <NotFoundPage />;
  }
}

export function App() {
  const { state, mfa, retryBoot } = useAuth();
  const { t } = useI18n();
  const { path } = useRouter();
  const route = matchRoute(path);
  const access = accessFromAuth(state);

  const guard = access ? resolveGuard(access, route, mfa !== null) : null;
  const redirectTo = guard?.kind === 'redirect' ? guard.to : null;
  const shouldRemember = guard?.kind === 'redirect' && guard.rememberTarget;

  useEffect(() => {
    if (!redirectTo) return;
    if (shouldRemember) {
      rememberReturnPath(path);
    }
    // Mutating the history and store here re-runs this component with the new
    // path; until then the loading view below is rendered.
    navigate(redirectTo, { replace: true });
  }, [redirectTo, shouldRemember, path]);

  if (!access) {
    return <BootScreen error={state.status === 'boot-error'} onRetry={retryBoot} />;
  }

  if (guard?.kind === 'redirect') {
    return (
      <div className="boot-screen" role="status">
        <span className="visually-hidden">{t('common.loading')}</span>
      </div>
    );
  }

  // Host data is only fetched for a signed-in session. The auth routes render
  // without the provider, so the setup and sign-in screens never fire host
  // requests and can never receive a 401 for a list they cannot see yet.
  if (access === 'authenticated') {
    return <HostsProvider>{renderRoute(route)}</HostsProvider>;
  }
  return <>{renderRoute(route)}</>;
}
