import type { ReactNode } from 'react';
import { cx } from '../lib/cx';

interface PanelProps {
  title?: ReactNode;
  meta?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}

export function Panel({ title, meta, children, className, bodyClassName }: PanelProps) {
  return (
    <section className={cx('panel', className)}>
      {title || meta ? (
        <div className="panel-head">
          {title ? <h2 className="panel-title">{title}</h2> : <span />}
          {meta ? <span className="panel-meta">{meta}</span> : null}
        </div>
      ) : null}
      <div className={cx('panel-body', bodyClassName)}>{children}</div>
    </section>
  );
}
