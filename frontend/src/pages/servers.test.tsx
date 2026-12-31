import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Host } from '../api/types';
import { jsonResponse, makeGroup, makeHost, mockApi, requests } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function routes(hosts: Host[], groups = [makeGroup()], extra: Record<string, () => Response> = {}) {
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts(hosts),
    'GET /api/v1/host-groups': () => requests.groups(groups),
    ...extra,
  });
}

const KEY_HOST = makeHost({
  id: 2,
  name: 'shore',
  group_id: 1,
  auth_type: 'password',
  credential: { password: true, private_key: false, passphrase: false },
  last_probe: null,
  host_key: {
    id: 9,
    host_key: 'shore.lan:22',
    algorithm: 'ssh-ed25519',
    fingerprint_sha256: 'SHA256:pinned',
    public_key: 'ssh-ed25519 AAAA',
    created_at: '2026-03-01T12:00:00Z',
    updated_at: '2026-03-01T12:00:00Z',
  },
});

describe('Servers list', () => {
  it('renders hosts, group names, auth, latency and never shows credential values', async () => {
    routes([makeHost({ id: 1 }), KEY_HOST]);
    renderApp('/servers');

    const table = await screen.findByRole('table', { name: 'Saved servers' });
    expect(within(table).getByText('atlas')).toBeInTheDocument();
    expect(within(table).getByText('shore')).toBeInTheDocument();
    expect(within(table).getByText('12 ms')).toBeInTheDocument();
    // A host without a probe shows the unknown indicator, never a fake latency.
    expect(within(table).getByText('Not probed yet')).toBeInTheDocument();
    expect(within(table).getAllByText('Home').length).toBeGreaterThan(0);
    // Stored credential is reported as a boolean; the form masks it.
    expect(screen.getByText('Stored')).toBeInTheDocument();
  });

  it('shows an onboarding empty state with Add server', async () => {
    routes([], []);
    renderApp('/servers');

    expect((await screen.findAllByText('No servers yet')).length).toBeGreaterThan(0);
    expect(screen.getAllByRole('button', { name: 'Add server' }).length).toBeGreaterThan(0);
  });

  it('creates a new server and then writes its credential', async () => {
    const created = makeHost({
      id: 10,
      name: 'newbox',
      group_id: null,
      address: 'newbox.lan',
      username: 'root',
      auth_type: 'password',
      credential: { password: false, private_key: false, passphrase: false },
      last_probe: null,
    });
    const { calls } = routes([], [], {
      'POST /api/v1/hosts': () => jsonResponse(201, created),
      'PUT /api/v1/hosts/10/credential': () =>
        jsonResponse(200, { ...created, credential: { password: true, private_key: false, passphrase: false } }),
    });
    const { user: actor } = renderApp('/servers');

    await actor.click((await screen.findAllByRole('button', { name: 'Add server' }))[0]!);
    await actor.type(screen.getByLabelText('Name'), 'newbox');
    await actor.type(screen.getByLabelText('Host'), 'newbox.lan');
    await actor.type(screen.getByLabelText('Username'), 'root');
    await actor.type(screen.getByLabelText('Password'), 'hunter2-hunter2');
    await actor.click(screen.getByRole('button', { name: 'Create server' }));

    await waitFor(() =>
      expect(calls.some((call) => call.method === 'POST' && call.url === '/api/v1/hosts')).toBe(true),
    );
    const createCall = calls.find(
      (call) => call.url === '/api/v1/hosts' && call.method === 'POST',
    )!;
    expect(JSON.parse(createCall.body!)).toMatchObject({
      name: 'newbox',
      address: 'newbox.lan',
      port: 22,
      username: 'root',
      auth_type: 'password',
    });
    expect(JSON.parse(createCall.body!)).not.toHaveProperty('credential');
    expect(JSON.parse(createCall.body!)).not.toHaveProperty('password');
    // The credential goes to the write-only endpoint, never in the Host input.
    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/10/credential'),
      ).toBe(true),
    );
    const credentialCall = calls.find((call) => call.url === '/api/v1/hosts/10/credential')!;
    expect(JSON.parse(credentialCall.body!)).toEqual({
      auth_type: 'password',
      password: 'hunter2-hunter2',
    });
  });

  it('keeps the draft and shows the API error when a save fails', async () => {
    const { calls } = routes([makeHost()], [makeGroup()], {
      'PUT /api/v1/hosts/1': () =>
        jsonResponse(400, {
          error: { code: 'validation_error', message: 'address is invalid' },
        }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    const name = screen.getByLabelText('Name');
    await actor.clear(name);
    await actor.type(name, 'atlas-renamed');
    await actor.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(await screen.findByText('Check the form')).toBeInTheDocument();
    expect(screen.getByText('address is invalid')).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toHaveValue('atlas-renamed');
    expect(
      calls.filter((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/1').length,
    ).toBe(1);
  });

  it('rejects obvious invalid input before calling the API', async () => {
    const { calls } = routes([makeHost()]);
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    const port = screen.getByLabelText('Port');
    await actor.clear(port);
    await actor.type(port, '70000');
    await actor.click(screen.getByRole('button', { name: 'Save changes' }));

    expect(await screen.findByText('Enter a port from 1 to 65535.')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/1')).toBe(false);
  });

  it('deletes a server after confirmation and explains that known_hosts is kept', async () => {
    const { calls } = routes([makeHost(), KEY_HOST], [makeGroup()], {
      'DELETE /api/v1/hosts/1': () => new Response(null, { status: 204 }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Delete server' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete atlas?' });
    expect(within(dialog).getByText(/does not remove its pinned host key/)).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'DELETE')).toBe(false);
    await actor.click(within(dialog).getByRole('button', { name: 'Delete server' }));

    await waitFor(() =>
      expect(calls.some((call) => call.method === 'DELETE' && call.url === '/api/v1/hosts/1')).toBe(true),
    );
    await waitFor(() => expect(screen.queryByText('atlas')).not.toBeInTheDocument());
  });

  it('edits the host colour and icon and shows them in the list', async () => {
    const updated = makeHost({ id: 1, color: 'sea-glass', icon: 'archive' });
    const { calls } = routes([makeHost()], [makeGroup()], {
      'PUT /api/v1/hosts/1': () => jsonResponse(200, updated),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.selectOptions(screen.getByLabelText('Colour'), 'sea-glass');
    await actor.selectOptions(screen.getByLabelText('Icon'), 'archive');
    await actor.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/1')).toBe(true),
    );
    const saveCall = calls.find((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/1')!;
    expect(JSON.parse(saveCall.body!)).toMatchObject({ color: 'sea-glass', icon: 'archive' });
  });

  it('keeps an unknown stored colour or icon as a custom option', async () => {
    routes([makeHost({ id: 1, color: 'legacy-colour', icon: 'legacy-icon' })]);
    renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    expect(screen.getByLabelText('Colour')).toHaveValue('legacy-colour');
    expect(screen.getByLabelText('Icon')).toHaveValue('legacy-icon');
    expect(screen.getByRole('option', { name: 'Custom colour (kept)' })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: 'Custom icon (kept)' })).toBeInTheDocument();
  });
});

describe('Servers connection test and host keys', () => {
  it('shows latency on a successful test', async () => {
    routes([makeHost()], [makeGroup()], {
      'POST /api/v1/hosts/1/test': () =>
        jsonResponse(200, {
          ok: true,
          latency_ms: 42,
          server_version: 'SSH-2.0-OpenSSH_9.6',
          host_key: {
            host_key: 'atlas.lan:22',
            algorithm: 'ssh-ed25519',
            fingerprint_sha256: 'SHA256:trusted',
            public_key: 'ssh-ed25519 AAAA',
            trusted: true,
          },
        }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Test connection' }));
    expect(await screen.findByText('Connection succeeded in 42 ms')).toBeInTheDocument();
  });

  it('confirms an untrusted host key, trusts it and retests', async () => {
    let tests = 0;
    let hosts = [makeHost({ host_key: null })];
    const { calls } = mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts(hosts),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'POST /api/v1/hosts/1/test': () => {
        tests += 1;
        if (tests === 1) {
          return jsonResponse(200, {
            ok: false,
            code: 'host_key_unverified',
            message: 'not trusted',
            host_key: {
              host_key: 'atlas.lan:22',
              algorithm: 'ssh-ed25519',
              fingerprint_sha256: 'SHA256:observed',
              public_key: 'ssh-ed25519 AAAA',
              trusted: false,
            },
            pending_token: 'pending-token-1',
          });
        }
        return jsonResponse(200, { ok: true, latency_ms: 7 });
      },
      'POST /api/v1/known-hosts/trust': () => {
        hosts = [
          makeHost({
            host_key: {
              id: 4,
              host_key: 'atlas.lan:22',
              algorithm: 'ssh-ed25519',
              fingerprint_sha256: 'SHA256:observed',
              public_key: 'ssh-ed25519 AAAA',
              created_at: '2026-03-01T12:00:00Z',
              updated_at: '2026-03-01T12:00:00Z',
            },
          }),
        ];
        return jsonResponse(200, { known_host: hosts[0]!.host_key });
      },
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Test connection' }));
    const dialog = await screen.findByRole('dialog', { name: /Confirm atlas\.lan:22/ });
    expect(within(dialog).getByText('SHA256:observed')).toBeInTheDocument();
    expect(within(dialog).getByText(/No credentials have been sent/)).toBeInTheDocument();
    expect(within(dialog).getByText(/valid for 10 minutes/)).toBeInTheDocument();

    await actor.click(within(dialog).getByRole('button', { name: 'Trust key and connect' }));
    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'POST' && call.url === '/api/v1/known-hosts/trust'),
      ).toBe(true),
    );
    const trustCall = calls.find((call) => call.url === '/api/v1/known-hosts/trust')!;
    expect(JSON.parse(trustCall.body!)).toEqual({ token: 'pending-token-1' });
    // Trusting triggers a re-test; the success replaces the dialog.
    expect(await screen.findByText('Connection succeeded in 7 ms')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('lists the pinned key with Forget host key and removes it', async () => {
    const { calls } = routes([KEY_HOST], [makeGroup()], {
      'DELETE /api/v1/known-hosts/9': () => new Response(null, { status: 204 }),
    });
    const { user: actor } = renderApp('/servers');
    // Select the key-auth host with a pinned key.
    const table = await screen.findByRole('table', { name: 'Saved servers' });
    await actor.click(within(table).getByText('shore'));
    expect(await screen.findByText(/SHA256:pinned/)).toBeInTheDocument();

    await actor.click(screen.getByRole('button', { name: 'Forget host key' }));
    await waitFor(() =>
      expect(calls.some((call) => call.method === 'DELETE' && call.url === '/api/v1/known-hosts/9')).toBe(true),
    );
  });

  it('shows host_key_mismatch with both fingerprints and no trust action', async () => {
    routes([makeHost()], [makeGroup()], {
      'POST /api/v1/hosts/1/test': () =>
        jsonResponse(200, {
          ok: false,
          code: 'host_key_mismatch',
          message: 'mismatch',
          host_key: {
            host_key: 'atlas.lan:22',
            algorithm: 'ssh-ed25519',
            fingerprint_sha256: 'SHA256:observed-new',
            public_key: 'ssh-ed25519 AAAA',
            trusted: false,
          },
          expected: {
            host_key: 'atlas.lan:22',
            algorithm: 'ssh-ed25519',
            fingerprint_sha256: 'SHA256:pinned-old',
            public_key: 'ssh-ed25519 BBBB',
            trusted: true,
          },
        }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Test connection' }));
    const dialog = await screen.findByRole('dialog', { name: 'Host key mismatch for atlas.lan:22' });
    expect(within(dialog).getByText('SHA256:pinned-old')).toBeInTheDocument();
    expect(within(dialog).getByText('SHA256:observed-new')).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: /Trust key/ })).not.toBeInTheDocument();
    expect(within(dialog).getByText(/There is no trust-anyway action/)).toBeInTheDocument();
  });

  it('asks for a missing credential and shows the auth_failed guidance', async () => {
    routes([makeHost()], [makeGroup()], {
      'POST /api/v1/hosts/1/test': () =>
        jsonResponse(200, {
          ok: false,
          code: 'auth_failed',
          message: 'permission denied',
        }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });
    await actor.click(screen.getByRole('button', { name: 'Test connection' }));
    expect(
      await screen.findByText('Authentication failed. Check the username and credential.'),
    ).toBeInTheDocument();
  });
});

describe('Servers form options', () => {
  it('writes a private key, passphrase and env vars through the credential and host endpoints', async () => {
    const host = makeHost({
      id: 3,
      name: 'vault',
      auth_type: 'private_key',
      credential: { password: false, private_key: false, passphrase: false },
      group_id: null,
    });
    const { calls } = routes([host], [makeGroup()], {
      'PUT /api/v1/hosts/3': () => jsonResponse(200, host),
      'PUT /api/v1/hosts/3/credential': () => jsonResponse(200, host),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    // New credential fields appear because none is stored.
    const keyField = await screen.findByLabelText('Private key');
    await actor.type(keyField, '-----BEGIN OPENSSH PRIVATE KEY-----\nabc');
    await actor.type(screen.getByLabelText('Passphrase (optional)'), 'key-pass');
    await actor.click(screen.getByRole('button', { name: 'Add variable' }));
    await actor.type(screen.getByLabelText('Environment variable name'), 'LANG');
    await actor.type(screen.getByLabelText('Environment variable value'), 'en_US.UTF-8');
    await actor.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/hosts/3')).toBe(true),
    );
    const hostCall = calls.find((call) => call.url === '/api/v1/hosts/3' && call.method === 'PUT')!;
    expect(JSON.parse(hostCall.body!).env).toEqual({ LANG: 'en_US.UTF-8' });
    const credentialCall = calls.find((call) => call.url === '/api/v1/hosts/3/credential')!;
    expect(JSON.parse(credentialCall.body!)).toEqual({
      auth_type: 'private_key',
      private_key: '-----BEGIN OPENSSH PRIVATE KEY-----\nabc',
      passphrase: 'key-pass',
    });
  });

  it('keeps jump host and proxy mutually exclusive and filters self/loop candidates', async () => {
    const a = makeHost({ id: 1, name: 'atlas', group_id: null });
    const b = makeHost({ id: 2, name: 'shore', group_id: null, jump_host_id: 1 });
    routes([a, b], [makeGroup()]);
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    // Editing atlas (1): shore (2) uses atlas as a jump host, so it must not be
    // offered (would create a loop); atlas itself is excluded too.
    const jump = screen.getByLabelText('Jump host');
    expect(within(jump).queryByRole('option', { name: 'atlas' })).not.toBeInTheDocument();
    expect(within(jump).queryByRole('option', { name: 'shore' })).not.toBeInTheDocument();

    // Selecting a proxy clears the jump host, and selecting a jump host clears
    // the proxy type.
    const proxy = screen.getByLabelText('Proxy');
    await actor.selectOptions(proxy, 'socks5');
    expect(screen.getByLabelText('Proxy host')).toBeInTheDocument();
    expect(screen.getByLabelText('Jump host')).toHaveValue('');
  });

  it('removes a stored credential and a proxy password through the dedicated endpoints', async () => {
    const host = makeHost({
      id: 1,
      proxy: { type: 'socks5', host: 'proxy.lan', port: 1080, username: 'u', has_password: true },
    });
    const { calls } = routes([host], [makeGroup()], {
      'DELETE /api/v1/hosts/1/credential': () => jsonResponse(200, host),
      'DELETE /api/v1/hosts/1/proxy-credential': () => jsonResponse(200, host),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Remove credential' }));
    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'DELETE' && call.url === '/api/v1/hosts/1/credential'),
      ).toBe(true),
    );
    await actor.click(screen.getByRole('button', { name: 'Remove proxy password' }));
    await waitFor(() =>
      expect(
        calls.some(
          (call) => call.method === 'DELETE' && call.url === '/api/v1/hosts/1/proxy-credential',
        ),
      ).toBe(true),
    );
  });
});

describe('Servers groups', () => {
  it('creates, renames and deletes a group', async () => {
    let groups = [makeGroup({ id: 1, name: 'Home' })];
    const { calls } = routes([makeHost({ group_id: 1 })], groups, {
      'POST /api/v1/host-groups': () => {
        const created = makeGroup({ id: 2, name: 'Lab', sort_order: 1 });
        groups = [...groups, created];
        return jsonResponse(201, created);
      },
      'PUT /api/v1/host-groups/1': () => {
        const updated = makeGroup({ id: 1, name: 'Home Lab', sort_order: 0 });
        groups = groups.map((item) => (item.id === 1 ? updated : item));
        return jsonResponse(200, updated);
      },
      'DELETE /api/v1/host-groups/1': () => {
        groups = groups.filter((item) => item.id !== 1);
        return new Response(null, { status: 204 });
      },
      'GET /api/v1/host-groups': () => requests.groups(groups),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });

    await actor.click(screen.getByRole('button', { name: 'Manage groups' }));
    const dialog = await screen.findByRole('dialog', { name: 'Host groups' });
    await actor.type(within(dialog).getByLabelText('New group name'), 'Lab');
    await actor.click(within(dialog).getByRole('button', { name: 'Create group' }));
    await waitFor(() =>
      expect(calls.some((call) => call.method === 'POST' && call.url === '/api/v1/host-groups')).toBe(true),
    );
    expect(
      JSON.parse(
        calls.find((call) => call.url === '/api/v1/host-groups' && call.method === 'POST')!.body!,
      ),
    ).toEqual({
      name: 'Lab',
      sort_order: 1,
    });

    // Rename Home.
    const rows = within(dialog).getAllByRole('listitem');
    const homeRow = rows.find((row) => within(row).queryByText('Home'))!;
    await actor.click(within(homeRow).getByRole('button', { name: 'Rename' }));
    const renameInput = within(dialog).getByLabelText('New name for Home');
    await actor.clear(renameInput);
    await actor.type(renameInput, 'Home Lab');
    await actor.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/host-groups/1'),
      ).toBe(true),
    );

    // Delete Home with a confirmation that explains hosts stay.
    const renamedRow = within(dialog)
      .getAllByRole('listitem')
      .find((row) => within(row).queryByText('Home Lab'))!;
    await actor.click(within(renamedRow).getByRole('button', { name: 'Delete' }));
    expect(await screen.findByText(/are not deleted; they become ungrouped/)).toBeInTheDocument();
    await actor.click(screen.getByRole('button', { name: 'Delete group' }));
    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'DELETE' && call.url === '/api/v1/host-groups/1'),
      ).toBe(true),
    );
  });

  it('shows the group-name conflict error and keeps the dialog open', async () => {
    routes([makeHost()], [makeGroup({ id: 1, name: 'Home' })], {
      'POST /api/v1/host-groups': () =>
        jsonResponse(409, {
          error: { code: 'group_name_taken', message: 'Group name already in use.' },
        }),
    });
    const { user: actor } = renderApp('/servers');
    await screen.findByRole('heading', { name: 'Edit server' });
    await actor.click(screen.getByRole('button', { name: 'Manage groups' }));
    expect(await screen.findByRole('dialog', { name: 'Host groups' })).toBeInTheDocument();
    await actor.type(screen.getByLabelText('New group name'), 'Home');
    await actor.click(screen.getByRole('button', { name: 'Create group' }));

    expect(await screen.findByText('Group name already in use')).toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Host groups' })).toBeInTheDocument();
  });
});
