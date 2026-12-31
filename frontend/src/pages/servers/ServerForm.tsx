import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  createHost,
  deleteHost,
  deleteHostCredential,
  deleteHostProxyCredential,
  deleteKnownHost,
  putHostCredential,
  putHostProxyCredential,
  testHost,
  updateHost,
} from '../../api/endpoints';
import type { Host, HostGroup, TestResult } from '../../api/types';
import { Button } from '../../components/Button';
import { Dialog, DialogNotice } from '../../components/Dialog';
import { InputField, SelectField, TextareaField } from '../../components/Field';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import {
  HOST_COLOR_PRESETS,
  HOST_ICON_PRESETS,
  hostColorPreset,
  hostIconPreset,
} from '../../hosts/appearance';
import type { TFunction } from '../../i18n/types';
import { HostKeyDialog } from './HostKeyDialog';
import {
  buildHostInput,
  DEFAULT_TERM,
  formStateFromHost,
  jumpHostCandidates,
  nextEnvRowId,
  showsProxyCredentialEntry,
  showsSshCredentialEntry,
  type ServerFormState,
} from './servers';

interface ServerFormProps {
  /** The host being edited, or null for a new server. */
  host: Host | null;
  hosts: Host[];
  groups: HostGroup[];
  onCancel: () => void;
  onSaved: (host: Host) => void;
  onDeleted: (id: number) => void;
  /** Replace the host in the page list after a credential/proxy change. */
  onChanged: (host: Host) => void;
  onManageGroups: () => void;
  /** Reload host data (and thus host_key) from the server. */
  onReloadHosts: () => Promise<void>;
}

/** Known connection-test result codes mapped to readable copy. */
export function testCodeKey(code: string | undefined): string {
  switch (code) {
    case 'host_key_unverified':
    case 'host_key_mismatch':
    case 'credential_missing':
    case 'credential_unreadable':
    case 'private_key_invalid':
    case 'private_key_passphrase_required':
    case 'auth_failed':
    case 'connection_failed':
    case 'internal_error':
      return `servers.test.code.${code}`;
    default:
      return 'servers.test.code.unknown';
  }
}

/**
 * The Servers edit/create form. Fields mirror the API's full HostInput. A
 * failed save keeps everything the user typed; secrets are write-only and are
 * never shown again after saving.
 */
export function ServerForm({
  host,
  hosts,
  groups,
  onCancel,
  onSaved,
  onDeleted,
  onChanged,
  onManageGroups,
  onReloadHosts,
}: ServerFormProps) {
  const { t, lang } = useI18n();
  const [form, setForm] = useState<ServerFormState>(() => formStateFromHost(host));
  // When a new server was created but the follow-up credential write failed,
  // remember its id so a retry updates that record instead of creating a
  // duplicate. The draft (and its typed secrets) stays untouched.
  const [createdId, setCreatedId] = useState<number | null>(host?.id ?? null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [testState, setTestState] = useState<
    { status: 'idle' } | { status: 'testing' } | { status: 'result'; result: TestResult }
  >({ status: 'idle' });
  const [testFailure, setTestFailure] = useState<ErrorCopy | null>(null);
  const [removingCredential, setRemovingCredential] = useState(false);
  const [removingProxyCredential, setRemovingProxyCredential] = useState(false);
  const [forgettingKey, setForgettingKey] = useState(false);

  // Reset the draft when a different host is selected (or a new one is
  // requested). A refreshed copy of the *same* host (after a save, a partial
  // credential failure, or a reload) must not discard what the user typed.
  // The page remounts this form with a key on host change; this effect covers
  // the case where the component stays mounted for the same id.
  const selectedId = host?.id ?? null;
  const initialisedRef = useRef<string | null>(null);
  useEffect(() => {
    const key = selectedId === null ? 'new' : String(selectedId);
    if (initialisedRef.current === key) return;
    initialisedRef.current = key;
    setForm(formStateFromHost(host));
    setCreatedId(host?.id ?? null);
    setFieldErrors({});
    setFailure(null);
    setTestState({ status: 'idle' });
    setTestFailure(null);
    setConfirmDelete(false);
    setRemovingCredential(false);
    setRemovingProxyCredential(false);
    // `host` is intentionally not a dependency: only the identity matters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId]);

  const jumpCandidates = useMemo(
    () => jumpHostCandidates(hosts, host?.id ?? null),
    [hosts, host?.id],
  );
  // The currently stored jump host may not be a valid candidate any more;
  // keep it visible so the select shows the real current value.
  const jumpOptions = useMemo(() => {
    if (!host?.jump_host_id || jumpCandidates.some((item) => item.id === host.jump_host_id)) {
      return jumpCandidates;
    }
    const current = hosts.find((item) => item.id === host.jump_host_id);
    return current ? [current, ...jumpCandidates] : jumpCandidates;
  }, [jumpCandidates, host, hosts]);

  const proxyCredentialExists = host?.proxy.has_password ?? false;
  const sshEntry = showsSshCredentialEntry(host, form.authType, form.replaceCredential);
  const proxyEntry = showsProxyCredentialEntry(host, form.proxyType, form.replaceProxyPassword);

  function patch<K extends keyof ServerFormState>(key: K, value: ServerFormState[K]) {
    setForm((previous) => ({ ...previous, [key]: value }));
  }

  function patchEnv(id: number, field: 'key' | 'value', value: string) {
    setForm((previous) => ({
      ...previous,
      env: previous.env.map((row) => (row.id === id ? { ...row, [field]: value } : row)),
    }));
  }

  function addEnvRow() {
    setForm((previous) => ({
      ...previous,
      env: [...previous.env, { id: nextEnvRowId(), key: '', value: '' }],
    }));
  }

  function removeEnvRow(id: number) {
    setForm((previous) => ({
      ...previous,
      env: previous.env.filter((row) => row.id !== id),
    }));
  }

  /** Jump host and outbound proxy are mutually exclusive in the API. */
  function handleJumpChange(value: string) {
    setForm((previous) => ({
      ...previous,
      jumpHostId: value,
      ...(value !== ''
        ? { proxyType: 'none' as const, proxyHost: '', proxyPort: '', proxyUsername: '', proxyPassword: '' }
        : {}),
    }));
  }

  function handleProxyTypeChange(value: ServerFormState['proxyType']) {
    setForm((previous) => ({
      ...previous,
      proxyType: value,
      ...(value !== 'none' ? { jumpHostId: '' } : {}),
      ...(value === 'none'
        ? { proxyHost: '', proxyPort: '', proxyUsername: '', proxyPassword: '' }
        : {}),
    }));
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving) return;
    setFailure(null);
    const built = buildHostInput(form, host, t);
    if (Object.keys(built.fieldErrors).length > 0) {
      setFieldErrors(built.fieldErrors);
      return;
    }
    setFieldErrors({});
    setSaving(true);
    try {
      // 1. Create or full-replace the host record.
      const existingId = host?.id ?? createdId;
      const saved =
        existingId !== null ? await updateHost(existingId, built.input) : await createHost(built.input);
      setCreatedId(saved.id);
      let current = saved;

      // 2. Write the SSH credential (only when the user entered new values).
      try {
        if (built.credential) {
          current = await putHostCredential(saved.id, built.credential);
        }
        // 3. Write the proxy password when applicable.
        if (built.proxyPassword) {
          current = await putHostProxyCredential(saved.id, built.proxyPassword);
        }
      } catch (error) {
        // The host record already exists. Surface it in the list (without
        // selecting it) so the retry updates the same record; the form keeps
        // everything the user typed, including the not-yet-saved secret.
        onChanged(current);
        setCreatedId(saved.id);
        throw error;
      }

      setForm(formStateFromHost(current));
      setCreatedId(current.id);
      onSaved(current);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setSaving(false);
    }
  }

  const effectiveId = host?.id ?? createdId;
  const effectiveName = host?.name ?? form.name;

  async function runTest() {
    if (effectiveId === null) return;
    setTestFailure(null);
    setTestState({ status: 'testing' });
    try {
      const result = await testHost(effectiveId);
      setTestState({ status: 'result', result });
    } catch (error) {
      setTestState({ status: 'idle' });
      setTestFailure(errorCopy(error, t, lang));
    }
  }

  /** Test a specific host id (used right after trusting a host key). */
  async function runTestFromId(id: number | null) {
    if (id === null) return;
    setTestFailure(null);
    setTestState({ status: 'testing' });
    try {
      const result = await testHost(id);
      setTestState({ status: 'result', result });
    } catch (error) {
      setTestState({ status: 'idle' });
      setTestFailure(errorCopy(error, t, lang));
    }
  }

  async function handleDelete() {
    if (effectiveId === null || deleting) return;
    setFailure(null);
    setDeleting(true);
    try {
      await deleteHost(effectiveId);
      setConfirmDelete(false);
      onDeleted(effectiveId);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setConfirmDelete(false);
    } finally {
      setDeleting(false);
    }
  }

  async function handleRemoveCredential() {
    if (!host || removingCredential) return;
    setFailure(null);
    setRemovingCredential(true);
    try {
      const updated = await deleteHostCredential(host.id);
      // The stored credential is gone: the entry fields now apply again.
      setForm((previous) => ({
        ...previous,
        replaceCredential: false,
        password: '',
        privateKey: '',
        passphrase: '',
      }));
      setFieldErrors({});
      onChanged(updated);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setRemovingCredential(false);
    }
  }

  async function handleRemoveProxyCredential() {
    if (!host || removingProxyCredential) return;
    setFailure(null);
    setRemovingProxyCredential(true);
    try {
      const updated = await deleteHostProxyCredential(host.id);
      setForm((previous) => ({
        ...previous,
        replaceProxyPassword: false,
        proxyPassword: '',
      }));
      setFieldErrors({});
      onChanged(updated);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setRemovingProxyCredential(false);
    }
  }

  async function forgetHostKey(id: number) {
    setFailure(null);
    setForgettingKey(true);
    try {
      await deleteKnownHost(id);
      await onReloadHosts();
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setForgettingKey(false);
    }
  }

  const testResult = testState.status === 'result' ? testState.result : null;
  const hostKeyResult =
    testResult &&
    (testResult.code === 'host_key_unverified' || testResult.code === 'host_key_mismatch')
      ? testResult
      : null;

  const title = host ? t('servers.form.editTitle') : t('servers.form.newTitle');
  const subtitle = host
    ? `${host.name} · ${host.auth_type === 'private_key' ? t('host.auth.key') : t('host.auth.password')}`
    : t('servers.form.newSubtitle');
  const isNew = host === null;

  return (
    <section className="side-panel form-panel server-form-panel" aria-labelledby="server-form-title">
      <div className="panel-head">
        <div>
          <h2 className="panel-title" id="server-form-title">
            {title}
          </h2>
          <p className="panel-note">{subtitle}</p>
        </div>
        {host?.last_probe ? (
          <span className="panel-meta">
            {host.last_probe.ok && typeof host.last_probe.latency_ms === 'number'
              ? t('rail.latency', { ms: host.last_probe.latency_ms })
              : t('servers.status.offline')}
          </span>
        ) : null}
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

      <form className="form-grid" onSubmit={handleSubmit} noValidate autoComplete="off">
        <InputField
          label={t('servers.form.name')}
          value={form.name}
          error={fieldErrors.name}
          onChange={(event) => patch('name', event.target.value)}
          maxLength={100}
          required
        />
        <div className="field">
          <label className="field-label" htmlFor="server-form-group">
            {t('servers.form.group')}
          </label>
          <div className="field-inline">
            <select
              id="server-form-group"
              className="input select-input"
              value={form.groupId}
              onChange={(event) => patch('groupId', event.target.value)}
            >
              <option value="">{t('servers.form.ungrouped')}</option>
              {groups.map((group) => (
                <option key={group.id} value={String(group.id)}>
                  {group.name}
                </option>
              ))}
            </select>
            <Button onClick={onManageGroups} className="field-inline-button">
              {t('servers.groups.manage')}
            </Button>
          </div>
        </div>
        <InputField
          label={t('servers.form.address')}
          value={form.address}
          error={fieldErrors.address}
          mono
          onChange={(event) => patch('address', event.target.value)}
          spellCheck={false}
          autoCapitalize="none"
          placeholder="192.168.1.10"
          required
        />
        <InputField
          label={t('servers.form.port')}
          value={form.port}
          error={fieldErrors.port}
          mono
          inputMode="numeric"
          onChange={(event) => patch('port', event.target.value)}
          required
        />
        <InputField
          label={t('servers.form.username')}
          value={form.username}
          error={fieldErrors.username}
          mono
          onChange={(event) => patch('username', event.target.value)}
          spellCheck={false}
          autoCapitalize="none"
          required
        />
        <SelectField
          label={t('servers.form.authType')}
          value={form.authType}
          onChange={(event) => {
            const next = event.target.value as 'password' | 'private_key';
            setForm((previous) => ({
              ...previous,
              authType: next,
              replaceCredential: false,
              password: '',
              privateKey: '',
              passphrase: '',
            }));
          }}
        >
          <option value="password">{t('host.auth.password')}</option>
          <option value="private_key">{t('host.auth.key')}</option>
        </SelectField>

        {sshEntry ? (
          <div className="field field-span-2 credential-block">
            {form.authType === 'password' ? (
              <InputField
                label={t('servers.form.password')}
                type="password"
                value={form.password}
                error={fieldErrors.credential}
                hint={
                  host ? t('servers.form.credentialWriteHint') : t('servers.form.credentialWriteHintNew')
                }
                autoComplete="new-password"
                onChange={(event) => patch('password', event.target.value)}
              />
            ) : (
              <>
                <TextareaField
                  label={t('servers.form.privateKey')}
                  value={form.privateKey}
                  mono
                  rows={3}
                  spellCheck={false}
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  error={fieldErrors.credential}
                  hint={
                    host ? t('servers.form.credentialWriteHint') : t('servers.form.credentialWriteHintNew')
                  }
                  onChange={(event) => patch('privateKey', event.target.value)}
                />
                <InputField
                  label={t('servers.form.passphrase')}
                  type="password"
                  value={form.passphrase}
                  hint={t('servers.form.passphraseHint')}
                  autoComplete="new-password"
                  onChange={(event) => patch('passphrase', event.target.value)}
                />
              </>
            )}
            {host ? (
              <div className="credential-actions">
                <Button onClick={() => patch('replaceCredential', false)} disabled={saving}>
                  {t('servers.form.cancelReplace')}
                </Button>
              </div>
            ) : null}
          </div>
        ) : host ? (
          <div className="field field-span-2">
            <span className="field-label">
              {form.authType === 'password'
                ? t('servers.form.password')
                : t('servers.form.privateKey')}
            </span>
            <div className="credential-field">
              <span className="credential-value">
                {t('servers.form.credentialStored')}{' '}
                <span className="credential-mask">••••••••</span>
              </span>
              <Button
                onClick={() => patch('replaceCredential', true)}
                disabled={saving || removingCredential}
              >
                {t('servers.form.replace')}
              </Button>
            </div>
            <div className="credential-actions">
              <Button
                variant="danger"
                onClick={handleRemoveCredential}
                disabled={saving || removingCredential}
              >
                {removingCredential
                  ? t('servers.form.removingCredential')
                  : t('servers.form.removeCredential')}
              </Button>
            </div>
          </div>
        ) : null}

        {host?.host_key ? (
          <div className="field field-span-2">
            <span className="field-label">{t('servers.form.pinnedHostKey')}</span>
            <div className="credential-field hostkey-field">
              <span className="credential-value hostkey-value">
                {host.host_key.algorithm} <span className="sep">·</span>{' '}
                {host.host_key.fingerprint_sha256}
              </span>
              <Button
                variant="danger"
                onClick={() => forgetHostKey(host.host_key!.id)}
                disabled={forgettingKey || saving}
              >
                {forgettingKey ? t('hostkey.forgetting') : t('hostkey.forget')}
              </Button>
            </div>
            <p className="field-hint">{t('servers.form.pinnedHostKeyHint')}</p>
          </div>
        ) : null}

        <InputField
          label={t('servers.form.term')}
          value={form.term}
          error={fieldErrors.term}
          mono
          placeholder={DEFAULT_TERM}
          onChange={(event) => patch('term', event.target.value)}
        />

        <div className="field field-span-2">
          <label className="field-label" htmlFor="server-form-jump">
            {t('servers.form.jumpHost')}
          </label>
          <select
            id="server-form-jump"
            className="input select-input"
            value={form.jumpHostId}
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
          value={form.proxyType}
          onChange={(event) =>
            handleProxyTypeChange(event.target.value as ServerFormState['proxyType'])
          }
        >
          <option value="none">{t('servers.form.proxyNone')}</option>
          <option value="socks5">SOCKS5</option>
          <option value="http">HTTP</option>
        </SelectField>

        {form.proxyType !== 'none' ? (
          <>
            <InputField
              label={t('servers.form.proxyHost')}
              value={form.proxyHost}
              error={fieldErrors.proxyHost}
              mono
              onChange={(event) => patch('proxyHost', event.target.value)}
              spellCheck={false}
            />
            <InputField
              label={t('servers.form.proxyPort')}
              value={form.proxyPort}
              error={fieldErrors.proxyPort}
              mono
              inputMode="numeric"
              onChange={(event) => patch('proxyPort', event.target.value)}
            />
            <InputField
              label={t('servers.form.proxyUsername')}
              value={form.proxyUsername}
              hint={t('servers.form.proxyUsernameHint')}
              onChange={(event) => patch('proxyUsername', event.target.value)}
              spellCheck={false}
              autoComplete="off"
            />
            {proxyEntry ? (
              <InputField
                label={t('servers.form.proxyPassword')}
                type="password"
                value={form.proxyPassword}
                error={fieldErrors.proxyPassword}
                hint={
                  host
                    ? t('servers.form.proxyPasswordHint')
                    : t('servers.form.proxyPasswordHintNew')
                }
                autoComplete="new-password"
                onChange={(event) => patch('proxyPassword', event.target.value)}
              />
            ) : proxyCredentialExists ? (
              <div className="field">
                <span className="field-label">{t('servers.form.proxyPassword')}</span>
                <div className="credential-field">
                  <span className="credential-value">
                    {t('servers.form.credentialStored')}{' '}
                    <span className="credential-mask">••••••••</span>
                  </span>
                  <Button
                    onClick={() => patch('replaceProxyPassword', true)}
                    disabled={saving || removingProxyCredential}
                  >
                    {t('servers.form.replace')}
                  </Button>
                </div>
                <div className="credential-actions">
                  <Button
                    variant="danger"
                    onClick={handleRemoveProxyCredential}
                    disabled={saving || removingProxyCredential}
                  >
                    {removingProxyCredential
                      ? t('servers.form.removingCredential')
                      : t('servers.form.removeProxyCredential')}
                  </Button>
                </div>
              </div>
            ) : null}
          </>
        ) : null}

        <div className="field field-span-2 env-block">
          <span className="field-label">{t('servers.form.env')}</span>
          {form.env.length === 0 ? (
            <p className="field-hint">{t('servers.form.envEmpty')}</p>
          ) : (
            <ul className="env-list">
              {form.env.map((row) => (
                <li key={row.id} className="env-row">
                  <input
                    className="input mono-input"
                    aria-label={t('servers.form.envName')}
                    placeholder="LANG"
                    value={row.key}
                    spellCheck={false}
                    autoCapitalize="characters"
                    onChange={(event) => patchEnv(row.id, 'key', event.target.value)}
                  />
                  <span className="env-equals" aria-hidden="true">
                    =
                  </span>
                  <input
                    className="input mono-input"
                    aria-label={t('servers.form.envValue')}
                    placeholder="en_US.UTF-8"
                    value={row.value}
                    spellCheck={false}
                    onChange={(event) => patchEnv(row.id, 'value', event.target.value)}
                  />
                  <button
                    type="button"
                    className="icon-button env-remove"
                    aria-label={t('servers.form.envRemove')}
                    title={t('servers.form.envRemove')}
                    onClick={() => removeEnvRow(row.id)}
                  >
                    <Icon name="x" />
                  </button>
                  {fieldErrors[`env-${row.id}`] ? (
                    <p className="field-error env-error" role="alert">
                      {fieldErrors[`env-${row.id}`]}
                    </p>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
          <div className="credential-actions">
            <Button icon="plus" onClick={addEnvRow} disabled={saving}>
              {t('servers.form.envAdd')}
            </Button>
          </div>
        </div>

        <div className="field">
          <label className="field-label" htmlFor="server-form-color">
            {t('servers.form.color')}
          </label>
          <div className="field-inline">
            <select
              id="server-form-color"
              className="input select-input"
              value={form.color}
              onChange={(event) => patch('color', event.target.value)}
            >
              <option value="">{t('servers.form.colorNone')}</option>
              {HOST_COLOR_PRESETS.map((preset) => (
                <option key={preset.value} value={preset.value}>
                  {t(preset.labelKey)}
                </option>
              ))}
              {form.color !== '' && !hostColorPreset(form.color) ? (
                <option value={form.color}>{t('servers.form.colorCustom')}</option>
              ) : null}
            </select>
            {hostColorPreset(form.color) ? (
              <span
                className="host-color-swatch"
                data-color={form.color}
                aria-hidden="true"
              />
            ) : null}
          </div>
          <p className="field-hint">{t('servers.form.colorHint')}</p>
        </div>
        <div className="field">
          <label className="field-label" htmlFor="server-form-icon">
            {t('servers.form.icon')}
          </label>
          <div className="field-inline">
            <select
              id="server-form-icon"
              className="input select-input"
              value={form.icon}
              onChange={(event) => patch('icon', event.target.value)}
            >
              <option value="">{t('servers.form.iconNone')}</option>
              {HOST_ICON_PRESETS.map((preset) => (
                <option key={preset.value} value={preset.value}>
                  {t(preset.labelKey)}
                </option>
              ))}
              {form.icon !== '' && !hostIconPreset(form.icon) ? (
                <option value={form.icon}>{t('servers.form.iconCustom')}</option>
              ) : null}
            </select>
            {hostIconPreset(form.icon) ? (
              <Icon name={hostIconPreset(form.icon)!.value} />
            ) : null}
          </div>
          <p className="field-hint">{t('servers.form.iconHint')}</p>
        </div>

        <TextareaField
          label={t('servers.form.notes')}
          value={form.notes}
          rows={2}
          className="field-span-3"
          onChange={(event) => patch('notes', event.target.value)}
        />
        <InputField
          label={t('servers.form.sortOrder')}
          value={form.sortOrder}
          error={fieldErrors.sortOrder}
          mono
          inputMode="numeric"
          hint={t('servers.form.sortOrderHint')}
          onChange={(event) => patch('sortOrder', event.target.value)}
          className="field-span-2"
        />

        <div className="form-actions">
          {effectiveId !== null ? (
            <Button
              variant="danger"
              icon="trash"
              onClick={() => setConfirmDelete(true)}
              disabled={saving || deleting}
            >
              {t('servers.form.delete')}
            </Button>
          ) : (
            <span />
          )}
          <div className="form-actions-end">
            {effectiveId !== null ? (
              <Button
                onClick={runTest}
                disabled={saving || testState.status === 'testing'}
              >
                {testState.status === 'testing' ? (
                  <>
                    <Spinner size={14} />
                    {t('servers.form.testing')}
                  </>
                ) : (
                  t('servers.form.test')
                )}
              </Button>
            ) : null}
            <Button onClick={onCancel} disabled={saving}>
              {t('common.cancel')}
            </Button>
            <Button variant="primary" type="submit" disabled={saving}>
              {saving
                ? t('servers.form.saving')
                : isNew && createdId === null
                  ? t('servers.form.create')
                  : t('servers.form.save')}
            </Button>
          </div>
        </div>
      </form>

      {testFailure ? (
        <div className="notice is-danger" role="alert">
          <Icon name={testFailure.icon} />
          <div className="notice-copy">
            <p className="notice-title">{testFailure.title}</p>
            <p className="notice-text">{testFailure.text}</p>
          </div>
        </div>
      ) : null}

      {testResult && testResult.ok ? (
        <div className="notice is-success test-result" role="status">
          <Icon name="check" />
          <div className="notice-copy">
            <p className="notice-title">
              {t('servers.test.ok', { ms: testResult.latency_ms ?? 0 })}
            </p>
            {testResult.server_version ? (
              <p className="notice-text cell-mono">{testResult.server_version}</p>
            ) : null}
          </div>
        </div>
      ) : null}

      {testResult && !testResult.ok && !hostKeyResult ? (
        <div className="notice is-danger" role="alert">
          <Icon name="warn" />
          <div className="notice-copy">
            <p className="notice-title">{t('servers.test.failed')}</p>
            <p className="notice-text">
              {t(testCodeKey(testResult.code) as Parameters<TFunction>[0], {
                message: testResult.message ?? '',
              })}
            </p>
          </div>
        </div>
      ) : null}

      {hostKeyResult ? (
        <HostKeyDialog
          key={`${hostKeyResult.code}:${hostKeyResult.host_key?.fingerprint_sha256 ?? ''}`}
          result={hostKeyResult}
          hostName={effectiveName}
          pinnedId={host?.host_key?.id ?? null}
          onClose={() => setTestState({ status: 'idle' })}
          onTrusted={() => {
            setTestState({ status: 'idle' });
            void onReloadHosts().then(() => {
              void runTestFromId(effectiveId);
            });
          }}
          onForgotten={() => {
            setTestState({ status: 'idle' });
            void onReloadHosts();
          }}
        />
      ) : null}

      {confirmDelete && effectiveId !== null ? (
        <Dialog
          title={t('servers.delete.title', { host: effectiveName })}
          description={t('servers.delete.text')}
          onClose={() => setConfirmDelete(false)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setConfirmDelete(false)} disabled={deleting}>
                {t('common.cancel')}
              </Button>
              <Button variant="danger" icon="trash" onClick={handleDelete} disabled={deleting}>
                {deleting ? t('servers.delete.deleting') : t('servers.delete.confirm')}
              </Button>
            </>
          }
        >
          <DialogNotice icon="info">{t('servers.delete.knownHosts')}</DialogNotice>
        </Dialog>
      ) : null}
    </section>
  );
}
