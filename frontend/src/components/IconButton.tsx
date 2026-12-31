import type { ComponentPropsWithRef } from 'react';
import { cx } from '../lib/cx';
import { Icon, type IconName } from './Icon';

interface IconButtonProps extends Omit<ComponentPropsWithRef<'button'>, 'aria-label'> {
  icon: IconName;
  label: string;
  tone?: 'default' | 'rail';
  pressed?: boolean;
}

export function IconButton({
  icon,
  label,
  tone = 'default',
  pressed,
  className,
  type = 'button',
  ...props
}: IconButtonProps) {
  return (
    <button
      type={type}
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      className={cx('icon-button', tone === 'rail' && 'rail-icon-button', className)}
      {...props}
    >
      <Icon name={icon} />
    </button>
  );
}
