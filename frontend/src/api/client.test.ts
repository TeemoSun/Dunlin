import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, apiRequest, getCsrfToken, setCsrfToken, setUnauthorizedHandler } from './client';
import { jsonResponse } from '../test/fixtures';

describe('apiRequest', () => {
  afterEach(() => {
    setCsrfToken(null);
    setUnauthorizedHandler(null);
    vi.unstubAllGlobals();
  });

  it('prefixes /api/v1, sends JSON, and uses same-origin credentials', async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, { ok: true }));
    vi.stubGlobal('fetch', fetchMock);

    const result = await apiRequest<{ ok: boolean }>('/hosts', {
      method: 'POST',
      body: { name: 'atlas' },
    });

    expect(result).toEqual({ ok: true });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/hosts');
    expect(init.method).toBe('POST');
    expect(init.credentials).toBe('same-origin');
    expect(init.body).toBe('{"name":"atlas"}');
    expect(init.headers).toMatchObject({
      Accept: 'application/json',
      'Content-Type': 'application/json',
    });
  });

  it('adds X-CSRF-Token to unsafe methods once a token is known', async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, {}));
    vi.stubGlobal('fetch', fetchMock);
    setCsrfToken('token-abc');

    await apiRequest('/hosts', { method: 'DELETE' });
    await apiRequest('/hosts', { method: 'PUT', body: {} });
    await apiRequest('/hosts');

    const calls = fetchMock.mock.calls as unknown as Array<[string, RequestInit]>;
    expect((calls[0]?.[1].headers as Record<string, string>)['X-CSRF-Token']).toBe('token-abc');
    expect((calls[1]?.[1].headers as Record<string, string>)['X-CSRF-Token']).toBe('token-abc');
    expect((calls[2]?.[1].headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined();
    expect(getCsrfToken()).toBe('token-abc');
  });

  it('never persists the CSRF token to browser storage', async () => {
    const fetchMock = vi.fn(async () => jsonResponse(200, {}));
    vi.stubGlobal('fetch', fetchMock);
    setCsrfToken('token-memory-only');
    await apiRequest('/hosts', { method: 'POST', body: {} });

    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });

  it('parses the error envelope and exposes code, message and retry_after', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse(429, {
          error: {
            code: 'account_locked',
            message: 'Account locked.',
            retry_after: 900,
          },
        }),
      ),
    );

    const error = await apiRequest('/auth/login', { method: 'POST', body: {} }).catch(
      (caught: unknown) => caught,
    );

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      status: 429,
      code: 'account_locked',
      message: 'Account locked.',
      retryAfter: 900,
    });
  });

  it('falls back to a generic code when the error body is not the documented envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('<html>bad gateway</html>', { status: 502 })),
    );

    const error = await apiRequest('/hosts').catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 502, code: 'unexpected' });
  });

  it('reports 401 to the session handler, except when the caller opts out', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse(401, { error: { code: 'unauthenticated', message: 'Authentication is required.' } }),
      ),
    );
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);

    await expect(apiRequest('/hosts')).rejects.toMatchObject({ status: 401 });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);

    await expect(apiRequest('/auth/me', { unauthorized: 'ignore' })).rejects.toMatchObject({
      status: 401,
    });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it('does not call the session handler for a 403 CSRF failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse(403, { error: { code: 'csrf_failed', message: 'Missing or invalid CSRF token.' } }),
      ),
    );
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);

    await expect(apiRequest('/hosts', { method: 'POST', body: {} })).rejects.toMatchObject({
      code: 'csrf_failed',
    });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it('maps a network failure to a network_error ApiError', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('Failed to fetch');
      }),
    );

    const error = await apiRequest('/hosts').catch((caught: unknown) => caught);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 0, code: 'network_error' });
  });

  it('returns undefined for 204 responses without parsing a body', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 204 })));
    await expect(apiRequest('/auth/logout', { method: 'POST' })).resolves.toBeUndefined();
  });
});
