import { vi } from 'vitest';
import type { AuthSession, Host, HostGroup, TerminalSession, User } from '../api/types';

export function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export function emptyResponse(status: number): Response {
  return new Response(null, { status });
}

export const user: User = {
  id: 1,
  username: 'admin',
  totp_enabled: false,
  created_at: '2026-03-01T12:00:00Z',
  password_changed_at: '2026-03-01T12:00:00Z',
};

export const session: AuthSession = {
  user,
  csrf_token: 'csrf-token-123',
  session: {
    id: '0123456789abcdef0123456789abcdef',
    created_at: '2026-03-01T12:00:00Z',
    expires_at: '2026-03-08T12:00:00Z',
  },
};

export function makeHost(overrides: Partial<Host> = {}): Host {
  return {
    id: 1,
    name: 'atlas',
    group_id: 1,
    sort_order: 0,
    color: '',
    icon: '',
    notes: '',
    address: 'atlas.lan',
    port: 22,
    username: 'teemo',
    term: 'xterm-256color',
    env: {},
    auth_type: 'private_key',
    credential: { password: false, private_key: true, passphrase: false },
    jump_host_id: null,
    proxy: { type: 'none', host: '', port: 0, username: '', has_password: false },
    last_probe: { ok: true, latency_ms: 12, checked_at: '2026-03-01T12:00:00Z' },
    host_key: null,
    created_at: '2026-03-01T12:00:00Z',
    updated_at: '2026-03-01T12:00:00Z',
    ...overrides,
  };
}

export function makeGroup(overrides: Partial<HostGroup> = {}): HostGroup {
  return {
    id: 1,
    name: 'Home',
    sort_order: 0,
    created_at: '2026-03-01T12:00:00Z',
    updated_at: '2026-03-01T12:00:00Z',
    ...overrides,
  };
}

export function makeTerminalSession(overrides: Partial<TerminalSession> = {}): TerminalSession {
  const id = overrides.id ?? '8f2a0c4b9d1e4f60a7b3c2d1e0f9a8b7';
  return {
    id,
    title: 'atlas',
    host_id: 1,
    host_name: 'atlas',
    address: 'atlas.lan',
    port: 22,
    username: 'teemo',
    term: 'xterm-256color',
    cols: 80,
    rows: 24,
    state: 'running',
    attached: false,
    ws_url: `/api/v1/terminal/sessions/${id}/ws`,
    created_at: '2026-03-01T12:00:00Z',
    updated_at: '2026-03-01T12:00:05Z',
    attached_at: null,
    ended_at: null,
    ...overrides,
  };
}

export type RouteHandler = (input: RequestInfo | URL, init?: RequestInit) => Response | Promise<Response>;
export type RouteTable = Record<string, RouteHandler>;

export interface FetchCall {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: string | undefined;
}

/**
 * Installs a fetch stub keyed by "METHOD /path". Each handler can be replaced
 * per test; every call is recorded so headers, bodies and ordering can be
 * asserted without a real backend.
 */
export function mockApi(routes: RouteTable) {
  const calls: FetchCall[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = (init?.method ?? 'GET').toUpperCase();
    const rawHeaders = (init?.headers ?? {}) as Record<string, string>;
    calls.push({
      url,
      method,
      headers: rawHeaders,
      body: typeof init?.body === 'string' ? init.body : undefined,
    });
    const key = `${method} ${url}`;
    const handler = routes[key];
    if (!handler) {
      throw new Error(`Unhandled fetch in test: ${key}`);
    }
    return handler(input, init);
  });
  vi.stubGlobal('fetch', fetchMock);
  return { calls, fetchMock };
}

export interface SftpFixture {
  path: string;
  parent: string;
  home: string;
  entries: Array<{
    name: string;
    path: string;
    type: 'file' | 'directory' | 'symlink' | 'other';
    size: number;
    mode: string;
    modified_at: string;
    link_target?: string;
  }>;
  truncated?: boolean;
}

/** A directory-listing response for the SFTP list endpoint. */
export function sftpList(fixture: SftpFixture): Response {
  return jsonResponse(200, {
    path: fixture.path,
    parent: fixture.parent,
    home: fixture.home,
    entries: fixture.entries,
    truncated: fixture.truncated ?? false,
  });
}

export const requests = {
  status: (initialized = true, setupTokenRequired = false) =>
    jsonResponse(200, { initialized, setup_token_required: setupTokenRequired }),
  me: () => jsonResponse(200, session),
  meUnauthenticated: () =>
    jsonResponse(401, {
      error: { code: 'unauthenticated', message: 'Authentication is required.' },
    }),
  hosts: (hosts: Host[] = []) => jsonResponse(200, { hosts }),
  terminalSessions: (sessions: TerminalSession[] = []) =>
    jsonResponse(200, { sessions }),
  groups: (groups: HostGroup[] = []) => jsonResponse(200, { groups }),
  login: () =>
    jsonResponse(200, {
      mfa_required: false,
      user,
      csrf_token: session.csrf_token,
      session: session.session,
    }),
  mfa: () =>
    jsonResponse(200, {
      mfa_required: true,
      challenge_token: 'challenge-token-abc',
      challenge_expires_at: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
    }),
};
