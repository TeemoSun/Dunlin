import { beforeEach, describe, expect, it } from 'vitest';
import { getCsrfToken, setCsrfToken } from './client';
import * as api from './endpoints';
import { jsonResponse, mockApi } from '../test/fixtures';

const HOST_INPUT = {
  name: 'atlas',
  group_id: null,
  sort_order: 0,
  color: '',
  icon: '',
  notes: '',
  address: 'atlas.lan',
  port: 22,
  username: 'teemo',
  term: 'xterm-256color',
  env: {},
  auth_type: 'password' as const,
  jump_host_id: null,
  proxy_type: 'none' as const,
  proxy_host: '',
  proxy_port: 0,
  proxy_username: '',
};

describe('management endpoint wrappers', () => {
  beforeEach(() => {
    setCsrfToken(null);
  });

  it('calls host CRUD with the documented methods and bodies', async () => {
    const { calls } = mockApi({
      'GET /api/v1/hosts/7': () => jsonResponse(200, { id: 7 }),
      'POST /api/v1/hosts': () => jsonResponse(201, { id: 8 }),
      'PUT /api/v1/hosts/7': () => jsonResponse(200, { id: 7 }),
      'DELETE /api/v1/hosts/7': () => new Response(null, { status: 204 }),
    });
    setCsrfToken('csrf-abc');

    await api.getHost(7);
    await api.createHost(HOST_INPUT);
    await api.updateHost(7, HOST_INPUT);
    await api.deleteHost(7);

    expect(calls.map((call) => `${call.method} ${call.url}`)).toEqual([
      'GET /api/v1/hosts/7',
      'POST /api/v1/hosts',
      'PUT /api/v1/hosts/7',
      'DELETE /api/v1/hosts/7',
    ]);
    expect(calls[1]?.headers['X-CSRF-Token']).toBe('csrf-abc');
    expect(calls[2]?.headers['X-CSRF-Token']).toBe('csrf-abc');
    expect(calls[3]?.headers['X-CSRF-Token']).toBe('csrf-abc');
    // Safe method: no CSRF header.
    expect(calls[0]?.headers['X-CSRF-Token']).toBeUndefined();
    expect(JSON.parse(calls[2]!.body!)).toEqual(HOST_INPUT);
    expect(getCsrfToken()).toBe('csrf-abc');
  });

  it('writes credentials only through the dedicated credential endpoints', async () => {
    const { calls } = mockApi({
      'PUT /api/v1/hosts/3/credential': () => jsonResponse(200, { id: 3 }),
      'DELETE /api/v1/hosts/3/credential': () => jsonResponse(200, { id: 3 }),
      'PUT /api/v1/hosts/3/proxy-credential': () => jsonResponse(200, { id: 3 }),
      'DELETE /api/v1/hosts/3/proxy-credential': () => jsonResponse(200, { id: 3 }),
    });
    setCsrfToken('csrf');

    await api.putHostCredential(3, { auth_type: 'password', password: 'secret' });
    await api.deleteHostCredential(3);
    await api.putHostProxyCredential(3, 'proxy-secret');
    await api.deleteHostProxyCredential(3);

    expect(JSON.parse(calls[0]!.body!)).toEqual({ auth_type: 'password', password: 'secret' });
    expect(JSON.parse(calls[2]!.body!)).toEqual({ password: 'proxy-secret' });
    expect(calls[1]?.method).toBe('DELETE');
    expect(calls[3]?.method).toBe('DELETE');
  });

  it('calls connection test, trust and known-host deletion', async () => {
    const { calls } = mockApi({
      'POST /api/v1/hosts/2/test': () => jsonResponse(200, { ok: true, latency_ms: 12 }),
      'POST /api/v1/known-hosts/trust': () =>
        jsonResponse(200, { known_host: { id: 1 } }),
      'DELETE /api/v1/known-hosts/5': () => new Response(null, { status: 204 }),
    });
    setCsrfToken('csrf');

    const result = await api.testHost(2);
    await api.trustHostKey('pending-token');
    await api.deleteKnownHost(5);

    expect(result.ok).toBe(true);
    expect(calls[0]?.method).toBe('POST');
    expect(calls[0]?.body).toBeUndefined();
    expect(JSON.parse(calls[1]!.body!)).toEqual({ token: 'pending-token' });
    expect(calls[2]?.method).toBe('DELETE');
    expect(calls[2]?.headers['X-CSRF-Token']).toBe('csrf');
  });

  it('calls host group CRUD', async () => {
    const { calls } = mockApi({
      'POST /api/v1/host-groups': () => jsonResponse(201, { id: 1, name: 'Lab' }),
      'PUT /api/v1/host-groups/1': () => jsonResponse(200, { id: 1, name: 'Lab 2' }),
      'DELETE /api/v1/host-groups/1': () => new Response(null, { status: 204 }),
    });
    setCsrfToken('csrf');

    await api.createHostGroup({ name: 'Lab', sort_order: 3 });
    await api.updateHostGroup(1, { name: 'Lab 2', sort_order: 3 });
    await api.deleteHostGroup(1);

    expect(JSON.parse(calls[0]!.body!)).toEqual({ name: 'Lab', sort_order: 3 });
    expect(calls[1]?.method).toBe('PUT');
    expect(calls[2]?.method).toBe('DELETE');
  });

  it('calls API key endpoints and never exposes a key outside creation', async () => {
    const { calls } = mockApi({
      'GET /api/v1/api-keys': () => jsonResponse(200, { api_keys: [] }),
      'POST /api/v1/api-keys': () =>
        jsonResponse(201, { api_key: { id: 1, name: 'agent' }, key: 'dunlin_secret' }),
      'PUT /api/v1/api-keys/1': () => jsonResponse(200, { api_key: { id: 1, name: 'b' } }),
      'POST /api/v1/api-keys/1/revoke': () => jsonResponse(200, { api_key: { id: 1 } }),
    });
    setCsrfToken('csrf');

    await api.listApiKeys();
    const created = await api.createApiKey({
      name: 'agent',
      permissions: {
        hosts: true,
        sessions: false,
        terminal_io: false,
        commands: false,
        sftp: false,
        metrics: false,
        audit: false,
      },
    });
    await api.updateApiKey(1, {
      name: 'b',
      permissions: {
        hosts: false,
        sessions: true,
        terminal_io: false,
        commands: false,
        sftp: false,
        metrics: false,
        audit: false,
      },
    });
    await api.revokeApiKey(1);

    expect(created.key).toBe('dunlin_secret');
    expect(JSON.parse(calls[1]!.body!)).toMatchObject({ name: 'agent' });
    expect(calls[3]?.url).toBe('/api/v1/api-keys/1/revoke');
    expect(calls[3]?.method).toBe('POST');
    expect(calls[3]?.headers['X-CSRF-Token']).toBe('csrf');
  });

  it('builds audit query strings from the documented parameters', async () => {
    const { calls } = mockApi({
      'GET /api/v1/audit-logs': () => jsonResponse(200, { items: [], next_before: null }),
      'GET /api/v1/audit-logs?limit=25&before=100&action=auth.login&outcome=failure': () =>
        jsonResponse(200, { items: [], next_before: null }),
    });

    await api.listAuditEvents();
    await api.listAuditEvents({
      limit: 25,
      before: 100,
      action: 'auth.login',
      outcome: 'failure',
    });

    expect(calls[0]?.url).toBe('/api/v1/audit-logs');
    expect(calls[1]?.url).toBe(
      '/api/v1/audit-logs?limit=25&before=100&action=auth.login&outcome=failure',
    );
    // Safe method: no CSRF header.
    expect(calls[1]?.headers['X-CSRF-Token']).toBeUndefined();
  });

  it('calls account security endpoints', async () => {
    const { calls } = mockApi({
      'POST /api/v1/auth/password': () => jsonResponse(200, { sessions_revoked: 2 }),
      'GET /api/v1/auth/sessions': () => jsonResponse(200, { sessions: [] }),
      'DELETE /api/v1/auth/sessions/abc123': () => new Response(null, { status: 204 }),
      'POST /api/v1/auth/totp/setup': () =>
        jsonResponse(200, { secret: 'S', otpauth_url: 'otpauth://x', issuer: 'Dunlin', account: 'admin' }),
      'POST /api/v1/auth/totp/enable': () =>
        jsonResponse(200, { recovery_codes: ['A'], recovery_codes_remaining: 10 }),
      'POST /api/v1/auth/totp/disable': () => new Response(null, { status: 204 }),
    });
    setCsrfToken('csrf');

    await api.changePassword({ current_password: 'old', new_password: 'new-password-123' });
    await api.listAuthSessions();
    await api.revokeAuthSession('abc123');
    await api.setupTotp('old');
    await api.enableTotp({ password: 'old', code: '123456' });
    await api.disableTotp({ password: 'old', code: '123456' });

    expect(JSON.parse(calls[0]!.body!)).toEqual({
      current_password: 'old',
      new_password: 'new-password-123',
    });
    expect(calls[2]?.url).toBe('/api/v1/auth/sessions/abc123');
    expect(calls[2]?.method).toBe('DELETE');
    expect(JSON.parse(calls[3]!.body!)).toEqual({ password: 'old' });
    expect(JSON.parse(calls[4]!.body!)).toEqual({ password: 'old', code: '123456' });
    expect(calls[5]?.url).toBe('/api/v1/auth/totp/disable');
    expect(calls[5]?.method).toBe('POST');
  });
});
