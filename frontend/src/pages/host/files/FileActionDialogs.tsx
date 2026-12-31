import { useEffect, useId, useRef, useState } from 'react';
import { Button } from '../../../components/Button';
import { Dialog, DialogNotice } from '../../../components/Dialog';
import { InputField } from '../../../components/Field';
import { useI18n } from '../../../i18n/I18nProvider';
import { errorCopy, type ErrorCopy } from '../../../i18n/errors';
import { baseName, validateOctalMode, validateRemoteName } from '../../../lib/sftp';
import type { SftpEntry } from '../../../api/types';

/**
 * Small, focused dialogs for the F4 file operations (new folder, rename,
 * copy, move, delete, chmod). Each keeps its input and shows the API error in
 * place when a request fails; the caller refreshes the folder and selection on
 * success.
 */

/** Inline error block shared by the dialogs. Focus lands on it on failure. */
function DialogFailure({ failure }: { failure: ErrorCopy | null }) {
  const ref = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (failure) ref.current?.focus();
  }, [failure]);
  if (!failure) return null;
  return (
    <div className="files-form" role="alert">
      <p className="notice-title">{failure.title}</p>
      <p className="files-form-error" ref={ref} tabIndex={-1}>
        {failure.text}
      </p>
    </div>
  );
}

interface NameDialogProps {
  mode: 'mkdir' | 'rename';
  /** Remaining path for the mkdir hint/rename hint. */
  directory: string;
  entry?: SftpEntry;
  onClose: () => void;
  onSubmit: (name: string) => Promise<void>;
}

/** New folder and Rename share the same single-name input. */
export function FileNameDialog({ mode, directory, entry, onClose, onSubmit }: NameDialogProps) {
  const { t, lang } = useI18n();
  const [name, setName] = useState(mode === 'rename' && entry ? entry.name : '');
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [validation, setValidation] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    if (busy) return;
    setFailure(null);
    const trimmed = name.trim();
    const problem = validateRemoteName(trimmed);
    if (problem) {
      setValidation(t(`files.validate.name.${problem === 'too_long' ? 'tooLong' : problem}`));
      return;
    }
    setValidation(null);
    setBusy(true);
    try {
      await onSubmit(trimmed);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(false);
    }
  }

  return (
    <Dialog
      title={
        mode === 'mkdir'
          ? t('files.dialog.mkdir.title')
          : t('files.dialog.rename.title', { name: entry?.name ?? '' })
      }
      description={mode === 'mkdir' ? undefined : t('files.dialog.rename.hint', { path: directory })}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t('files.dialog.cancel')}
          </Button>
          <Button variant="primary" onClick={handleSubmit} disabled={busy}>
            {busy
              ? t('files.action.saving')
              : mode === 'mkdir'
                ? t('files.dialog.mkdir.confirm')
                : t('files.dialog.rename.confirm')}
          </Button>
        </>
      }
    >
      <form className="files-form" onSubmit={handleSubmit}>
        <InputField
          label={mode === 'mkdir' ? t('files.dialog.mkdir.label') : t('files.dialog.rename.label')}
          value={name}
          onChange={(event) => setName(event.target.value)}
          hint={mode === 'mkdir' ? t('files.dialog.mkdir.hint', { path: directory }) : undefined}
          error={validation ?? undefined}
          autoFocus
          spellCheck={false}
          autoComplete="off"
          disabled={busy}
        />
        <DialogFailure failure={failure} />
      </form>
    </Dialog>
  );
}

interface TransferPathDialogProps {
  mode: 'copy' | 'move';
  entry: SftpEntry;
  onClose: () => void;
  onSubmit: (destination: string, recursive: boolean) => Promise<void>;
}

/** Copy to… / Move to… — a full destination path plus the recursive flag. */
export function FileTransferDialog({ mode, entry, onClose, onSubmit }: TransferPathDialogProps) {
  const { t, lang } = useI18n();
  const [destination, setDestination] = useState('');
  const [recursive, setRecursive] = useState(entry.type === 'directory');
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [validation, setValidation] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const checkboxId = useId();

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    if (busy) return;
    setFailure(null);
    const value = destination.trim();
    if (value === '') {
      setValidation(t('files.validate.path.empty'));
      return;
    }
    if (!value.startsWith('/')) {
      setValidation(t('files.validate.path.absolute'));
      return;
    }
    if (value.length > 1 && value.endsWith('/')) {
      setValidation(t('files.validate.path.trailing'));
      return;
    }
    if (value === entry.path) {
      setValidation(t('files.validate.path.same'));
      return;
    }
    if (entry.type === 'directory' && value.startsWith(`${entry.path}/`)) {
      setValidation(t('files.validate.path.inside'));
      return;
    }
    setValidation(null);
    setBusy(true);
    try {
      await onSubmit(value, recursive);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(false);
    }
  }

  return (
    <Dialog
      title={
        mode === 'copy'
          ? t('files.dialog.copy.title', { name: entry.name })
          : t('files.dialog.move.title', { name: entry.name })
      }
      description={mode === 'copy' ? t('files.dialog.copy.hint') : t('files.dialog.move.hint')}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t('files.dialog.cancel')}
          </Button>
          <Button variant="primary" onClick={handleSubmit} disabled={busy}>
            {busy
              ? t('files.action.working')
              : mode === 'copy'
                ? t('files.dialog.copy.confirm')
                : t('files.dialog.move.confirm')}
          </Button>
        </>
      }
    >
      <form className="files-form" onSubmit={handleSubmit}>
        <InputField
          label={t('files.dialog.copy.label')}
          value={destination}
          onChange={(event) => setDestination(event.target.value)}
          hint={t('files.dialog.copy.hint')}
          error={validation ?? undefined}
          mono
          autoFocus
          spellCheck={false}
          autoComplete="off"
          placeholder={entry.path}
          disabled={busy}
        />
        {mode === 'copy' && entry.type === 'directory' ? (
          <div className="field">
            <label className="checkbox" htmlFor={checkboxId}>
              <input
                id={checkboxId}
                type="checkbox"
                className="checkbox-input"
                checked={recursive}
                onChange={(event) => setRecursive(event.target.checked)}
                disabled={busy}
              />
              <span className="checkbox-copy">
                <span className="checkbox-name">{t('files.dialog.copy.recursive')}</span>
                <span className="checkbox-desc">{t('files.dialog.copy.recursiveHint')}</span>
              </span>
            </label>
          </div>
        ) : null}
        <DialogFailure failure={failure} />
      </form>
    </Dialog>
  );
}

interface DeleteDialogProps {
  entries: SftpEntry[];
  onClose: () => void;
  onSubmit: (entries: SftpEntry[], recursive: boolean) => Promise<void>;
}

/** Delete confirmation; names the recursive consequence when folders are included. */
export function FileDeleteDialog({ entries, onClose, onSubmit }: DeleteDialogProps) {
  const { t, lang } = useI18n();
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [busy, setBusy] = useState(false);
  const hasDirectory = entries.some((entry) => entry.type === 'directory');

  async function handleDelete() {
    if (busy) return;
    setFailure(null);
    setBusy(true);
    try {
      await onSubmit(entries, hasDirectory);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(false);
    }
  }

  const title =
    entries.length === 1
      ? t('files.dialog.delete.title', { name: entries[0]?.name ?? '' })
      : t('files.dialog.delete.titleMany', { count: entries.length });

  return (
    <Dialog
      title={title}
      description={t('files.dialog.delete.text')}
      tone="danger"
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t('files.dialog.cancel')}
          </Button>
          <Button variant="danger" icon="trash" onClick={handleDelete} disabled={busy}>
            {busy ? t('files.dialog.delete.deleting') : t('files.dialog.delete.confirm')}
          </Button>
        </>
      }
    >
      {hasDirectory ? (
        <DialogNotice tone="danger" icon="warn">
          {t('files.dialog.delete.recursive')}
        </DialogNotice>
      ) : null}
      {entries.length > 1 ? (
        <ul className="files-delete-list">
          {entries.map((entry) => (
            <li key={entry.path} className="mono-inline">
              {entry.path}
            </li>
          ))}
        </ul>
      ) : entries[0] ? (
        <p className="mono-inline">{entries[0].path}</p>
      ) : null}
      <DialogFailure failure={failure} />
    </Dialog>
  );
}

interface ChmodDialogProps {
  entry: SftpEntry;
  onClose: () => void;
  onSubmit: (mode: string) => Promise<void>;
}

/** Changes the four-digit octal permission mode (0000–0777). */
export function FileChmodDialog({ entry, onClose, onSubmit }: ChmodDialogProps) {
  const { t, lang } = useI18n();
  const [mode, setMode] = useState(entry.mode);
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [validation, setValidation] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    if (busy) return;
    setFailure(null);
    const value = mode.trim();
    if (!validateOctalMode(value)) {
      setValidation(t('files.validate.mode'));
      return;
    }
    setValidation(null);
    setBusy(true);
    try {
      await onSubmit(value);
    } catch (error) {
      setFailure(errorCopy(error, t, lang));
      setBusy(false);
    }
  }

  return (
    <Dialog
      title={t('files.dialog.chmod.title', { name: baseName(entry.path) })}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose} disabled={busy}>
            {t('files.dialog.cancel')}
          </Button>
          <Button variant="primary" onClick={handleSubmit} disabled={busy}>
            {busy ? t('files.action.saving') : t('files.dialog.chmod.confirm')}
          </Button>
        </>
      }
    >
      <form className="files-form" onSubmit={handleSubmit}>
        <InputField
          label={t('files.dialog.chmod.label')}
          value={mode}
          onChange={(event) => setMode(event.target.value.replace(/[^0-7]/g, ''))}
          hint={t('files.dialog.chmod.hint')}
          error={validation ?? undefined}
          mono
          inputMode="numeric"
          maxLength={4}
          autoFocus
          spellCheck={false}
          autoComplete="off"
          disabled={busy}
        />
        <p className="files-mode-preview">{t('files.dialog.chmod.current', { mode: entry.mode })}</p>
        <DialogFailure failure={failure} />
      </form>
    </Dialog>
  );
}
