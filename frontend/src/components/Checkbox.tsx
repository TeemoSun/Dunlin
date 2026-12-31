import { useId, type InputHTMLAttributes } from 'react';
import { cx } from '../lib/cx';

interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'id' | 'type'> {
  label: string;
  description?: string;
  /** Adds the compact permission-row treatment used by the API-key form. */
  variant?: 'default' | 'permission';
}

/**
 * Labelled checkbox. The native input keeps keyboard and assistive-technology
 * behaviour; the label wraps the visible name and optional description and
 * receives focus styling through the adjacent input.
 */
export function Checkbox({
  label,
  description,
  variant = 'default',
  className,
  ...props
}: CheckboxProps) {
  const id = useId();
  const descriptionId = description ? `${id}-description` : undefined;
  return (
    <label
      className={cx(
        'checkbox',
        variant === 'permission' && 'permission',
        className,
      )}
      htmlFor={id}
    >
      <input
        id={id}
        type="checkbox"
        className="checkbox-input"
        aria-label={label}
        aria-describedby={descriptionId}
        {...props}
      />
      <span className="checkbox-copy">
        <span className={cx('checkbox-name', variant === 'permission' && 'permission-name')}>
          {label}
        </span>
        {description ? (
          <span
            className={cx('checkbox-desc', variant === 'permission' && 'permission-desc')}
            id={descriptionId}
          >
            {description}
          </span>
        ) : null}
      </span>
    </label>
  );
}
