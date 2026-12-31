import { useCallback, useEffect, useRef, useState } from 'react';
import { listAuthSessions, revokeAuthSession } from '../../api/endpoints';
import type { AuthSessionEntry } from '../../api/types';
import { Button } from '../../components/Button';
import { Dialog, DialogNotice } from '../../components/Dialog';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { formatDateTime } from '../../lib/format';

type LoadState =
  | { status: 'loading'; sessions: AuthSessionEntry[] }
  | { status: 'ready'; sessions: AuthSessionEntry[] }
  | { status: 'error'; sessions: AuthSessionEntry[]; error: unknown };

/**
 * Active browser sessions. The current session is labelled and cannot be
 * revoked here (sign-out is the explicit way out); other sessions need a
 * confirmation. The server revokes immediately when asked.
 */
export function SessionsSection({ refreshToken = 0 }: { refreshToken?: number }) {
  const { t, lang } = useI18n();
  const [state, setState] = useState<LoadState>({ status: 'loading', sessions: [] });
  const [revokeTarget, setRevokeTarget] = useState<AuthSessionEntry | null>(null);
  const [revoking, setRevoking] = useState(false);
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const requestSeq = useRef(0);

  const load = useCallback(() => {
    const seq = ++requestSeq.current;
    setState((previous) => ({ status: 'loading', sessions: previous.sessions }));
    listAuthSessions()
      .then((response) => {
        if (seq !== requestSeq.current) return;
        setState({ status: 'ready', sessions: response.sessions });
      })
      .catch((error: unknown) => {
        if (seq !== requestSeq.current) return;
        setState((previous) => ({ status: 'error', sessions: previous.sessions, error }));
      });
  }, []);

  // `refreshToken` bumps when an account security change (e.g. a password
  // change that signs other browsers out) may have changed the session list.
  useEffect(() => {
    load();
  }, [load, refreshToken]);

  async function handleRevoke() {
    if (!revokeTarget || revoking) return;
    setFailure(null);
    setRevoking(true);
    try {
      await revokeAuthSession(revokeTarget.id);
      setRevokeTarget(null);
      setNotice(t('settings.sessions.revokedNotice'));
      load();
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setRevokeTarget(null);
    } finally {
      setRevoking(false);
    }
  }

  const sessions = state.sessions;
  const failureState = state.status === 'error' ? errorCopy(state.error, t, lang) : null;

  return (
    <div className="setting-block">
      <div className="setting-row">
        <div className="setting-copy">
          <h3 className="setting-title">{t('settings.sessions.title')}</h3>
          <p className="setting-desc">{t('settings.sessions.desc')}</p>
        </div>
        <div className="setting-actions">
          <Button onClick={load} disabled={state.status === 'loading'}>
            {state.status === 'loading' ? t('common.loading') : t('settings.sessions.refresh')}
          </Button>
        </div>
      </div>

      {failure ? (
        <div className="notice is-danger" role="alert">
          <Icon name={failure.icon} />
          <div className="notice-copy">
            <p className="notice-title">{failure.title}</p>
            <p className="notice-text">{failure.text}</p>
          </div>
        </div>
      ) : null}
      {notice ? (
        <div className="notice is-success" role="status">
          <Icon name="check" />
          <div className="notice-copy">
            <p className="notice-text">{notice}</p>
          </div>
        </div>
      ) : null}

      {failureState && sessions.length === 0 ? (
        <div className="notice is-danger" role="alert">
          <Icon name={failureState.icon} />
          <div className="notice-copy">
            <p className="notice-title">{failureState.title}</p>
            <p className="notice-text">{failureState.text}</p>
          </div>
        </div>
      ) : state.status === 'loading' && sessions.length === 0 ? (
        <p className="field-hint session-loading" role="status">
          <Spinner size={14} /> {t('settings.sessions.loading')}
        </p>
      ) : sessions.length === 0 ? (
        <p className="field-hint">{t('settings.sessions.empty')}</p>
      ) : (
        <ul className="session-list">
          {sessions.map((session) => {
            const device = session.user_agent || t('settings.sessions.unknownDevice');
            return (
              <li key={session.id} className="session-row">
                <div className="session-copy">
                  <span className="session-name session-device">
                    <span className="session-device-text">{device}</span>
                    {session.current ? (
                      <span className="badge is-neutral">{t('settings.sessions.thisDevice')}</span>
                    ) : null}
                  </span>
                  <span className="session-meta">
                    <span className="mono-inline">{session.ip || '—'}</span>{' '}
                    <span className="sep">·</span> {t('settings.sessions.created', {
                      date: formatDateTime(session.created_at, lang),
                    })}{' '}
                    <span className="sep">·</span> {t('settings.sessions.lastSeen', {
                      date: formatDateTime(session.last_seen_at, lang),
                    })}{' '}
                    <span className="sep">·</span> {t('settings.sessions.expires', {
                      date: formatDateTime(session.expires_at, lang),
                    })}
                  </span>
                </div>
                {session.current ? (
                  <span className="session-current-note">
                    {t('settings.sessions.currentNote')}
                  </span>
                ) : (
                  <Button
                    variant="danger"
                    onClick={() => {
                      setFailure(null);
                      setNotice(null);
                      setRevokeTarget(session);
                    }}
                    disabled={revoking}
                    aria-label={t('settings.sessions.revokeAria', { device })}
                  >
                    {t('settings.sessions.revoke')}
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}

      {revokeTarget ? (
        <Dialog
          title={t('settings.sessions.revokeTitle')}
          description={t('settings.sessions.revokeText')}
          onClose={() => setRevokeTarget(null)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setRevokeTarget(null)} disabled={revoking}>
                {t('common.cancel')}
              </Button>
              <Button variant="danger" icon="lock" onClick={handleRevoke} disabled={revoking}>
                {revoking ? t('settings.sessions.revoking') : t('settings.sessions.revokeConfirm')}
              </Button>
            </>
          }
        >
          <DialogNotice icon="info">
            {t('settings.sessions.revokeDevice', {
              device: revokeTarget.user_agent || t('settings.sessions.unknownDevice'),
              ip: revokeTarget.ip || '—',
            })}
          </DialogNotice>
        </Dialog>
      ) : null}
    </div>
  );
}
