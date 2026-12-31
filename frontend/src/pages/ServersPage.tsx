import { useHosts } from '../hosts/HostsProvider';
import {
  hostAuthText,
  hostLatencyText,
  hostStatus,
  sortGroups,
  sortHosts,
} from '../hosts/presentation';
import { useI18n } from '../i18n/I18nProvider';
import { AppShell } from '../components/AppShell';
import { Button } from '../components/Button';
import { StatusDot } from '../components/StatusDot';
import { ViewToolbar } from '../components/ViewToolbar';
import { Link } from '../components/Link';
import { ViewState } from './ViewState';

export function ServersPage() {
  const { t } = useI18n();
  const { hosts, groups, status, reload } = useHosts();

  const orderedHosts = sortHosts(hosts);
  const groupNames = new Map(sortGroups(groups).map((group) => [group.id, group.name]));
  const hostNames = new Map(hosts.map((host) => [host.id, host.name]));

  return (
    <AppShell
      activeControl="servers"
      title={t('pages.servers.title')}
      subtitle={t('pages.servers.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewToolbar
        title={t('servers.list.title')}
        meta={t('servers.list.meta', { count: hosts.length })}
      />

      <div className="notice" role="note">
        <div className="notice-copy">
          <p className="notice-title">{t('servers.notice.title')}</p>
          <p className="notice-text">{t('servers.notice.text')}</p>
        </div>
      </div>

      {status === 'error' && hosts.length === 0 ? (
        <ViewState
          icon="server"
          tone="danger"
          title={t('rail.loadError')}
          actions={
            <Button variant="primary" onClick={reload}>
              {t('common.retry')}
            </Button>
          }
        />
      ) : status === 'loading' && hosts.length === 0 ? (
        <ViewState icon="server" title={t('servers.loading')} />
      ) : orderedHosts.length === 0 ? (
        <ViewState
          icon="server"
          title={t('servers.empty.title')}
          text={t('servers.empty.text')}
          actions={
            <Link to="/" className="button">
              {t('topbar.backToHosts')}
            </Link>
          }
        />
      ) : (
        <div className="data-panel">
          <div className="table-scroll">
            <table className="data-table">
              <caption className="visually-hidden">{t('servers.list.title')}</caption>
              <thead>
                <tr>
                  <th scope="col">{t('servers.columns.host')}</th>
                  <th scope="col">{t('servers.columns.group')}</th>
                  <th scope="col">{t('servers.columns.connection')}</th>
                  <th scope="col">{t('servers.columns.auth')}</th>
                  <th scope="col">{t('servers.columns.latency')}</th>
                </tr>
              </thead>
              <tbody>
                {orderedHosts.map((host) => {
                  const hostStatusValue = hostStatus(host);
                  const jumpName =
                    host.jump_host_id !== null ? hostNames.get(host.jump_host_id) : undefined;
                  return (
                    <tr key={host.id}>
                      <td>
                        <Link to={`/hosts/${host.id}`} className="cell-name">
                          <StatusDot tone={hostStatusValue} />
                          <span>{host.name}</span>
                        </Link>
                        <div className="cell-mono">
                          {host.username}@{host.address}
                          {host.port !== 22 ? `:${host.port}` : ''}
                        </div>
                      </td>
                      <td>{host.group_id !== null ? groupNames.get(host.group_id) ?? '—' : '—'}</td>
                      <td>
                        {host.jump_host_id !== null
                          ? t('servers.connection.via', { host: jumpName ?? `#${host.jump_host_id}` })
                          : t('servers.connection.direct')}
                      </td>
                      <td>{hostAuthText(host, t)}</td>
                      <td className="cell-mono">{hostLatencyText(host, t)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </AppShell>
  );
}
