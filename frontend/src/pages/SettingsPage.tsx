import { useCallback, useState } from 'react';
import { useAuth } from '../auth/AuthProvider';
import { AppShell } from '../components/AppShell';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { Panel } from '../components/Panel';
import { LanguageOptions, ThemeOptions } from '../components/Toggles';
import { errorCopy, type ErrorCopy } from '../i18n/errors';
import { useI18n } from '../i18n/I18nProvider';
import { formatDate } from '../lib/format';
import { navigate } from '../router/router';
import { resetReturnPath } from '../router/guards';
import { PasswordSection } from './settings/PasswordSection';
import { SessionsSection } from './settings/SessionsSection';
import { TotpSection } from './settings/TotpSection';

export function SettingsPage() {
  const { t, lang } = useI18n();
  const { state, logout, refreshSession } = useAuth();
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const [securityVersion, setSecurityVersion] = useState(0);
  const user = state.status === 'authenticated' ? state.user : null;

  const refresh = useCallback(async () => {
    setSecurityVersion((value) => value + 1);
    try {
      await refreshSession();
    } catch {
      // A 401 already returns to the sign-in screen via the shared handler.
      // Other failures leave the page usable; the next action reports them.
    }
  }, [refreshSession]);

  async function handleSignOut() {
    if (signingOut) return;
    setFailure(null);
    setSigningOut(true);
    try {
      await logout();
      resetReturnPath();
      navigate('/login', { replace: true });
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setSigningOut(false);
    }
  }

  return (
    <AppShell
      activeControl="settings"
      title={t('pages.settings.title')}
      subtitle={t('pages.settings.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      {failure ? (
        <div className="notice is-danger" role="alert">
          <div className="notice-copy">
            <p className="notice-title">{failure.title}</p>
            <p className="notice-text">{failure.text}</p>
          </div>
        </div>
      ) : null}

      <div className="settings-grid">
        <div className="settings-stack settings-main">
          <Panel title={t('settings.security.title')} meta={user?.username}>
            {user ? (
              <>
                <PasswordSection
                  passwordChangedAt={user.password_changed_at}
                  onChanged={refresh}
                />
                <TotpSection enabled={user.totp_enabled} onChanged={refresh} />
                <SessionsSection refreshToken={securityVersion} />
              </>
            ) : null}
          </Panel>
        </div>

        <div className="settings-stack">
          <Panel title={t('settings.appearance.title')}>
            <div className="setting-row">
              <div className="setting-copy">
                <h3 className="setting-title">{t('settings.appearance.theme.title')}</h3>
                <p className="setting-desc">{t('settings.appearance.theme.desc')}</p>
              </div>
              <div className="setting-actions">
                <ThemeOptions />
              </div>
            </div>
            <div className="setting-row">
              <div className="setting-copy">
                <h3 className="setting-title">{t('settings.appearance.language.title')}</h3>
                <p className="setting-desc">{t('settings.appearance.language.desc')}</p>
              </div>
              <div className="setting-actions">
                <LanguageOptions />
              </div>
            </div>
          </Panel>

          <Panel title={t('settings.account.title')}>
            {user ? (
              <>
                <div className="account-row">
                  <span className="avatar" aria-hidden="true">
                    {user.username.slice(0, 1)}
                  </span>
                  <span className="account-row-copy">
                    <span className="account-row-name">{user.username}</span>
                    <span className="account-row-desc">
                      {t('settings.account.desc', { username: user.username })}
                    </span>
                  </span>
                </div>
                <div className="setting-row">
                  <div className="setting-copy">
                    <h3 className="setting-title">{t('settings.account.role')}</h3>
                    <p className="setting-desc">{t('settings.account.roleDesc')}</p>
                  </div>
                  <div className="setting-actions">
                    <Badge tone="neutral">{t('rail.account.role')}</Badge>
                  </div>
                </div>
                <div className="setting-row">
                  <div className="setting-copy">
                    <h3 className="setting-title">{t('settings.account.passwordChanged')}</h3>
                    <p className="setting-desc">
                      {t('settings.account.passwordChangedDesc', {
                        date: formatDate(user.password_changed_at, lang),
                      })}
                    </p>
                  </div>
                  <div className="setting-actions">
                    <Badge tone="neutral">
                      {formatDate(user.password_changed_at, lang)}
                    </Badge>
                  </div>
                </div>
                <div className="setting-row">
                  <div className="setting-copy">
                    <h3 className="setting-title">{t('settings.account.signOut')}</h3>
                    <p className="setting-desc">{t('settings.account.signOutDesc')}</p>
                  </div>
                  <div className="setting-actions">
                    <Button
                      variant="danger"
                      icon="logout"
                      onClick={handleSignOut}
                      disabled={signingOut}
                    >
                      {signingOut
                        ? t('settings.account.signingOut')
                        : t('settings.account.signOut')}
                    </Button>
                  </div>
                </div>
              </>
            ) : null}
          </Panel>
        </div>
      </div>
    </AppShell>
  );
}
