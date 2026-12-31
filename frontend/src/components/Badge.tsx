import type { ReactNode } from 'react';
import { cx } from '../lib/cx';

type Tone = 'neutral' | 'success' | 'warn' | 'danger';

interface BadgeProps {
  tone?: Tone;
  children: ReactNode;
  className?: string;
}

export function Badge({ tone = 'neutral', children, className }: BadgeProps) {
  return <span className={cx('badge', `is-${tone}`, className)}>{children}</span>;
}
