import { useEffect, useMemo, useRef, useState } from 'react';
import type { Host, TerminalSession } from '../api/types';
import { Badge } from '../components/Badge';
import { Button } from '../components/Button';
import { IconButton } from '../components/IconButton';
import { useI18n } from '../i18n/I18nProvider';
import { cx } from '../lib/cx';
import { formatDateTime } from './format';
import { useModalFocus } from './useModalFocus';

export type SessionAction = 'rename' | 'suspend' | 'resume' | 'end' | 'remove';

export interface SessionsDrawerProps {
  open: boolean;
  sessions: TerminalSession[];
  hosts: Host[];
  activeSessionId: string | null;
  /** Session id currently being acted on, if any. */
  busySessionId: string | null;
  /** Whether the last list refresh failed (the list shown is stale). */
  stale: boolean;
  onClose: () => void;
  onSelect: (sessionId: string) => void;
  onRename: (sessionId: string, title: string) => Promise<boolean>;
  onAction: (sessionId: string, action: Exclude<SessionAction, 'rename'>) => Promise<boolean>;
  onClearEnded: () => Promise<void>;
  errorMessage: string | null;
}

const STATUS_ORDER: Record<TerminalSession['state'], number> = {
  running: 0,
  suspended: 1,
  ended: 2,
};

export function SessionsDrawer({
  open,
  sessions,
  hosts,
  activeSessionId,
  busySessionId,
  stale,
  onClose,
  onSelect,
  onRename,
  onAction,
  onClearEnded,
  errorMessage,
}: SessionsDrawerProps) {
  const { t, lang } = useI18n();
  const drawerRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [localError, setLocalError] = useState<string | null>(null);
  const [renameUnsaved, setRenameUnsaved] = useState(false);
  const [clearing, setClearing] = useState(false);

  useModalFocus(open, drawerRef, onClose, closeRef);

  useEffect(() => {
    if (!open) {
      setEditingId(null);
      setDraft('');
      setLocalError(null);
    }
  }, [open]);

  // Drop an edit that no longer matches a live record (removed/ended elsewhere).
  useEffect(() => {
    if (editingId && !sessions.some((session) => session.id === editingId)) {
      setEditingId(null);
      setDraft('');
    }
  }, [sessions, editingId]);

  const ordered = useMemo(
    () =>
      [...sessions].sort((a, b) => {
        const byState = STATUS_ORDER[a.state] - STATUS_ORDER[b.state];
        if (byState !== 0) return byState;
        const byCreated = Date.parse(b.created_at) - Date.parse(a.created_at);
        if (byCreated !== 0) return byCreated;
        return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
      }),
    [sessions],
  );

  const hostById = useMemo(() => {
    const map = new Map<number, Host>();
    for (const host of hosts) map.set(host.id, host);
    return map;
  }, [hosts]);

  const endedCount = sessions.filter((session) => session.state === 'ended').length;

  const startRename = (session: TerminalSession) => {
    if (renameUnsaved && editingId && editingId !== session.id) {
      setLocalError(t('terminal.drawer.unsavedRename'));
      return;
    }
    setEditingId(session.id);
    setDraft(session.title);
    setLocalError(null);
  };

  const submitRename = async (session: TerminalSession) => {
    const title = draft.trim();
    if (title.length < 1 || title.length > 100 || /[\u0000-\u001f\u007f]/.test(title)) {
      setLocalError(t('terminal.drawer.renameError'));
      return;
    }
    if (title === session.title) {
      setEditingId(null);
      setRenameUnsaved(false);
      setLocalError(null);
      return;
    }
    const ok = await onRename(session.id, title);
    if (ok) {
      setEditingId(null);
      setRenameUnsaved(false);
      setLocalError(null);
    } else {
      setRenameUnsaved(true);
    }
  };

  const act = async (session: TerminalSession, action: Exclude<SessionAction, 'rename'>) => {
    setLocalError(null);
    // The parent reports failures through the errorMessage prop, which is
    // announced at the top of the drawer; nothing to duplicate here.
    await onAction(session.id, action);
  };

  const clearEnded = async () => {
    setClearing(true);
    setLocalError(null);
    try {
      await onClearEnded();
    } finally {
      setClearing(false);
    }
  };

  if (!open) return null;

  const activeSession = activeSessionId
    ? sessions.find((session) => session.id === activeSessionId) ?? null
    : null;
  const activeHost = activeSession?.host_id != null ? hostById.get(activeSession.host_id) : undefined;
  const hostLabel = activeSession
    ? activeHost
      ? activeHost.name
      : activeSession.host_name || t('terminal.drawer.hostRemoved')
    : '';
  const activeHostMeta = activeHost
    ? `${activeHost.username}@${activeHost.address}`
    : activeSession
      ? `${activeSession.username}@${activeSession.address}`
      : '';

  const reasonKey = (session: TerminalSession): string => {
    const known = ['user_requested', 'shell_exited', 'connection_lost', 'server_shutdown', 'server_restart'];
    const reason = session.end_reason && known.includes(session.end_reason) ? session.end_reason : 'unknown';
    return reason;
  };

  const reasonText = (session: TerminalSession): string => {
    switch (reasonKey(session)) {
      case 'user_requested':
        return t('terminal.drawer.reason.user_requested');
      case 'shell_exited':
        return t('terminal.drawer.reason.shell_exited');
      case 'connection_lost':
        return t('terminal.drawer.reason.connection_lost');
      case 'server_shutdown':
        return t('terminal.drawer.reason.server_shutdown');
      case 'server_restart':
        return t('terminal.drawer.reason.server_restart');
      default:
        return t('terminal.drawer.reason.unknown');
    }
  };

  const metaLine = (session: TerminalSession): string => {
    const host = session.host_id != null ? hostById.get(session.host_id) : undefined;
    const hostName = host ? host.name : session.host_name || t('terminal.drawer.hostRemoved');
    if (session.state === 'ended') {
      return `${hostName} · ${t('terminal.drawer.meta.ended', {
        ended: formatDateTime(session.ended_at, lang),
        reason: reasonText(session),
      })}`;
    }
    if (session.state === 'suspended') {
      return `${hostName} · ${t('terminal.drawer.meta.suspended', {
        last: formatDateTime(session.updated_at, lang),
      })}`;
    }
    return `${hostName} · ${t('terminal.drawer.meta.running', {
      since: formatDateTime(session.attached_at ?? session.created_at, lang),
      last: formatDateTime(session.updated_at, lang),
    })}`;
  };

  const stateTone = (state: TerminalSession['state']) =>
    state === 'running' ? 'success' : state === 'suspended' ? 'warn' : 'neutral';

  const stateLabel = (state: TerminalSession['state']) => t(`terminal.state.${state}`);

  return (
    <>
      <div className="term-overlay-backdrop" aria-hidden="true" onClick={onClose} />
      <aside
        className="term-drawer"
        id="terminal-sessions-drawer"
        ref={drawerRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="terminal-sessions-title"
        tabIndex={-1}
      >
        <header className="term-drawer-head">
          <div>
            <h2 className="term-drawer-title" id="terminal-sessions-title">
              {t('terminal.drawer.title')}
            </h2>
            {hostLabel ? (
              <p className="term-drawer-sub">
                {t('terminal.drawer.sub', { host: hostLabel, user: activeSession?.username ?? '', address: activeHostMeta.split('@')[1] ?? activeSession?.address ?? '' })}
              </p>
            ) : null}
          </div>
          <IconButton ref={closeRef} icon="x" label={t('terminal.drawer.close')} onClick={onClose} />
        </header>
        <p className="term-drawer-note">{t('terminal.drawer.note')}</p>
        {stale ? (
          <p className="term-drawer-warning" role="status">
            {t('terminal.drawer.loadError')}
          </p>
        ) : null}
        {localError ? (
          <p className="term-drawer-warning is-danger" role="alert">
            {localError}
          </p>
        ) : null}
        {errorMessage && !localError ? (
          <p className="term-drawer-warning is-danger" role="alert">
            {errorMessage}
          </p>
        ) : null}
        {ordered.length === 0 ? (
          <p className="term-drawer-empty">{t('terminal.drawer.empty')}</p>
        ) : (
          <ul className="term-drawer-list">
            {ordered.map((session) => {
              const busy = busySessionId === session.id;
              const editing = editingId === session.id;
              const isActive = session.id === activeSessionId;
              const suspended = session.state === 'suspended';
              return (
                <li
                  key={session.id}
                  className={cx('term-session-card', isActive && 'is-current')}
                  aria-current={isActive ? 'true' : undefined}
                >
                  <div className="term-session-head">
                    {editing ? (
                      <form
                        className="term-session-rename"
                        onSubmit={(event) => {
                          event.preventDefault();
                          void submitRename(session);
                        }}
                      >
                        <input
                          className="input term-session-rename-input"
                          value={draft}
                          onChange={(event) => {
                            setDraft(event.target.value);
                            setLocalError(null);
                          }}
                          aria-label={t('terminal.drawer.renameLabel')}
                          maxLength={100}
                          autoFocus
                          onKeyDown={(event) => {
                            if (event.key === 'Escape') {
                              event.stopPropagation();
                              setEditingId(null);
                              setLocalError(null);
                            }
                          }}
                        />
                        <Button type="submit" variant="primary" disabled={busy}>
                          {t('terminal.drawer.action.save')}
                        </Button>
                        <Button
                          onClick={() => {
                            setEditingId(null);
                            setLocalError(null);
                          }}
                        >
                          {t('terminal.drawer.action.cancel')}
                        </Button>
                      </form>
                    ) : (
                      <>
                        <button
                          type="button"
                          className="term-session-name"
                          onClick={() => {
                            onSelect(session.id);
                            if (session.state !== 'ended') onClose();
                          }}
                          disabled={session.state === 'ended'}
                          title={session.title}
                        >
                          {session.title}
                        </button>
                        <Badge tone={stateTone(session.state)}>{stateLabel(session.state)}</Badge>
                      </>
                    )}
                  </div>
                  {!editing ? <p className="term-session-meta">{metaLine(session)}</p> : null}
                  {!editing ? (
                    <div className="term-session-actions">
                      <Button onClick={() => startRename(session)} disabled={busy}>
                        {t('terminal.drawer.action.rename')}
                      </Button>
                      {suspended ? (
                        <Button
                          variant="primary"
                          onClick={() => void act(session, 'resume')}
                          disabled={busy}
                        >
                          {t('terminal.drawer.action.restore')}
                        </Button>
                      ) : null}
                      {session.state === 'running' ? (
                        <Button onClick={() => void act(session, 'suspend')} disabled={busy}>
                          {t('terminal.drawer.action.suspend')}
                        </Button>
                      ) : null}
                      {session.state !== 'ended' ? (
                        <Button
                          variant="danger"
                          onClick={() => void act(session, 'end')}
                          disabled={busy}
                        >
                          {t('terminal.drawer.action.end')}
                        </Button>
                      ) : (
                        <Button
                          variant="danger"
                          onClick={() => void act(session, 'remove')}
                          disabled={busy}
                        >
                          {t('terminal.drawer.action.remove')}
                        </Button>
                      )}
                    </div>
                  ) : null}
                  {busy ? (
                    <p className="term-session-busy" role="status">
                      {t('terminal.drawer.busy')}
                    </p>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
        <footer className="term-drawer-foot">
          <Button icon="trash" onClick={() => void clearEnded()} disabled={endedCount === 0 || clearing}>
            {endedCount > 0
              ? t('terminal.drawer.clearEnded', { count: endedCount })
              : t('terminal.drawer.clearEndedEmpty')}
          </Button>
          <p className="term-drawer-note">{t('terminal.drawer.footNote')}</p>
        </footer>
      </aside>
    </>
  );
}

