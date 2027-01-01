import {
  useCallback,
  useEffect,
  useId,
  useRef,
  type ReactNode,
} from 'react';
import { cx } from '../lib/cx';
import { Icon } from './Icon';
import { IconButton } from './IconButton';
import { useI18n } from '../i18n/I18nProvider';

interface DialogProps {
  /** Visible title; also used as the accessible name of the dialog. */
  title: string;
  /** Optional supporting text announced with the dialog. */
  description?: string;
  onClose: () => void;
  children?: ReactNode;
  /** Footer actions, usually right-aligned buttons. */
  actions?: ReactNode;
  tone?: 'default' | 'danger';
  size?: 'default' | 'wide';
  /** Extra class for the dialog panel, for a surface-specific footer/layout. */
  panelClassName?: string;
}

const FOCUSABLE =
  'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

/**
 * Modal dialog for destructive confirmations and short focused tasks. It uses
 * the Tideline dialog treatment (52% ink backdrop, 1px line, no shadow),
 * closes on Escape or a backdrop click, moves focus inside on open, traps Tab
 * and returns focus to the element that opened it on close.
 */
export function Dialog({
  title,
  description,
  onClose,
  children,
  actions,
  tone = 'default',
  size = 'default',
  panelClassName,
}: DialogProps) {
  const { t } = useI18n();
  const id = useId();
  const titleId = `${id}-title`;
  const descriptionId = `${id}-description`;
  const panelRef = useRef<HTMLDivElement>(null);
  const returnFocusRef = useRef<HTMLElement | null>(null);

  // Capture the opener before focus moves, and restore it on unmount.
  useEffect(() => {
    returnFocusRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    return () => {
      const opener = returnFocusRef.current;
      if (opener && document.contains(opener)) {
        opener.focus();
      }
    };
  }, []);

  useEffect(() => {
    const panel = panelRef.current;
    if (!panel) return;
    // Prefer the control the task starts with; otherwise the first focusable
    // inside the dialog (so short confirmations stay on their primary action).
    const first =
      panel.querySelector<HTMLElement>('[data-autofocus]') ??
      panel.querySelector<HTMLElement>(FOCUSABLE);
    (first ?? panel).focus();
  }, []);

  // Lock page scrolling while the dialog is open; restore the previous
  // overflow value so nested dialogs and the app shell stay unaffected.
  useEffect(() => {
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = previous;
    };
  }, []);

  const handleKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLDivElement>) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        onClose();
        return;
      }
      if (event.key !== 'Tab') return;
      const panel = panelRef.current;
      if (!panel) return;
      const focusable = Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (focusable.length === 0) {
        event.preventDefault();
        panel.focus();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last?.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first?.focus();
      }
    },
    [onClose],
  );

  return (
    <div className="dialog-layer">
      <div className="dialog-backdrop" aria-hidden="true" onClick={onClose} />
      <div
        ref={panelRef}
        className={cx(
          'dialog',
          size === 'wide' && 'dialog-wide',
          tone === 'danger' && 'is-danger',
          panelClassName,
        )}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descriptionId : undefined}
        tabIndex={-1}
        onKeyDown={handleKeyDown}
      >
        <div className="dialog-head">
          <h2 className={cx('dialog-title', tone === 'danger' && 'is-danger')} id={titleId}>
            {title}
          </h2>
          <IconButton icon="x" label={t('common.closeDialog')} onClick={onClose} />
        </div>
        {description ? (
          <p className="dialog-text" id={descriptionId}>
            {description}
          </p>
        ) : null}
        {children ? <div className="dialog-body">{children}</div> : null}
        {actions ? <div className="dialog-actions">{actions}</div> : null}
      </div>
    </div>
  );
}

/** A danger notice for dialog bodies; uses the shared `.notice` vocabulary. */
export function DialogNotice({
  tone = 'warn',
  icon = 'warn',
  title,
  children,
}: {
  tone?: 'warn' | 'danger';
  icon?: 'warn' | 'lock' | 'info';
  title?: string;
  children: ReactNode;
}) {
  return (
    <div className={cx('notice', tone === 'danger' && 'is-danger', tone === 'warn' && 'is-warn')}>
      <Icon name={icon} />
      <div className="notice-copy">
        {title ? <p className="notice-title">{title}</p> : null}
        <div className="notice-text">{children}</div>
      </div>
    </div>
  );
}
