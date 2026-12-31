import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  createApiKey,
  listApiKeys,
  revokeApiKey,
  updateApiKey,
} from '../api/endpoints';
import type {
  ApiKey,
  ApiKeyPermissions,
  ApiKeyPermission,
} from '../api/types';
import { AppShell } from '../components/AppShell';
import { Button } from '../components/Button';
import { Checkbox } from '../components/Checkbox';
import { Dialog, DialogNotice } from '../components/Dialog';
import { Icon } from '../components/Icon';
import { IconButton } from '../components/IconButton';
import { InputField } from '../components/Field';
import { ViewToolbar } from '../components/ViewToolbar';
import { errorCopy, type ErrorCopy } from '../i18n/errors';
import { useI18n } from '../i18n/I18nProvider';
import type { MessageKey } from '../i18n/messages';
import { copyText } from '../lib/browser';
import { formatDate } from '../lib/format';
import { ViewState } from './ViewState';
import { Skeleton } from '../components/Skeleton';

type LoadState =
  | { status: 'loading'; keys: ApiKey[] }
  | { status: 'ready'; keys: ApiKey[] }
  | { status: 'error'; keys: ApiKey[]; error: unknown };

export const API_KEY_PERMISSIONS: readonly ApiKeyPermission[] = [
  'hosts',
  'sessions',
  'terminal_io',
  'commands',
  'sftp',
  'metrics',
  'audit',
];

function emptyPermissions(): ApiKeyPermissions {
  return {
    hosts: false,
    sessions: false,
    terminal_io: false,
    commands: false,
    sftp: false,
    metrics: false,
    audit: false,
  };
}

function permissionsFrom(key: ApiKey | null): ApiKeyPermissions {
  const base = emptyPermissions();
  if (!key) return base;
  for (const permission of API_KEY_PERMISSIONS) {
    base[permission] = key.permissions[permission] === true;
  }
  return base;
}

function permissionSummary(
  permissions: ApiKeyPermissions,
  t: (key: MessageKey) => string,
): string {
  const enabled = API_KEY_PERMISSIONS.filter((permission) => permissions[permission]);
  if (enabled.length === 0) return '—';
  return enabled.map((permission) => t(`keys.permission.${permission}.name`)).join(' · ');
}

interface OneTimeKey {
  key: string;
  apiKey: ApiKey;
}

/** The one and only display of a newly created secret. Never persisted. */
function OneTimeKeyDialog({ value, onClose }: { value: OneTimeKey; onClose: () => void }) {
  const { t } = useI18n();
  const [copied, setCopied] = useState<'idle' | 'copied' | 'failed'>('idle');
  const keyRef = useRef<HTMLInputElement>(null);

  async function handleCopy() {
    const ok = await copyText(value.key);
    setCopied(ok ? 'copied' : 'failed');
  }

  return (
    <Dialog
      title={t('keys.oneTime.title')}
      description={t('keys.oneTime.lede')}
      onClose={onClose}
      size="wide"
      actions={
        <Button variant="primary" onClick={onClose}>
          {t('keys.oneTime.done')}
        </Button>
      }
    >
      <div className="secret-block">
        <label className="field-label" htmlFor="one-time-api-key">
          {t('keys.oneTime.keyLabel')}
        </label>
        <div className="secret-line">
          <input
            id="one-time-api-key"
            ref={keyRef}
            className="secret-code one-time-key"
            value={value.key}
            readOnly
            spellCheck={false}
            autoComplete="off"
            onFocus={(event) => event.target.select()}
          />
          <button
            type="button"
            className="icon-button copy-button"
            aria-label={copied === 'copied' ? t('keys.oneTime.copied') : t('keys.oneTime.copy')}
            title={copied === 'copied' ? t('keys.oneTime.copied') : t('keys.oneTime.copy')}
            onClick={handleCopy}
          >
            <Icon name={copied === 'copied' ? 'check' : 'copy'} />
          </button>
        </div>
        {copied === 'copied' ? (
          <p className="field-hint copy-feedback" role="status">
            {t('keys.oneTime.copied')}
          </p>
        ) : null}
        {copied === 'failed' ? (
          <p className="field-error" role="alert">
            {t('common.copyFailed')}
          </p>
        ) : null}
      </div>
      <DialogNotice tone="warn" icon="warn">
        {t('keys.oneTime.warning')}
      </DialogNotice>
    </Dialog>
  );
}

export function KeysPage() {
  const { t, lang } = useI18n();
  const [state, setState] = useState<LoadState>({ status: 'loading', keys: [] });
  const [selection, setSelection] = useState<number | 'new' | null>(null);
  const [name, setName] = useState('');
  const [permissions, setPermissions] = useState<ApiKeyPermissions>(emptyPermissions);
  const [fieldErrors, setFieldErrors] = useState<{ name?: string; permissions?: string }>({});
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [saving, setSaving] = useState(false);
  const [oneTime, setOneTime] = useState<OneTimeKey | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ApiKey | null>(null);
  const [revoking, setRevoking] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const requestSeq = useRef(0);
  const permissionsId = useId();

  const load = useCallback(() => {
    const seq = ++requestSeq.current;
    setState((previous) => ({ status: 'loading', keys: previous.keys }));
    listApiKeys()
      .then((response) => {
        if (seq !== requestSeq.current) return;
        setState({ status: 'ready', keys: response.api_keys });
      })
      .catch((error: unknown) => {
        if (seq !== requestSeq.current) return;
        setState((previous) => ({ status: 'error', keys: previous.keys, error }));
      });
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const keys = state.keys;
  const selectedKey: ApiKey | null =
    selection === 'new'
      ? null
      : (keys.find((key) => key.id === selection) ?? keys[0] ?? null);
  const selectedKeyId = selection === 'new' ? 'new' : selectedKey?.id ?? null;

  // Load the selected key's fields into the editor. A failed save keeps the
  // draft: the reset only runs when a different key becomes selected.
  const loadedKeyRef = useRef<string | null>(null);
  useEffect(() => {
    const marker = selectedKeyId === null ? 'none' : String(selectedKeyId);
    if (loadedKeyRef.current === marker) return;
    loadedKeyRef.current = marker;
    setName(selectedKey?.name ?? '');
    setPermissions(permissionsFrom(selectedKey));
    setFieldErrors({});
    setFailure(null);
  }, [selectedKeyId, selectedKey]);

  // If the selected key disappears (list refreshed), fall back cleanly.
  useEffect(() => {
    if (typeof selection === 'number' && !keys.some((key) => key.id === selection)) {
      setSelection(null);
    }
  }, [keys, selection]);

  const isNew = selectedKey === null;
  const isRevoked = selectedKey?.revoked === true;
  const hasNoKeys = keys.length === 0;

  function startNew() {
    setSelection('new');
    setFailure(null);
    setNotice(null);
  }

  function selectKey(key: ApiKey) {
    setSelection(key.id);
    setFailure(null);
    setNotice(null);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving) return;
    setFailure(null);
    const errors: { name?: string; permissions?: string } = {};
    const trimmed = name.trim();
    if (trimmed.length < 1 || trimmed.length > 64) errors.name = t('keys.validation.name');
    const enabled = API_KEY_PERMISSIONS.some((permission) => permissions[permission]);
    if (!enabled) errors.permissions = t('keys.validation.permissions');
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0 || isRevoked) return;
    setSaving(true);
    try {
      if (isNew) {
        const created = await createApiKey({ name: trimmed, permissions });
        setState((previous) => ({
          status: 'ready',
          keys: [created.api_key, ...previous.keys],
        }));
        setSelection(created.api_key.id);
        // Keep the one-time value only in component state for this dialog.
        setOneTime({ key: created.key, apiKey: created.api_key });
        setName(created.api_key.name);
        setPermissions(permissionsFrom(created.api_key));
      } else if (selectedKey) {
        const updated = await updateApiKey(selectedKey.id, { name: trimmed, permissions });
        setState((previous) => ({
          status: 'ready',
          keys: previous.keys.map((key) =>
            key.id === updated.api_key.id ? updated.api_key : key,
          ),
        }));
        setName(updated.api_key.name);
        setPermissions(permissionsFrom(updated.api_key));
        setNotice(t('keys.saved'));
      }
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
    } finally {
      setSaving(false);
    }
  }

  async function handleRevoke() {
    if (!revokeTarget || revoking) return;
    setFailure(null);
    setRevoking(true);
    try {
      const revoked = await revokeApiKey(revokeTarget.id);
      setState((previous) => ({
        status: 'ready',
        keys: previous.keys.map((key) =>
          key.id === revoked.api_key.id ? revoked.api_key : key,
        ),
      }));
      setRevokeTarget(null);
      setNotice(t('keys.revokedNotice'));
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setRevokeTarget(null);
    } finally {
      setRevoking(false);
    }
  }

  const ordered = useMemo(
    () => [...keys].sort((a, b) => b.created_at.localeCompare(a.created_at) || b.id - a.id),
    [keys],
  );

  return (
    <AppShell
      activeControl="keys"
      title={t('pages.keys.title')}
      subtitle={t('pages.keys.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewToolbar
        title={t('keys.list.title')}
        meta={t('keys.list.meta', { count: keys.length })}
        actions={
          <Button variant="primary" icon="plus" onClick={startNew} disabled={state.status === 'error'}>
            {t('keys.add')}
          </Button>
        }
      />

      {failure && !revokeTarget ? (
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

      {state.status === 'error' && hasNoKeys ? (
        <ViewState
          icon="key"
          tone="danger"
          title={t('keys.loadError.title')}
          text={t('keys.loadError.text')}
          actions={
            <Button variant="primary" onClick={load}>
              {t('common.retry')}
            </Button>
          }
        />
      ) : state.status === 'loading' && hasNoKeys ? (
        <Skeleton label={t('keys.loading')} rows={5} columns={4} />
      ) : hasNoKeys && selection !== 'new' ? (
        <ViewState
          icon="key"
          title={t('keys.empty.title')}
          text={t('keys.empty.text')}
          actions={
            <Button variant="primary" icon="plus" onClick={startNew}>
              {t('keys.empty.action')}
            </Button>
          }
          note={t('keys.empty.note')}
        />
      ) : (
        <div className="keys-layout">
          <div className="data-panel key-list-panel">
            <div className="table-scroll">
              <table className="data-table keys-table">
                <caption className="visually-hidden">{t('keys.list.caption')}</caption>
                <thead>
                  <tr>
                    <th scope="col">{t('keys.columns.name')}</th>
                    <th scope="col">{t('keys.columns.permissions')}</th>
                    <th scope="col">{t('keys.columns.created')}</th>
                    <th scope="col">{t('keys.columns.lastUsed')}</th>
                    <th scope="col">{t('keys.columns.status')}</th>
                    <th scope="col" className="actions-col">
                      <span className="visually-hidden">{t('keys.columns.actions')}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {ordered.map((key) => {
                    const active = selectedKey?.id === key.id && selection !== 'new';
                    return (
                      <tr
                        key={key.id}
                        className={active ? 'is-selected' : undefined}
                        onClick={() => selectKey(key)}
                      >
                        <td>
                          <span className="cell-name">
                            <span>{key.name}</span>
                          </span>
                          <div className="cell-mono">
                            {key.prefix}…{key.last4}
                          </div>
                        </td>
                        <td>
                          <span className="key-permissions">
                            {permissionSummary(key.permissions, t)}
                          </span>
                        </td>
                        <td className="cell-mono">{formatDate(key.created_at, lang)}</td>
                        <td className="cell-mono">
                          {key.last_used_at
                            ? formatDate(key.last_used_at, lang)
                            : t('keys.lastUsed.never')}
                        </td>
                        <td>
                          <span className={key.revoked ? 'badge is-danger' : 'badge is-success'}>
                            {key.revoked ? t('keys.status.revoked') : t('keys.status.active')}
                          </span>
                        </td>
                        <td className="actions-col" onClick={(event) => event.stopPropagation()}>
                          <IconButton
                            icon="edit"
                            label={t('keys.row.edit', { name: key.name })}
                            onClick={() => selectKey(key)}
                          />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>

          <section className="side-panel form-panel key-form-panel" aria-labelledby="key-form-title">
            <div className="panel-head">
              <div>
                <h2 className="panel-title" id="key-form-title">
                  {isNew ? t('keys.form.newTitle') : t('keys.form.editTitle')}
                </h2>
                <p className="panel-note">
                  {isNew
                    ? t('keys.form.newSubtitle')
                    : selectedKey
                      ? `${selectedKey.name} · ${selectedKey.prefix}…${selectedKey.last4}`
                      : ''}
                </p>
              </div>
              {selectedKey ? (
                <span className="panel-meta">
                  {selectedKey.revoked_at
                    ? t('keys.form.revokedAt', { date: formatDate(selectedKey.revoked_at, lang) })
                    : selectedKey.last_used_at
                      ? t('keys.form.lastUsedMeta', {
                          date: formatDate(selectedKey.last_used_at, lang),
                        })
                      : t('keys.lastUsed.never')}
                </span>
              ) : null}
            </div>

            {isRevoked ? (
              <div className="notice" role="note">
                <Icon name="lock" />
                <div className="notice-copy">
                  <p className="notice-text">{t('keys.form.revokedNote')}</p>
                </div>
              </div>
            ) : (
              <p className="form-note">{t('keys.form.note')}</p>
            )}

            <form className="form-stack" onSubmit={handleSubmit} noValidate autoComplete="off">
              <InputField
                label={t('keys.form.name')}
                value={name}
                error={fieldErrors.name}
                onChange={(event) => setName(event.target.value)}
                maxLength={64}
                disabled={isRevoked}
                required
              />
              <fieldset className="permission-set" aria-describedby={permissionsId}>
                <legend className="field-label">{t('keys.form.permissions')}</legend>
                <div className="permission-grid" id={permissionsId}>
                  {API_KEY_PERMISSIONS.map((permission) => (
                    <Checkbox
                      key={permission}
                      variant="permission"
                      label={t(`keys.permission.${permission}.name`)}
                      description={t(`keys.permission.${permission}.desc`)}
                      checked={permissions[permission]}
                      disabled={isRevoked || saving}
                      onChange={(event) =>
                        setPermissions((previous) => ({
                          ...previous,
                          [permission]: event.target.checked,
                        }))
                      }
                    />
                  ))}
                </div>
                {fieldErrors.permissions ? (
                  <p className="field-error" role="alert">
                    {fieldErrors.permissions}
                  </p>
                ) : null}
              </fieldset>
              <div className="form-actions">
                {!isNew && !isRevoked && selectedKey ? (
                  <Button
                    variant="danger"
                    icon="trash"
                    onClick={() => {
                      setFailure(null);
                      setRevokeTarget(selectedKey);
                    }}
                    disabled={saving}
                  >
                    {t('keys.form.revoke')}
                  </Button>
                ) : (
                  <span />
                )}
                <div className="form-actions-end">
                  {isNew ? (
                    <Button onClick={() => setSelection(null)} disabled={saving}>
                      {t('common.cancel')}
                    </Button>
                  ) : null}
                  {isRevoked ? (
                    <Button onClick={() => setSelection(null)}>{t('keys.form.close')}</Button>
                  ) : (
                    <Button variant="primary" type="submit" disabled={saving}>
                      {saving
                        ? isNew
                          ? t('keys.form.creating')
                          : t('keys.form.saving')
                        : isNew
                          ? t('keys.form.create')
                          : t('keys.form.save')}
                    </Button>
                  )}
                </div>
              </div>
            </form>
          </section>
        </div>
      )}

      {oneTime ? <OneTimeKeyDialog value={oneTime} onClose={() => setOneTime(null)} /> : null}

      {revokeTarget ? (
        <Dialog
          title={t('keys.revoke.title', { name: revokeTarget.name })}
          description={t('keys.revoke.text')}
          onClose={() => setRevokeTarget(null)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setRevokeTarget(null)} disabled={revoking}>
                {t('keys.revoke.keep')}
              </Button>
              <Button variant="danger" icon="trash" onClick={handleRevoke} disabled={revoking}>
                {revoking ? t('keys.revoke.revoking') : t('keys.revoke.confirm')}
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
          ) : (
            <DialogNotice icon="warn" tone="warn">
              {t('keys.revoke.text')}
            </DialogNotice>
          )}
        </Dialog>
      ) : null}
    </AppShell>
  );
}
