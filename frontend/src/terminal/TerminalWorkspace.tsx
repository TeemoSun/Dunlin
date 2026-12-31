import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ApiError } from '../api/client';
import {
  createTerminalSession,
  deleteTerminalSession,
  endTerminalSession,
  listTerminalSessions,
  renameTerminalSession,
  resumeTerminalSession,
  suspendTerminalSession,
} from '../api/endpoints';
import type { Host, TerminalSession } from '../api/types';
import { Button } from '../components/Button';
import { Icon } from '../components/Icon';
import { IconButton } from '../components/IconButton';
import { Spinner } from '../components/Spinner';
import { useI18n } from '../i18n/I18nProvider';
import { navigate } from '../router/router';
import type { MessageKey } from '../i18n/messages';
import { cx } from '../lib/cx';
import { ViewState } from '../pages/ViewState';
import { CloseTabDialog } from './CloseTabDialog';
import { elapsedSince } from './format';
import { ShortcutsPanel } from './ShortcutsPanel';
import { SessionsDrawer, type SessionAction } from './SessionsDrawer';
import { TerminalPane, type PaneApi } from './TerminalPane';
import type { ConnectionStatus } from './connection';

export interface TerminalWorkspaceProps {
  host: Host;
  hosts: Host[];
}

interface TabState {
  sessionId: string;
  /** This tab existed before this page loaded (refresh / reopen). */
  restored: boolean;
  /** Timestamp at which this page closed the tab (drives the rejoin bar). */
  startedAsRejoin: boolean;
  initialAwayMs: number | null;
  unread: boolean;
}

interface CreateError {
  code: string;
  message: string;
  status: number;
}

function isKnownCreateCode(code: string): boolean {
  return [
    'host_key_unverified',
    'host_key_mismatch',
    'credential_missing',
    'credential_unreadable',
    'private_key_invalid',
    'private_key_passphrase_required',
    'auth_failed',
    'connection_failed',
    'too_many_sessions',
    'not_found',
    'server_shutting_down',
    'network_error',
    'validation_error',
  ].includes(code);
}

function toCreateError(error: unknown): CreateError {
  if (error instanceof ApiError) {
    return { code: error.code, message: error.message, status: error.status };
  }
  if (error instanceof Error) return { code: 'unexpected', message: error.message, status: 0 };
  return { code: 'unexpected', message: '', status: 0 };
}

function matchesHost(session: TerminalSession, host: Host): boolean {
  if (session.host_id !== null) return session.host_id === host.id;
  // host_id is null after the host was deleted; fall back to the snapshot.
  return session.host_name === host.name && session.address === host.address;
}

/**
 * The terminal workspace for one host: session tabs, the xterm panes, the
 * Sessions drawer, the close-tab dialog and the shortcut help. Sessions are
 * server-held; this view lists and attaches to them via REST + WebSocket.
 */
export function TerminalWorkspace({ host, hosts }: TerminalWorkspaceProps) {
  const { t } = useI18n();
  const [sessions, setSessions] = useState<TerminalSession[]>([]);
  const [listStatus, setListStatus] = useState<'loading' | 'ready' | 'error'>('loading');
  const [tabs, setTabs] = useState<TabState[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<CreateError | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [closeTarget, setCloseTarget] = useState<TerminalSession | null>(null);
  const [closing, setClosing] = useState(false);
  const [closeError, setCloseError] = useState<string | null>(null);
  const [drawerBusyId, setDrawerBusyId] = useState<string | null>(null);
  const [drawerError, setDrawerError] = useState<string | null>(null);
  const [statuses, setStatuses] = useState<Record<string, ConnectionStatus | null>>({});

  const panesRef = useRef(new Map<string, PaneApi>());
  const tabsRef = useRef(tabs);
  tabsRef.current = tabs;
  const sessionsRef = useRef(sessions);
  sessionsRef.current = sessions;
  const activeIdRef = useRef(activeId);
  activeIdRef.current = activeId;
  const mountedRef = useRef(true);
  const initialisedRef = useRef(false);
  const hostRef = useRef(host);
  hostRef.current = host;
  const hostsRef = useRef(hosts);
  hostsRef.current = hosts;

  // Tab titles follow the remote OSC title (C19) but the tab's accessible
  // name stays the session title.
  const [remoteTitles, setRemoteTitles] = useState<Record<string, string>>({});

  const refreshSessions = useCallback(async (): Promise<TerminalSession[] | null> => {
    try {
      const response = await listTerminalSessions();
      if (!mountedRef.current) return null;
      setSessions(response.sessions);
      setListStatus('ready');
      return response.sessions;
    } catch (error) {
      if (!mountedRef.current) return null;
      setListStatus((previous) => (previous === 'loading' ? 'error' : previous));
      return null;
    }
  }, []);

  // Load the session list once on mount, then attach to this host's live
  // sessions. A page refresh or a reopened terminal reattaches to them.
  useEffect(() => {
    mountedRef.current = true;
    let cancelled = false;
    const load = async () => {
      const list = await refreshSessions();
      if (cancelled || !mountedRef.current) return;
      if (!list) {
        if (!initialisedRef.current) setListStatus('error');
        return;
      }
      initialisedRef.current = true;
      const currentHost = hostRef.current;
      const releasable = list.filter(
        (session) => session.state !== 'ended' && matchesHost(session, currentHost),
      );
      const restored: TabState[] = releasable.map((session) => {
        // The protocol does not record when a browser left, so a duration is
        // only shown when the server has both a prior attachment and a
        // suspension: a suspended session's updated_at is its suspend time.
        // (A rename while suspended also moves updated_at and shortens the
        // figure; see README "Known limits".) Everything else uses the
        // neutral "scrollback restored" copy instead of an invented time.
        const away =
          session.state === 'suspended' && session.attached_at ? elapsedSince(session.updated_at, Date.now()) : null;
        return {
          sessionId: session.id,
          restored: true,
          startedAsRejoin: true,
          initialAwayMs: away,
          unread: false,
        };
      });
      if (restored.length === 0) return;
      setTabs((previous) => {
        const known = new Set(previous.map((tab) => tab.sessionId));
        const additions = restored.filter((tab) => !known.has(tab.sessionId));
        if (additions.length === 0) return previous;
        return [...previous, ...additions];
      });
      setActiveId((previous) => {
        if (previous && restored.some((tab) => tab.sessionId === previous)) return previous;
        if (previous && tabsRef.current.some((tab) => tab.sessionId === previous)) return previous;
        return restored[0]?.sessionId ?? previous;
      });
    };
    void load();
    return () => {
      cancelled = true;
    };
  }, [refreshSessions]);

  useEffect(() => {
    return () => {
      mountedRef.current = false;
    };
  }, []);

  // Leaving a host workspace detaches the panes; a socket that is merely
  // disconnected auto-suspends on the server, which is the intended B2
  // behaviour. Coming back re-lists and reattaches.
  const sessionById = useMemo(() => {
    const map = new Map<string, TerminalSession>();
    for (const session of sessions) map.set(session.id, session);
    return map;
  }, [sessions]);

  const hostSessions = useMemo(
    () => sessions.filter((session) => matchesHost(session, host)),
    [sessions, host],
  );

  // A tab whose session record vanished (removed elsewhere) should not keep a
  // dead pane around. End records stay visible in the tab until closed.
  const tabSessions = useMemo(
    () =>
      tabs
        .map((tab) => sessionById.get(tab.sessionId))
        .filter((session): session is TerminalSession => session !== undefined),
    [tabs, sessionById],
  );

  const createSession = useCallback(async () => {
    if (creating) return;
    setCreating(true);
    setCreateError(null);
    try {
      const created = await createTerminalSession({
        host_id: host.id,
        title: host.name,
      });
      if (!mountedRef.current) return;
      setSessions((previous) => {
        const without = previous.filter((session) => session.id !== created.id);
        return [created, ...without];
      });
      const tab: TabState = {
        sessionId: created.id,
        restored: false,
        startedAsRejoin: false,
        initialAwayMs: null,
        unread: false,
      };
      setTabs((previous) => [...previous.filter((item) => item.sessionId !== created.id), tab]);
      setActiveId(created.id);
      setListStatus('ready');
    } catch (error) {
      if (!mountedRef.current) return;
      setCreateError(toCreateError(error));
    } finally {
      if (mountedRef.current) setCreating(false);
    }
  }, [creating, host.id, host.name]);

  const selectTab = useCallback((sessionId: string) => {
    setActiveId(sessionId);
    setTabs((previous) =>
      previous.map((tab) => (tab.sessionId === sessionId ? { ...tab, unread: false } : tab)),
    );
  }, []);

  /**
   * Selecting a session in the drawer. Tabs only exist for the current host;
   * a live session on another host opens that host's terminal workspace, which
   * then re-lists and reattaches to its own sessions.
   */
  const selectFromDrawer = useCallback(
    (sessionId: string) => {
      if (tabsRef.current.some((tab) => tab.sessionId === sessionId)) {
        selectTab(sessionId);
        setDrawerOpen(false);
        return;
      }
      const session = sessionsRef.current.find((item) => item.id === sessionId);
      if (session && session.host_id !== null && session.host_id !== hostRef.current.id) {
        if (hostsRef.current.some((hostItem) => hostItem.id === session.host_id)) {
          setDrawerOpen(false);
          navigate(`/hosts/${session.host_id}`);
        }
      }
    },
    [selectTab],
  );

  const finishCloseTab = useCallback((sessionId: string) => {
    setTabs((previous) => previous.filter((tab) => tab.sessionId !== sessionId));
    setActiveId((previous) => {
      if (previous !== sessionId) return previous;
      const remaining = tabsRef.current.filter((tab) => tab.sessionId !== sessionId);
      return remaining[remaining.length - 1]?.sessionId ?? null;
    });
  }, []);

  const requestCloseTab = useCallback(
    (sessionId: string) => {
      const session = sessionById.get(sessionId);
      if (session && session.state === 'ended') {
        // An ended session has no SSH left to end or suspend; its tab is just
        // a scrollback view. Closing the tab removes the pane only.
        finishCloseTab(sessionId);
        return;
      }
      if (!session) {
        // No record (removed elsewhere): just drop the tab.
        setTabs((previous) => previous.filter((tab) => tab.sessionId !== sessionId));
        setActiveId((previous) => {
          if (previous !== sessionId) return previous;
          const remaining = tabsRef.current.filter((tab) => tab.sessionId !== sessionId);
          return remaining[remaining.length - 1]?.sessionId ?? null;
        });
        return;
      }
      setCloseError(null);
      setCloseTarget(session);
    },
    [finishCloseTab, sessionById],
  );

  const closeTab = useCallback(
    async (sessionId: string, action: 'suspend' | 'end'): Promise<boolean> => {
      const session = sessionsRef.current.find((item) => item.id === sessionId);
      if (session && session.state === 'ended') {
        finishCloseTab(sessionId);
        return true;
      }
      // Suspend/end on a live attached pane go through the protocol's close
      // handshake, which lets the server reply with the documented close code
      // (4000 / 4003). Anything else (already suspended, no socket) falls back
      // to the REST endpoints so the action still works.
      const pane = panesRef.current.get(sessionId);
      const canUseSocket = pane && session && session.state === 'running';
      let viaSocket = false;
      if (canUseSocket) {
        viaSocket = await pane.requestClose(action);
      }
      if (!viaSocket) {
        try {
          const updated =
            action === 'suspend'
              ? await suspendTerminalSession(sessionId)
              : await endTerminalSession(sessionId);
          if (!mountedRef.current) return false;
          setSessions((previous) =>
            previous.map((item) => (item.id === sessionId ? updated : item)),
          );
        } catch (error) {
          if (!mountedRef.current) return false;
          setCloseError(
            t('terminal.close.failed', {
              message: error instanceof Error ? error.message : 'unknown_error',
            }),
          );
          return false;
        }
      }
      finishCloseTab(sessionId);
      await refreshSessions();
      return true;
    },
    [finishCloseTab, refreshSessions, t],
  );

  const confirmClose = async (action: 'suspend' | 'end') => {
    const target = closeTarget;
    if (!target) return;
    setClosing(true);
    setCloseError(null);
    try {
      const ok = await closeTab(target.id, action);
      if (ok) {
        setCloseTarget(null);
      }
    } finally {
      if (mountedRef.current) setClosing(false);
    }
  };

  // Session actions from the Sessions drawer.
  const drawerAction = useCallback(
    async (sessionId: string, action: Exclude<SessionAction, 'rename'>): Promise<boolean> => {
      setDrawerBusyId(sessionId);
      setDrawerError(null);
      try {
        if (action === 'remove') {
          await deleteTerminalSession(sessionId);
          if (!mountedRef.current) return false;
          setSessions((previous) => previous.filter((session) => session.id !== sessionId));
          finishCloseTab(sessionId);
          return true;
        }
        if (action === 'resume') {
          await resumeTerminalSession(sessionId);
        } else if (action === 'suspend') {
          await suspendTerminalSession(sessionId);
        } else if (action === 'end') {
          await endTerminalSession(sessionId);
        }
        const updated = await refreshSessions();
        if (!mountedRef.current) return false;
        if (action === 'end') {
          // End keeps the record; keep the tab open showing the ended state
          // until the user closes it.
          return updated !== null;
        }
        return updated !== null;
      } catch (error) {
        if (!mountedRef.current) return false;
        setDrawerError(
          error instanceof Error ? error.message : 'unknown_error',
        );
        return false;
      } finally {
        if (mountedRef.current) setDrawerBusyId(null);
      }
    },
    [finishCloseTab, refreshSessions],
  );

  const drawerRename = useCallback(
    async (sessionId: string, title: string): Promise<boolean> => {
      setDrawerBusyId(sessionId);
      setDrawerError(null);
      try {
        const updated = await renameTerminalSession(sessionId, title);
        if (!mountedRef.current) return false;
        setSessions((previous) =>
          previous.map((session) => (session.id === sessionId ? updated : session)),
        );
        return true;
      } catch (error) {
        if (!mountedRef.current) return false;
        setDrawerError(error instanceof Error ? error.message : 'unknown_error');
        return false;
      } finally {
        if (mountedRef.current) setDrawerBusyId(null);
      }
    },
    [],
  );

  const clearEnded = useCallback(async () => {
    const ended = sessionsRef.current.filter((session) => session.state === 'ended');
    if (ended.length === 0) return;
    setDrawerBusyId('__clear__');
    setDrawerError(null);
    try {
      const results = await Promise.allSettled(
        ended.map((session) => deleteTerminalSession(session.id)),
      );
      const failed = results.find((result): result is PromiseRejectedResult => result.status === 'rejected');
      if (!mountedRef.current) return;
      if (failed) {
        setDrawerError(
          failed.reason instanceof Error ? failed.reason.message : 'unknown_error',
        );
      }
      const updated = await refreshSessions();
      if (!mountedRef.current || !updated) return;
      const remaining = new Set(updated.map((session) => session.id));
      setTabs((previous) => previous.filter((tab) => remaining.has(tab.sessionId)));
      setActiveId((previous) => (previous && remaining.has(previous) ? previous : null));
    } finally {
      if (mountedRef.current) setDrawerBusyId(null);
    }
  }, [refreshSessions]);

  const onStatus = useCallback((sessionId: string, status: ConnectionStatus | null) => {
    setStatuses((previous) => ({ ...previous, [sessionId]: status }));
  }, []);

  const onTitle = useCallback((sessionId: string, title: string) => {
    setRemoteTitles((previous) => {
      if (previous[sessionId] === title) return previous;
      return { ...previous, [sessionId]: title };
    });
  }, []);

  const onUnread = useCallback((sessionId: string) => {
    if (activeIdRef.current === sessionId) return;
    setTabs((previous) =>
      previous.some((tab) => tab.sessionId === sessionId && !tab.unread)
        ? previous.map((tab) => (tab.sessionId === sessionId ? { ...tab, unread: true } : tab))
        : previous,
    );
  }, []);

  const onRegisterApi = useCallback((sessionId: string, api: PaneApi | null) => {
    if (api) panesRef.current.set(sessionId, api);
    else panesRef.current.delete(sessionId);
  }, []);

  const cycleTab = useCallback(
    (direction: 1 | -1) => {
      const ordered = tabsRef.current;
      if (ordered.length < 2) return;
      const currentIndex = ordered.findIndex((tab) => tab.sessionId === activeIdRef.current);
      const nextIndex =
        currentIndex < 0
          ? 0
          : (currentIndex + direction + ordered.length) % ordered.length;
      const next = ordered[nextIndex];
      if (next) selectTab(next.sessionId);
    },
    [selectTab],
  );

  // Global Alt shortcuts (capture phase so xterm's key handler cannot swallow
  // them). They do not fire while a text field other than the terminal's
  // hidden textarea has focus, so the search box and rename input behave
  // normally. Copy/paste/search are handled by the pane itself.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      // xterm captures keydown on its hidden helper textarea and stops
      // propagation before it reaches window, so the Alt shortcuts are bound
      // in the capture phase (see the listener options below). The terminal's
      // helper textarea counts as "the terminal", not a form field.
      const inTerminal = !!target?.classList?.contains('xterm-helper-textarea');
      const inField =
        !!target &&
        !inTerminal &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable);
      if (inField) return;
      if (
        event.altKey &&
        !event.ctrlKey &&
        !event.metaKey &&
        (event.key === '?' || !event.shiftKey)
      ) {
        const key = event.key.toLowerCase();
        if (key === '?') {
          event.preventDefault();
          setShortcutsOpen((open) => !open);
          return;
        }
        if (key === 't') {
          event.preventDefault();
          void createSession();
          return;
        }
        if (key === 'w') {
          event.preventDefault();
          const current = activeIdRef.current;
          if (current) requestCloseTab(current);
          return;
        }
        if (event.key === 'ArrowUp') {
          event.preventDefault();
          cycleTab(-1);
          return;
        }
        if (event.key === 'ArrowDown') {
          event.preventDefault();
          cycleTab(1);
          return;
        }
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [createSession, cycleTab, requestCloseTab]);

  const createErrorMessage = useMemo(() => {
    if (!createError) return null;
    const code = createError.code;
    if (isKnownCreateCode(code)) {
      return {
        title: t(`terminal.create.${code}.title` as MessageKey, { host: host.name }),
        text: code === 'validation_error'
          ? t('terminal.create.validation_error.text', { message: createError.message })
          : t(`terminal.create.${code}.text` as MessageKey, { host: host.name }),
        needsServers: [
          'host_key_unverified',
          'host_key_mismatch',
          'credential_missing',
          'credential_unreadable',
          'private_key_invalid',
          'private_key_passphrase_required',
          'auth_failed',
          'connection_failed',
        ].includes(code),
      };
    }
    return {
      title: t('terminal.create.failed.title'),
      text: t('terminal.create.failed.text', {
        message: createError.message || createError.code,
      }),
      needsServers: false,
    };
  }, [createError, host.name, t]);

  const hasLiveSessions = hostSessions.some((session) => session.state !== 'ended');
  const showEmpty = tabs.length === 0 && !creating && listStatus !== 'loading';

  return (
    <div className="term-workspace">
      <div className="term-tabs">
        <div className="term-tab-list" role="tablist" aria-label={t('terminal.tabs.label')}>
          {tabSessions.map((session) => {
            const tab = tabs.find((item) => item.sessionId === session.id);
            const isActive = session.id === activeId;
            const status = statuses[session.id] ?? null;
            const unread = tab?.unread ?? false;
            const connecting = status?.kind === 'connecting' || status?.kind === 'reconnecting';
            const suspended = session.state === 'suspended' || status?.kind === 'suspended';
            const ended = session.state === 'ended' || status?.kind === 'ended';
            const displayTitle = remoteTitles[session.id] || session.title;
            return (
              <div
                key={session.id}
                className={cx('term-tab', isActive && 'is-active', ended && 'is-ended')}
                role="presentation"
              >
                <button
                  type="button"
                  role="tab"
                  id={`term-tab-${session.id}`}
                  aria-controls={`term-panel-${session.id}`}
                  aria-selected={isActive}
                  className="term-tab-button"
                  tabIndex={isActive ? 0 : -1}
                  title={
                    connecting
                      ? t('terminal.tab.connecting')
                      : t(`terminal.state.${ended ? 'ended' : suspended ? 'suspended' : 'running'}`)
                  }
                  onClick={() => selectTab(session.id)}
                >
                  <span className="term-tab-mark" aria-hidden="true">
                    {suspended ? (
                      <span className="term-tab-suspended" />
                    ) : (
                      <span className={cx('status-dot', !ended && 'is-online')} />
                    )}
                  </span>
                  <span className="term-tab-title">{displayTitle}</span>
                  {unread ? (
                    <span className="term-tab-unread" aria-label={t('terminal.tab.unread')} />
                  ) : null}
                </button>
                <button
                  type="button"
                  className="term-tab-close"
                  aria-label={t('terminal.tab.close', { title: displayTitle })}
                  title={t('terminal.tab.close', { title: displayTitle })}
                  onClick={() => requestCloseTab(session.id)}
                >
                  <Icon name="x" />
                </button>
              </div>
            );
          })}
        </div>
        <div className="term-tab-tools">
          <IconButton
            icon="plus"
            label={t('terminal.action.new')}
            className="term-add"
            onClick={() => void createSession()}
            disabled={creating}
          />
          <IconButton
            icon="keyboard"
            label={t('terminal.shortcuts.open')}
            className="term-help"
            onClick={() => setShortcutsOpen(true)}
          />
          <Button
            className="term-sessions-button"
            icon="sessions"
            onClick={() => setDrawerOpen(true)}
            aria-controls="terminal-sessions-drawer"
            aria-expanded={drawerOpen}
            aria-label={t('terminal.action.sessions')}
          >
            <span className="term-sessions-label">{t('terminal.action.sessions')}</span>
          </Button>
        </div>
      </div>

      {createErrorMessage ? (
        <div className="notice is-danger term-create-error" role="alert">
          <Icon name="warn" />
          <div className="notice-copy">
            <p className="notice-title">{createErrorMessage.title}</p>
            <p className="notice-text">{createErrorMessage.text}</p>
            <div className="term-create-actions">
              {createErrorMessage.needsServers ? (
                <a className="button" href="/servers">
                  <Icon name="server" />
                  {t('terminal.create.servers')}
                </a>
              ) : null}
              {createError?.code !== 'too_many_sessions' && createError?.code !== 'not_found' ? (
                <Button variant="secondary" onClick={() => void createSession()} disabled={creating}>
                  {t('terminal.create.retry')}
                </Button>
              ) : null}
            </div>
          </div>
          <IconButton
            icon="x"
            label={t('common.close')}
            onClick={() => setCreateError(null)}
          />
        </div>
      ) : null}

      <div className="terminal-frame">
        {listStatus === 'loading' && tabs.length === 0 ? (
          <div className="term-loading" role="status">
            <Spinner size={18} />
            <span>{t('terminal.loading')}</span>
          </div>
        ) : null}

        {listStatus === 'error' && tabs.length === 0 ? (
          <ViewState
            icon="sessions"
            tone="danger"
            title={t('terminal.loadError.title')}
            text={t('terminal.loadError.text')}
            actions={
              <Button
                variant="primary"
                onClick={() => {
                  setListStatus('loading');
                  void refreshSessions();
                }}
              >
                {t('common.retry')}
              </Button>
            }
          />
        ) : null}

        {showEmpty && listStatus === 'ready' ? (
          <ViewState
            icon="sessions"
            tone={hasLiveSessions ? 'default' : 'default'}
            title={t('terminal.empty.title', { host: host.name })}
            text={t('terminal.empty.text', { host: host.name })}
            note={hasLiveSessions ? t('terminal.empty.endedNote') : t('terminal.empty.note')}
            actions={
              <>
                <Button
                  variant="primary"
                  icon="plus"
                  onClick={() => void createSession()}
                  disabled={creating}
                >
                  {creating ? t('terminal.action.creating') : t('terminal.action.new')}
                </Button>
                <Button onClick={() => setDrawerOpen(true)}>
                  {t('terminal.empty.openSessions')}
                </Button>
              </>
            }
          />
        ) : null}

        {tabs.map((tab) => {
          const session = sessionById.get(tab.sessionId);
          if (!session) return null;
          return (
            <TerminalPane
              key={session.id}
              session={session}
              active={session.id === activeId}
              startedAsRejoin={tab.startedAsRejoin}
              initialAwayMs={tab.initialAwayMs}
              onStatus={onStatus}
              onTitle={onTitle}
              onUnread={onUnread}
              onRegisterApi={onRegisterApi}
              onNewSession={() => void createSession()}
              onOpenSessions={() => setDrawerOpen(true)}
              onCloseTab={(sessionId) => finishCloseTab(sessionId)}
            />
          );
        })}
      </div>

      <SessionsDrawer
        open={drawerOpen}
        sessions={sessions}
        hosts={hosts}
        activeSessionId={activeId}
        busySessionId={drawerBusyId}
        stale={listStatus === 'error'}
        onClose={() => setDrawerOpen(false)}
        onSelect={selectFromDrawer}
        onRename={drawerRename}
        onAction={drawerAction}
        onClearEnded={clearEnded}
        errorMessage={drawerError}
      />

      <CloseTabDialog
        open={closeTarget !== null}
        title={closeTarget?.title ?? ''}
        error={closeError}
        busy={closing}
        onCancel={() => {
          if (!closing) {
            setCloseTarget(null);
            setCloseError(null);
          }
        }}
        onConfirm={(action) => void confirmClose(action)}
      />

      <ShortcutsPanel open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
    </div>
  );
}
