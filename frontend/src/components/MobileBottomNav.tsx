import { useI18n } from '../i18n/I18nProvider';
import { Link } from './Link';
import { Icon } from './Icon';
import type { ControlPage, HostView } from './AppShell';

interface MobileBottomNavProps {
  activeControl?: ControlPage;
  activeHostId?: number | null;
  /** The current host view; absent on control pages. */
  view?: HostView;
  hostCount: number;
}

const HOST_VIEWS: Array<{ view: HostView; icon: 'sessions' | 'folder' | 'chart' }> = [
  { view: 'terminal', icon: 'sessions' },
  { view: 'files', icon: 'folder' },
  { view: 'monitor', icon: 'chart' },
];

/**
 * I6: the mobile bottom tab bar. Below 720px it becomes the primary navigation
 * (host views + the control pages); the topbar's segmented view switch is
 * hidden there so the two never compete. It sits above the safe-area inset and
 * the terminal key bar stays inside the terminal frame, so neither covers the
 * other.
 */
export function MobileBottomNav({ activeControl, activeHostId, view, hostCount }: MobileBottomNavProps) {
  const { t } = useI18n();
  const hasHost = activeHostId !== null && activeHostId !== undefined;

  const isControl = (page: ControlPage) => activeControl === page;
  const viewHref = (target: HostView) =>
    hasHost
      ? target === 'terminal'
        ? `/hosts/${activeHostId}`
        : `/hosts/${activeHostId}/${target}`
      : '/';

  return (
    <nav className="polish-bottom-nav" aria-label={t('bottomNav.label')}>
      {!hasHost ? (
        <Link
          to="/quick"
          className="polish-bottom-link"
          aria-current={isControl('quick') ? 'page' : undefined}
        >
          <Icon name="plug" />
          <span>{t('rail.quick')}</span>
        </Link>
      ) : null}
      <Link
        to="/servers"
        className="polish-bottom-link"
        aria-current={isControl('servers') ? 'page' : undefined}
      >
        <Icon name="server" />
        <span>
          {t('rail.servers')}
          {hostCount > 0 ? <span className="polish-bottom-count">{hostCount}</span> : null}
        </span>
      </Link>
      {hasHost
        ? HOST_VIEWS.map((item) => (
            <Link
              key={item.view}
              to={viewHref(item.view)}
              className="polish-bottom-link"
              aria-current={view === item.view && !activeControl ? 'page' : undefined}
            >
              <Icon name={item.icon} />
              <span>{t(`topbar.view.${item.view}`)}</span>
            </Link>
          ))
        : null}
      <Link
        to="/keys"
        className="polish-bottom-link"
        aria-current={isControl('keys') ? 'page' : undefined}
      >
        <Icon name="key" />
        <span>{t('rail.keys')}</span>
      </Link>
    </nav>
  );
}
