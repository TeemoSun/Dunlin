import { cx } from '../lib/cx';

export type StatusTone = 'online' | 'offline' | 'unknown' | 'warn';

interface StatusDotProps {
  tone: StatusTone;
  className?: string;
}

export function StatusDot({ tone, className }: StatusDotProps) {
  return (
    <span
      className={cx('status-dot', tone !== 'unknown' && `is-${tone}`, className)}
      aria-hidden="true"
    />
  );
}
