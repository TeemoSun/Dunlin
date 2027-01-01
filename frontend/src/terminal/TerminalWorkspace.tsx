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
import { useI18n } from '../i18n/I18nProvider';
import { errorCopy } from '../i18n/errors';
import { navigate } from '../router/router';
import type { MessageKey } from '../i18n/messages';
import { ViewState } from '../pages/ViewState';
import { CloseTabDialog } from './CloseTabDialog';
import { elapsedSince } from './format';
import { ShortcutsPanel } from './ShortcutsPanel';
import { SessionsDrawer, type SessionAction } from './SessionsDrawer';
import { TerminalPane, type PaneApi } from './TerminalPane';
import { TabBar } from './TabBar';
import { TabMenu, type TabMenuItem, type TabMenuSection } from './TabMenu';
import {
  CloseEndedDialog,
  CloseOthersDialog,
  GroupDeleteDialog,
  GroupNameDialog,
} from './TabDialogs';
import { TabGroupManager } from './TabGroupManager';
import {
  moveTab,
  moveTabInGroup,
  otherTabIds,
  type TabGroup,
} from './tabModel';
import type { ConnectionStatus } from './connection';
import { Skeleton } from '../components/Skeleton';
import { QuickConnectDialog } from './QuickConnectDialog';

export interface TerminalWorkspaceProps {
  /** The saved host this workspace belongs to, or null on /quick. */
  host: Host | null;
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

interface TabMenuState {
  kind: 'tab' | 'group';
  /** Session id for a tab menu, group id for a group menu. */
  targetId: string;
  anchor: { x: number; y: number };
}

interface GroupNameState {
  mode: 'new' | 'rename';
  editingId?: string;
  initialValue: string;
  /** When created from a tab's menu, that tab moves into the new group. */
  moveTabId?: string;
}

interface CloseOthersState {
  ids: string[];
  busy: boolean;
  error: string | null;
}

interface CloseEndedState {
  busy: boolean;
  error: string | null;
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

function matchesHost(session: TerminalSession, host: Host | null): boolean {
  if (host === null) return isQuickSession(session);
  if (isQuickSession(session)) return false;
  if (session.host_id !== null) return session.host_id === host.id;
  // host_id is null after the host was deleted; fall back to the snapshot.
  return session.host_name === host.name && session.address === host.address;
}

/** A quick-connect session belongs to no saved host. */
function isQuickSession(session: TerminalSession): boolean {
  return session.quick === true;
}

/**
 * The terminal workspace for one saved host, or for quick-connect sessions when
 * `host` is null: session tabs, the xterm panes, the Sessions drawer, the
 * close-tab dialog and the shortcut help. Sessions are server-held; this view
 * lists and attaches to them via REST + WebSocket.
 */
export function TerminalWorkspace({ host, hosts }: TerminalWorkspaceProps) {
  const { t, lang } = useI18n();
  const langRef = useRef(lang);
  langRef.current = lang;
  const [sessions, setSessions] = useState<TerminalSession[]>([]);
  const [listStatus, setListStatus] = useState<'loading' | 'ready' | 'error'>('loading');
  const [tabs, setTabs] = useState<TabState[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<CreateError | null>(null);
  const [quickOpen, setQuickOpen] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [closeTarget, setCloseTarget] = useState<TerminalSession | null>(null);
  const [closing, setClosing] = useState(false);
  const [closeError, setCloseError] = useState<string | null>(null);
  const [drawerBusyId, setDrawerBusyId] = useState<string | null>(null);
  const [drawerError, setDrawerError] = useState<string | null>(null);
  const [statuses, setStatuses] = useState<Record<string, ConnectionStatus | null>>({});

  // C3: client-side tab order and grouping. Neither is persisted: the API has
  // no ordering/group fields, so a reload restores server order.
  const [groups, setGroups] = useState<TabGroup[]>([]);
  const [groupOf, setGroupOf] = useState<Record<string, string>>({});
  const [dragId, setDragId] = useState<string | null>(null);
  const [dropTarget, setDropTarget] = useState<{ id: string; position: 'before' | 'after' } | null>(null);
  const [dropGroup, setDropGroup] = useState<string | null>(null);
  const [menu, setMenu] = useState<TabMenuState | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [renameDraft, setRenameDraft] = useState('');
  const [renameError, setRenameError] = useState<string | null>(null);
  const [groupNameState, setGroupNameState] = useState<GroupNameState | null>(null);
  const [groupManagerOpen, setGroupManagerOpen] = useState(false);
  const [groupDelete, setGroupDelete] = useState<TabGroup | null>(null);
  const [closeOthers, setCloseOthers] = useState<CloseOthersState | null>(null);
  const [closeEnded, setCloseEnded] = useState<CloseEndedState | null>(null);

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
  const groupOfRef = useRef(groupOf);
  groupOfRef.current = groupOf;
  const statusesRef = useRef(statuses);
  statusesRef.current = statuses;
  const groupsRef = useRef(groups);
  groupsRef.current = groups;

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
    if (hostRef.current === null) {
      setQuickOpen(true);
      return;
    }
    if (creating) return;
    const currentHost = hostRef.current;
    setCreating(true);
    setCreateError(null);
    try {
      const created = await createTerminalSession({
        host_id: currentHost.id,
        title: currentHost.name,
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
  }, [creating]);

  /** A quick session created by the form becomes a tab in this workspace. */
  const adoptQuickSession = useCallback((created: TerminalSession) => {
    setQuickOpen(false);
    setSessions((previous) => [created, ...previous.filter((session) => session.id !== created.id)]);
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
  }, []);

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
      if (!session) return;
      const currentHost = hostRef.current;
      if (isQuickSession(session)) {
        if (currentHost === null) {
          if (session.state === 'ended') return;
          setTabs((previous) => [
            ...previous,
            {
              sessionId: session.id,
              restored: true,
              startedAsRejoin: true,
              initialAwayMs: null,
              unread: false,
            },
          ]);
          setActiveId(session.id);
          setDrawerOpen(false);
          return;
        }
        navigate('/quick');
        setDrawerOpen(false);
        return;
      }
      if (currentHost === null) {
        if (session.host_id !== null) {
          if (hostsRef.current.some((hostItem) => hostItem.id === session.host_id)) {
            setDrawerOpen(false);
            navigate(`/hosts/${session.host_id}`);
          }
        }
        return;
      }
      if (session.host_id !== null && session.host_id !== currentHost.id) {
        if (hostsRef.current.some((hostItem) => hostItem.id === session.host_id)) {
          setDrawerOpen(false);
          navigate(`/hosts/${session.host_id}`);
        }
        return;
      }
      // A live session for this host with no tab (created elsewhere): open it.
      if (session.state !== 'ended') {
        setTabs((previous) => [
          ...previous,
          {
            sessionId: session.id,
            restored: true,
            startedAsRejoin: true,
            initialAwayMs: null,
            unread: false,
          },
        ]);
        setActiveId(session.id);
        setDrawerOpen(false);
      }
    },
    [selectTab],
  );

  const finishCloseTab = useCallback((sessionId: string) => {
    setTabs((previous) => previous.filter((tab) => tab.sessionId !== sessionId));
    setGroupOf((previous) => {
      if (!(sessionId in previous)) return previous;
      const next = { ...previous };
      delete next[sessionId];
      return next;
    });
    setActiveId((previous) => {
      if (previous !== sessionId) return previous;
      const remaining = tabsRef.current.filter((tab) => tab.sessionId !== sessionId);
      return remaining[remaining.length - 1]?.sessionId ?? null;
    });
  }, []);

  // ---- C3: tab order and grouping (client-side only) -------------------
  const reorderTab = useCallback(
    (sourceId: string, targetId: string, position: 'before' | 'after') => {
      setTabs((previous) => moveTab(previous, sourceId, targetId, position));
      // Dropping a tab onto a tab from another group also joins that group.
      const sourceGroup = groupOfRef.current[sourceId] ?? '';
      const targetGroup = groupOfRef.current[targetId] ?? '';
      if (sourceGroup !== targetGroup) {
        setGroupOf((previous) => {
          const next = { ...previous };
          if (targetGroup) next[sourceId] = targetGroup;
          else delete next[sourceId];
          return next;
        });
      }
    },
    [],
  );

  const moveTabStep = useCallback((sessionId: string, direction: -1 | 1) => {
    setTabs((previous) => moveTabInGroup(previous, groupOfRef.current, sessionId, direction));
    // React may move the node; put focus back on the same tab button.
    window.requestAnimationFrame(() => {
      document.getElementById(`term-tab-${sessionId}`)?.focus();
    });
  }, []);

  const openTabMenu = useCallback(
    (sessionId: string, anchor: { x: number; y: number }) => {
      selectTab(sessionId);
      setMenu({ kind: 'tab', targetId: sessionId, anchor });
    },
    [selectTab],
  );

  const openGroupMenu = useCallback(
    (groupId: string, anchor: { x: number; y: number }) => {
      setMenu({ kind: 'group', targetId: groupId, anchor });
    },
    [],
  );

  // Rename from the tab itself (double-click, F2 or the context menu) uses
  // the same PUT endpoint and validation as the Sessions drawer.
  const startTabRename = useCallback(
    (sessionId: string) => {
      const session = sessionsRef.current.find((item) => item.id === sessionId);
      if (!session) return;
      setMenu(null);
      setRenamingId(sessionId);
      setRenameDraft(session.title);
      setRenameError(null);
    },
    [],
  );

  const cancelTabRename = useCallback(() => {
    setRenamingId(null);
    setRenameDraft('');
    setRenameError(null);
    window.requestAnimationFrame(() => {
      if (activeIdRef.current) document.getElementById(`term-tab-${activeIdRef.current}`)?.focus();
    });
  }, []);

  const commitTabRename = useCallback(async () => {
    const sessionId = renamingId;
    if (!sessionId) return;
    const title = renameDraft.trim();
    if (title.length < 1 || title.length > 100 || /[\u0000-\u001f\u007f]/.test(title)) {
      setRenameError(t('terminal.drawer.renameError'));
      return;
    }
    const current = sessionsRef.current.find((item) => item.id === sessionId);
    if (current && current.title === title) {
      setRenamingId(null);
      setRenameDraft('');
      setRenameError(null);
      return;
    }
    try {
      const updated = await renameTerminalSession(sessionId, title);
      if (!mountedRef.current) return;
      setSessions((previous) =>
        previous.map((session) => (session.id === sessionId ? updated : session)),
      );
      // A user-chosen name wins over the OSC title the shell set before; a
      // later OSC title change takes over again, as before.
      setRemoteTitles((previous) => {
        if (!(sessionId in previous)) return previous;
        const next = { ...previous };
        delete next[sessionId];
        return next;
      });
      setRenamingId(null);
      setRenameDraft('');
      setRenameError(null);
    } catch (error) {
      if (!mountedRef.current) return;
      setRenameError(
        t('terminal.tab.renameFailed', {
          message: errorCopy(error, t, langRef.current).title,
        }),
      );
    }
  }, [renamingId, renameDraft, t]);

  const createGroup = useCallback((name: string, moveTabId?: string) => {
    const id = `grp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
    setGroups((previous) => [...previous, { id, name, collapsed: false }]);
    if (moveTabId) {
      setGroupOf((previous) => ({ ...previous, [moveTabId]: id }));
    }
    setGroupNameState(null);
  }, []);

  const renameGroup = useCallback((groupId: string, name: string) => {
    setGroups((previous) =>
      previous.map((group) => (group.id === groupId ? { ...group, name } : group)),
    );
    setGroupNameState(null);
  }, []);

  const deleteGroup = useCallback((groupId: string) => {
    setGroups((previous) => previous.filter((group) => group.id !== groupId));
    setGroupOf((previous) => {
      const next: Record<string, string> = {};
      for (const [sessionId, value] of Object.entries(previous)) {
        if (value !== groupId) next[sessionId] = value;
      }
      return next;
    });
    setGroupDelete(null);
    setMenu(null);
  }, []);

  const moveTabToGroup = useCallback((sessionId: string, groupId: string) => {
    setGroupOf((previous) => {
      const next = { ...previous };
      if (groupId) next[sessionId] = groupId;
      else delete next[sessionId];
      return next;
    });
    setMenu(null);
  }, []);

  const toggleGroup = useCallback((groupId: string) => {
    setGroups((previous) =>
      previous.map((group) =>
        group.id === groupId ? { ...group, collapsed: !group.collapsed } : group,
      ),
    );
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
    async (
      sessionId: string,
      action: 'suspend' | 'end',
      onError?: (message: string) => void,
    ): Promise<boolean> => {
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
          const message = t('terminal.close.failed', {
            message: error instanceof Error ? error.message : 'unknown_error',
          });
          if (onError) onError(message);
          else setCloseError(message);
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

  // Close every tab except the current one. The user picks one action for all
  // of them (Suspend is the default); each session goes through the same
  // socket/REST path as the single-tab dialog and the run stops on the first
  // failure instead of pretending the rest closed.
  const confirmCloseOthers = useCallback(
    async (action: 'suspend' | 'end') => {
      const ids = closeOthers?.ids ?? [];
      if (ids.length === 0) return;
      setCloseOthers((previous) => (previous ? { ...previous, busy: true, error: null } : previous));
      let failure: string | null = null;
      for (const sessionId of ids) {
        try {
          const ok = await closeTab(sessionId, action, (message) => {
            failure = message;
          });
          if (!ok) break;
        } catch (error) {
          failure = t('terminal.tab.closeOthers.failed', {
            message: error instanceof Error ? error.message : 'unknown_error',
          });
          break;
        }
      }
      if (!mountedRef.current) return;
      if (failure) {
        setCloseOthers({ ids, busy: false, error: failure });
      } else {
        setCloseOthers(null);
      }
    },
    [closeOthers, closeTab, t],
  );

  // Close ended tabs: only their scrollback records are deleted (DELETE is
  // allowed for ended sessions only); no SSH session is touched.
  const endedTabIds = useMemo(
    () =>
      tabs
        .filter((tab) => {
          const session = sessionById.get(tab.sessionId);
          return session?.state === 'ended' || statuses[tab.sessionId]?.kind === 'ended';
        })
        .map((tab) => tab.sessionId),
    [tabs, sessionById, statuses],
  );

  const confirmCloseEnded = useCallback(async () => {
    const ended = tabsRef.current.filter((tab) => {
      const session = sessionsRef.current.find((item) => item.id === tab.sessionId);
      return session?.state === 'ended' || statusesRef.current[tab.sessionId]?.kind === 'ended';
    });
    if (ended.length === 0) {
      setCloseEnded(null);
      return;
    }
    setCloseEnded({ busy: true, error: null });
    let failure: string | null = null;
    for (const tab of ended) {
      try {
        await deleteTerminalSession(tab.sessionId);
        if (!mountedRef.current) return;
        setSessions((previous) => previous.filter((session) => session.id !== tab.sessionId));
        finishCloseTab(tab.sessionId);
      } catch (error) {
        failure = error instanceof Error ? error.message : 'unknown_error';
        break;
      }
    }
    if (!mountedRef.current) return;
    if (failure) {
      setCloseEnded({ busy: false, error: failure });
    } else {
      setCloseEnded(null);
    }
  }, [finishCloseTab]);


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
      // Alt+Shift+Left/Right moves the active tab within its group — the
      // keyboard alternative to dragging.
      if (
        event.altKey &&
        event.shiftKey &&
        !event.ctrlKey &&
        !event.metaKey &&
        (event.key === 'ArrowLeft' || event.key === 'ArrowRight')
      ) {
        event.preventDefault();
        const current = activeIdRef.current;
        if (current) moveTabStep(current, event.key === 'ArrowLeft' ? -1 : 1);
        return;
      }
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
  }, [createSession, cycleTab, moveTabStep, requestCloseTab]);

  const createErrorMessage = useMemo(() => {
    if (!createError || host === null) return null;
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
  }, [createError, host, t]);

  const hasLiveSessions = hostSessions.some((session) => session.state !== 'ended');
  const showEmpty = tabs.length === 0 && !creating && listStatus !== 'loading';
  const quick = host === null;
  const newActionLabel = quick ? t('quick.action.new') : creating ? t('terminal.action.creating') : t('terminal.action.new');

  const unreadMap = useMemo(() => {
    const map: Record<string, boolean> = {};
    for (const tab of tabs) map[tab.sessionId] = tab.unread;
    return map;
  }, [tabs]);

  const menuSections = useMemo((): TabMenuSection[] => {
    if (!menu) return [];
    if (menu.kind === 'group') {
      const group = groups.find((item) => item.id === menu.targetId);
      if (!group) return [];
      return [
        {
          id: 'group',
          items: [
            {
              id: 'rename-group',
              label: t('terminal.tab.group.rename'),
              icon: 'edit',
              onSelect: () => {
                setMenu(null);
                setGroupNameState({
                  mode: 'rename',
                  editingId: group.id,
                  initialValue: group.name,
                });
              },
            },
            {
              id: 'delete-group',
              label: t('terminal.tab.group.delete'),
              icon: 'trash',
              danger: true,
              onSelect: () => {
                setMenu(null);
                setGroupDelete(group);
              },
            },
          ],
        },
        {
          id: 'new-group',
          items: [
            {
              id: 'new-group',
              label: t('terminal.tab.group.new'),
              icon: 'folder-plus',
              onSelect: () => {
                setMenu(null);
                setGroupNameState({ mode: 'new', initialValue: '' });
              },
            },
          ],
        },
      ];
    }
    const tabIndex = tabs.findIndex((tab) => tab.sessionId === menu.targetId);
    const session = sessionById.get(menu.targetId);
    if (tabIndex < 0 || !session) return [];
    const currentGroup = groupOf[menu.targetId] ?? '';
    const others = otherTabIds(tabs, menu.targetId);
    const groupItems: TabMenuItem[] = [
      {
        id: 'group-none',
        label: t('terminal.tab.moveDefault'),
        current: currentGroup === '',
        onSelect: () => {
          moveTabToGroup(menu.targetId, '');
        },
      },
      ...groups.map((group) => ({
        id: `group-${group.id}`,
        label: group.name,
        current: currentGroup === group.id,
        onSelect: () => {
          moveTabToGroup(menu.targetId, group.id);
        },
      })),
      {
        id: 'group-new',
        label: t('terminal.tab.group.new'),
        icon: 'folder-plus',
        onSelect: () => {
          const target = menu.targetId;
          setMenu(null);
          setGroupNameState({ mode: 'new', initialValue: '', moveTabId: target });
        },
      },
    ];
    return [
      {
        id: 'tab',
        items: [
          {
            id: 'rename',
            label: t('terminal.tab.rename'),
            icon: 'edit',
            onSelect: () => {
              startTabRename(menu.targetId);
            },
          },
          {
            id: 'move-left',
            label: t('terminal.tab.moveLeft'),
            icon: 'arrow-left',
            disabled: tabIndex === 0,
            onSelect: () => {
              setMenu(null);
              moveTabStep(menu.targetId, -1);
            },
          },
          {
            id: 'move-right',
            label: t('terminal.tab.moveRight'),
            icon: 'chevron-right',
            disabled: tabIndex === tabs.length - 1,
            onSelect: () => {
              setMenu(null);
              moveTabStep(menu.targetId, 1);
            },
          },
          {
            id: 'move-start',
            label: t('terminal.tab.moveStart'),
            icon: 'arrow-up',
            disabled: tabIndex === 0,
            onSelect: () => {
              setMenu(null);
              setTabs((previous) => moveTab(previous, menu.targetId, previous[0]?.sessionId ?? '', 'before'));
            },
          },
          {
            id: 'move-end',
            label: t('terminal.tab.moveEnd'),
            icon: 'arrow-down',
            disabled: tabIndex === tabs.length - 1,
            onSelect: () => {
              setMenu(null);
              setTabs((previous) => {
                const last = previous[previous.length - 1];
                return last
                  ? moveTab(previous, menu.targetId, last.sessionId, 'after')
                  : previous;
              });
            },
          },
        ],
      },
      { id: 'groups', label: t('terminal.tab.moveGroup'), items: groupItems },
      {
        id: 'close',
        items: [
          {
            id: 'close-others',
            label: t('terminal.tab.closeOthers'),
            icon: 'sessions',
            disabled: others.length === 0,
            onSelect: () => {
              const ids = otherTabIds(tabsRef.current, menu.targetId);
              setMenu(null);
              setCloseOthers({ ids, busy: false, error: null });
            },
          },
          {
            id: 'close-ended',
            label: t('terminal.tab.closeEnded'),
            icon: 'archive',
            disabled: endedTabIds.length === 0,
            onSelect: () => {
              setMenu(null);
              setCloseEnded({ busy: false, error: null });
            },
          },
          {
            id: 'close',
            label: t('terminal.tab.close', { title: remoteTitles[session.id] || session.title }),
            icon: 'x',
            danger: true,
            onSelect: () => {
              setMenu(null);
              requestCloseTab(menu.targetId);
            },
          },
        ],
      },
    ];
  }, [
    menu,
    groups,
    tabs,
    sessionById,
    groupOf,
    remoteTitles,
    endedTabIds.length,
    t,
    startTabRename,
    moveTabToGroup,
    moveTabStep,
    requestCloseTab,
  ]);

  return (
    <div className="term-workspace">
      <div className="term-tabs">
        <div className="term-tab-list" role="tablist" aria-label={t('terminal.tabs.label')}>
          {tabSessions.length > 0 ? (
            <TabBar
              sessions={tabSessions}
              activeId={activeId}
              statuses={statuses}
              remoteTitles={remoteTitles}
              unread={unreadMap}
              groups={groups}
              groupOf={groupOf}
              dragId={dragId}
              dropTarget={dropTarget}
              dropGroup={dropGroup}
              renamingId={renamingId}
              renameDraft={renameDraft}
              renameError={renameError}
              onSelect={selectTab}
              onClose={requestCloseTab}
              onRenameStart={startTabRename}
              onRenameChange={(value) => {
                setRenameDraft(value);
                setRenameError(null);
              }}
              onRenameCommit={() => void commitTabRename()}
              onRenameCancel={cancelTabRename}
              onMenu={openTabMenu}
              onGroupMenu={openGroupMenu}
              onToggleGroup={toggleGroup}
              onGroupDropTarget={(groupId) => setDropGroup(groupId)}
              onMoveGroup={moveTabToGroup}
              onDragStart={(sessionId) => {
                setDragId(sessionId);
                setDropTarget(null);
                setMenu(null);
              }}
              onDragOverTab={(sessionId, position) => {
                if (sessionId !== dragId) setDropTarget({ id: sessionId, position });
              }}
              onDragEnd={() => {
                setDragId(null);
                setDropTarget(null);
                setDropGroup(null);
              }}
              onDropTab={(targetId) => {
                if (dragId && dropTarget && dragId !== targetId) {
                  reorderTab(dragId, targetId, dropTarget.position);
                } else if (dragId && dropGroup && dragId !== targetId) {
                  reorderTab(dragId, targetId, 'before');
                }
                setDragId(null);
                setDropTarget(null);
                setDropGroup(null);
              }}
            />
          ) : null}
        </div>
        <div className="term-tab-tools">
          <IconButton
            icon="plus"
            label={quick ? t('quick.action.new') : t('terminal.action.new')}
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
          {groups.length > 0 ? (
            <IconButton
              icon="folder"
              label={t('terminal.tab.group.manageAction')}
              className="term-groups"
              onClick={() => setGroupManagerOpen(true)}
            />
          ) : null}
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
          <Skeleton
            tone="term"
            label={t('terminal.loading')}
            rows={7}
            columns={1}
            className="term-skeleton"
          />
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
          quick ? (
            <ViewState
              icon="plug"
              title={t('quick.empty.title')}
              text={t('quick.empty.text')}
              note={hasLiveSessions ? t('terminal.empty.endedNote') : t('quick.empty.note')}
              actions={
                <>
                  <Button
                    variant="primary"
                    icon="plug"
                    onClick={() => void createSession()}
                    disabled={creating}
                  >
                    {t('quick.action.connect')}
                  </Button>
                  <Button onClick={() => setDrawerOpen(true)}>
                    {t('terminal.empty.openSessions')}
                  </Button>
                </>
              }
            />
          ) : (
            <ViewState
              icon="sessions"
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
                    {newActionLabel}
                  </Button>
                  <Button onClick={() => setDrawerOpen(true)}>
                    {t('terminal.empty.openSessions')}
                  </Button>
                </>
              }
            />
          )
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

      {menu ? (
        <TabMenu
          label={
            menu.kind === 'group'
              ? t('terminal.tab.menu')
              : t('terminal.tab.menuLabel', {
                  title:
                    remoteTitles[menu.targetId] ||
                    sessionById.get(menu.targetId)?.title ||
                    '',
                })
          }
          sections={menuSections}
          anchor={menu.anchor}
          onClose={() => setMenu(null)}
        />
      ) : null}

      {groupNameState ? (
        <GroupNameDialog
          mode={groupNameState.mode}
          initialValue={groupNameState.initialValue}
          groups={groups}
          editingId={groupNameState.editingId}
          onCancel={() => setGroupNameState(null)}
          onSubmit={(name) =>
            groupNameState.mode === 'new'
              ? createGroup(name, groupNameState.moveTabId)
              : renameGroup(groupNameState.editingId ?? '', name)
          }
        />
      ) : null}

      {groupManagerOpen ? (
        <TabGroupManager
          groups={groups}
          counts={Object.fromEntries(
            groups.map((group) => [
              group.id,
              tabs.filter((tab) => groupOf[tab.sessionId] === group.id).length,
            ]),
          )}
          onClose={() => setGroupManagerOpen(false)}
          onCreate={() => {
            setGroupManagerOpen(false);
            setGroupNameState({ mode: 'new', initialValue: '' });
          }}
          onRename={(group) => {
            setGroupManagerOpen(false);
            setGroupNameState({ mode: 'rename', editingId: group.id, initialValue: group.name });
          }}
          onDelete={(group) => {
            setGroupManagerOpen(false);
            setGroupDelete(group);
          }}
        />
      ) : null}

      {groupDelete ? (
        <GroupDeleteDialog
          group={groupDelete}
          count={tabs.filter((tab) => groupOf[tab.sessionId] === groupDelete.id).length}
          onCancel={() => setGroupDelete(null)}
          onConfirm={() => deleteGroup(groupDelete.id)}
        />
      ) : null}

      {closeOthers ? (
        <CloseOthersDialog
          count={closeOthers.ids.length}
          busy={closeOthers.busy}
          error={closeOthers.error}
          onCancel={() => {
            if (!closeOthers.busy) setCloseOthers(null);
          }}
          onConfirm={(action) => void confirmCloseOthers(action)}
        />
      ) : null}

      {closeEnded ? (
        <CloseEndedDialog
          count={endedTabIds.length}
          busy={closeEnded.busy}
          error={closeEnded.error}
          onCancel={() => {
            if (!closeEnded.busy) setCloseEnded(null);
          }}
          onConfirm={() => void confirmCloseEnded()}
        />
      ) : null}

      {quickOpen ? (
        <QuickConnectDialog
          hosts={hosts}
          onClose={() => setQuickOpen(false)}
          onCreated={adoptQuickSession}
        />
      ) : null}
    </div>
  );
}
