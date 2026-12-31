import type { Route } from './router';

export type AccessState = 'setup' | 'unauthenticated' | 'authenticated';

export type GuardResult =
  | { kind: 'allow' }
  | { kind: 'redirect'; to: string; rememberTarget?: boolean };

/**
 * Decides whether the current URL may render for the current auth state, and
 * where to send the browser otherwise. Kept free of React and browser APIs so
 * the full state/route matrix can be unit tested.
 */
export function resolveGuard(
  access: AccessState,
  route: Route,
  mfaPending: boolean,
): GuardResult {
  if (access === 'setup') {
    return route.name === 'setup' ? { kind: 'allow' } : { kind: 'redirect', to: '/setup' };
  }

  if (access === 'authenticated') {
    if (route.name === 'login' || route.name === 'setup' || route.name === 'totp') {
      return { kind: 'redirect', to: '/' };
    }
    return { kind: 'allow' };
  }

  // unauthenticated, server already initialized
  if (route.name === 'login') {
    return { kind: 'allow' };
  }
  if (route.name === 'totp') {
    return mfaPending
      ? { kind: 'allow' }
      : { kind: 'redirect', to: '/login', rememberTarget: false };
  }
  if (route.name === 'setup') {
    return { kind: 'redirect', to: '/login' };
  }
  return { kind: 'redirect', to: '/login', rememberTarget: true };
}

// The post-login destination is kept in memory only. Losing it on a reload is
// fine: the user simply lands on the default host workspace.
let returnPath: string | null = null;

export function rememberReturnPath(path: string): void {
  if (path.startsWith('/') && !path.startsWith('/login') && !path.startsWith('/setup')) {
    returnPath = path;
  }
}

export function consumeReturnPath(): string | null {
  const value = returnPath;
  returnPath = null;
  return value;
}

export function resetReturnPath(): void {
  returnPath = null;
}
