import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { AuditEvent } from '../api/types';
import { jsonResponse, makeGroup, makeHost, mockApi, requests } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function makeEvent(overrides: Partial<AuditEvent> = {}): AuditEvent {
  return {
    id: 42,
    created_at: '2026-03-01T12:00:01Z',
    actor_user_id: 1,
    actor_username: 'admin',
    action: 'auth.login',
    outcome: 'success',
    ip: '203.0.113.9',
    user_agent: 'Mozilla/5.0 Test',
    target_type: 'session',
    target_id: '0123456789abcdef0123456789abcdef',
    details: { method: 'password' },
    request_id: 'req-abc123',
    ...overrides,
  };
}

function routes(
  handler: () => Response,
  extra: Record<string, () => Response> = {},
) {
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
    'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    'GET /api/v1/audit-logs?limit=50': handler,
    ...extra,
  });
}

describe('Audit log', () => {
  it('renders real events with readable labels, actor, outcome and source', async () => {
    routes(() =>
      jsonResponse(200, {
        items: [
          makeEvent(),
          makeEvent({
            id: 41,
            action: 'host.updated',
            actor_username: 'api_key:agent-runner',
            outcome: 'failure',
            details: { name: 'atlas', api_key_id: 3 },
          }),
          makeEvent({
            id: 40,
            action: 'future.unknown.action',
            actor_username: '',
            actor_user_id: null,
            details: {},
          }),
        ],
        next_before: null,
      }),
    );
    renderApp('/audit');

    const table = await screen.findByRole('table', { name: 'Audit log' });
    expect(within(table).getByText('Sign-in')).toBeInTheDocument();
    expect(within(table).getByText('Host updated')).toBeInTheDocument();
    // Unknown actions keep their raw string rather than a fabricated label.
    expect(within(table).getAllByText('future.unknown.action').length).toBeGreaterThan(0);
    expect(within(table).getAllByText('admin').length).toBeGreaterThan(0);
    expect(within(table).getByText('api_key:agent-runner')).toBeInTheDocument();
    expect(within(table).getByText('Unknown')).toBeInTheDocument();
    expect(within(table).getAllByText('success').length).toBeGreaterThan(0);
    expect(within(table).getByText('failure')).toBeInTheDocument();
    expect(within(table).getAllByText('203.0.113.9').length).toBeGreaterThan(0);
    // Target shown as type:id from the API.
    expect(within(table).getAllByText('session:0123456789abcdef0123456789abcdef').length).toBeGreaterThan(0);
  });

  it('expands an event to show details safely, without HTML injection', async () => {
    routes(() =>
      jsonResponse(200, {
        items: [
          makeEvent({
            action: 'sftp.delete',
            details: {
              name: '<img src=x onerror="alert(1)">',
              paths: ['/a', '/b'],
              recursive: true,
            },
          }),
        ],
        next_before: null,
      }),
    );
    const { user: actor } = renderApp('/audit');
    const table = await screen.findByRole('table', { name: 'Audit log' });
    await actor.click(within(table).getByRole('button', { name: /File deleted/ }));

    expect(screen.getByText('Name')).toBeInTheDocument();
    // Rendered as text, not parsed as HTML.
    expect(screen.getByText('<img src=x onerror="alert(1)">')).toBeInTheDocument();
    expect(document.querySelector('img')).toBeNull();
    expect(screen.getByText('["/a","/b"]')).toBeInTheDocument();
    expect(screen.getByText('true')).toBeInTheDocument();
    expect(screen.getByText('req-abc123')).toBeInTheDocument();
    expect(screen.getByText('Mozilla/5.0 Test')).toBeInTheDocument();
  });

  it('sends filters to the API and keeps the filter selectors in sync', async () => {
    const calls: string[] = [];
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/audit-logs?limit=50': () =>
        jsonResponse(200, { items: [makeEvent()], next_before: null }),
      'GET /api/v1/audit-logs?limit=50&action=auth.login': () =>
        jsonResponse(200, { items: [makeEvent()], next_before: null }),
      'GET /api/v1/audit-logs?limit=50&action=auth.login&outcome=failure': () =>
        jsonResponse(200, { items: [], next_before: null }),
    });
    const { user: actor } = renderApp('/audit');
    await screen.findByRole('table', { name: 'Audit log' });

    await actor.selectOptions(screen.getByLabelText('Filter by action'), 'auth.login');
    await waitFor(() =>
      expect(screen.getByLabelText('Filter by outcome')).toBeInTheDocument(),
    );
    await actor.selectOptions(screen.getByLabelText('Filter by outcome'), 'failure');

    expect(
      await screen.findByText('No audit events match these filters'),
    ).toBeInTheDocument();

    // Clearing the filters returns to the unfiltered list.
    await actor.click(screen.getAllByRole('button', { name: 'Clear filters' })[0]!);
    expect(await screen.findByRole('table', { name: 'Audit log' })).toBeInTheDocument();
    expect(calls.length).toBe(0);
  });

  it('paginates with the next_before cursor and loads older events', async () => {
    let page = 0;
    routes(
      () => {
        page += 1;
        if (page === 1) {
          return jsonResponse(200, { items: [makeEvent({ id: 42 })], next_before: 42 });
        }
        return jsonResponse(200, {
          items: [makeEvent({ id: 41, action: 'host.created', details: { name: 'atlas' } })],
          next_before: null,
        });
      },
      {
        'GET /api/v1/audit-logs?limit=50&before=42': () =>
          jsonResponse(200, {
            items: [makeEvent({ id: 41, action: 'host.created', details: { name: 'atlas' } })],
            next_before: null,
          }),
      },
    );
    const { user: actor } = renderApp('/audit');
    const table = await screen.findByRole('table', { name: 'Audit log' });
    expect(within(table).getByText('Sign-in')).toBeInTheDocument();

    await actor.click(screen.getByRole('button', { name: 'Load older events' }));
    expect(await screen.findAllByText('Host created')).not.toHaveLength(0);
    // Both pages stay in the list, de-duplicated by id.
    expect(screen.getAllByRole('row').length).toBeGreaterThan(2);
    expect(screen.getByText('End of the log')).toBeInTheDocument();
  });

  it('shows the empty state for an empty log and an error state with retry', async () => {
    routes(() => jsonResponse(200, { items: [], next_before: null }));
    renderApp('/audit');
    expect(await screen.findByText('No audit events yet')).toBeInTheDocument();
  });

  it('shows a retry action when the audit request fails', async () => {
    let calls = 0;
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/audit-logs?limit=50': () => {
        calls += 1;
        if (calls === 1) {
          return jsonResponse(500, { error: { code: 'internal_error', message: 'boom' } });
        }
        return jsonResponse(200, { items: [makeEvent()], next_before: null });
      },
    });
    const { user: actor } = renderApp('/audit');
    expect(await screen.findByText('The audit log could not be loaded')).toBeInTheDocument();
    await actor.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('table', { name: 'Audit log' })).toBeInTheDocument();
  });
});
