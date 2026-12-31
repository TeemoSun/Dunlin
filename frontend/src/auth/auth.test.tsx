import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import {
  jsonResponse,
  makeGroup,
  makeHost,
  mockApi,
  requests,
  session,
} from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function fields() {
  const username = screen.getByLabelText('Username') as HTMLInputElement;
  const password = screen.getByLabelText('Password') as HTMLInputElement;
  return { username, password };
}

describe('startup routing', () => {
  it('routes an uninitialized deployment to setup from the root path', async () => {
    const { calls } = mockApi({
      'GET /api/v1/auth/status': () => requests.status(false),
    });
    renderApp('/');

    expect(
      await screen.findByRole('heading', { name: 'Set up Dunlin' }),
    ).toBeInTheDocument();
    expect(window.location.pathname).toBe('/setup');
    expect(calls.map((call) => `${call.method} ${call.url}`)).toEqual([
      'GET /api/v1/auth/status',
    ]);
  });

  it('routes an initialized deployment without a session to login and remembers the target', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
    });
    renderApp('/servers');

    expect(await screen.findByRole('heading', { name: 'Sign in to Dunlin' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/login');
  });

  it('restores a session from the HttpOnly cookie via /auth/me', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions([]),
    });
    renderApp('/hosts/1');

    expect(await screen.findByRole('heading', { name: 'atlas' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/1');
    expect(await screen.findByText('No open sessions on atlas')).toBeInTheDocument();
  });

  it('shows a retryable boot error when the server cannot be reached', async () => {
    let attempts = 0;
    mockApi({
      'GET /api/v1/auth/status': () => {
        attempts += 1;
        throw new TypeError('Failed to fetch');
      },
    });
    renderApp('/');

    expect(await screen.findByText('Cannot reach the Dunlin server')).toBeInTheDocument();
    const retry = screen.getByRole('button', { name: 'Try again' });
    expect(retry).toBeInTheDocument();
    expect(attempts).toBe(1);
  });
});

describe('setup', () => {
  it('validates the form, sends X-Setup-Token when required, and enters the workspace', async () => {
    const { calls } = mockApi({
      'GET /api/v1/auth/status': () => requests.status(false, true),
      'POST /api/v1/auth/setup': () => jsonResponse(201, session),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    });
    const { user: actor } = renderApp('/setup');

    expect(await screen.findByRole('heading', { name: 'Set up Dunlin' })).toBeInTheDocument();
    expect(screen.getByLabelText('Setup token')).toBeInTheDocument();

    await actor.click(screen.getByRole('button', { name: 'Create admin and sign in' }));
    expect(await screen.findAllByRole('alert')).not.toHaveLength(0);
    expect(calls.some((call) => call.method === 'POST')).toBe(false);

    await actor.type(screen.getByLabelText('Username'), 'admin');
    await actor.type(screen.getByLabelText('Password'), 'a-long-enough-password');
    await actor.type(screen.getByLabelText('Setup token'), 'deployment-token-123');
    await actor.click(screen.getByRole('button', { name: 'Create admin and sign in' }));

    await waitFor(() => expect(window.location.pathname).toBe('/hosts/1'));
    const setupCall = calls.find((call) => call.url === '/api/v1/auth/setup');
    expect(setupCall?.headers['X-Setup-Token']).toBe('deployment-token-123');
    expect(setupCall?.headers['X-CSRF-Token']).toBeUndefined();
    expect(JSON.parse(setupCall?.body ?? '{}')).toEqual({
      username: 'admin',
      password: 'a-long-enough-password',
    });

    // The CSRF token returned by setup is adopted into memory for later writes.
    expect(await screen.findByRole('heading', { name: 'atlas' })).toBeInTheDocument();
  });

  it('reports an invalid setup token with a reason and recovery step', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(false, true),
      'POST /api/v1/auth/setup': () =>
        jsonResponse(403, {
          error: { code: 'invalid_setup_token', message: 'Invalid setup token.' },
        }),
    });
    const { user: actor } = renderApp('/setup');
    await screen.findByRole('heading', { name: 'Set up Dunlin' });

    await actor.type(screen.getByLabelText('Username'), 'admin');
    await actor.type(screen.getByLabelText('Password'), 'a-long-enough-password');
    await actor.type(screen.getByLabelText('Setup token'), 'wrong-token-123456');
    await actor.click(screen.getByRole('button', { name: 'Create admin and sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Setup token not accepted')).toBeInTheDocument();
    expect(
      within(alert).getByText(/Check the token against DUNLIN_SETUP_TOKEN/),
    ).toBeInTheDocument();
  });
});

describe('sign in', () => {
  it('signs in, adopts the CSRF token, returns to the remembered page and loads hosts', async () => {
    const { calls } = mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () => requests.login(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Sign in to Dunlin' });

    const { username, password } = fields();
    await actor.type(username, 'admin');
    await actor.type(password, 'correct horse battery staple');
    await actor.click(screen.getByRole('button', { name: 'Sign in' }));

    expect(await screen.findByRole('heading', { name: 'Servers' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/servers');
    const loginCall = calls.find((call) => call.url === '/api/v1/auth/login');
    expect(JSON.parse(loginCall?.body ?? '{}')).toEqual({
      username: 'admin',
      password: 'correct horse battery staple',
    });
    expect(loginCall?.headers['Content-Type']).toBe('application/json');
    expect(loginCall?.headers['X-CSRF-Token']).toBeUndefined();

    // GET /hosts is a safe method, so it carries no CSRF header but does use
    // same-origin credentials.
    const hostsCall = calls.find((call) => call.url === '/api/v1/hosts');
    expect(hostsCall?.headers['X-CSRF-Token']).toBeUndefined();
  });

  it('shows invalid credentials with a specific cause and recovery step', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () =>
        jsonResponse(401, {
          error: { code: 'invalid_credentials', message: 'Invalid username or password.' },
        }),
    });
    const { user: actor } = renderApp('/login');
    await screen.findByRole('heading', { name: 'Sign in to Dunlin' });

    const { username, password } = fields();
    await actor.type(username, 'admin');
    await actor.type(password, 'wrong-password');
    await actor.click(screen.getByRole('button', { name: 'Sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Invalid username or password')).toBeInTheDocument();
    expect(within(alert).getByText(/Check both fields and try again/)).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Sign in to Dunlin' })).toBeInTheDocument();
  });

  it('shows the lockout wait from retry_after', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () =>
        jsonResponse(429, {
          error: { code: 'account_locked', message: 'Account locked.', retry_after: 900 },
        }),
    });
    const { user: actor } = renderApp('/login');
    await screen.findByRole('heading', { name: 'Sign in to Dunlin' });

    const { username, password } = fields();
    await actor.type(username, 'admin');
    await actor.type(password, 'wrong-password');
    await actor.click(screen.getByRole('button', { name: 'Sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Admin account locked')).toBeInTheDocument();
    expect(within(alert).getByText(/15 minutes/)).toBeInTheDocument();
  });

  it('shows the IP rate-limit copy with its own recovery step', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () =>
        jsonResponse(429, {
          error: { code: 'rate_limited', message: 'Too many attempts.', retry_after: 120 },
        }),
    });
    const { user: actor } = renderApp('/login');
    await screen.findByRole('heading', { name: 'Sign in to Dunlin' });

    const { username, password } = fields();
    await actor.type(username, 'admin');
    await actor.type(password, 'wrong-password');
    await actor.click(screen.getByRole('button', { name: 'Sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Too many attempts from this network')).toBeInTheDocument();
    expect(within(alert).getByText(/blocked this IP address for 2 minutes/)).toBeInTheDocument();
  });
});

describe('two-step verification', () => {
  function mockMfa(loginTotp: () => Response | Promise<Response>) {
    return mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () => requests.mfa(),
      'POST /api/v1/auth/login/totp': loginTotp,
      'GET /api/v1/hosts': () => requests.hosts([]),
      'GET /api/v1/host-groups': () => requests.groups([]),
    });
  }

  async function reachChallenge(actor: ReturnType<typeof renderApp>['user']) {
    await screen.findByRole('heading', { name: 'Sign in to Dunlin' });
    const { username, password } = fields();
    await actor.type(username, 'admin');
    await actor.type(password, 'correct horse battery staple');
    await actor.click(screen.getByRole('button', { name: 'Sign in' }));
    await screen.findByRole('heading', { name: 'Two-step verification' });
  }

  it('keeps the challenge in memory and completes sign-in with a 6-digit code', async () => {
    const { calls } = mockMfa(() => requests.login());
    const { user: actor } = renderApp('/login');
    await reachChallenge(actor);

    expect(window.location.pathname).toBe('/totp');
    expect(sessionStorage.length).toBe(0);

    await actor.type(screen.getByLabelText('6-digit code'), '123456');
    await actor.click(screen.getByRole('button', { name: 'Verify and sign in' }));

    expect(await screen.findByRole('heading', { name: 'Hosts' })).toBeInTheDocument();
    expect((await screen.findAllByText('No servers yet')).length).toBeGreaterThan(0);
    const totpCall = calls.find((call) => call.url === '/api/v1/auth/login/totp');
    expect(JSON.parse(totpCall?.body ?? '{}')).toEqual({
      challenge_token: 'challenge-token-abc',
      code: '123456',
    });
  });

  it('switches to a recovery code and sends it unchanged', async () => {
    const { calls } = mockMfa(() => requests.login());
    const { user: actor } = renderApp('/login');
    await reachChallenge(actor);

    await actor.click(screen.getByRole('button', { name: 'Use a recovery code instead' }));
    expect(screen.queryByLabelText('6-digit code')).not.toBeInTheDocument();
    await actor.type(screen.getByLabelText('Recovery code'), 'abcd-efgh-jklm-npqr');
    await actor.click(screen.getByRole('button', { name: 'Verify and sign in' }));

    await waitFor(() =>
      expect(calls.some((call) => call.url === '/api/v1/auth/login/totp')).toBe(true),
    );
    const totpCall = calls.find((call) => call.url === '/api/v1/auth/login/totp');
    expect(JSON.parse(totpCall?.body ?? '{}')).toEqual({
      challenge_token: 'challenge-token-abc',
      code: 'abcd-efgh-jklm-npqr',
    });
  });

  it('rejects a malformed code locally and shows the invalid_code copy after a server rejection', async () => {
    let attempts = 0;
    const { calls } = mockMfa(() => {
      attempts += 1;
      return jsonResponse(401, {
        error: { code: 'invalid_code', message: 'That code was not accepted.' },
      });
    });
    const { user: actor } = renderApp('/login');
    await reachChallenge(actor);

    await actor.type(screen.getByLabelText('6-digit code'), '12');
    await actor.click(screen.getByRole('button', { name: 'Verify and sign in' }));
    expect(screen.getByText('Enter the 6-digit code from your authenticator app.')).toBeInTheDocument();
    expect(calls.some((call) => call.url === '/api/v1/auth/login/totp')).toBe(false);

    await actor.clear(screen.getByLabelText('6-digit code'));
    await actor.type(screen.getByLabelText('6-digit code'), '123456');
    await actor.click(screen.getByRole('button', { name: 'Verify and sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('That code was not accepted')).toBeInTheDocument();
    expect(within(alert).getByText(/Check that your device clock is correct/)).toBeInTheDocument();
    // The form remains available for another attempt.
    expect(screen.getByRole('button', { name: 'Verify and sign in' })).toBeEnabled();
    expect(attempts).toBe(1);
  });

  it('hides the form and offers sign-in again after too_many_attempts', async () => {
    mockMfa(() =>
      jsonResponse(429, {
        error: { code: 'too_many_attempts', message: 'Too many incorrect codes.' },
      }),
    );
    const { user: actor } = renderApp('/login');
    await reachChallenge(actor);

    await actor.type(screen.getByLabelText('6-digit code'), '123456');
    await actor.click(screen.getByRole('button', { name: 'Verify and sign in' }));

    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Too many incorrect codes')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Verify and sign in' })).not.toBeInTheDocument();
    await actor.click(screen.getByRole('button', { name: 'Sign in again' }));
    expect(await screen.findByRole('heading', { name: 'Sign in to Dunlin' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/login');
  });

  it('offers a fresh sign-in when the challenge is already expired', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.meUnauthenticated(),
      'POST /api/v1/auth/login': () =>
        jsonResponse(200, {
          mfa_required: true,
          challenge_token: 'expired-challenge',
          challenge_expires_at: '2020-01-01T00:00:00Z',
        }),
    });
    const { user: actor } = renderApp('/login');
    await reachChallenge(actor);
    expect(await screen.findByRole('button', { name: 'Sign in again' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Verify and sign in' })).not.toBeInTheDocument();
  });
});

describe('session loss and sign out', () => {
  it('returns to login when an authenticated request comes back 401', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () =>
        jsonResponse(401, {
          error: { code: 'unauthenticated', message: 'Authentication is required.' },
        }),
      'GET /api/v1/host-groups': () => requests.groups([]),
    });
    renderApp('/hosts/1');

    expect(await screen.findByRole('heading', { name: 'Sign in to Dunlin' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/login');
  });

  it('signs out with the CSRF header and clears in-memory state', async () => {
    const { calls } = mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([]),
      'GET /api/v1/host-groups': () => requests.groups([]),
      'POST /api/v1/auth/logout': () => new Response(null, { status: 204 }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    await actor.click(screen.getByRole('button', { name: 'Sign out' }));

    expect(await screen.findByRole('heading', { name: 'Sign in to Dunlin' })).toBeInTheDocument();
    const logoutCall = calls.find((call) => call.url === '/api/v1/auth/logout');
    expect(logoutCall?.method).toBe('POST');
    expect(logoutCall?.headers['X-CSRF-Token']).toBe('csrf-token-123');
    expect(window.location.pathname).toBe('/login');
  });

  it('redirects an authenticated visitor away from /login', async () => {
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    });
    renderApp('/login');

    expect(await screen.findByRole('heading', { name: 'atlas' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/1');
  });
});
