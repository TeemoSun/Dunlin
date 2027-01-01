import { AppShell, type HostView } from '../components/AppShell';
import { Button } from '../components/Button';
import { Link } from '../components/Link';
import { Spinner } from '../components/Spinner';
import { StatusDot } from '../components/StatusDot';
import { useHosts } from '../hosts/HostsProvider';
import {
  hostAuthText,
  hostLatencyText,
  hostStatus,
  hostUserAtAddress,
} from '../hosts/presentation';
import { useI18n } from '../i18n/I18nProvider';
import { TerminalWorkspace } from '../terminal/TerminalWorkspace';
import { ViewState } from './ViewState';
import { FilesWorkspace } from './host/FilesWorkspace';
import { MonitorWorkspace } from './host/MonitorWorkspace';

interface HostWorkspacePageProps {
  hostId: string;
  view: HostView;
}

export function HostWorkspacePage({ hostId, view }: HostWorkspacePageProps) {
  const { t } = useI18n();
  const { hosts, status, reload } = useHosts();
  const numericId = /^\d+$/.test(hostId) ? Number(hostId) : null;
  const host = numericId !== null ? hosts.find((item) => item.id === numericId) : undefined;

  if (!host) {
    if (status === 'loading') {
      return (
        <AppShell title={t('rail.loading')} subtitle="" statusTone="unknown">
          <div className="view-state" role="status">
            <Spinner size={22} />
          </div>
        </AppShell>
      );
    }
    return (
      <AppShell
        title={t('host.notFound.title')}
        subtitle={t('host.notFound.subtitle')}
        back={{ to: '/', label: t('topbar.backToHosts') }}
      >
        {status === 'error' ? (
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
        ) : (
          <ViewState
            icon="server"
            title={t('host.notFound.title')}
            text={t('host.notFound.text', { id: hostId })}
            actions={
              <Link to="/" className="button">
                {t('topbar.backToHosts')}
              </Link>
            }
          />
        )}
      </AppShell>
    );
  }

  const statusTone = hostStatus(host);

  return (
    <AppShell
      activeHostId={host.id}
      title={host.name}
      subtitle={
        <>
          {hostUserAtAddress(host)} <span className="sep">·</span> {hostAuthText(host, t)}
        </>
      }
      statusTone={statusTone}
      viewSwitch={{ hostId: host.id, current: view }}
      connection={
        <>
          <StatusDot tone={statusTone} />
          {hostLatencyText(host, t)}
        </>
      }
    >
      {view === 'terminal' ? (
        // Keyed by host: selecting another host in the rail must detach this
        // host's panes, reset its tabs and attach the new host's sessions.
        <TerminalWorkspace key={host.id} host={host} hosts={hosts} />
      ) : view === 'files' ? (
        <FilesWorkspace host={host} />
      ) : (
        <MonitorWorkspace host={host} />
      )}
    </AppShell>
  );
}
