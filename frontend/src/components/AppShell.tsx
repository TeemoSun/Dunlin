import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useAuth } from '../auth/AuthProvider';
import { useHosts } from '../hosts/HostsProvider';
import {
  groupHosts,
  hostLatencyText,
  hostStatus,
  hostUserAtAddress,
} from '../hosts/presentation';
import { useI18n } from '../i18n/I18nProvider';
import { cx } from '../lib/cx';
import { Link } from './Link';
import { BrandMark } from './BrandMark';
import { Icon } from './Icon';
import { IconButton } from './IconButton';
import { LanguageToggle, ThemeToggle } from './Toggles';
import { StatusDot, type StatusTone } from './StatusDot';

export type ControlPage = 'servers' | 'keys' | 'audit' | 'settings';
export type HostView = 'terminal' | 'files' | 'monitor';

interface AppShellProps {
  activeControl?: ControlPage;
  activeHostId?: number | null;
  title: string;
  subtitle?: ReactNode;
  /** Back link for control pages; omitted when the title is the host. */
  back?: { to: string; label: string };
  statusTone?: StatusTone;
  /** Mode switch links for a host workspace; controls pages omit this. */
  viewSwitch?: { hostId: number; current: HostView };
  connection?: ReactNode;
  children: ReactNode;
}

const CONTROL_ITEMS: Array<{
  id: ControlPage;
  href: string;
  icon: 'server' | 'key' | 'audit';
  labelKey: 'rail.servers' | 'rail.keys' | 'rail.audit';
}> = [
  { id: 'servers', href: '/servers', icon: 'server', labelKey: 'rail.servers' },
  { id: 'keys', href: '/keys', icon: 'key', labelKey: 'rail.keys' },
  { id: 'audit', href: '/audit', icon: 'audit', labelKey: 'rail.audit' },
];

const HOST_VIEWS: HostView[] = ['terminal', 'files', 'monitor'];

export function AppShell({
  activeControl,
  activeHostId = null,
  title,
  subtitle,
  back,
  statusTone,
  viewSwitch,
  connection,
  children,
}: AppShellProps) {
  const { state: authState } = useAuth();
  const { t } = useI18n();
  const { hosts, groups, status: hostsStatus, reload } = useHosts();
  const [railOpen, setRailOpen] = useState(false);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const railRef = useRef<HTMLElement>(null);
  const wasOpenRef = useRef(false);

  const user = authState.status === 'authenticated' ? authState.user : null;
  const sections = useMemo(() => groupHosts(hosts, groups), [hosts, groups]);
  const hasHosts = hosts.length > 0;

  const closeRail = useCallback(() => setRailOpen(false), []);

  useEffect(() => {
    if (!railOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeRail();
        return;
      }
      if (event.key === 'Tab' && railRef.current) {
        const focusable = Array.from(
          railRef.current.querySelectorAll<HTMLElement>(
            'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])',
          ),
        ).filter((element) => element.getClientRects().length > 0);
        if (focusable.length === 0) return;
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last?.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first?.focus();
        }
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [railOpen, closeRail]);

  // Move focus into the drawer when it opens, then return it to the menu
  // button after it closes. Focus never gets stranded off-screen.
  useEffect(() => {
    if (railOpen) {
      wasOpenRef.current = true;
      const first = railRef.current?.querySelector<HTMLElement>(
        'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      first?.focus();
      return;
    }
    if (wasOpenRef.current) {
      wasOpenRef.current = false;
      menuButtonRef.current?.focus();
    }
  }, [railOpen]);

  // Leaving the mobile breakpoint while the drawer is open should not leave
  // a stale overlay behind on the next narrow viewport.
  useEffect(() => {
    const query = window.matchMedia('(max-width: 980px)');
    const onChange = () => {
      if (!query.matches) setRailOpen(false);
    };
    query.addEventListener('change', onChange);
    return () => query.removeEventListener('change', onChange);
  }, []);

  const rail = (
    <aside
      id="host-rail"
      ref={railRef}
      className={cx('rail', railOpen && 'is-open')}
      aria-label={t('rail.label')}
    >
      <Link to="/" className="brand" aria-label={t('rail.home')}>
        <BrandMark />
        <span className="brand-word">dunlin</span>
      </Link>

      <div className="rail-section">
        <div className="rail-heading">
          <span>{t('rail.heading')}</span>
          {hasHosts ? <span className="rail-count">{hosts.length}</span> : null}
        </div>

        {hostsStatus === 'loading' && !hasHosts ? (
          <p className="rail-empty" role="status">
            {t('rail.loading')}
          </p>
        ) : null}

        {hostsStatus === 'error' && !hasHosts ? (
          <div className="rail-empty" role="status">
            <p>{t('rail.loadError')}</p>
            <button type="button" className="link-button" onClick={reload}>
              {t('common.retry')}
            </button>
          </div>
        ) : null}

        {hostsStatus !== 'error' && !hasHosts && hostsStatus !== 'loading' ? (
          <div className="rail-empty">
            <p className="rail-empty-title">{t('rail.empty.title')}</p>
            <p>{t('rail.empty.text')}</p>
            <Link to="/servers" className="link-button">
              {t('rail.empty.action')}
            </Link>
          </div>
        ) : null}

        {sections.map((section) => (
          <div className="host-group" key={section.key}>
            {section.name ? (
              <div className="host-group-title">{section.name}</div>
            ) : groups.length > 0 ? (
              <div className="host-group-title">{t('rail.ungrouped')}</div>
            ) : null}
            <ul className="host-list">
              {section.hosts.map((host) => {
                const status = hostStatus(host);
                const active = host.id === activeHostId;
                return (
                  <li key={host.id}>
                    <Link
                      to={`/hosts/${host.id}`}
                      className={cx('host', active && 'is-active', status === 'offline' && 'is-offline')}
                      aria-current={active ? 'page' : undefined}
                      onClick={closeRail}
                    >
                      <span
                        className={cx('host-dot', status === 'online' && 'is-online')}
                        aria-hidden="true"
                      />
                      <span className="host-copy">
                        <span className="host-name">{host.name}</span>
                        <span className="host-address">{hostUserAtAddress(host)}</span>
                      </span>
                      <span className="host-latency">{hostLatencyText(host, t)}</span>
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </div>

      <nav className="rail-utility" aria-label={t('rail.controlNav')}>
        <ul className="rail-utility-list">
          {CONTROL_ITEMS.map((item) => (
            <li key={item.id}>
              <Link
                to={item.href}
                className={cx('utility-item', activeControl === item.id && 'is-active')}
                aria-current={activeControl === item.id ? 'page' : undefined}
                onClick={closeRail}
              >
                <Icon name={item.icon} />
                <span>{t(item.labelKey)}</span>
              </Link>
            </li>
          ))}
        </ul>
      </nav>

      <footer className="rail-footer">
        <div className="account">
          <span className="avatar" aria-hidden="true">
            {user?.username.slice(0, 1) ?? '?'}
          </span>
          <span className="account-copy">
            <span className="account-name">{user?.username}</span>
            <span className="account-role">{t('rail.account.role')}</span>
          </span>
          <Link
            to="/settings"
            className={cx('rail-icon-button', activeControl === 'settings' && 'is-active')}
            aria-label={t('rail.settings')}
            title={t('rail.settings')}
            onClick={closeRail}
          >
            <Icon name="settings" />
          </Link>
        </div>
        <div className="rail-foot">{t('rail.foot')}</div>
      </footer>
    </aside>
  );

  return (
    <>
      <a className="skip-link" href="#main-content">
        {t('shell.skipToContent')}
      </a>
      <div className={cx('rail-backdrop', railOpen && 'is-open')} aria-hidden="true" onClick={closeRail} />
      <div className="app">
        {rail}
        <main className="main" id="main-content" tabIndex={-1}>
          <header className={cx('topbar', activeControl && 'is-control')}>
            <div className="host-head">
              <IconButton
                ref={menuButtonRef}
                icon="menu"
                label={railOpen ? t('rail.closeMenu') : t('rail.openMenu')}
                className="mobile-menu"
                aria-expanded={railOpen}
                aria-controls="host-rail"
                onClick={() => setRailOpen((open) => !open)}
              />
              <div className="host-id">
                <div className="host-title-row">
                  {statusTone ? <StatusDot tone={statusTone} /> : null}
                  <h1 className="host-title">{title}</h1>
                </div>
                {subtitle ? <p className="host-sub">{subtitle}</p> : null}
              </div>
            </div>

            <div className="host-actions">
              {back ? (
                <Link to={back.to} className="button control-back">
                  <Icon name="arrow-left" />
                  {back.label}
                </Link>
              ) : null}
              {viewSwitch ? (
                <nav className="segmented" aria-label={t('topbar.views.label')}>
                  {HOST_VIEWS.map((view) => (
                    <Link
                      key={view}
                      to={view === 'terminal' ? `/hosts/${viewSwitch.hostId}` : `/hosts/${viewSwitch.hostId}/${view}`}
                      className={cx(
                        'segmented-button',
                        viewSwitch.current === view && 'is-active',
                      )}
                      aria-current={viewSwitch.current === view ? 'page' : undefined}
                    >
                      {t(`topbar.view.${view}`)}
                    </Link>
                  ))}
                </nav>
              ) : null}
              {connection ? <span className="conn-status">{connection}</span> : null}
              <LanguageToggle />
              <ThemeToggle />
            </div>
          </header>

          <div className={cx('view', activeControl && 'control-view')}>{children}</div>
        </main>
      </div>
    </>
  );
}
