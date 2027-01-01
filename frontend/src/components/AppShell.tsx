import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from 'react';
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
import { hostColor, hostIconName } from '../hosts/appearance';
import { IconButton } from './IconButton';
import { LanguageToggle, ThemeToggle } from './Toggles';
import { StatusDot, type StatusTone } from './StatusDot';
import { MobileBottomNav } from './MobileBottomNav';

export type ControlPage = 'servers' | 'keys' | 'audit' | 'settings' | 'quick';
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
  /**
   * How the view fills the main area. Control pages scroll by default; the
   * quick-connect page hosts a terminal workspace and must fill the height.
   */
  controlLayout?: 'scroll' | 'fill';
  children: ReactNode;
}

const CONTROL_ITEMS: Array<{
  id: ControlPage;
  href: string;
  icon: 'server' | 'key' | 'audit' | 'plug';
  labelKey: 'rail.quick' | 'rail.servers' | 'rail.keys' | 'rail.audit';
}> = [
  { id: 'quick', href: '/quick', icon: 'plug', labelKey: 'rail.quick' },
  { id: 'servers', href: '/servers', icon: 'server', labelKey: 'rail.servers' },
  { id: 'keys', href: '/keys', icon: 'key', labelKey: 'rail.keys' },
  { id: 'audit', href: '/audit', icon: 'audit', labelKey: 'rail.audit' },
];

const HOST_VIEWS: HostView[] = ['terminal', 'files', 'monitor'];

const RAIL_STORAGE_KEY = 'dunlin.rail';
const RAIL_WIDTH_STORAGE_KEY = 'dunlin.railWidth';
const RAIL_WIDTH_DEFAULT = 272;
const RAIL_WIDTH_MIN = 220;
const RAIL_WIDTH_MAX = 420;
const RAIL_WIDTH_STEP = 16;

function clampRailWidth(value: number): number {
  if (!Number.isFinite(value)) return RAIL_WIDTH_DEFAULT;
  return Math.min(RAIL_WIDTH_MAX, Math.max(RAIL_WIDTH_MIN, Math.round(value)));
}

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(RAIL_STORAGE_KEY) === 'collapsed';
  } catch {
    return false;
  }
}

function readRailWidth(): number {
  try {
    const stored = Number(localStorage.getItem(RAIL_WIDTH_STORAGE_KEY));
    return stored ? clampRailWidth(stored) : RAIL_WIDTH_DEFAULT;
  } catch {
    return RAIL_WIDTH_DEFAULT;
  }
}

export function AppShell({
  activeControl,
  activeHostId = null,
  title,
  subtitle,
  back,
  statusTone,
  viewSwitch,
  connection,
  controlLayout = 'scroll',
  children,
}: AppShellProps) {
  const { state: authState } = useAuth();
  const { t } = useI18n();
  const { hosts, groups, status: hostsStatus, reload } = useHosts();
  const [railOpen, setRailOpen] = useState(false);
  const [railCollapsed, setRailCollapsed] = useState(readCollapsed);
  const [railWidth, setRailWidth] = useState(readRailWidth);
  const [resizing, setResizing] = useState(false);
  const appRef = useRef<HTMLDivElement>(null);
  const railToggleRef = useRef<HTMLButtonElement>(null);
  const resizeStartRef = useRef<{ x: number; width: number } | null>(null);
  const menuButtonRef = useRef<HTMLButtonElement>(null);
  const railRef = useRef<HTMLElement>(null);
  const wasOpenRef = useRef(false);

  const user = authState.status === 'authenticated' ? authState.user : null;
  const sections = useMemo(() => groupHosts(hosts, groups), [hosts, groups]);
  const hasHosts = hosts.length > 0;

  const closeRail = useCallback(() => setRailOpen(false), []);

  // The rail width is a dynamic geometry value, so it is published as a CSS
  // custom property through CSSOM (CSP `style-src 'self'` allows this; inline
  // style attributes are still not used for static styling).
  useEffect(() => {
    appRef.current?.style.setProperty('--rail-width', `${railWidth}px`);
  }, [railWidth]);

  useEffect(() => {
    try {
      localStorage.setItem(RAIL_STORAGE_KEY, railCollapsed ? 'collapsed' : 'open');
    } catch {
      /* Storage may be unavailable; the collapse still works for this tab. */
    }
  }, [railCollapsed]);

  const commitRailWidth = useCallback((next: number) => {
    const clamped = clampRailWidth(next);
    setRailWidth(clamped);
    try {
      localStorage.setItem(RAIL_WIDTH_STORAGE_KEY, String(clamped));
    } catch {
      /* ignore storage failures */
    }
  }, []);

  const toggleRailCollapsed = useCallback(() => {
    setRailCollapsed((previous) => {
      const next = !previous;
      // Focus must not stay on a rail that is about to be hidden.
      if (next) {
        window.requestAnimationFrame(() => railToggleRef.current?.focus());
      }
      return next;
    });
  }, []);

  const onResizerPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0 && event.pointerType !== 'touch') return;
    event.preventDefault();
    resizeStartRef.current = { x: event.clientX, width: railWidth };
    setResizing(true);
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      /* jsdom and older browsers lack pointer capture. */
    }
  };

  const onResizerPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const start = resizeStartRef.current;
    if (!start) return;
    commitRailWidth(start.width + (event.clientX - start.x));
  };

  const endResize = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!resizeStartRef.current) return;
    resizeStartRef.current = null;
    setResizing(false);
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {
      /* ignore */
    }
  };

  const onResizerKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'ArrowLeft') {
      event.preventDefault();
      commitRailWidth(railWidth - RAIL_WIDTH_STEP);
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      commitRailWidth(railWidth + RAIL_WIDTH_STEP);
    } else if (event.key === 'Home') {
      event.preventDefault();
      commitRailWidth(RAIL_WIDTH_MIN);
    } else if (event.key === 'End') {
      event.preventDefault();
      commitRailWidth(RAIL_WIDTH_MAX);
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      commitRailWidth(RAIL_WIDTH_DEFAULT);
    }
  };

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
                        <span className="host-name">
                          {hostIconName(host) ? (
                            <Icon
                              name={hostIconName(host)!}
                              className="host-icon-color"
                              data-color={hostColor(host)?.value ?? ''}
                            />
                          ) : null}
                          {host.name}
                          {hostColor(host) ? (
                            <span
                              className="host-color-swatch"
                              data-color={hostColor(host)!.value}
                              aria-hidden="true"
                            />
                          ) : null}
                        </span>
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
      <div
        ref={appRef}
        className={cx(
          'app',
          railCollapsed && 'is-rail-collapsed',
          resizing && 'is-resizing',
          'polish-has-bottom-nav',
        )}
      >
        {rail}
        {!railCollapsed ? (
          <div
            className="rail-resizer"
            role="separator"
            aria-orientation="vertical"
            aria-label={t('rail.resize')}
            aria-valuemin={RAIL_WIDTH_MIN}
            aria-valuemax={RAIL_WIDTH_MAX}
            aria-valuenow={railWidth}
            aria-valuetext={`${railWidth}px`}
            tabIndex={0}
            title={t('rail.resize')}
            onPointerDown={onResizerPointerDown}
            onPointerMove={onResizerPointerMove}
            onPointerUp={endResize}
            onPointerCancel={endResize}
            onKeyDown={onResizerKeyDown}
            onDoubleClick={() => commitRailWidth(RAIL_WIDTH_DEFAULT)}
          />
        ) : null}
        <main className="main" id="main-content" tabIndex={-1}>
          <header className={cx('topbar', activeControl && 'is-control')}>
            <div className="host-head">
              <IconButton
                ref={railToggleRef}
                icon="menu"
                label={railCollapsed ? t('rail.expand') : t('rail.collapse')}
                className="rail-toggle"
                aria-expanded={!railCollapsed}
                aria-controls="host-rail"
                onClick={toggleRailCollapsed}
              />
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

          <div className={cx('view', activeControl && controlLayout === 'scroll' && 'control-view')}>
            {children}
          </div>
        </main>
      </div>
      <MobileBottomNav
        activeControl={activeControl}
        activeHostId={activeHostId}
        view={viewSwitch?.current}
        hostCount={hosts.length}
      />
    </>
  );
}
