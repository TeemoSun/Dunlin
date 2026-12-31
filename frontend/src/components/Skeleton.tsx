import { cx } from '../lib/cx';

interface SkeletonProps {
  /** Visible (and accessible) loading text; never replaced by the bars. */
  label: string;
  rows?: number;
  /** Column count for table-like lists. */
  columns?: number;
  /** Wider/narrower first column (used for the audit log's time column). */
  className?: string;
  /** Ink-toned variant for the terminal frame. */
  tone?: 'default' | 'term' | 'files' | 'monitor';
}

/**
 * I23: one quiet loading placeholder for lists and panels. The bars are
 * decorative; the real loading text is still rendered (visually and to screen
 * readers) inside a `role=status`/`aria-busy` live region so the state is
 * announced exactly as before. No animation runs under reduced-motion, and
 * the reveal is a single restrained 160ms fade rather than per-row motion.
 */
export function Skeleton({ label, rows = 5, columns = 4, className, tone = 'default' }: SkeletonProps) {
  const cells = Math.max(2, Math.min(columns, 5));
  return (
    <div
      className={cx(
        'polish-skeleton-panel',
        tone === 'term' && 'is-term',
        tone === 'files' && 'is-files',
        tone === 'monitor' && 'is-monitor',
        className,
      )}
      role="status"
      aria-busy="true"
      aria-label={label}
    >
      <div className="polish-skeleton-label" aria-hidden="true">
        {label}
      </div>
      <div className="polish-skeleton-rows" aria-hidden="true">
        {Array.from({ length: rows }, (_, rowIndex) => (
          <div
            key={rowIndex}
            className="polish-skeleton-row"
            data-columns={cells}
          >
            {Array.from({ length: cells }, (_, cellIndex) => (
              <span
                key={cellIndex}
                className={cx(
                  'polish-skeleton polish-skeleton-line',
                  cellIndex === 0 && 'is-main',
                  cellIndex > 0 && cellIndex % 2 === 1 && 'is-short',
                  cellIndex > 1 && 'is-tiny',
                )}
              />
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
