import { useState } from 'react';
import { deleteKnownHost, trustHostKey } from '../../api/endpoints';
import type { TestResult, TestResultHostKey } from '../../api/types';
import { Button } from '../../components/Button';
import { Dialog, DialogNotice } from '../../components/Dialog';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { copyText } from '../../lib/browser';

interface HostKeyDialogProps {
  result: TestResult;
  /** Name of the host being tested; used in the title. */
  hostName: string;
  onClose: () => void;
  /**
   * Called after the observed key was trusted. The caller re-runs the
   * connection test; the dialog stays open (showing progress) until it closes
   * itself or the caller changes the result.
   */
  onTrusted: () => void;
  /** Id of the already pinned known_hosts record for the host, if any. */
  pinnedId?: number | null;
  /** Called after the pinned record was removed so the caller can refresh. */
  onForgotten?: () => void;
}

function FingerprintCard({
  title,
  badge,
  hostKey,
  tone,
}: {
  title: string;
  badge: { label: string; tone: 'success' | 'danger' };
  hostKey: TestResultHostKey;
  tone?: 'danger';
}) {
  const { t } = useI18n();
  return (
    <div className={tone === 'danger' ? 'fingerprint-card is-danger' : 'fingerprint-card'}>
      <div className="fingerprint-head">
        <span className="fingerprint-card-title">{title}</span>
        <span className={badge.tone === 'success' ? 'badge is-success' : 'badge is-danger'}>
          {badge.label}
        </span>
      </div>
      <dl className="fingerprint-dl">
        <div>
          <dt>{t('hostkey.address')}</dt>
          <dd className="mono-inline">{hostKey.host_key}</dd>
        </div>
        <div>
          <dt>{t('hostkey.algorithm')}</dt>
          <dd className="mono-inline">{hostKey.algorithm}</dd>
        </div>
        <div>
          <dt>{t('hostkey.fingerprint')}</dt>
          <dd className="mono-inline fingerprint-break">{hostKey.fingerprint_sha256}</dd>
        </div>
      </dl>
    </div>
  );
}

function FingerprintRow({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="fingerprint-row">
      <span className="fingerprint-label">{label}</span>
      <span className="fingerprint-value">{children}</span>
    </div>
  );
}

/**
 * The host-key decision dialog. First connection shows the observed fingerprint
 * and offers Trust; a changed key shows pinned vs observed with no trust
 * action and the recovery path (Forget host key, then test again). The backend
 * never allows trust to overwrite a mismatch; this UI does not offer it.
 */
export function HostKeyDialog({
  result,
  hostName,
  onClose,
  onTrusted,
  pinnedId,
  onForgotten,
}: HostKeyDialogProps) {
  const { t, lang } = useI18n();
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [busy, setBusy] = useState<'trust' | 'forget' | null>(null);
  const [copied, setCopied] = useState<string | null>(null);
  const [forgotten, setForgotten] = useState(false);

  const observed = result.host_key;
  const expected = result.expected;

  async function handleCopy(value: string, key: string) {
    const ok = await copyText(value);
    if (ok) {
      setCopied(key);
      window.setTimeout(() => setCopied((current) => (current === key ? null : current)), 2000);
    }
  }

  async function handleTrust() {
    if (!result.pending_token || busy) return;
    setFailure(null);
    setBusy('trust');
    try {
      await trustHostKey(result.pending_token);
      setBusy(null);
      onTrusted();
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(null);
    }
  }

  async function handleForget() {
    if (pinnedId === null || pinnedId === undefined || busy) return;
    setFailure(null);
    setBusy('forget');
    try {
      await deleteKnownHost(pinnedId);
      setBusy(null);
      setForgotten(true);
      onForgotten?.();
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(null);
    }
  }

  if (result.code === 'host_key_mismatch') {
    return (
      <Dialog
        title={t('hostkey.mismatch.title', { target: observed?.host_key ?? hostName })}
        description={t('hostkey.mismatch.lede')}
        onClose={onClose}
        tone="danger"
        size="wide"
        actions={
          <>
            <Button onClick={onClose}>{t('common.close')}</Button>
            {!forgotten && pinnedId !== null && pinnedId !== undefined ? (
              <Button
                variant="danger"
                icon="trash"
                onClick={handleForget}
                disabled={busy !== null}
              >
                {busy === 'forget' ? t('hostkey.forgetting') : t('hostkey.forget')}
              </Button>
            ) : null}
          </>
        }
      >
        {failure ? (
          <div className="notice is-danger" role="alert">
            <Icon name={failure.icon} />
            <div className="notice-copy">
              <p className="notice-title">{failure.title}</p>
              <p className="notice-text">{failure.text}</p>
            </div>
          </div>
        ) : null}
        {forgotten ? (
          <DialogNotice icon="info" tone="warn" title={t('hostkey.forgotten.title')}>
            {t('hostkey.forgotten.text')}
          </DialogNotice>
        ) : (
          <DialogNotice tone="danger" icon="warn" title={t('hostkey.mismatch.refused.title')}>
            {t('hostkey.mismatch.refused.text')}
          </DialogNotice>
        )}
        <div className="fingerprint-compare">
          {expected ? (
            <FingerprintCard
              title={t('hostkey.mismatch.pinned')}
              badge={{ label: t('hostkey.mismatch.pinnedBadge'), tone: 'success' }}
              hostKey={expected}
            />
          ) : null}
          {observed ? (
            <FingerprintCard
              title={t('hostkey.mismatch.observed')}
              badge={{ label: t('hostkey.mismatch.observedBadge'), tone: 'danger' }}
              hostKey={observed}
              tone="danger"
            />
          ) : null}
        </div>
        {!forgotten ? (
          <div className="mismatch-guidance">
            <h3 className="flow-subtitle">{t('hostkey.mismatch.next')}</h3>
            <ol className="next-steps">
              <li>{t('hostkey.mismatch.next1')}</li>
              <li>{t('hostkey.mismatch.next2')}</li>
              <li>{t('hostkey.mismatch.next3')}</li>
            </ol>
          </div>
        ) : null}
      </Dialog>
    );
  }

  // First connection: observed key, awaiting a trust decision.
  return (
    <Dialog
      title={t('hostkey.confirm.title', { target: observed?.host_key ?? hostName })}
      description={t('hostkey.confirm.lede')}
      onClose={onClose}
      size="wide"
      actions={
        <>
          <Button onClick={onClose} disabled={busy === 'trust'}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            icon={busy === 'trust' ? undefined : 'check'}
            onClick={handleTrust}
            disabled={busy === 'trust' || !result.pending_token}
          >
            {busy === 'trust' ? (
              <>
                <Spinner size={14} />
                {t('hostkey.confirm.trusting')}
              </>
            ) : (
              t('hostkey.confirm.trust')
            )}
          </Button>
        </>
      }
    >
      {failure ? (
        <div className="notice is-danger" role="alert">
          <Icon name={failure.icon} />
          <div className="notice-copy">
            <p className="notice-title">{failure.title}</p>
            <p className="notice-text">{failure.text}</p>
          </div>
        </div>
      ) : null}
      <div className="fingerprint-card">
        <FingerprintRow label={t('hostkey.address')}>
          <span className="mono-inline">{observed?.host_key}</span>
        </FingerprintRow>
        <FingerprintRow label={t('hostkey.algorithm')}>
          <span className="mono-inline">{observed?.algorithm}</span>
        </FingerprintRow>
        <FingerprintRow label={t('hostkey.fingerprint')}>
          <span className="fingerprint-main">
            <code>{observed?.fingerprint_sha256}</code>
            {observed ? (
              <button
                type="button"
                className="icon-button copy-button"
                aria-label={t('hostkey.copyFingerprint')}
                title={t('hostkey.copyFingerprint')}
                onClick={() => handleCopy(observed.fingerprint_sha256, 'fingerprint')}
              >
                {copied === 'fingerprint' ? (
                  <Icon name="check" />
                ) : (
                  <Icon name="copy" />
                )}
              </button>
            ) : null}
          </span>
        </FingerprintRow>
        <FingerprintRow label={t('hostkey.publicKey')}>
          <code className="key-line">{observed?.public_key}</code>
        </FingerprintRow>
      </div>
      <p className="flow-hint">{t('hostkey.confirm.compareHint')}</p>
      <DialogNotice icon="lock" tone="warn">
        <strong>{t('hostkey.confirm.noCredentialsTitle')}</strong>{' '}
        {t('hostkey.confirm.noCredentialsText')}
      </DialogNotice>
      <p className="flow-foot-note">{t('hostkey.confirm.expiry')}</p>
    </Dialog>
  );
}

