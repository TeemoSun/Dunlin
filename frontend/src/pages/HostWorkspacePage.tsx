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
import { ViewState } from './ViewState';
import { FilesWorkspace } from './host/FilesWorkspace';
import { MonitorWorkspace } from './host/MonitorWorkspace';

interface HostWorkspacePageProps {
  hostId: string;
  view: HostView;
}

const VIEW_META: Record<
  HostView,
  { icon: 'sessions' | 'folder' | 'chart'; titleKey: 'host.placeholder.terminal.title' | 'host.placeholder.files.title' | 'host.placeholder.monitor.title'; textKey: 'host.placeholder.terminal.text' | 'host.placeholder.files.text' | 'host.placeholder.monitor.text' }
> = {
  terminal: {
    icon: 'sessions',
    titleKey: 'host.placeholder.terminal.title',
    textKey: 'host.placeholder.terminal.text',
  },
  files: {
    icon: 'folder',
    titleKey: 'host.placeholder.files.title',
    textKey: 'host.placeholder.files.text',
  },
  monitor: {
    icon: 'chart',
    titleKey: 'host.placeholder.monitor.title',
    textKey: 'host.placeholder.monitor.text',
  },
};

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

  const meta = VIEW_META[view];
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
      {view === 'files' ? (
        <FilesWorkspace host={host} />
      ) : view === 'monitor' ? (
        <MonitorWorkspace host={host} />
      ) : (
        <ViewState
          icon={meta.icon}
          title={t(meta.titleKey)}
          text={t(meta.textKey)}
          note={t('host.placeholder.note')}
        />
      )}
    </AppShell>
  );
}
