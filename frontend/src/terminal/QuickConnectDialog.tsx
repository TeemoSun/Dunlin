import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { ApiError } from '../api/client';
import { createQuickTerminalSession, listKnownHosts } from '../api/endpoints';
import type { Host, QuickConnectInput, TerminalSession, TestResult } from '../api/types';
import { Button } from '../components/Button';
import { Dialog, DialogNotice } from '../components/Dialog';
import { InputField, SelectField, TextareaField } from '../components/Field';
import { Icon } from '../components/Icon';
import { Spinner } from '../components/Spinner';
import { errorCopy, type ErrorCopy } from '../i18n/errors';
import { useI18n } from '../i18n/I18nProvider';
import { HostKeyDialog } from '../pages/servers/HostKeyDialog';
import { jumpHostCandidates, parseInteger } from '../pages/servers/servers';

export interface QuickConnectDialogProps {
  hosts: Host[];
  onClose: () => void;
  /** Called once the quick session exists; the workspace adopts it as a tab. */
  onCreated: (session: TerminalSession) => void;
}

type ProxyType = 'none' | 'socks5' | 'http';

interface PendingKey {
  input: QuickConnectInput;
  result: TestResult;
}

const PROXY_DEFAULTS: Record<Exclude<ProxyType, 'none'>, string> = {
  socks5: '1080',
  http: '8080',
};

const NETWORK_ERROR_CODES = [
  'auth_failed',
  'connection_failed',
  'private_key_invalid',
  'private_key_passphrase_required',
  'credential_unreadable',
  'credential_missing',
  'too_many_sessions',
  'not_found',
  'server_shutting_down',
  'network_error',
  'validation_error',
];

function quickFailureCopy(error: unknown, t: ReturnType<typeof useI18n>['t'], lang: 'en' | 'zh'): ErrorCopy {
  if (error instanceof ApiError && NETWORK_ERROR_CODES.includes(error.code)) {
    const title = t(`quick.error.${error.code}.title` as Parameters<typeof t>[0]);
    const text =
      error.code === 'validation_error'
        ? t('quick.error.validation_error.text', { message: error.message })
        : t(`quick.error.${error.code}.text` as Parameters<typeof t>[0]);
    const icons: Record<string, ErrorCopy['icon']> = {
      credential_missing: 'warn',
      private_key_invalid: 'warn',
      private_key_passphrase_required: 'warn',
      auth_failed: 'warn',
      connection_failed: 'warn',
      credential_unreadable: 'warn',
      too_many_sessions: 'warn',
      not_found: 'info',
      server_shutting_down: 'clock',
      network_error: 'warn',
      validation_error: 'warn',
    };
    return { title, text, icon: icons[error.code] ?? 'warn' };
  }
  return errorCopy(error, t, lang);
}

function hostKeyErrorToResult(error: ApiError): TestResult | null {
  if (
    (error.code !== 'host_key_unverified' && error.code !== 'host_key_mismatch') ||
    !error.hostKey
  ) {
    return null;
  }
  return {
    ok: false,
    code: error.code,
    message: error.message,
    host_key: error.hostKey,
    expected: error.expected,
    pending_token: error.pendingToken,
  };
}

/**
 * One-off connection form (A15). The target and credentials live in component
 * state only: they are sent once to POST /terminal/sessions/quick and never
 * written to storage. Closing the dialog drops every value, including the
 * passphrase and proxy password.
 *
 * A 409 host_key_unverified opens HostKeyDialog on top; after the admin trusts
 * the observed key the same request is retried, so a jump chain can be
 * confirmed hop by hop. A host_key_mismatch is refused without a trust action;
 * when the pinned record can be found it is offered for forgetting here,
 * otherwise the dialog explains the Servers route.
 */
export function QuickConnectDialog({ hosts, onClose, onCreated }: QuickConnectDialogProps) {
  const { t, lang } = useI18n();
  const [address, setAddress] = useState('');
  const [port, setPort] = useState('22');
  const [username, setUsername] = useState('');
  const [authType, setAuthType] = useState<'password' | 'private_key'>('password');
  const [password, setPassword] = useState('');
  const [privateKey, setPrivateKey] = useState('');
  const [passphrase, setPassphrase] = useState('');
  const [tabTitle, setTabTitle] = useState('');
  const [jumpHostId, setJumpHostId] = useState('');
  const [proxyType, setProxyType] = useState<ProxyType>('none');
  const [proxyHost, setProxyHost] = useState('');
  const [proxyPort, setProxyPort] = useState('');
  const [proxyUsername, setProxyUsername] = useState('');
  const [proxyPassword, setProxyPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [pending, setPending] = useState<PendingKey | null>(null);
  const [pinnedId, setPinnedId] = useState<number | null>(null);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const jumpOptions = useMemo(() => jumpHostCandidates(hosts, null), [hosts]);
  const keyTarget = pending?.result.host_key?.host_key ?? `${address.trim()}:${port.trim()}`;

  function patchError(field: string) {
    setFieldErrors((previous) => {
      if (!(field in previous)) return previous;
      const next = { ...previous };
      delete next[field];
      return next;
    });
  }

  // Jump host and outbound proxy are mutually exclusive (API rule): choosing
  // one clears the other, matching the Servers form.
  function handleJumpChange(value: string) {
    setJumpHostId(value);
    if (value !== '') {
      setProxyType('none');
      setProxyHost('');
      setProxyPort('');
      setProxyUsername('');
      setProxyPassword('');
    }
  }

  function handleProxyTypeChange(value: ProxyType) {
    setProxyType(value);
    if (value !== 'none') {
      setJumpHostId('');
      setProxyPort((previous) => (previous === '' ? PROXY_DEFAULTS[value] : previous));
    } else {
      setProxyHost('');
      setProxyPort('');
      setProxyUsername('');
      setProxyPassword('');
    }
  }

  function handleAuthTypeChange(value: 'password' | 'private_key') {
    setAuthType(value);
    setPassword('');
    setPrivateKey('');
    setPassphrase('');
    patchError('credential');
  }

  function handleClose() {
    if (!submitting) onClose();
  }

  function resetTransient() {
    setFailure(null);
    setPending(null);
    setPinnedId(null);
  }

  async function findPinnedId(result: TestResult) {
    try {
      const response = await listKnownHosts();
      if (!mountedRef.current) return;
      const wanted = result.expected?.host_key ?? result.host_key?.host_key;
      const found = response.known_hosts.find((known) => known.host_key === wanted);
      setPinnedId(found?.id ?? null);
    } catch {
      if (mountedRef.current) setPinnedId(null);
    }
  }

  async function submitInput(input: QuickConnectInput) {
    if (submitting) return;
    setFailure(null);
    setSubmitting(true);
    try {
      const created = await createQuickTerminalSession(input);
      if (!mountedRef.current) return;
      onCreated(created);
    } catch (error) {
      if (!mountedRef.current) return;
      const hostKey = error instanceof ApiError ? hostKeyErrorToResult(error) : null;
      if (hostKey) {
        setPending({ input, result: hostKey });
        setPinnedId(null);
        if (hostKey.code === 'host_key_mismatch') void findPinnedId(hostKey);
        return;
      }
      setFailure(quickFailureCopy(error, t, lang));
    } finally {
      if (mountedRef.current) setSubmitting(false);
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting) return;
    const errors: Record<string, string> = {};

    const cleanAddress = address.trim();
    if (
      cleanAddress.length < 1 ||
      cleanAddress.length > 253 ||
      /\s/.test(cleanAddress) ||
      cleanAddress.includes('/')
    ) {
      errors.address = t('servers.validation.address');
    }
    const cleanPort = parseInteger(port);
    if (cleanPort === null || cleanPort < 1 || cleanPort > 65535) {
      errors.port = t('servers.validation.port');
    }
    const cleanUsername = username.trim();
    if (
      cleanUsername.length < 1 ||
      cleanUsername.length > 64 ||
      /\s/.test(cleanUsername)
    ) {
      errors.username = t('servers.validation.username');
    }
    const cleanTitle = tabTitle.trim();
    if (cleanTitle.length > 100 || /[\u0000-\u001f\u007f]/.test(cleanTitle)) {
      errors.tabTitle = t('quick.validation.title');
    }
    if (authType === 'password' && password.length === 0) {
      errors.credential = t('quick.validation.password');
    }
    if (authType === 'private_key' && privateKey.trim().length === 0) {
      errors.credential = t('quick.validation.privateKey');
    }
    if (proxyType !== 'none') {
      const cleanProxyHost = proxyHost.trim();
      if (
        cleanProxyHost.length < 1 ||
        cleanProxyHost.length > 253 ||
        /\s/.test(cleanProxyHost) ||
        cleanProxyHost.includes('/')
      ) {
        errors.proxyHost = t('servers.validation.proxyHost');
      }
      const cleanProxyPort = parseInteger(proxyPort);
      if (cleanProxyPort === null || cleanProxyPort < 1 || cleanProxyPort > 65535) {
        errors.proxyPort = t('servers.validation.proxyPort');
      }
    }
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;

    const input: QuickConnectInput = {
      address: cleanAddress,
      port: cleanPort ?? 22,
      username: cleanUsername,
      auth_type: authType,
      ...(authType === 'password' ? { password } : {}),
      ...(authType === 'private_key'
        ? {
            private_key: privateKey,
            ...(passphrase.length > 0 ? { passphrase } : {}),
          }
        : {}),
      jump_host_id: jumpHostId === '' ? null : Number(jumpHostId),
      proxy_type: proxyType,
      ...(proxyType !== 'none'
        ? {
            proxy_host: proxyHost.trim(),
            proxy_port: parseInteger(proxyPort) ?? 0,
            proxy_username: proxyUsername.trim(),
            ...(proxyPassword.length > 0 ? { proxy_password: proxyPassword } : {}),
          }
        : {}),
      ...(cleanTitle !== '' ? { title: cleanTitle } : {}),
    };
    void submitInput(input);
  }

  return (
    <>
      <Dialog
        title={t('quick.form.title')}
        description={t('quick.form.lede')}
        onClose={handleClose}
        size="wide"
        panelClassName="quick-dialog"
        actions={
          <>
            <Button onClick={handleClose} disabled={submitting || pending !== null}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              type="submit"
              form="quick-connect-form"
              disabled={submitting || pending !== null}
            >
              {submitting ? (
                <>
                  <Spinner size={14} />
                  {t('quick.action.connecting')}
                </>
              ) : (
                t('quick.action.connect')
              )}
            </Button>
          </>
        }
      >
        <form
          id="quick-connect-form"
          className="form-grid quick-form"
          onSubmit={handleSubmit}
          noValidate
          autoComplete="off"
        >
          {failure ? (
            <div className="notice is-danger field-span-3" role="alert">
              <Icon name={failure.icon} />
              <div className="notice-copy">
                <p className="notice-title">{failure.title}</p>
                <p className="notice-text">{failure.text}</p>
              </div>
            </div>
          ) : null}
          <div className="field-span-2">
            <InputField
              label={t('servers.form.address')}
              value={address}
              error={fieldErrors.address}
              mono
              onChange={(event) => {
                setAddress(event.target.value);
                patchError('address');
              }}
              spellCheck={false}
              autoCapitalize="none"
              placeholder="192.168.1.10"
              data-autofocus
              required
            />
          </div>
          <InputField
            label={t('servers.form.port')}
            value={port}
            error={fieldErrors.port}
            mono
            inputMode="numeric"
            onChange={(event) => {
              setPort(event.target.value);
              patchError('port');
            }}
            required
          />
          <InputField
            label={t('servers.form.username')}
            value={username}
            error={fieldErrors.username}
            mono
            onChange={(event) => {
              setUsername(event.target.value);
              patchError('username');
            }}
            spellCheck={false}
            autoCapitalize="none"
            required
          />
          <SelectField
            label={t('servers.form.authType')}
            value={authType}
            onChange={(event) =>
              handleAuthTypeChange(event.target.value as 'password' | 'private_key')
            }
          >
            <option value="password">{t('host.auth.password')}</option>
            <option value="private_key">{t('host.auth.key')}</option>
          </SelectField>
          <InputField
            label={t('quick.form.tabTitle')}
            value={tabTitle}
            error={fieldErrors.tabTitle}
            onChange={(event) => {
              setTabTitle(event.target.value);
              patchError('tabTitle');
            }}
            maxLength={100}
          />

          {authType === 'password' ? (
            <div className="field-span-3">
              <InputField
                label={t('servers.form.password')}
                type="password"
                value={password}
                error={fieldErrors.credential}
                hint={t('quick.form.credentialHint')}
                autoComplete="new-password"
                onChange={(event) => {
                  setPassword(event.target.value);
                  patchError('credential');
                }}
                required
              />
            </div>
          ) : (
            <>
              <div className="field-span-3">
                <TextareaField
                  label={t('servers.form.privateKey')}
                  value={privateKey}
                  mono
                  rows={3}
                  spellCheck={false}
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  error={fieldErrors.credential}
                  hint={t('quick.form.credentialHint')}
                  onChange={(event) => {
                    setPrivateKey(event.target.value);
                    patchError('credential');
                  }}
                  required
                />
              </div>
              <div className="field-span-3">
                <InputField
                  label={t('servers.form.passphrase')}
                  type="password"
                  value={passphrase}
                  hint={t('servers.form.passphraseHint')}
                  autoComplete="new-password"
                  onChange={(event) => setPassphrase(event.target.value)}
                />
              </div>
            </>
          )}

          <div className="field field-span-2">
            <label className="field-label" htmlFor="quick-connect-jump">
              {t('servers.form.jumpHost')}
            </label>
            <select
              id="quick-connect-jump"
              className="input select-input"
              value={jumpHostId}
              onChange={(event) => handleJumpChange(event.target.value)}
            >
              <option value="">{t('servers.form.jumpNone')}</option>
              {jumpOptions.map((candidate) => (
                <option key={candidate.id} value={String(candidate.id)}>
                  {candidate.name}
                </option>
              ))}
            </select>
            <p className="field-hint">{t('servers.form.jumpHint')}</p>
          </div>

          <SelectField
            label={t('servers.form.proxy')}
            value={proxyType}
            onChange={(event) => handleProxyTypeChange(event.target.value as ProxyType)}
          >
            <option value="none">{t('servers.form.proxyNone')}</option>
            <option value="socks5">SOCKS5</option>
            <option value="http">HTTP</option>
          </SelectField>

          {proxyType !== 'none' ? (
            <>
              <div className="field-span-2">
                <InputField
                  label={t('servers.form.proxyHost')}
                  value={proxyHost}
                  error={fieldErrors.proxyHost}
                  mono
                  onChange={(event) => {
                    setProxyHost(event.target.value);
                    patchError('proxyHost');
                  }}
                  spellCheck={false}
                  required
                />
              </div>
              <InputField
                label={t('servers.form.proxyPort')}
                value={proxyPort}
                error={fieldErrors.proxyPort}
                mono
                inputMode="numeric"
                onChange={(event) => {
                  setProxyPort(event.target.value);
                  patchError('proxyPort');
                }}
                required
              />
              <div className="field-span-2">
                <InputField
                  label={t('servers.form.proxyUsername')}
                  value={proxyUsername}
                  hint={t('servers.form.proxyUsernameHint')}
                  onChange={(event) => setProxyUsername(event.target.value)}
                  spellCheck={false}
                  autoComplete="off"
                />
              </div>
              <InputField
                label={t('servers.form.proxyPassword')}
                type="password"
                value={proxyPassword}
                autoComplete="new-password"
                onChange={(event) => setProxyPassword(event.target.value)}
              />
            </>
          ) : null}

          <div className="field-span-3">
            <DialogNotice icon="lock" tone="warn">
              {t('quick.form.note')}
            </DialogNotice>
          </div>
        </form>
      </Dialog>

      {pending ? (
        <HostKeyDialog
          key={`${pending.result.code}:${pending.result.host_key?.fingerprint_sha256 ?? ''}`}
          result={pending.result}
          hostName={keyTarget}
          pinnedId={pinnedId}
          onClose={() => {
            if (!submitting) {
              resetTransient();
            }
          }}
          onTrusted={() => {
            const input = pending.input;
            resetTransient();
            void submitInput(input);
          }}
          onForgotten={() => {
            setPinnedId(null);
          }}
        />
      ) : null}
    </>
  );
}
