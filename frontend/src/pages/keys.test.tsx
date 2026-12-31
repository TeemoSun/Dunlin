import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { ApiKey } from '../api/types';
import { jsonResponse, makeGroup, makeHost, mockApi, requests } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function makeKey(overrides: Partial<ApiKey> = {}): ApiKey {
  return {
    id: 1,
    name: 'agent-runner',
    prefix: 'dunlin_AbCdEfGh',
    last4: 'xYz9',
    permissions: {
      hosts: true,
      sessions: true,
      terminal_io: false,
      commands: false,
      sftp: false,
      metrics: false,
      audit: false,
    },
    created_at: '2026-03-01T12:00:00Z',
    last_used_at: '2026-03-01T12:05:00Z',
    revoked_at: null,
    revoked: false,
    ...overrides,
  };
}

function routes(keys: ApiKey[], extra: Record<string, () => Response> = {}) {
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
    'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    'GET /api/v1/api-keys': () => jsonResponse(200, { api_keys: keys }),
    ...extra,
  });
}

const FULL_KEY = 'dunlin_abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG';

describe('API keys list', () => {
  it('lists keys with permission summary, prefix and revoked state but never a full key', async () => {
    routes([
      makeKey(),
      makeKey({
        id: 2,
        name: 'old-key',
        prefix: 'dunlin_ZzYyXxWw',
        revoked: true,
        revoked_at: '2026-03-02T12:00:00Z',
        last_used_at: null,
        permissions: {
          hosts: false,
          sessions: false,
          terminal_io: false,
          commands: false,
          sftp: false,
          metrics: true,
          audit: true,
        },
      }),
    ]);
    renderApp('/keys');

    const table = await screen.findByRole('table', { name: 'API keys' });
    expect(within(table).getByText('agent-runner')).toBeInTheDocument();
    expect(within(table).getByText('Hosts · Sessions')).toBeInTheDocument();
    expect(within(table).getByText('Metrics · Audit')).toBeInTheDocument();
    expect(within(table).getByText('dunlin_AbCdEfGh…xYz9')).toBeInTheDocument();
    // The secret material is not part of the list response and never rendered.
    expect(screen.queryByText(FULL_KEY)).not.toBeInTheDocument();
    expect(within(table).getByText('Revoked')).toBeInTheDocument();
    expect(within(table).getByText('Active')).toBeInTheDocument();
  });

  it('shows the empty state with a create action', async () => {
    routes([]);
    renderApp('/keys');
    expect(await screen.findByText('No API keys yet')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'New API key' }).length).toBeGreaterThan(0);
  });
});

describe('API key creation', () => {
  it('shows the full key exactly once with a copy action and never stores it', async () => {
    const created = makeKey({ id: 3, name: 'deploy', prefix: 'dunlin_NewKey12' });
    const { calls } = routes([], {
      'POST /api/v1/api-keys': () => jsonResponse(201, { api_key: created, key: FULL_KEY }),
    });
    const { user: actor } = renderApp('/keys');
    await screen.findByText('No API keys yet');

    await actor.click(screen.getAllByRole('button', { name: 'New API key' })[0]!);
    await actor.type(screen.getByLabelText('Key name'), 'deploy');
    await actor.click(screen.getByRole('checkbox', { name: 'Hosts' }));
    await actor.click(screen.getByRole('button', { name: 'Create key' }));

    await waitFor(() =>
      expect(
        calls.some((call) => call.method === 'POST' && call.url === '/api/v1/api-keys'),
      ).toBe(true),
    );
    const postCall = calls.find((call) => call.url === '/api/v1/api-keys' && call.method === 'POST')!;
    expect(JSON.parse(postCall.body!)).toEqual({
      name: 'deploy',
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

    const dialog = await screen.findByRole('dialog', { name: 'Copy your new API key' });
    const keyInput = within(dialog).getByLabelText('API key');
    expect(keyInput).toHaveValue(FULL_KEY);
    expect(within(dialog).getByText(/only time the full key is shown/)).toBeInTheDocument();
    // The secret is never persisted anywhere.
    expect(localStorage.getItem('dunlin.apiKey')).toBeNull();
    expect(JSON.stringify(localStorage)).not.toContain(FULL_KEY);

    await actor.click(within(dialog).getByRole('button', { name: 'Copy key' }));
    await expect(navigator.clipboard.readText()).resolves.toBe(FULL_KEY);
    expect(await within(dialog).findByText('Copied')).toBeInTheDocument();

    await actor.click(within(dialog).getByRole('button', { name: 'I’ve saved the key' }));
    expect(screen.queryByRole('dialog', { name: 'Copy your new API key' })).not.toBeInTheDocument();
    // Closing the dialog discards the secret: it is nowhere in the DOM.
    expect(screen.queryByDisplayValue(FULL_KEY)).not.toBeInTheDocument();
    expect(screen.queryByText(FULL_KEY)).not.toBeInTheDocument();
    // The list shows only the prefix/last4.
    expect(await screen.findByText('dunlin_NewKey12…xYz9')).toBeInTheDocument();
  });

  it('requires at least one permission and keeps the form on failure', async () => {
    const { calls } = routes([], {
      'POST /api/v1/api-keys': () =>
        jsonResponse(409, {
          error: { code: 'api_key_name_taken', message: 'An active key already uses this name.' },
        }),
    });
    const { user: actor } = renderApp('/keys');
    await screen.findByText('No API keys yet');

    await actor.click(screen.getAllByRole('button', { name: 'New API key' })[0]!);
    await actor.type(screen.getByLabelText('Key name'), 'agent-runner');
    await actor.click(screen.getByRole('button', { name: 'Create key' }));
    expect(await screen.findByText('Choose at least one permission.')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'POST')).toBe(false);

    await actor.click(screen.getByRole('checkbox', { name: 'Hosts' }));
    await actor.click(screen.getByRole('button', { name: 'Create key' }));
    expect(await screen.findByText('Key name already in use')).toBeInTheDocument();
    // The name is not lost.
    expect(screen.getByLabelText('Key name')).toHaveValue('agent-runner');
  });
});

describe('API key editing and revocation', () => {
  it('edits name and permissions through PUT', async () => {
    let key = makeKey();
    const { calls } = routes([key], {
      'PUT /api/v1/api-keys/1': () => {
        key = {
          ...key,
          name: 'renamed',
          permissions: { ...key.permissions, sessions: false, audit: true },
        };
        return jsonResponse(200, { api_key: key });
      },
    });
    const { user: actor } = renderApp('/keys');
    await screen.findByRole('table', { name: 'API keys' });
    await actor.click(screen.getByRole('button', { name: 'Edit agent-runner' }));

    const name = await screen.findByLabelText('Key name');
    await actor.clear(name);
    await actor.type(name, 'renamed');
    await actor.click(screen.getByRole('checkbox', { name: 'Sessions' }));
    await actor.click(screen.getByRole('checkbox', { name: 'Audit' }));
    await actor.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(calls.some((call) => call.method === 'PUT' && call.url === '/api/v1/api-keys/1')).toBe(true),
    );
    const put = calls.find((call) => call.url === '/api/v1/api-keys/1')!;
    expect(JSON.parse(put.body!)).toEqual({
      name: 'renamed',
      permissions: {
        hosts: true,
        sessions: false,
        terminal_io: false,
        commands: false,
        sftp: false,
        metrics: false,
        audit: true,
      },
    });
    expect(await screen.findByText('Changes saved. New permissions apply to the next API call.')).toBeInTheDocument();
  });

  it('revokes a key after confirmation and disables further edits', async () => {
    let key = makeKey();
    const { calls } = routes([key], {
      'POST /api/v1/api-keys/1/revoke': () => {
        key = { ...key, revoked: true, revoked_at: '2026-03-03T12:00:00Z' };
        return jsonResponse(200, { api_key: key });
      },
    });
    const { user: actor } = renderApp('/keys');
    await screen.findByRole('table', { name: 'API keys' });
    await actor.click(screen.getByRole('button', { name: 'Edit agent-runner' }));
    await screen.findByLabelText('Key name');

    await actor.click(screen.getByRole('button', { name: 'Revoke key' }));
    const dialog = await screen.findByRole('dialog', { name: 'Revoke agent-runner?' });
    expect(within(dialog).getAllByText(/cannot be undone/).length).toBeGreaterThan(0);
    await actor.click(within(dialog).getByRole('button', { name: 'Revoke key' }));

    await waitFor(() =>
      expect(
        calls.some(
          (call) => call.method === 'POST' && call.url === '/api/v1/api-keys/1/revoke',
        ),
      ).toBe(true),
    );
    expect(await screen.findByText('This key is revoked and cannot be edited or used again. Its name is free for a new key.')).toBeInTheDocument();
    // Fields are disabled; the revoke action is gone.
    expect(screen.getByLabelText('Key name')).toBeDisabled();
    expect(screen.queryByRole('button', { name: 'Revoke key' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument();
  });

  it('shows a revoked key for viewing only', async () => {
    routes([makeKey({ revoked: true, revoked_at: '2026-03-02T12:00:00Z' })]);
    const { user: actor } = renderApp('/keys');
    await screen.findByRole('table', { name: 'API keys' });
    await actor.click(screen.getByRole('button', { name: 'Edit agent-runner' }));
    expect(
      await screen.findByText('This key is revoked and cannot be edited or used again. Its name is free for a new key.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Key name')).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Close' })).toBeInTheDocument();
  });
});
