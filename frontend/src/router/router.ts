import { useSyncExternalStore } from 'react';

export interface RouterValue {
  path: string;
  navigate: (to: string, options?: { replace?: boolean }) => void;
}

const listeners = new Set<() => void>();

function notify(): void {
  for (const listener of listeners) {
    listener();
  }
}

export function currentPath(): string {
  return window.location.pathname + window.location.search;
}

export function navigate(to: string, options: { replace?: boolean } = {}): void {
  // The app never uses hash routing, so anything that is not an in-app
  // absolute path is rejected rather than opening an arbitrary URL.
  if (!to.startsWith('/') || to.startsWith('//')) {
    return;
  }
  if (options.replace) {
    window.history.replaceState(null, '', to);
  } else {
    window.history.pushState(null, '', to);
  }
  notify();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const onPopState = () => notify();
  window.addEventListener('popstate', onPopState);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('popstate', onPopState);
  };
}

export function useRouter(): RouterValue {
  const path = useSyncExternalStore(subscribe, currentPath, () => '/');
  return { path, navigate };
}

/**
 * Parses `/hosts/12/files` into a route. Query strings are ignored for route
 * matching but are still available through the browser URL when needed.
 */
export type Route =
  | { name: 'login' }
  | { name: 'setup' }
  | { name: 'totp' }
  | { name: 'hosts' }
  | { name: 'servers' }
  | { name: 'keys' }
  | { name: 'audit' }
  | { name: 'settings' }
  | { name: 'quick' }
  | { name: 'host'; hostId: string; view: 'terminal' | 'files' | 'monitor' }
  | { name: 'not-found' };

export function matchRoute(rawPath: string): Route {
  const pathname = rawPath.split('?')[0]?.replace(/\/+$/, '') || '/';
  switch (pathname) {
    case '/':
      return { name: 'hosts' };
    case '/login':
      return { name: 'login' };
    case '/setup':
      return { name: 'setup' };
    case '/totp':
      return { name: 'totp' };
    case '/servers':
      return { name: 'servers' };
    case '/keys':
      return { name: 'keys' };
    case '/audit':
      return { name: 'audit' };
    case '/settings':
      return { name: 'settings' };
    case '/quick':
      return { name: 'quick' };
    default:
      break;
  }

  const hostMatch = /^\/hosts\/([^/]+)(?:\/(terminal|files|monitor))?$/.exec(pathname);
  if (hostMatch) {
    const hostId = decodeURIComponent(hostMatch[1] ?? '');
    const view = (hostMatch[2] as 'terminal' | 'files' | 'monitor' | undefined) ?? 'terminal';
    return { name: 'host', hostId, view };
  }

  return { name: 'not-found' };
}

export const AUTH_ROUTES: ReadonlySet<Route['name']> = new Set(['login', 'setup', 'totp']);
