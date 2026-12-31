import { useEffect, useRef, useState } from 'react';
import { Button } from '../components/Button';
import { IconButton } from '../components/IconButton';
import { useI18n } from '../i18n/I18nProvider';
import { useModalFocus } from './useModalFocus';

export interface CloseTabDialogProps {
  open: boolean;
  title: string;
  /** Set when a previous attempt failed; shown inside the dialog. */
  error: string | null;
  busy: boolean;
  onCancel: () => void;
  onConfirm: (action: 'suspend' | 'end') => void;
}

/**
 * B8: closing a tab asks what happens to the SSH session. Suspend is the
 * default; ending the SSH session is the explicit alternative.
 */
export function CloseTabDialog({
  open,
  title,
  error,
  busy,
  onCancel,
  onConfirm,
}: CloseTabDialogProps) {
  const { t } = useI18n();
  const dialogRef = useRef<HTMLDivElement>(null);
  const [action, setAction] = useState<'suspend' | 'end'>('suspend');
  const wasOpen = useRef(false);

  useModalFocus(open, dialogRef, onCancel);

  useEffect(() => {
    if (open && !wasOpen.current) {
      setAction('suspend');
    }
    wasOpen.current = open;
  }, [open]);

  if (!open) return null;

  return (
    <>
      <div className="term-overlay-backdrop is-dialog" aria-hidden="true" onClick={onCancel} />
      <div
        className="term-dialog"
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="close-tab-title"
        aria-describedby="close-tab-desc"
        tabIndex={-1}
      >
        <div className="term-dialog-head">
          <h2 className="term-dialog-title" id="close-tab-title">
            {t('terminal.close.title', { title })}
          </h2>
          <IconButton icon="x" label={t('common.close')} onClick={onCancel} disabled={busy} />
        </div>
        <p className="term-dialog-text" id="close-tab-desc">
          {t('terminal.close.text')}
        </p>
        <fieldset className="term-close-options">
          <legend className="visually-hidden">{t('terminal.close.legend')}</legend>
          <label className="term-close-option">
            <input
              type="radio"
              name="close-action"
              value="suspend"
              checked={action === 'suspend'}
              onChange={() => setAction('suspend')}
            />
            <span className="term-close-option-copy">
              <span className="term-close-option-title">
                {t('terminal.close.suspend')}{' '}
                <span className="badge is-neutral">{t('terminal.close.suspend.default')}</span>
              </span>
              <span className="term-close-option-desc">{t('terminal.close.suspend.desc')}</span>
            </span>
          </label>
          <label className="term-close-option">
            <input
              type="radio"
              name="close-action"
              value="end"
              checked={action === 'end'}
              onChange={() => setAction('end')}
            />
            <span className="term-close-option-copy">
              <span className="term-close-option-title">{t('terminal.close.end')}</span>
              <span className="term-close-option-desc">{t('terminal.close.end.desc')}</span>
            </span>
          </label>
        </fieldset>
        {error ? (
          <p className="term-dialog-error" role="alert">
            {error}
          </p>
        ) : null}
        <p className="term-dialog-note">{t('terminal.close.note')}</p>
        <div className="term-dialog-actions">
          <Button onClick={onCancel} disabled={busy}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            onClick={() => onConfirm(action)}
            disabled={busy}
          >
            {busy ? t('terminal.close.confirming') : t('terminal.close.confirm')}
          </Button>
        </div>
      </div>
    </>
  );
}
