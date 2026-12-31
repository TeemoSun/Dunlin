import { cx } from '../lib/cx';

interface SpinnerProps {
  className?: string;
  size?: number;
}

/**
 * A quiet activity glyph. It inherits currentColor and has no label of its
 * own; pair it with visible status text (or a visually hidden one) so the
 * condition is announced.
 */
export function Spinner({ className, size = 16 }: SpinnerProps) {
  return (
    <svg
      className={cx('spinner', className)}
      viewBox="0 0 24 24"
      width={size}
      height={size}
      aria-hidden="true"
      focusable="false"
    >
      <circle cx="12" cy="12" r="8.5" fill="none" stroke="currentColor" strokeOpacity="0.22" strokeWidth="2" />
      <path d="M20.5 12a8.5 8.5 0 0 0-8.5-8.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    </svg>
  );
}
