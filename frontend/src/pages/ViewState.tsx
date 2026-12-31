import type { ReactNode } from 'react';
import { Icon, type IconName } from '../components/Icon';
import { cx } from '../lib/cx';

interface ViewStateProps {
  icon: IconName;
  title: string;
  text?: string;
  note?: string;
  actions?: ReactNode;
  tone?: 'default' | 'danger';
  className?: string;
}

/** The single empty / error / placeholder treatment from DESIGN.md. */
export function ViewState({
  icon,
  title,
  text,
  note,
  actions,
  tone = 'default',
  className,
}: ViewStateProps) {
  return (
    <div className={cx('view-state', tone === 'danger' && 'is-danger', className)}>
      <span className="view-state-mark" aria-hidden="true">
        <Icon name={icon} />
      </span>
      <p className="view-state-title">{title}</p>
      {text ? <p className="view-state-text">{text}</p> : null}
      {actions ? <div className="view-state-actions">{actions}</div> : null}
      {note ? <p className="view-state-note">{note}</p> : null}
    </div>
  );
}
