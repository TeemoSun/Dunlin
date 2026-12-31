import { useEffect, useRef, useState, type FormEvent } from 'react';
import QRCode from 'qrcode';
import {
  disableTotp,
  enableTotp,
  setupTotp,
} from '../../api/endpoints';
import type { TotpSetupResponse } from '../../api/types';
import { Badge } from '../../components/Badge';
import { Button } from '../../components/Button';
import { Dialog, DialogNotice } from '../../components/Dialog';
import { InputField } from '../../components/Field';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { ApiError } from '../../api/client';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import type { Lang } from '../../i18n/messages';
import type { TFunction } from '../../i18n/types';
import { copyText, downloadText } from '../../lib/browser';

interface TotpSectionProps {
  enabled: boolean;
  /** Refresh `/auth/me` after enabling/disabling so the page and shell agree. */
  onChanged: () => Promise<void> | void;
}

/** Groups a base32 secret for easier manual entry (4 characters per group). */
export function groupSecret(secret: string): string {
  return secret.replace(/(.{4})/g, '$1 ').trim();
}

/**
 * Copy for a rejected code. `invalid_code` (401) is a wrong code, not a lost
 * session; its generic login wording does not fit here, so use the TOTP copy.
 */
function totpFailure(error: unknown, t: TFunction, lang: Lang): ErrorCopy {
  if (error instanceof ApiError && error.code === 'invalid_code') {
    return {
      title: t('settings.totp.codeInvalid.title'),
      text: t('settings.totp.codeInvalid.text'),
      icon: 'warn',
    };
  }
  return errorCopy(error, t, lang);
}

type Enrollment = {
  setup: TotpSetupResponse;
  qrDataUrl: string | null;
  qrError: boolean;
};

/**
 * Two-factor authentication: status row plus the enrollment and disable flows.
 * The TOTP secret and recovery codes are kept in component state only. The QR
 * is a PNG data URL (CSP allows img-src data:); nothing is stored or logged.
 */
export function TotpSection({ enabled, onChanged }: TotpSectionProps) {
  const { t, lang } = useI18n();
  const [mode, setMode] = useState<'idle' | 'enroll' | 'recovery'>('idle');
  const [setupPassword, setSetupPassword] = useState('');
  const [setupFailure, setSetupFailure] = useState<ErrorCopy | null>(null);
  const [starting, setStarting] = useState(false);
  const [enrollment, setEnrollment] = useState<Enrollment | null>(null);
  const [enablePassword, setEnablePassword] = useState('');
  const [enableCode, setEnableCode] = useState('');
  const [enableFailure, setEnableFailure] = useState<ErrorCopy | null>(null);
  const [enabling, setEnabling] = useState(false);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [copied, setCopied] = useState<'key' | 'uri' | 'codes' | 'recovery-key' | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [disableOpen, setDisableOpen] = useState(false);
  const [disablePassword, setDisablePassword] = useState('');
  const [disableCode, setDisableCode] = useState('');
  const [disableFailure, setDisableFailure] = useState<ErrorCopy | null>(null);
  const [disableBusy, setDisableBusy] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    };
  }, []);

  function flashCopied(which: 'key' | 'uri' | 'codes' | 'recovery-key') {
    setCopied(which);
    if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    timerRef.current = window.setTimeout(() => setCopied(null), 2000);
  }

  async function startSetup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (starting) return;
    setSetupFailure(null);
    if (setupPassword === '') {
      setSetupFailure({
        title: t('settings.totp.setup.passwordRequired.title'),
        text: t('settings.totp.setup.passwordRequired.text'),
        icon: 'lock',
      });
      return;
    }
    setStarting(true);
    try {
      const setup = await setupTotp(setupPassword);
      let qrDataUrl: string | null = null;
      let qrError = false;
      try {
        qrDataUrl = await QRCode.toDataURL(setup.otpauth_url, {
          errorCorrectionLevel: 'M',
          margin: 1,
          width: 200,
        });
      } catch {
        qrError = true;
      }
      setEnrollment({ setup, qrDataUrl, qrError });
      setSetupPassword('');
      setEnableCode('');
      setEnableFailure(null);
      setMode('enroll');
    } catch (error) {
      setSetupFailure(errorCopy(error, t, lang));
    } finally {
      setStarting(false);
    }
  }

  async function submitEnable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (enabling) return;
    setEnableFailure(null);
    if (enablePassword === '') {
      setEnableFailure({
        title: t('settings.totp.setup.passwordRequired.title'),
        text: t('settings.totp.setup.passwordRequired.text'),
        icon: 'lock',
      });
      return;
    }
    if (!/^\d{6}$/.test(enableCode.trim())) {
      setEnableFailure({
        title: t('settings.totp.codeInvalid.title'),
        text: t('settings.totp.codeInvalid.text'),
        icon: 'warn',
      });
      return;
    }
    setEnabling(true);
    try {
      const result = await enableTotp({ password: enablePassword, code: enableCode.trim() });
      setRecoveryCodes(result.recovery_codes);
      setEnablePassword('');
      setEnableCode('');
      setEnrollment(null);
      setMode('recovery');
      await onChanged();
    } catch (error) {
      // Keep the password/code fields and the QR so the user can retry.
      if (error instanceof ApiError && error.code === 'unauthenticated') {
        await onChanged();
        return;
      }
      setEnableFailure(totpFailure(error, t, lang));
    } finally {
      setEnabling(false);
    }
  }

  function finishRecovery() {
    setRecoveryCodes(null);
    setMode('idle');
    setNotice(t('settings.totp.enabledNotice'));
  }

  async function submitDisable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disableBusy) return;
    setDisableFailure(null);
    if (disablePassword === '') {
      setDisableFailure({
        title: t('settings.totp.setup.passwordRequired.title'),
        text: t('settings.totp.setup.passwordRequired.text'),
        icon: 'lock',
      });
      return;
    }
    if (disableCode.trim() === '') {
      setDisableFailure({
        title: t('settings.totp.codeInvalid.title'),
        text: t('settings.totp.disable.codeRequired'),
        icon: 'warn',
      });
      return;
    }
    setDisableBusy(true);
    try {
      await disableTotp({ password: disablePassword, code: disableCode.trim() });
      setDisableOpen(false);
      setDisablePassword('');
      setDisableCode('');
      setNotice(t('settings.totp.disabledNotice'));
      await onChanged();
    } catch (error) {
      if (error instanceof ApiError && error.code === 'unauthenticated') {
        await onChanged();
        return;
      }
      setDisableFailure(totpFailure(error, t, lang));
    } finally {
      setDisableBusy(false);
    }
  }

  async function handleCopy(value: string, which: 'key' | 'uri' | 'codes') {
    const ok = await copyText(value);
    if (ok) flashCopied(which);
  }

  const recoveryText = recoveryCodes
    ? recoveryCodes.join('\n')
    : '';

  return (
    <div className="setting-block">
      <div className="setting-row">
        <div className="setting-copy">
          <h3 className="setting-title">{t('settings.totp.title')}</h3>
          <p className="setting-desc">
            {enabled
              ? t('settings.totp.enabledDesc')
              : t('settings.totp.disabledDesc')}
          </p>
        </div>
        <div className="setting-actions">
          <Badge tone={enabled ? 'success' : 'neutral'}>
            {enabled ? t('settings.account.totpOn') : t('settings.account.totpOff')}
          </Badge>
          {enabled ? (
            <Button
              variant="danger"
              onClick={() => {
                setDisableOpen(true);
                setDisableFailure(null);
                setDisablePassword('');
                setDisableCode('');
              }}
            >
              {t('settings.totp.disable')}
            </Button>
          ) : (
            <Button
              variant={mode === 'idle' ? 'primary' : 'secondary'}
              onClick={() => {
                setMode(mode === 'idle' ? 'enroll' : 'idle');
                setSetupFailure(null);
                setSetupPassword('');
                setEnrollment(null);
                setNotice(null);
              }}
              aria-expanded={mode !== 'idle'}
              aria-controls="totp-enroll-region"
            >
              {mode === 'idle' ? t('settings.totp.enable') : t('common.cancel')}
            </Button>
          )}
        </div>
      </div>

      {notice ? (
        <div className="notice is-success" role="status">
          <Icon name="check" />
          <div className="notice-copy">
            <p className="notice-text">{notice}</p>
          </div>
        </div>
      ) : null}

      {!enabled && mode === 'enroll' ? (
        <div className="setting-form" id="totp-enroll-region">
          {!enrollment ? (
            <>
              <p className="form-note">{t('settings.totp.setup.lede')}</p>
              {setupFailure ? (
                <div className="notice is-danger" role="alert">
                  <Icon name={setupFailure.icon} />
                  <div className="notice-copy">
                    <p className="notice-title">{setupFailure.title}</p>
                    <p className="notice-text">{setupFailure.text}</p>
                  </div>
                </div>
              ) : null}
              <form className="form-stack" onSubmit={startSetup} noValidate>
                <InputField
                  label={t('settings.totp.setup.currentPassword')}
                  type="password"
                  value={setupPassword}
                  hint={t('settings.totp.setup.currentPasswordHint')}
                  autoComplete="current-password"
                  onChange={(event) => setSetupPassword(event.target.value)}
                />
                <p className="field-hint">{t('settings.totp.setup.warning')}</p>
                <div className="form-actions">
                  <span />
                  <div className="form-actions-end">
                    <Button
                      onClick={() => {
                        setMode('idle');
                        setSetupFailure(null);
                      }}
                      disabled={starting}
                    >
                      {t('common.cancel')}
                    </Button>
                    <Button variant="primary" type="submit" disabled={starting}>
                      {starting ? (
                        <>
                          <Spinner size={14} />
                          {t('settings.totp.setup.starting')}
                        </>
                      ) : (
                        t('settings.totp.setup.start')
                      )}
                    </Button>
                  </div>
                </div>
              </form>
            </>
          ) : (
            <>
              <div className="enroll-grid">
                <figure className="qr-tile">
                  {enrollment.qrDataUrl ? (
                    <img
                      src={enrollment.qrDataUrl}
                      width={200}
                      height={200}
                      alt={t('settings.totp.setup.qrAlt', {
                        account: enrollment.setup.account,
                        issuer: enrollment.setup.issuer,
                      })}
                    />
                  ) : (
                    <p className="field-hint">{t('settings.totp.setup.qrUnavailable')}</p>
                  )}
                  <figcaption className="qr-caption">
                    {t('settings.totp.setup.qrCaption', {
                      issuer: enrollment.setup.issuer,
                      account: enrollment.setup.account,
                    })}
                  </figcaption>
                </figure>
                <div className="enroll-manual">
                  <div className="secret-block">
                    <span className="field-label">{t('settings.totp.setup.setupKey')}</span>
                    <div className="secret-line">
                      <code className="secret-code">{groupSecret(enrollment.setup.secret)}</code>
                      <button
                        type="button"
                        className="icon-button copy-button"
                        aria-label={
                          copied === 'key' ? t('settings.totp.copied') : t('settings.totp.copyKey')
                        }
                        title={
                          copied === 'key' ? t('settings.totp.copied') : t('settings.totp.copyKey')
                        }
                        onClick={() => handleCopy(enrollment.setup.secret, 'key')}
                      >
                        <Icon name={copied === 'key' ? 'check' : 'copy'} />
                      </button>
                    </div>
                  </div>
                  <div className="secret-block">
                    <span className="field-label">{t('settings.totp.setup.uri')}</span>
                    <div className="secret-line">
                      <code className="secret-code secret-uri">
                        {enrollment.setup.otpauth_url}
                      </code>
                      <button
                        type="button"
                        className="icon-button copy-button"
                        aria-label={
                          copied === 'uri' ? t('settings.totp.copied') : t('settings.totp.copyUri')
                        }
                        title={
                          copied === 'uri' ? t('settings.totp.copied') : t('settings.totp.copyUri')
                        }
                        onClick={() => handleCopy(enrollment.setup.otpauth_url, 'uri')}
                      >
                        <Icon name={copied === 'uri' ? 'check' : 'copy'} />
                      </button>
                    </div>
                  </div>
                  <p className="field-hint">{t('settings.totp.setup.manualHint')}</p>
                </div>
              </div>

              {enableFailure ? (
                <div className="notice is-danger" role="alert">
                  <Icon name={enableFailure.icon} />
                  <div className="notice-copy">
                    <p className="notice-title">{enableFailure.title}</p>
                    <p className="notice-text">{enableFailure.text}</p>
                  </div>
                </div>
              ) : null}

              <form className="form-stack" onSubmit={submitEnable} noValidate autoComplete="off">
                <InputField
                  label={t('settings.totp.enableForm.password')}
                  type="password"
                  value={enablePassword}
                  hint={t('settings.totp.enableForm.passwordHint')}
                  autoComplete="current-password"
                  onChange={(event) => setEnablePassword(event.target.value)}
                />
                <InputField
                  label={t('settings.totp.enableForm.code')}
                  value={enableCode}
                  mono
                  code
                  inputMode="numeric"
                  maxLength={6}
                  placeholder="000000"
                  hint={t('settings.totp.enableForm.codeHint')}
                  autoComplete="one-time-code"
                  onChange={(event) => setEnableCode(event.target.value.replace(/\D/g, ''))}
                />
                <p className="field-hint">{t('settings.totp.setup.oneTimeHint')}</p>
                <div className="form-actions">
                  <span />
                  <div className="form-actions-end">
                    <Button
                      onClick={() => {
                        setMode('idle');
                        setEnrollment(null);
                        setEnableFailure(null);
                        setEnablePassword('');
                        setEnableCode('');
                      }}
                      disabled={enabling}
                    >
                      {t('common.cancel')}
                    </Button>
                    <Button variant="primary" type="submit" disabled={enabling}>
                      {enabling ? (
                        <>
                          <Spinner size={14} />
                          {t('settings.totp.enableForm.submitting')}
                        </>
                      ) : (
                        t('settings.totp.enableForm.submit')
                      )}
                    </Button>
                  </div>
                </div>
              </form>
            </>
          )}
        </div>
      ) : null}

      {enabled && mode === 'idle' ? (
        <p className="setting-note">{t('settings.totp.enabledNote')}</p>
      ) : null}

      {recoveryCodes ? (
        <Dialog
          title={t('settings.recovery.title')}
          description={t('settings.recovery.lede')}
          onClose={finishRecovery}
          size="wide"
          actions={
            <Button variant="primary" onClick={finishRecovery}>
              {t('settings.recovery.confirm')}
            </Button>
          }
        >
          <ul className="recovery-codes" aria-label={t('settings.recovery.listLabel')}>
            {recoveryCodes.map((code) => (
              <li key={code}>
                <code>{code}</code>
              </li>
            ))}
          </ul>
          <div className="recovery-actions">
            <Button
              icon={copied === 'codes' ? 'check' : 'copy'}
              onClick={() => handleCopy(recoveryText, 'codes')}
            >
              {copied === 'codes' ? t('settings.totp.copied') : t('settings.recovery.copyAll')}
            </Button>
            <Button
              icon="download"
              onClick={() => {
                downloadText('dunlin-recovery-codes.txt', `${recoveryText}\n`);
              }}
            >
              {t('settings.recovery.download')}
            </Button>
          </div>
          <DialogNotice tone="warn" icon="warn">
            {t('settings.recovery.warning')}
          </DialogNotice>
          <p className="flow-foot-note">{t('settings.recovery.foot')}</p>
        </Dialog>
      ) : null}

      {disableOpen ? (
        <Dialog
          title={t('settings.totp.disableTitle')}
          description={t('settings.totp.disableText')}
          onClose={() => setDisableOpen(false)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setDisableOpen(false)} disabled={disableBusy}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="danger"
                icon="lock"
                onClick={() => {
                  const form = document.getElementById('totp-disable-form') as HTMLFormElement | null;
                  form?.requestSubmit();
                }}
                disabled={disableBusy}
              >
                {disableBusy ? t('settings.totp.disabling') : t('settings.totp.disableConfirm')}
              </Button>
            </>
          }
        >
          {disableFailure ? (
            <div className="notice is-danger" role="alert">
              <Icon name={disableFailure.icon} />
              <div className="notice-copy">
                <p className="notice-title">{disableFailure.title}</p>
                <p className="notice-text">{disableFailure.text}</p>
              </div>
            </div>
          ) : null}
          <form id="totp-disable-form" className="form-stack" onSubmit={submitDisable} noValidate>
            <InputField
              label={t('settings.totp.disableForm.password')}
              type="password"
              value={disablePassword}
              autoComplete="current-password"
              onChange={(event) => setDisablePassword(event.target.value)}
            />
            <InputField
              label={t('settings.totp.disableForm.code')}
              value={disableCode}
              mono
              hint={t('settings.totp.disableForm.codeHint')}
              autoComplete="one-time-code"
              onChange={(event) => setDisableCode(event.target.value)}
            />
          </form>
        </Dialog>
      ) : null}
    </div>
  );
}
