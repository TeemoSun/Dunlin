import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { jsonResponse, makeGroup, makeHost, mockApi, requests, sftpList } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

function pendingLatest() {
  return {
    host_id: 1,
    host_name: 'atlas',
    enabled: true,
    status: 'pending',
    last_error_code: '',
    last_error: '',
    last_success_at: null,
    last_failure_at: null,
    consecutive_failures: 0,
    backoff: false,
    backoff_until: null,
    never_sampled: true,
    sample: null,
    processes: null,
  };
}

function emptyHistory(range: string) {
  const to = new Date();
  const from = new Date(to.getTime() - (range === '1h' ? 3600_000 : 86_400_000));
  return {
    host_id: 1,
    host_name: 'atlas',
    from: from.toISOString(),
    to: to.toISOString(),
    bucket_seconds: 60,
    points: [],
  };
}

function authenticatedRoutes(
  hosts = [makeHost()],
  groups = [makeGroup()],
  overrides: Record<string, () => Response> = {},
) {
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts(hosts),
    'GET /api/v1/host-groups': () => requests.groups(groups),
    'GET /api/v1/api-keys': () => jsonResponse(200, { api_keys: [] }),
    'GET /api/v1/audit-logs?limit=50': () => jsonResponse(200, { items: [], next_before: null }),
    'GET /api/v1/auth/sessions': () => jsonResponse(200, { sessions: [] }),
    'GET /api/v1/terminal/sessions': () => requests.terminalSessions([]),
    'GET /api/v1/sftp/hosts/1/list': () =>
      sftpList({
        path: '/home/teemo',
        parent: '/home',
        home: '/home/teemo',
        entries: [
          {
            name: 'notes.txt',
            path: '/home/teemo/notes.txt',
            type: 'file',
            size: 12,
            mode: '0644',
            modified_at: '2026-03-01T12:00:00Z',
          },
        ],
      }),
    'GET /api/v1/hosts/1/monitoring/latest': () => jsonResponse(200, pendingLatest()),
    'GET /api/v1/hosts/1/monitoring/history?range=1h&bucket=60&max_points=120': () =>
      jsonResponse(200, emptyHistory('1h')),
    ...overrides,
  });
}

describe('host rail', () => {
  it('renders hosts grouped with status, address and latency from the API', async () => {
    authenticatedRoutes(
      [
        makeHost({ id: 1, name: 'atlas', group_id: 1, last_probe: { ok: true, latency_ms: 12, checked_at: '2026-03-01T12:00:00Z' } }),
        makeHost({ id: 2, name: 'shore', group_id: 2, address: 'shore.lan', last_probe: { ok: false, checked_at: '2026-03-01T12:00:00Z' } }),
        makeHost({ id: 3, name: 'solo', group_id: null, last_probe: null }),
      ],
      [makeGroup({ id: 1, name: 'Home', sort_order: 0 }), makeGroup({ id: 2, name: 'Cloud', sort_order: 1 })],
    );
    const { user: actor } = renderApp('/hosts/1');

    const rail = await screen.findByRole('complementary', { name: 'Hosts' });
    expect(await within(rail).findByText('Home')).toBeInTheDocument();
    expect(within(rail).getByText('Cloud')).toBeInTheDocument();
    expect(within(rail).getByText('atlas')).toBeInTheDocument();
    expect(within(rail).getAllByText('teemo@atlas.lan').length).toBeGreaterThan(0);
    expect(within(rail).getByText('12 ms')).toBeInTheDocument();
    expect(within(rail).getByText('teemo@shore.lan')).toBeInTheDocument();
    const active = rail.querySelector('a[href="/hosts/1"]');
    expect(active).not.toBeNull();
    expect(active).toHaveAttribute('aria-current', 'page');

    // The topbar exposes the host identity and the placeholder is explicit.
    expect(screen.getByRole('heading', { name: 'atlas' })).toBeInTheDocument();
    const main = screen.getByRole('main');
    expect(within(main).getByText(/teemo@atlas\.lan/)).toBeInTheDocument();

    await actor.click(rail.querySelector('a[href="/hosts/2"]')!);
    expect(await screen.findByRole('heading', { name: 'shore' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/2');
  });

  it('shows a real empty state when the deployment has no hosts', async () => {
    authenticatedRoutes([], []);
    renderApp('/');

    expect((await screen.findAllByText('No servers yet')).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/Add your first SSH server/).length).toBeGreaterThan(0);
    const main = screen.getByRole('main');
    expect(within(main).getByRole('link', { name: 'Open Servers' })).toHaveAttribute(
      'href',
      '/servers',
    );
  });

  it('offers a retry when the host list request fails', async () => {
    let hostCalls = 0;
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => {
        hostCalls += 1;
        if (hostCalls === 1) {
          throw new TypeError('Failed to fetch');
        }
        return requests.hosts([makeHost()]);
      },
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    });
    const { user: actor } = renderApp('/');

    expect(
      (await screen.findAllByText('The host list could not be loaded.')).length,
    ).toBeGreaterThan(0);
    const main = screen.getByRole('main');
    await actor.click(within(main).getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'atlas' })).toBeInTheDocument();
  });
});

describe('host workspace', () => {
  it('switches between Terminal, Files and Monitor via links', async () => {
    authenticatedRoutes();
    const { user: actor } = renderApp('/hosts/1');

    expect(await screen.findByText('No open sessions on atlas')).toBeInTheDocument();
    const viewSwitch = screen.getByRole('navigation', { name: 'Host views' });
    await actor.click(within(viewSwitch).getByRole('link', { name: 'Files' }));
    expect(await screen.findByText('notes.txt')).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/1/files');
    expect(within(viewSwitch).getByRole('link', { name: 'Files' })).toHaveAttribute(
      'aria-current',
      'page',
    );

    await actor.click(within(viewSwitch).getByRole('link', { name: 'Monitor' }));
    expect(await screen.findByRole('heading', { name: 'Host signals' })).toBeInTheDocument();
    expect(window.location.pathname).toBe('/hosts/1/monitor');
  });

  it('shows a host-not-found state for an id that is not in the list', async () => {
    authenticatedRoutes();
    renderApp('/hosts/999');
    expect(await screen.findByRole('heading', { name: 'Host not found' })).toBeInTheDocument();
    expect(screen.getByText(/Host #999 is not in the list/)).toBeInTheDocument();
  });

  it('renders a not-found page for unknown routes behind the shell', async () => {
    authenticatedRoutes();
    renderApp('/nope');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to hosts' })).toHaveAttribute('href', '/');
  });
});

describe('control pages', () => {
  it('lists real hosts on Servers and opens the edit form', async () => {
    authenticatedRoutes();
    renderApp('/servers');

    expect(await screen.findByRole('heading', { name: 'Servers' })).toBeInTheDocument();
    expect(await screen.findByRole('cell', { name: /atlas/ })).toBeInTheDocument();
    expect(screen.getByText('1 hosts · 1 groups')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Edit server' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add server' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to hosts' })).toBeInTheDocument();
  });

  it('keeps the rail host list visible on control pages but drops the host highlight', async () => {
    authenticatedRoutes();
    renderApp('/keys');
    expect(await screen.findByRole('heading', { name: 'API keys' })).toBeInTheDocument();
    const rail = screen.getByRole('complementary', { name: 'Hosts' });
    expect(await within(rail).findByText('atlas')).toBeInTheDocument();
    expect(within(rail).getByRole('link', { name: 'API keys' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(await screen.findByText('No API keys yet')).toBeInTheDocument();
  });

  it('shows the real audit log empty state without fake events', async () => {
    authenticatedRoutes();
    renderApp('/audit');
    expect(await screen.findByText('No audit events yet')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});

describe('settings and preferences', () => {
  it('shows account facts and changes theme via the three-way preference', async () => {
    authenticatedRoutes();
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    const themeGroup = screen.getByRole('group', { name: 'Theme' });
    expect(within(themeGroup).getByRole('button', { name: 'System' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    await actor.click(within(themeGroup).getByRole('button', { name: 'Light' }));
    expect(document.documentElement).toHaveAttribute('data-theme', 'light');
    expect(localStorage.getItem('dunlin.theme')).toBe('light');
    expect(within(themeGroup).getByRole('button', { name: 'Light' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );

    await actor.click(within(themeGroup).getByRole('button', { name: 'Dark' }));
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark');
    expect(localStorage.getItem('dunlin.theme')).toBe('dark');

    await actor.click(within(themeGroup).getByRole('button', { name: 'System' }));
    expect(localStorage.getItem('dunlin.theme')).toBe('system');
    // The stubbed system preference is dark.
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark');
  });

  it('cycles the topbar toggle through System → Light → Dark', async () => {
    authenticatedRoutes();
    const { user: actor } = renderApp('/hosts/1');
    await screen.findByRole('heading', { name: 'atlas' });
    const button = screen.getByRole('button', { name: /Theme: System/ });
    await actor.click(button);
    expect(document.documentElement).toHaveAttribute('data-theme', 'light');
    await actor.click(screen.getByRole('button', { name: /Theme: Light/ }));
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark');
    expect(localStorage.getItem('dunlin.theme')).toBe('dark');
  });

  it('switches the interface language and persists the choice', async () => {
    authenticatedRoutes();
    const { user: actor } = renderApp('/settings');
    await screen.findByRole('heading', { name: 'Settings' });

    const languageGroup = screen.getAllByRole('group', { name: 'Language' })[0]!;
    await actor.click(within(languageGroup).getByRole('button', { name: '中文' }));

    expect(await screen.findByRole('heading', { name: '设置' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('zh');
    expect(localStorage.getItem('dunlin.lang')).toBe('zh');
    expect(screen.getByRole('button', { name: '退出登录' })).toBeInTheDocument();

    await actor.click(screen.getByRole('button', { name: 'EN' }));
    expect(await screen.findByRole('heading', { name: 'Settings' })).toBeInTheDocument();
  });

});

describe('mobile rail drawer', () => {
  it('opens the drawer, moves focus inside, closes on Escape and restores focus', async () => {
    authenticatedRoutes();
    renderApp('/hosts/1');
    await screen.findByRole('heading', { name: 'atlas' });

    const menu = screen.getByRole('button', { name: 'Show hosts' });
    expect(menu).toHaveAttribute('aria-expanded', 'false');
    await act(async () => {
      fireEvent.click(menu);
    });
    expect(menu).toHaveAttribute('aria-expanded', 'true');
    expect(menu).toHaveAttribute('aria-controls', 'host-rail');

    const rail = document.getElementById('host-rail');
    expect(rail).toHaveClass('is-open');
    await waitFor(() => expect(rail?.contains(document.activeElement)).toBe(true));

    await act(async () => {
      fireEvent.keyDown(document, { key: 'Escape' });
    });
    expect(rail).not.toHaveClass('is-open');
    await waitFor(() => expect(document.activeElement).toBe(menu));
  });
});
