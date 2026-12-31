import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { useAuth } from '../../auth/AuthProvider';
import { Button } from '../../components/Button';
import { InputField } from '../../components/Field';
import { AuthLayout } from '../../components/Toggles';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { ApiError } from '../../api/client';
import { navigate } from '../../router/router';
import { consumeReturnPath } from '../../router/guards';
import { FlowAlert } from './FlowAlert';

type CodeMode = 'totp' | 'recovery';

function remainingSeconds(expiresAt: string, now: number): number {
  const deadline = Date.parse(expiresAt);
  if (Number.isNaN(deadline)) {
    return 0;
  }
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

function formatCountdown(seconds: number): string {
  const safe = Math.max(0, seconds);
  const minutes = Math.floor(safe / 60);
  const rest = safe % 60;
  return `${minutes}:${String(rest).padStart(2, '0')}`;
}

export function TotpPage() {
  const { t, lang } = useI18n();
  const { mfa, verifyMfa, clearMfa } = useAuth();
  const [mode, setMode] = useState<CodeMode>('totp');
  const [code, setCode] = useState('');
  const [fieldError, setFieldError] = useState<string | null>(null);
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [exhausted, setExhausted] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  const expiresAt = mfa?.expiresAt;
  const remaining = useMemo(
    () => (expiresAt ? remainingSeconds(expiresAt, now) : 0),
    [expiresAt, now],
  );

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!mfa || remaining > 0) return;
    setFailure({
      title: t('error.mfa_challenge_invalid.title'),
      text: t('error.mfa_challenge_invalid.text'),
      icon: 'clock',
    });
    setExhausted(true);
  }, [mfa, remaining, t]);

  function switchMode(next: CodeMode) {
    setMode(next);
    setCode('');
    setFieldError(null);
  }

  function backToLogin() {
    clearMfa();
    navigate('/login', { replace: true });
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (exhausted) return;
    setFailure(null);
    const trimmed = code.trim();
    if (mode === 'totp' && !/^\d{6}$/.test(trimmed)) {
      setFieldError(t('totp.error.code'));
      return;
    }
    if (mode === 'recovery' && !/^[A-Za-z0-9]{16}$/.test(trimmed.replace(/[-\s]/g, ''))) {
      setFieldError(t('totp.error.recovery'));
      return;
    }
    setFieldError(null);
    setSubmitting(true);
    try {
      await verifyMfa(trimmed);
      navigate(consumeReturnPath() ?? '/', { replace: true });
    } catch (error) {
      const copy = errorCopy(error, t, lang);
      setFailure(copy);
      if (error instanceof ApiError) {
        if (error.code === 'too_many_attempts' || error.code === 'mfa_challenge_invalid') {
          setExhausted(true);
        }
      }
    } finally {
      setSubmitting(false);
    }
  }

  const inputMaxLength = mode === 'totp' ? 6 : 19;

  return (
    <AuthLayout labelledBy="totp-title">
      <section className="flow-screen">
        <header className="flow-head">
          <h1 className="flow-title" id="totp-title">
            {t('totp.title')}
          </h1>
          <p className="flow-lede">
            {mode === 'totp' ? t('totp.lede.totp') : t('totp.lede.recovery')}
          </p>
        </header>

        {failure ? <FlowAlert copy={failure} /> : null}

        {exhausted && !failure ? (
          <div className="flow-alert is-danger" role="alert">
            <div>
              <p className="flow-alert-title">{t('error.mfa_challenge_invalid.title')}</p>
              <p className="flow-alert-text">{t('error.mfa_challenge_invalid.text')}</p>
            </div>
          </div>
        ) : null}

        {exhausted ? (
          <Button variant="primary" block className="flow-submit" onClick={backToLogin}>
            {t('totp.signInAgain')}
          </Button>
        ) : (
          <form className="flow-form" onSubmit={onSubmit} noValidate>
            {mode === 'totp' ? (
              <div className="totp-mode">
                <InputField
                  label={t('totp.code.label')}
                  hint={t('totp.code.hint')}
                  error={fieldError ?? undefined}
                  name="code"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  spellCheck={false}
                  maxLength={inputMaxLength}
                  placeholder={t('totp.code.placeholder')}
                  code
                  required
                  value={code}
                  onChange={(event) => setCode(event.target.value.replace(/\D/g, ''))}
                />
                <button
                  type="button"
                  className="link-button code-switch"
                  onClick={() => switchMode('recovery')}
                >
                  {t('totp.switchToRecovery')}
                </button>
              </div>
            ) : (
              <div className="totp-mode">
                <InputField
                  label={t('totp.recovery.label')}
                  hint={t('totp.recovery.hint')}
                  error={fieldError ?? undefined}
                  name="recovery"
                  autoComplete="off"
                  autoCapitalize="characters"
                  spellCheck={false}
                  maxLength={inputMaxLength}
                  placeholder={t('totp.recovery.placeholder')}
                  mono
                  required
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                />
                <button
                  type="button"
                  className="link-button code-switch"
                  onClick={() => switchMode('totp')}
                >
                  {t('totp.switchToTotp')}
                </button>
              </div>
            )}

            <p className="flow-hint">{t('totp.hint')}</p>
            {mfa ? (
              <p className="totp-challenge">
                <span>{t('totp.expiresIn', { time: formatCountdown(remaining) })}</span>
                <span className="totp-expiry" aria-live="off">
                  {formatCountdown(remaining)}
                </span>
              </p>
            ) : null}

            <Button type="submit" variant="primary" block className="flow-submit" disabled={submitting}>
              {submitting ? t('totp.submitting') : t('totp.submit')}
            </Button>
          </form>
        )}

        <p className="flow-switch">
          {t('totp.wrongAccount')}{' '}
          <button type="button" className="link-button" onClick={backToLogin}>
            {t('totp.backToSignIn')}
          </button>
        </p>
      </section>
    </AuthLayout>
  );
}
