import { useEffect } from 'react';
import { AppShell } from '../components/AppShell';
import { Link } from '../components/Link';
import { useHosts } from '../hosts/HostsProvider';
import { sortHosts } from '../hosts/presentation';
import { useI18n } from '../i18n/I18nProvider';
import { navigate } from '../router/router';
import { ViewState } from './ViewState';

/**
 * `/` is a convenience entry point: open the first host workspace when the
 * deployment has hosts, otherwise show a real empty state.
 */
export function HomePage() {
  const { t } = useI18n();
  const { hosts, status, reload } = useHosts();
  const firstHost = sortHosts(hosts)[0];

  useEffect(() => {
    if (firstHost) {
      navigate(`/hosts/${firstHost.id}`, { replace: true });
    }
  }, [firstHost]);

  return (
    <AppShell title={t('rail.heading')} subtitle={t('rail.foot')}>
      {firstHost ? (
        <div className="view-state" role="status">
          <span className="visually-hidden">{t('common.loading')}</span>
        </div>
      ) : status === 'error' ? (
        <ViewState
          icon="server"
          tone="danger"
          title={t('rail.loadError')}
          actions={
            <button type="button" className="button button-primary" onClick={reload}>
              {t('common.retry')}
            </button>
          }
        />
      ) : status === 'loading' ? (
        <ViewState icon="server" title={t('rail.loading')} />
      ) : (
        <ViewState
          icon="server"
          title={t('rail.empty.title')}
          text={t('rail.empty.text')}
          actions={
            <>
              <Link to="/servers" className="button button-primary">
                {t('rail.empty.action')}
              </Link>
              <Link to="/quick" className="button">
                {t('rail.quick')}
              </Link>
            </>
          }
        />
      )}
    </AppShell>
  );
}
