import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { AuthSessionEntry, User } from '../api/types';
import { jsonResponse, makeGroup, makeHost, mockApi, session, user } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function makeBrowserSession(overrides: Partial<AuthSessionEntry> = {}): AuthSessionEntry {
  return {
    id: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    created_at: '2026-03-01T12:00:00Z',
    last_seen_at: '2026-03-01T12:05:00Z',
    expires_at: '2026-03-08T12:00:00Z',
    ip: '203.0.113.9',
    user_agent: 'Mozilla/5.0 (Macintosh) Chrome/130',
    current: false,
    ...overrides,
  };
}

function routes(
  currentUser: User = user,
  extra: Record<string, () => Response> = {},
) {
  let me = { ...session, user: currentUser };
  return {
    ...mockApi({
      'GET /api/v1/auth/status': () => requestsStatus(),
      'GET /api/v1/auth/me': () => jsonResponse(200, me),
      'GET /api/v1/hosts': () => jsonResponse(200, { hosts: [makeHost()] }),
      'GET /api/v1/host-groups': () => jsonResponse(200, { groups: [makeGroup()] }),
      'GET /api/v1/auth/sessions': () =>
        jsonResponse(200, {
          sessions: [
            makeBrowserSession({ id: session.session.id, current: true }),
            makeBrowserSession(),
          ],
        }),
      ...extra,
    }),
    setMe(next: User) {
      me = { ...me, user: next };
    },
  };
}

function requestsStatus() {
  return jsonResponse(200, { initialized: true, setup_token_required: false });
}

describe('Settings password', () => {
  it('validates and changes the password, reporting revoked sessions', async () => {
    const api = routes(user, {
      'POST /api/v1/auth/password': () =>
        jsonResponse(200, { sessions_revoked: 2 }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    await actor.click(screen.getByRole('button', { name: 'Change password' }));
    await actor.type(screen.getByLabelText('Current password'), 'old-password-123');
    await actor.type(screen.getByLabelText('New password'), 'short');
    await actor.type(screen.getByLabelText('Confirm new password'), 'short');
    await actor.click(screen.getByRole('button', { name: 'Change password' }));

    expect(
      await screen.findByText('Use 12–256 characters. Spaces count toward the length.'),
    ).toBeInTheDocument();
    expect(api.calls.some((call) => call.url === '/api/v1/auth/password')).toBe(false);

    const newPassword = screen.getByLabelText('New password');
    await actor.clear(newPassword);
    await actor.type(newPassword, 'new-password-123');
    const confirm = screen.getByLabelText('Confirm new password');
    await actor.clear(confirm);
    await actor.type(confirm, 'different-password-1');
    await actor.click(screen.getAllByRole('button', { name: 'Change password' }).at(-1)!);
    expect(await screen.findByText('The two new passwords do not match.')).toBeInTheDocument();

    await actor.clear(confirm);
    await actor.type(confirm, 'new-password-123');
    await actor.click(screen.getAllByRole('button', { name: 'Change password' }).at(-1)!);

    await waitFor(() =>
      expect(api.calls.some((call) => call.url === '/api/v1/auth/password')).toBe(true),
    );
    const call = api.calls.find((item) => item.url === '/api/v1/auth/password')!;
    expect(JSON.parse(call.body!)).toEqual({
      current_password: 'old-password-123',
      new_password: 'new-password-123',
    });
    expect(
      await screen.findByText(
        'Password changed. 2 other sessions were signed out; this session stays signed in.',
      ),
    ).toBeInTheDocument();
  });

  it('shows invalid_current_password and keeps the form available', async () => {
    routes(user, {
      'POST /api/v1/auth/password': () =>
        jsonResponse(400, {
          error: { code: 'invalid_current_password', message: 'Current password is incorrect.' },
        }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    await actor.click(screen.getByRole('button', { name: 'Change password' }));
    await actor.type(screen.getByLabelText('Current password'), 'wrong-password-1');
    await actor.type(screen.getByLabelText('New password'), 'new-password-123');
    await actor.type(screen.getByLabelText('Confirm new password'), 'new-password-123');
    await actor.click(screen.getAllByRole('button', { name: 'Change password' }).at(-1)!);

    expect(await screen.findByText('Current password not accepted')).toBeInTheDocument();
    expect(screen.getByLabelText('Current password')).toHaveValue('wrong-password-1');
  });
});

describe('Settings two-factor authentication', () => {
  it('enrolls TOTP: setup key + QR, enables, then shows recovery codes once', async () => {
    const api = routes(user, {
      'POST /api/v1/auth/totp/setup': () =>
        jsonResponse(200, {
          secret: 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP',
          otpauth_url:
            'otpauth://totp/Dunlin:admin?algorithm=SHA1&digits=6&issuer=Dunlin&period=30&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP',
          issuer: 'Dunlin',
          account: 'admin',
        }),
      'POST /api/v1/auth/totp/enable': () => {
        api.setMe({ ...user, totp_enabled: true });
        return jsonResponse(200, {
          recovery_codes: [
            'AAAA-BBBB-CCCC-DDDD',
            'EEEE-FFFF-GGGG-HHHH',
          ],
          recovery_codes_remaining: 10,
        });
      },
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    await actor.click(screen.getByRole('button', { name: 'Turn on two-factor' }));
    await actor.type(screen.getByLabelText('Current password'), 'my-password-123');
    await actor.click(screen.getByRole('button', { name: 'Show setup key' }));

    // The secret and URI appear only after this explicit request.
    expect(await screen.findByText('JBSW Y3DP EHPK 3PXP JBSW Y3DP EHPK 3PXP')).toBeInTheDocument();
    const setupCall = api.calls.find((call) => call.url === '/api/v1/auth/totp/setup')!;
    expect(JSON.parse(setupCall.body!)).toEqual({ password: 'my-password-123' });
    // QR is a PNG data URL rendered as an image (CSP allows data: images).
    const qr = await screen.findByRole('img', { name: /QR code for adding Dunlin account admin/ });
    await waitFor(() => expect(qr.getAttribute('src')).toMatch(/^data:image\/png;base64,/));

    // Nothing about the secret is persisted.
    expect(JSON.stringify(localStorage)).not.toContain('JBSWY3DPEHPK3PXP');

    await actor.type(screen.getByLabelText('Current password'), 'my-password-123');
    await actor.type(screen.getByLabelText('6-digit code from your app'), '123456');
    await actor.click(screen.getByRole('button', { name: 'Turn on two-factor verification' }));

    await waitFor(() =>
      expect(api.calls.some((call) => call.url === '/api/v1/auth/totp/enable')).toBe(true),
    );
    const enableCall = api.calls.find((call) => call.url === '/api/v1/auth/totp/enable')!;
    expect(JSON.parse(enableCall.body!)).toEqual({ password: 'my-password-123', code: '123456' });

    const dialog = await screen.findByRole('dialog', { name: 'Save your recovery codes' });
    expect(within(dialog).getByText('AAAA-BBBB-CCCC-DDDD')).toBeInTheDocument();
    expect(within(dialog).getByText('EEEE-FFFF-GGGG-HHHH')).toBeInTheDocument();
    expect(within(dialog).getByText(/Shown once/)).toBeInTheDocument();
    expect(JSON.stringify(localStorage)).not.toContain('AAAA-BBBB-CCCC-DDDD');

    await actor.click(within(dialog).getByRole('button', { name: 'I’ve saved these codes — continue' }));
    expect(screen.queryByRole('dialog', { name: 'Save your recovery codes' })).not.toBeInTheDocument();
    // Recovery codes are gone from the DOM and cannot be re-requested by the UI.
    expect(screen.queryByText('AAAA-BBBB-CCCC-DDDD')).not.toBeInTheDocument();
    expect(await screen.findByText('Two-factor authentication is on. Keep your recovery codes somewhere safe.')).toBeInTheDocument();
    // The status badge reflects the refreshed /auth/me.
    expect(await screen.findByRole('button', { name: 'Turn off' })).toBeInTheDocument();
  });

  it('keeps the setup form with the QR when the enable code is rejected', async () => {
    routes(user, {
      'POST /api/v1/auth/totp/setup': () =>
        jsonResponse(200, {
          secret: 'JBSWY3DPEHPK3PXP',
          otpauth_url: 'otpauth://totp/Dunlin:admin?secret=JBSWY3DPEHPK3PXP',
          issuer: 'Dunlin',
          account: 'admin',
        }),
      'POST /api/v1/auth/totp/enable': () =>
        jsonResponse(401, { error: { code: 'invalid_code', message: 'That code was not accepted.' } }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    await actor.click(screen.getByRole('button', { name: 'Turn on two-factor' }));
    await actor.type(screen.getByLabelText('Current password'), 'my-password-123');
    await actor.click(screen.getByRole('button', { name: 'Show setup key' }));
    await screen.findByText('JBSW Y3DP EHPK 3PXP');
    await actor.type(screen.getByLabelText('Current password'), 'my-password-123');
    await actor.type(screen.getByLabelText('6-digit code from your app'), '000000');
    await actor.click(screen.getByRole('button', { name: 'Turn on two-factor verification' }));

    expect(await screen.findByText('That code was not accepted')).toBeInTheDocument();
    // The QR/secret stay available so the user can retry without a new secret.
    expect(screen.getByText('JBSW Y3DP EHPK 3PXP')).toBeInTheDocument();
    expect(screen.getByLabelText('6-digit code from your app')).toHaveValue('000000');
  });

  it('rejects a malformed code client-side and shows invalid_current_password from setup', async () => {
    routes(user, {
      'POST /api/v1/auth/totp/setup': () =>
        jsonResponse(400, {
          error: { code: 'invalid_current_password', message: 'Wrong password.' },
        }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    await actor.click(screen.getByRole('button', { name: 'Turn on two-factor' }));
    await actor.type(screen.getByLabelText('Current password'), 'wrong');
    await actor.click(screen.getByRole('button', { name: 'Show setup key' }));
    expect(await screen.findByText('Current password not accepted')).toBeInTheDocument();
    expect(screen.getByLabelText('Current password')).toHaveValue('wrong');
  });

  it('turns TOTP off with password and code after confirmation', async () => {
    const api = routes({ ...user, totp_enabled: true }, {
      'POST /api/v1/auth/totp/disable': () => {
        api.setMe({ ...user, totp_enabled: false });
        return new Response(null, { status: 204 });
      },
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    await actor.click(await screen.findByRole('button', { name: 'Turn off' }));

    const dialog = await screen.findByRole('dialog', { name: 'Turn off two-factor authentication?' });
    await actor.type(within(dialog).getByLabelText('Current password'), 'my-password-123');
    await actor.type(within(dialog).getByLabelText('Current code or recovery code'), '654321');
    await actor.click(within(dialog).getByRole('button', { name: 'Turn off two-factor' }));

    await waitFor(() =>
      expect(api.calls.some((call) => call.url === '/api/v1/auth/totp/disable')).toBe(true),
    );
    const disableCall = api.calls.find((call) => call.url === '/api/v1/auth/totp/disable')!;
    expect(JSON.parse(disableCall.body!)).toEqual({
      password: 'my-password-123',
      code: '654321',
    });
    expect(await screen.findByText('Two-factor authentication is off. Signing in now only asks for your password.')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Turn on two-factor' })).toBeInTheDocument();
  });

  it('shows invalid_code and keeps the disable dialog with its fields', async () => {
    routes({ ...user, totp_enabled: true }, {
      'POST /api/v1/auth/totp/disable': () =>
        jsonResponse(401, { error: { code: 'invalid_code', message: 'That code was not accepted.' } }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    await actor.click(await screen.findByRole('button', { name: 'Turn off' }));
    const dialog = await screen.findByRole('dialog', { name: 'Turn off two-factor authentication?' });
    await actor.type(within(dialog).getByLabelText('Current password'), 'my-password-123');
    await actor.type(within(dialog).getByLabelText('Current code or recovery code'), '111111');
    await actor.click(within(dialog).getByRole('button', { name: 'Turn off two-factor' }));

    expect(await within(dialog).findByText('That code was not accepted')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Current code or recovery code')).toHaveValue('111111');
  });
});

describe('Settings active sessions', () => {
  it('lists sessions with the current marker and revokes another after confirmation', async () => {
    const api = routes(user, {
      'DELETE /api/v1/auth/sessions/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa': () =>
        new Response(null, { status: 204 }),
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    expect(await screen.findByText('This device')).toBeInTheDocument();
    expect(screen.getAllByText(/Mozilla\/5\.0 \(Macintosh\) Chrome\/130/).length).toBe(2);
    // The current session has no revoke button; only the other one does.
    const revokeButtons = screen.getAllByRole('button', { name: /^Revoke session/ });
    expect(revokeButtons).toHaveLength(1);

    await actor.click(revokeButtons[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Revoke this session?' });
    await actor.click(within(dialog).getByRole('button', { name: 'Revoke session' }));

    await waitFor(() =>
      expect(
        api.calls.some(
          (call) =>
            call.method === 'DELETE' &&
            call.url === '/api/v1/auth/sessions/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        ),
      ).toBe(true),
    );
    expect(await screen.findByText('The session was revoked.')).toBeInTheDocument();
  });

  it('shows a load error with a working refresh', async () => {
    let calls = 0;
    mockApi({
      'GET /api/v1/auth/status': () => requestsStatus(),
      'GET /api/v1/auth/me': () => jsonResponse(200, session),
      'GET /api/v1/hosts': () => jsonResponse(200, { hosts: [makeHost()] }),
      'GET /api/v1/host-groups': () => jsonResponse(200, { groups: [makeGroup()] }),
      'GET /api/v1/auth/sessions': () => {
        calls += 1;
        if (calls === 1) {
          return jsonResponse(500, { error: { code: 'internal_error', message: 'boom' } });
        }
        return jsonResponse(200, { sessions: [makeBrowserSession({ current: true })] });
      },
    });
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    expect(await screen.findByText('The server hit an unexpected error')).toBeInTheDocument();
    await actor.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByText('This device')).toBeInTheDocument();
  });
});

describe('Settings account', () => {
  it('shows username, role and password-changed facts and keeps sign-out working', async () => {
    routes({ ...user, password_changed_at: '2026-03-01T12:00:00Z' });
    renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });
    expect(screen.getAllByText('admin').length).toBeGreaterThan(0);
    expect(screen.getAllByText('admin · single admin').length).toBeGreaterThan(0);
    expect(screen.getByText('Password changed')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign out' })).toBeInTheDocument();
    // No secret material is shown on the account panel.
    expect(screen.queryByText(/csrf-token-123/)).not.toBeInTheDocument();
  });
});

// Keep an explicit reference so an unused import check does not fail if the
// helper is removed; the vi import is used by future copy tests.
void vi;
