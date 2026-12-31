import type { ReactNode } from 'react';

interface ViewToolbarProps {
  title?: ReactNode;
  meta?: ReactNode;
  actions?: ReactNode;
}

export function ViewToolbar({ title, meta, actions }: ViewToolbarProps) {
  return (
    <div className="view-toolbar">
      <div className="view-toolbar-heading">
        {title ? <h2 className="view-title">{title}</h2> : null}
        {meta ? <p className="view-meta">{meta}</p> : null}
      </div>
      {actions ? <div className="toolbar-actions">{actions}</div> : null}
    </div>
  );
}
