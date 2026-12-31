import { useRef, useState, type FormEvent } from 'react';
import { Button } from '../components/Button';
import { Dialog } from '../components/Dialog';
import { InputField } from '../components/Field';
import { useI18n } from '../i18n/I18nProvider';
import { useModalFocus } from './useModalFocus';
import { groupNameError, type TabGroup } from './tabModel';

/** Create or rename a client-side tab group. */
export function GroupNameDialog({
  mode,
  initialValue,
  groups,
  editingId,
  onCancel,
  onSubmit,
}: {
  mode: 'new' | 'rename';
  initialValue: string;
  groups: TabGroup[];
  editingId?: string;
  onCancel: () => void;
  onSubmit: (name: string) => void;
}) {
  const { t } = useI18n();
  const [name, setName] = useState(initialValue);
  const [error, setError] = useState<string | null>(null);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const problem = groupNameError(name, groups, editingId);
    if (problem === 'empty' || problem === 'long') {
      setError(t('terminal.tab.group.nameInvalid'));
      return;
    }
    if (problem === 'duplicate') {
      setError(t('terminal.tab.group.nameDuplicate'));
      return;
    }
    onSubmit(name.trim());
  };

  return (
    <Dialog
      title={mode === 'new' ? t('terminal.tab.group.newTitle') : t('terminal.tab.group.rename')}
      description={t('terminal.tab.group.manageText')}
      onClose={onCancel}
      actions={
        <>
          <Button onClick={onCancel}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="tab-group-name-form">
            {mode === 'new' ? t('terminal.tab.group.create') : t('common.save')}
          </Button>
        </>
      }
    >
      <form id="tab-group-name-form" className="form-stack" onSubmit={submit} noValidate>
        <InputField
          label={t('terminal.tab.group.nameLabel')}
          placeholder={t('terminal.tab.group.namePlaceholder')}
          value={name}
          maxLength={60}
          autoFocus
          error={error ?? undefined}
          onChange={(event) => {
            setName(event.target.value);
            setError(null);
          }}
        />
      </form>
    </Dialog>
  );
}

/** Confirm deleting a client-side group (its tabs fall back to "No group"). */
export function GroupDeleteDialog({
  group,
  count,
  onCancel,
  onConfirm,
}: {
  group: TabGroup;
  count: number;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      title={t('terminal.tab.group.deleteTitle', { name: group.name })}
      description={t('terminal.tab.group.deleteText', { count })}
      onClose={onCancel}
      tone="danger"
      actions={
        <>
          <Button onClick={onCancel}>{t('common.cancel')}</Button>
          <Button variant="danger" onClick={onConfirm}>
            {t('terminal.tab.group.deleteConfirm')}
          </Button>
        </>
      }
    />
  );
}

/**
 * "Close other tabs" asks once what happens to the SSH sessions behind all
 * other tabs (Suspend all is the default). It never closes silently.
 */
export function CloseOthersDialog({
  count,
  busy,
  error,
  onCancel,
  onConfirm,
}: {
  count: number;
  busy: boolean;
  error: string | null;
  onCancel: () => void;
  onConfirm: (action: 'suspend' | 'end') => void;
}) {
  const { t } = useI18n();
  const dialogRef = useRef<HTMLDivElement>(null);
  useModalFocus(true, dialogRef, onCancel);
  return (
    <>
      <div className="term-overlay-backdrop is-dialog" aria-hidden="true" onClick={onCancel} />
      <div
        className="term-dialog"
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="term-close-others-title"
        aria-describedby="term-close-others-desc"
        tabIndex={-1}
      >
        <div className="term-dialog-head">
          <h2 className="term-dialog-title" id="term-close-others-title">
            {t('terminal.tab.closeOthersConfirm.title')}
          </h2>
        </div>
        <p className="term-dialog-text" id="term-close-others-desc">
          {t('terminal.tab.closeOthersConfirm.text', { count })}
        </p>
        <fieldset className="term-close-options">
          <legend className="visually-hidden">{t('terminal.close.legend')}</legend>
          <label className="term-close-option">
            <input
              type="radio"
              name="close-others-action"
              value="suspend"
              defaultChecked
            />
            <span className="term-close-option-copy">
              <span className="term-close-option-title">
                {t('terminal.tab.closeOthers.suspendAll')}{' '}
                <span className="badge is-neutral">{t('terminal.close.suspend.default')}</span>
              </span>
              <span className="term-close-option-desc">{t('terminal.close.suspend.desc')}</span>
            </span>
          </label>
          <label className="term-close-option">
            <input type="radio" name="close-others-action" value="end" />
            <span className="term-close-option-copy">
              <span className="term-close-option-title">
                {t('terminal.tab.closeOthers.endAll')}
              </span>
              <span className="term-close-option-desc">{t('terminal.close.end.desc')}</span>
            </span>
          </label>
        </fieldset>
        {error ? (
          <p className="term-dialog-error" role="alert">
            {error}
          </p>
        ) : null}
        <p className="term-dialog-note">{t('terminal.tab.closeOthers.each')}</p>
        <div className="term-dialog-actions">
          <Button onClick={onCancel} disabled={busy}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            disabled={busy}
            onClick={(event) => {
              const doc = event.currentTarget.ownerDocument;
              const selected = doc.querySelector<HTMLInputElement>(
                'input[name="close-others-action"]:checked',
              );
              onConfirm(selected?.value === 'end' ? 'end' : 'suspend');
            }}
          >
            {busy ? t('terminal.tab.closeOthers.busy') : t('terminal.tab.closeOthers.confirm')}
          </Button>
        </div>
      </div>
    </>
  );
}

/** Confirm removing the ended tabs' scrollback records (DELETE, no SSH). */
export function CloseEndedDialog({
  count,
  busy,
  error,
  onCancel,
  onConfirm,
}: {
  count: number;
  busy: boolean;
  error: string | null;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      title={t('terminal.tab.closeEndedConfirm.title')}
      description={t('terminal.tab.closeEndedConfirm.text', { count })}
      onClose={busy ? () => undefined : onCancel}
      actions={
        <>
          <Button onClick={onCancel} disabled={busy}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" onClick={onConfirm} disabled={busy}>
            {busy ? t('terminal.tab.closeOthers.busy') : t('terminal.tab.closeEnded')}
          </Button>
        </>
      }
    >
      {error ? (
        <p className="term-dialog-error" role="alert">
          {error}
        </p>
      ) : null}
    </Dialog>
  );
}
