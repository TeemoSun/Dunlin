import type { AnchorHTMLAttributes, MouseEvent } from 'react';
import { navigate } from '../router/router';

interface LinkProps extends Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href'> {
  to: string;
  replace?: boolean;
}

/**
 * In-app link. Plain left clicks stay inside the SPA; modified clicks and
 * middle clicks keep the browser's native behaviour (new tab, copy link) so
 * deep links remain useful.
 */
export function Link({ to, replace = false, onClick, target, ...props }: LinkProps) {
  function handleClick(event: MouseEvent<HTMLAnchorElement>) {
    onClick?.(event);
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey ||
      target === '_blank'
    ) {
      return;
    }
    event.preventDefault();
    navigate(to, { replace });
  }

  return <a href={to} target={target} onClick={handleClick} {...props} />;
}
