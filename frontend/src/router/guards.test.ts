import { describe, expect, it } from 'vitest';
import { consumeReturnPath, rememberReturnPath, resetReturnPath, resolveGuard } from './guards';
import { matchRoute } from './router';

describe('resolveGuard', () => {
  it('sends an uninitialized deployment to /setup from any other route', () => {
    expect(resolveGuard('setup', { name: 'login' }, false)).toEqual({
      kind: 'redirect',
      to: '/setup',
    });
    expect(resolveGuard('setup', { name: 'hosts' }, false)).toEqual({
      kind: 'redirect',
      to: '/setup',
    });
    expect(resolveGuard('setup', { name: 'setup' }, false)).toEqual({ kind: 'allow' });
  });

  it('sends an authenticated visitor away from the auth routes', () => {
    for (const route of [
      { name: 'login' as const },
      { name: 'setup' as const },
      { name: 'totp' as const },
    ]) {
      expect(resolveGuard('authenticated', route, false)).toEqual({
        kind: 'redirect',
        to: '/',
      });
    }
    expect(resolveGuard('authenticated', { name: 'settings' }, false)).toEqual({ kind: 'allow' });
  });

  it('sends an unauthenticated visitor to /login and remembers the target', () => {
    expect(resolveGuard('unauthenticated', { name: 'hosts' }, false)).toEqual({
      kind: 'redirect',
      to: '/login',
      rememberTarget: true,
    });
    expect(
      resolveGuard('unauthenticated', { name: 'host', hostId: '3', view: 'files' }, false),
    ).toEqual({ kind: 'redirect', to: '/login', rememberTarget: true });
    expect(resolveGuard('unauthenticated', { name: 'not-found' }, false)).toEqual({
      kind: 'redirect',
      to: '/login',
      rememberTarget: true,
    });
  });

  it('only allows /totp while an MFA challenge is pending', () => {
    expect(resolveGuard('unauthenticated', { name: 'totp' }, true)).toEqual({ kind: 'allow' });
    expect(resolveGuard('unauthenticated', { name: 'totp' }, false)).toEqual({
      kind: 'redirect',
      to: '/login',
      rememberTarget: false,
    });
  });

  it('keeps an unauthenticated visitor on /login and off /setup', () => {
    expect(resolveGuard('unauthenticated', { name: 'login' }, false)).toEqual({ kind: 'allow' });
    expect(resolveGuard('unauthenticated', { name: 'setup' }, false)).toEqual({
      kind: 'redirect',
      to: '/login',
    });
  });
});

describe('return path memory', () => {
  it('remembers an in-app path once and ignores auth paths', () => {
    resetReturnPath();
    rememberReturnPath('/login');
    rememberReturnPath('/setup');
    expect(consumeReturnPath()).toBeNull();

    rememberReturnPath('/hosts/3/files');
    expect(consumeReturnPath()).toBe('/hosts/3/files');
    expect(consumeReturnPath()).toBeNull();
  });
});

describe('matchRoute', () => {
  it('matches the documented paths and tolerates trailing slashes', () => {
    expect(matchRoute('/')).toEqual({ name: 'hosts' });
    expect(matchRoute('/login/')).toEqual({ name: 'login' });
    expect(matchRoute('/servers')).toEqual({ name: 'servers' });
    expect(matchRoute('/keys?x=1')).toEqual({ name: 'keys' });
    expect(matchRoute('/audit')).toEqual({ name: 'audit' });
    expect(matchRoute('/settings')).toEqual({ name: 'settings' });
    expect(matchRoute('/quick')).toEqual({ name: 'quick' });
    expect(matchRoute('/quick/')).toEqual({ name: 'quick' });
    expect(matchRoute('/hosts/12')).toEqual({ name: 'host', hostId: '12', view: 'terminal' });
    expect(matchRoute('/hosts/12/files')).toEqual({ name: 'host', hostId: '12', view: 'files' });
    expect(matchRoute('/hosts/12/monitor')).toEqual({
      name: 'host',
      hostId: '12',
      view: 'monitor',
    });
  });

  it('returns not-found for unknown paths and unsupported host views', () => {
    expect(matchRoute('/nope')).toEqual({ name: 'not-found' });
    expect(matchRoute('/hosts/12/unknown')).toEqual({ name: 'not-found' });
    expect(matchRoute('/hosts')).toEqual({ name: 'not-found' });
    expect(matchRoute('/hosts/')).toEqual({ name: 'not-found' });
  });
});
