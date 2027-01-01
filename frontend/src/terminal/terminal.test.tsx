import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { emptyResponse, jsonResponse, makeGroup, makeHost, makeTerminalSession, mockApi, requests, type FetchCall } from '../test/fixtures';
import { renderApp } from '../test/renderApp';

// ---------------------------------------------------------------------------
// xterm and addons are mocked: jsdom has no canvas/layout, so the real
// Terminal cannot open. The fakes record constructor options and every call
// the view makes (open, write, fit, onData, ...).
// ---------------------------------------------------------------------------

const xterm = vi.hoisted(() => {
  const state = {
    terminals: [] as Array<Record<string, unknown>>,
    sockets: [] as unknown[],
  };
  class FakeTerminal {
    options: Record<string, unknown>;
    cols: number;
    rows: number;
    modes = { applicationCursorKeysMode: false };
    textarea: HTMLTextAreaElement | null = null;
    dataListeners: Array<(data: string) => void> = [];
    titleListeners: Array<(title: string) => void> = [];
    keyHandler: ((event: KeyboardEvent) => boolean) | null = null;
    written: Array<string | Uint8Array> = [];
    openCalls = 0;
    disposed = false;
    focused = 0;
    selection: string | null = null;
    pasted: string[] = [];
    selected: Array<{ column: number; row: number; length: number }> = [];
    selectAllCalls = 0;
    buffer = {
      active: {
        viewportY: 0,
        baseY: 0,
        length: 40,
        cursorY: 0,
        getLine: (y: number) => {
          const lines = [
            'teemo@atlas:~$ ls -la /srv',
            'total 48 drwxr-xr-x 4 root root',
            '   drwxr-xr-x   2 root root  4096 Jan  1 09:00 backups',
          ];
          const text = lines[y];
          if (text === undefined) return undefined;
          return {
            isWrapped: false,
            length: text.length,
            translateToString: (trim?: boolean) => (trim ? text.replace(/\s+$/, '') : text),
          };
        },
      },
    };
    addons: unknown[] = [];
    element: HTMLElement | null = null;

    constructor(options: Record<string, unknown>) {
      this.options = options;
      this.cols = (options.cols as number) ?? 80;
      this.rows = (options.rows as number) ?? 24;
      state.terminals.push(this as unknown as Record<string, unknown>);
    }

    loadAddon(addon: unknown): void {
      this.addons.push(addon);
    }

    open(host: HTMLElement): void {
      this.openCalls += 1;
      this.element = host;
      const textarea = document.createElement('textarea');
      this.textarea = textarea;
      host.appendChild(textarea);
    }

    onData(fn: (data: string) => void): { dispose(): void } {
      this.dataListeners.push(fn);
      return { dispose() {} };
    }

    onBinary(): { dispose(): void } {
      return { dispose() {} };
    }

    onTitleChange(fn: (title: string) => void): { dispose(): void } {
      this.titleListeners.push(fn);
      return { dispose() {} };
    }

    attachCustomKeyEventHandler(handler: (event: KeyboardEvent) => boolean): void {
      this.keyHandler = handler;
    }

    input(data: string): void {
      for (const listener of this.dataListeners) listener(data);
    }

    emitData(data: string): void {
      for (const listener of this.dataListeners) listener(data);
    }

    emitTitle(title: string): void {
      for (const listener of this.titleListeners) listener(title);
    }

    focus(): void {
      this.focused += 1;
    }

    write(data: string | Uint8Array): void {
      this.written.push(data);
    }

    hasSelection(): boolean {
      return this.selection !== null;
    }

    getSelection(): string {
      return this.selection ?? '';
    }

    clearSelection(): void {
      this.selection = null;
    }

    select(column: number, row: number, length: number): void {
      this.selected.push({ column, row, length });
      const line = this.buffer.active.getLine(row);
      const text = line ? line.translateToString(true) : '';
      this.selection = text.slice(column, column + length);
    }

    selectAll(): void {
      this.selectAllCalls += 1;
      this.selection = 'all visible text';
    }

    paste(data: string): void {
      this.pasted.push(data);
    }

    reset(): void {
      this.written = [];
    }

    dispose(): void {
      this.disposed = true;
    }

    fit(cols: number, rows: number): void {
      this.cols = cols;
      this.rows = rows;
    }
  }

  class FakeFitAddon {
    fitCalls = 0;
    terminal: FakeTerminal | null = null;
    activate(terminal: FakeTerminal): void {
      this.terminal = terminal;
    }
    fit(): void {
      this.fitCalls += 1;
      this.terminal?.fit(100 + this.fitCalls, 30 + this.fitCalls);
    }
    proposeDimensions() {
      return { cols: 100, rows: 30 };
    }
    dispose(): void {}
  }

  class FakeSearchAddon {
    results: Array<{ resultIndex: number; resultCount: number }> = [];
    listeners: Array<(event: { resultIndex: number; resultCount: number }) => void> = [];
    findCalls: Array<{ term: string; direction: 'next' | 'previous' }> = [];
    cleared = 0;
    constructor(_options?: unknown) {}
    activate(): void {}
    dispose(): void {}
    onDidChangeResults(fn: (event: { resultIndex: number; resultCount: number }) => void): { dispose(): void } {
      this.listeners.push(fn);
      return { dispose() {} };
    }
    findNext(term: string): boolean {
      this.findCalls.push({ term, direction: 'next' });
      for (const listener of this.listeners) listener({ resultIndex: 0, resultCount: 2 });
      return true;
    }
    findPrevious(term: string): boolean {
      this.findCalls.push({ term, direction: 'previous' });
      for (const listener of this.listeners) listener({ resultIndex: 1, resultCount: 2 });
      return true;
    }
    clearDecorations(): void {
      this.cleared += 1;
    }
  }

  class FakeLinksAddon {
    activate(): void {}
    dispose(): void {}
  }

  return { state, FakeTerminal, FakeFitAddon, FakeSearchAddon, FakeLinksAddon };
});

type FakeTerminal = InstanceType<typeof xterm.FakeTerminal>;
type FakeSearchAddon = InstanceType<typeof xterm.FakeSearchAddon>;
const FakeSearchAddonClass = xterm.FakeSearchAddon;

vi.mock('@xterm/xterm', () => ({ Terminal: xterm.FakeTerminal }));
vi.mock('@xterm/addon-fit', () => ({ FitAddon: xterm.FakeFitAddon }));
vi.mock('@xterm/addon-search', () => ({ SearchAddon: xterm.FakeSearchAddon }));
vi.mock('@xterm/addon-web-links', () => ({ WebLinksAddon: xterm.FakeLinksAddon }));

function terminals(): FakeTerminal[] {
  return xterm.state.terminals as unknown as FakeTerminal[];
}
function sockets(): FakeSocket[] {
  return xterm.state.sockets as unknown as FakeSocket[];
}

const lastSearchAddon = (): FakeSearchAddon | undefined => {
  const terminal = terminals().at(-1);
  return terminal?.addons.find((addon) => addon instanceof FakeSearchAddonClass) as
    | FakeSearchAddon
    | undefined;
};

// ---------------------------------------------------------------------------
// Fake WebSocket
// ---------------------------------------------------------------------------

class FakeSocket {
  static OPEN = 1;
  readyState = 0;
  binaryType = 'blob';
  sent: Array<string | Uint8Array> = [];
  url: string;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;

  constructor(url: string) {
    this.url = url;
    sockets().push(this);
  }

  send(data: string | Uint8Array): void {
    if (this.readyState !== 1) throw new Error('not open');
    this.sent.push(data);
  }

  close(): void {
    this.readyState = 3;
  }

  open(): void {
    this.readyState = 1;
    this.onopen?.(new Event('open'));
  }

  hello(sessionId: string, snapshot: Record<string, unknown> = {}, extra: Record<string, unknown> = {}): void {
    this.text({
      type: 'hello',
      protocol: 1,
      session: { id: sessionId, state: 'running', attached: true, cols: 80, rows: 24, title: 'atlas' },
      heartbeat_interval_ms: 15000,
      heartbeat_timeout_ms: 45000,
      replay_bytes: 0,
      replay_truncated: false,
      snapshot: {
        cols: 80,
        rows: 24,
        alternate_screen: false,
        cursor_hidden: false,
        cursor_x: 0,
        cursor_y: 0,
        title: '',
        ...snapshot,
      },
      ...extra,
    });
  }

  text(payload: unknown): void {
    this.onmessage?.(new MessageEvent('message', { data: JSON.stringify(payload) }));
  }

  binary(bytes: Uint8Array): void {
    this.onmessage?.(new MessageEvent('message', { data: bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) }));
  }

  serverClose(code: number, reason = ''): void {
    this.readyState = 3;
    this.onclose?.(new CloseEvent('close', { code, reason }));
  }
}

function routes(
  sessions = [] as ReturnType<typeof makeTerminalSession>[],
  overrides: Record<string, (input: RequestInfo | URL, init?: RequestInit) => Response | Promise<Response>> = {},
) {
  return mockApi({
    'GET /api/v1/auth/status': () => requests.status(true),
    'GET /api/v1/auth/me': () => requests.me(),
    'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
    'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
    'GET /api/v1/terminal/sessions': () => requests.terminalSessions(sessions),
    ...overrides,
  });
}

function attachSocket(sessionId: string, index = 0, snapshot: Record<string, unknown> = {}) {
  const socket = sockets()[index];
  if (!socket) throw new Error(`no socket ${index}`);
  act(() => {
    socket.open();
    socket.hello(sessionId, snapshot);
  });
  return socket;
}

beforeEach(() => {
  xterm.state.terminals.length = 0;
  xterm.state.sockets.length = 0;
  vi.stubGlobal('WebSocket', FakeSocket);
  // jsdom lacks ResizeObserver; TerminalPane guards for its absence, but a
  // real browser always has it. Provide a no-op so the code path exists.
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe(): void {}
      disconnect(): void {}
      unobserve(): void {}
    },
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
});

async function renderTerminal(sessions = [] as ReturnType<typeof makeTerminalSession>[]) {
  const mock = routes(sessions);
  const { user } = renderApp('/hosts/1');
  expect(await screen.findByRole('heading', { name: 'atlas' })).toBeInTheDocument();
  return { user, ...mock };
}

function jsonRequests(calls: FetchCall[], method: string, path: string) {
  return calls.filter((call) => call.method === method && call.url === `/api/v1${path}`);
}

// ---------------------------------------------------------------------------

describe('terminal workspace: empty state and creation', () => {
  it('shows a real empty state when the host has no sessions, with New session and Sessions', async () => {
    await renderTerminal();
    expect(await screen.findByText('No open sessions on atlas')).toBeInTheDocument();
    // Both the toolbar and the empty state offer the action.
    expect(screen.getAllByRole('button', { name: 'New session' })).toHaveLength(2);
    expect(screen.getByRole('button', { name: 'Sessions' })).toBeInTheDocument();
    // The empty state is not a placeholder: no "later phase" copy.
    expect(screen.queryByText(/later phase/i)).not.toBeInTheDocument();
    const main = screen.getByRole('main');
    expect(within(main).getByRole('tablist', { name: 'Terminal sessions' })).toBeInTheDocument();
  });

  it('creates a session, attaches a socket and mounts xterm with the Tideline token theme', async () => {
    const created = makeTerminalSession({ id: 'new-session', title: 'atlas' });
    const { calls } = routes([], {
      'POST /api/v1/terminal/sessions': () => jsonResponse(201, created),
    });
    const { user } = renderApp('/hosts/1');
    await screen.findByText('No open sessions on atlas');

    await user.click(screen.getAllByRole('button', { name: 'New session' })[0]!);

    // REST: POST with the saved host id and no pending-token flow.
    await waitFor(() => expect(jsonRequests(calls, 'POST', '/terminal/sessions')).toHaveLength(1));
    const post = jsonRequests(calls, 'POST', '/terminal/sessions')[0]!;
    expect(JSON.parse(post.body ?? '{}')).toEqual({ host_id: 1, title: 'atlas' });
    expect(post.headers['X-CSRF-Token']).toBe('csrf-token-123');

    // WS: opened on the session's ws_url, same origin.
    await waitFor(() => expect(sockets()).toHaveLength(1));
    expect(sockets()[0]!.url).toMatch(/\/api\/v1\/terminal\/sessions\/new-session\/ws$/);
    expect(sockets()[0]!.url.startsWith('ws://localhost/')).toBe(true);

    // xterm: one instance, opened in the pane, configured from the tokens.
    await waitFor(() => expect(terminals()).toHaveLength(1));
    const term = terminals()[0]!;
    expect(term.openCalls).toBe(1);
    expect(term.options.fontFamily).toMatch(/JetBrains Mono/);
    expect(term.options.fontSize).toBe(13);
    expect(term.options.lineHeight).toBe(1.65);
    expect(term.options.scrollback).toBe(5000);
    expect(term.options.theme).toMatchObject({
      background: '#061012',
      foreground: '#d6e5e0',
      cursor: '#8fe0d2',
    });
    // The search addon's highlighting uses registerDecoration, a proposed API;
    // no other proposed API is used.
    expect(term.options.allowProposedApi).toBe(true);

    attachSocket('new-session');
    await screen.findByRole('tab', { name: /atlas/ });
    expect(screen.getByRole('tab', { selected: true })).toHaveAccessibleName(/atlas/);
  });

  it('sends a session created by REST into the tab bar and a suspended session is restored as a tab', async () => {
    const running = makeTerminalSession({ id: 'run-1', title: 'main' });
    const suspended = makeTerminalSession({
      id: 'susp-1',
      title: 'build',
      state: 'suspended',
      updated_at: new Date(Date.now() - 134000).toISOString(),
    });
    await renderTerminal([running, suspended]);
    const tabs = await screen.findAllByRole('tab');
    expect(tabs).toHaveLength(2);
    // Both live sessions are reattached automatically (B4).
    await waitFor(() => expect(sockets()).toHaveLength(2));
    expect(sockets().map((socket) => socket.url)).toEqual([
      expect.stringContaining('/sessions/run-1/ws'),
      expect.stringContaining('/sessions/susp-1/ws'),
    ]);
    // The active tab is the first live session.
    expect(screen.getAllByRole('tab')[0]).toHaveAttribute('aria-selected', 'true');
  });

  it('does not reopen ended records as tabs but shows them in the Sessions drawer', async () => {
    const ended = makeTerminalSession({
      id: 'gone-1',
      title: 'deploy',
      state: 'ended',
      end_reason: 'user_requested',
      ended_at: '2026-03-01T12:05:00Z',
    });
    const { user } = await renderTerminal([ended]);
    // No tab and no socket for ended records.
    expect(screen.queryByRole('tab')).not.toBeInTheDocument();
    expect(sockets()).toHaveLength(0);
    expect(await screen.findByText('No open sessions on atlas')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    expect(within(drawer).getByText('deploy')).toBeInTheDocument();
    expect(within(drawer).getByText('Ended')).toBeInTheDocument();
    expect(within(drawer).getByRole('button', { name: 'Remove' })).toBeInTheDocument();
    expect(within(drawer).getByRole('button', { name: 'Clear ended (1)' })).toBeInTheDocument();
  });
});

describe('host switching', () => {
  it('resets the workspace when the rail selects another host', async () => {
    const host2 = makeHost({ id: 2, name: 'shore', address: 'shore.lan', username: 'deploy' });
    const s1 = makeTerminalSession({ id: 'atlas-1', title: 'atlas-shell', host_id: 1, host_name: 'atlas' });
    const s2 = makeTerminalSession({
      id: 'shore-1',
      title: 'shore-shell',
      host_id: 2,
      host_name: 'shore',
      address: 'shore.lan',
      username: 'deploy',
    });
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost(), host2]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions([s1, s2]),
    });
    const { user } = renderApp('/hosts/1');
    await screen.findByRole('heading', { name: 'atlas' });
    await screen.findByRole('tab', { name: /atlas-shell/ });
    const rail = screen.getByRole('complementary', { name: 'Hosts' });
    await user.click(rail.querySelector('a[href="/hosts/2"]')!);
    await waitFor(() => expect(screen.getByRole('heading', { name: 'shore' })).toBeInTheDocument());
    await screen.findByRole('tab', { name: /shore-shell/ });
    expect(screen.queryByRole('tab', { name: /atlas-shell/ })).not.toBeInTheDocument();
  });
});

describe('terminal creation failures', () => {
  const cases: Array<{
    code: string;
    status: number;
    title: string;
    servers: boolean;
    retry: boolean;
  }> = [
    {
      code: 'host_key_unverified',
      status: 409,
      title: 'Confirm the host key first',
      servers: true,
      retry: true,
    },
    {
      code: 'host_key_mismatch',
      status: 409,
      title: 'Host key changed',
      servers: true,
      retry: true,
    },
    {
      code: 'credential_missing',
      status: 409,
      title: 'No credentials stored',
      servers: true,
      retry: true,
    },
    {
      code: 'auth_failed',
      status: 502,
      title: 'The SSH server rejected the credentials',
      servers: true,
      retry: true,
    },
    {
      code: 'connection_failed',
      status: 502,
      title: 'atlas could not be reached',
      servers: true,
      retry: true,
    },
    {
      code: 'too_many_sessions',
      status: 409,
      title: 'Too many open sessions',
      servers: false,
      retry: false,
    },
  ];

  for (const item of cases) {
    it(`explains ${item.code} with a recovery path`, async () => {
      routes([], {
        'POST /api/v1/terminal/sessions': () =>
          jsonResponse(item.status, { error: { code: item.code, message: 'server detail' } }),
      });
      const { user } = renderApp('/hosts/1');
      await screen.findByText('No open sessions on atlas');
      await user.click(screen.getAllByRole('button', { name: 'New session' })[0]!);
      const alert = await screen.findByRole('alert');
      expect(within(alert).getByText(item.title)).toBeInTheDocument();
      // The server's raw message is never the only guidance.
      expect(within(alert).queryByText('server detail')).not.toBeInTheDocument();
      if (item.servers) {
        expect(within(alert).getByRole('link', { name: 'Open Servers' })).toHaveAttribute(
          'href',
          '/servers',
        );
      } else {
        expect(within(alert).queryByRole('link', { name: 'Open Servers' })).not.toBeInTheDocument();
      }
      if (item.retry) {
        expect(within(alert).getByRole('button', { name: 'Try again' })).toBeInTheDocument();
      } else {
        expect(within(alert).queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
      }
      // No tab or socket was created.
      expect(screen.queryByRole('tab')).not.toBeInTheDocument();
      expect(sockets()).toHaveLength(0);
    });
  }

  it('dismisses the error notice', async () => {
    routes([], {
      'POST /api/v1/terminal/sessions': () =>
        jsonResponse(409, { error: { code: 'too_many_sessions', message: 'limit' } }),
    });
    const { user } = renderApp('/hosts/1');
    await screen.findByText('No open sessions on atlas');
    await user.click(screen.getAllByRole('button', { name: 'New session' })[0]!);
    const alert = await screen.findByRole('alert');
    await user.click(within(alert).getByRole('button', { name: 'Close' }));
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
  });
});

describe('terminal attach: hello, replay, snapshot, output', () => {
  it('writes replay, snapshot then live output to xterm in order, sends pong on ping, and syncs the title', async () => {
    const session = makeTerminalSession({ id: 'sess-1', title: 'atlas' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1', 0, { title: 'user@atlas: ~' });
    await waitFor(() => expect(terminals()).toHaveLength(1));
    const term = terminals()[0]!;

    act(() => {
      socket.binary(new Uint8Array([1, 0x72, 0x65, 0x70, 0x6c, 0x61, 0x79]));
      socket.binary(new Uint8Array([2, 0x1b, 0x5b, 0x32, 0x4a]));
      socket.binary(new Uint8Array([3, 0x6f, 0x75, 0x74]));
    });
    const written = term.written.filter((chunk): chunk is Uint8Array => chunk instanceof Uint8Array);
    expect(written.map((chunk: Uint8Array) => Array.from(chunk))).toEqual([
      [0x72, 0x65, 0x70, 0x6c, 0x61, 0x79],
      [0x1b, 0x5b, 0x32, 0x4a],
      [0x6f, 0x75, 0x74],
    ]);

    // Server ping → client pong with the same ts.
    act(() => socket.text({ type: 'ping', ts: 777 }));
    expect(socket.sent.map((item) => (typeof item === 'string' ? JSON.parse(item) : item))).toContainEqual({
      type: 'pong',
      ts: 777,
    });

    // The hello snapshot title reaches the tab.
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: /user@atlas: ~/ })).toBeInTheDocument(),
    );
    expect(term.options.theme).toBeTruthy();
  });

  it('forwards xterm onData as binary input and applies Ctrl arming from the key bar', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    await waitFor(() => expect(terminals()).toHaveLength(1));
    const term = terminals()[0]!;
    socket.sent = [];

    act(() => term.emitData('ls\r'));
    expect(socket.sent.map((item) => Array.from(item as Uint8Array))).toEqual([
      Array.from(new TextEncoder().encode('ls\r')),
    ]);

    // Ctrl arming transforms the next data chunk.
    socket.sent = [];
    const ctrl = screen.getByRole('button', { name: 'Ctrl' });
    fireEvent.click(ctrl);
    expect(ctrl).toHaveAttribute('aria-pressed', 'true');
    act(() => term.emitData('c'));
    expect(socket.sent.map((item) => Array.from(item as Uint8Array))).toEqual([[0x03]]);
    expect(screen.getByRole('button', { name: 'Ctrl' })).toHaveAttribute('aria-pressed', 'false');

    // Arrow keys from the key bar use xterm's cursor-key mode.
    socket.sent = [];
    term.modes = { applicationCursorKeysMode: true };
    fireEvent.click(screen.getByRole('button', { name: 'Up arrow' }));
    expect(socket.sent.map((item) => Array.from(item as Uint8Array))).toEqual([
      [0x1b, 0x4f, 0x41],
    ]);
  });

  it('handles Cmd/Ctrl+Shift+C/V and Ctrl+F via the custom key handler without blocking IME', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    attachSocket('sess-1');
    await waitFor(() => expect(terminals()).toHaveLength(1));
    const term = terminals()[0]!;
    const handler = term.keyHandler!;
    expect(handler).toBeTruthy();

    // IME composition is never intercepted.
    const composing = new KeyboardEvent('keydown', { key: 'Process', isComposing: true });
    expect(handler(composing)).toBe(true);

    // Ctrl+F opens the search bar and prevents the browser find.
    const find = new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, cancelable: true });
    expect(handler(find)).toBe(false);
    expect(find.defaultPrevented).toBe(true);
    expect(await screen.findByRole('search')).toBeInTheDocument();
    const input = screen.getByRole('textbox', { name: 'Find in terminal' });
    fireEvent.change(input, { target: { value: 'error' } });
    const addon = lastSearchAddon();
    expect(addon?.findCalls.at(-1)).toMatchObject({ term: 'error', direction: 'next' });
    expect(await screen.findByText('1 of 2')).toBeInTheDocument();

    // Enter finds the next, Shift+Enter the previous.
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(addon?.findCalls.at(-1)?.direction).toBe('next');
    fireEvent.keyDown(input, { key: 'Enter', shiftKey: true });
    expect(addon?.findCalls.at(-1)?.direction).toBe('previous');

    // Escape closes the search and returns focus to the terminal.
    fireEvent.keyDown(input, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('search')).not.toBeInTheDocument());
    expect(addon?.cleared).toBeGreaterThan(0);

    // With no results the search bar says so.
    addon!.findNext = () => {
      for (const listener of addon!.listeners) listener({ resultIndex: -1, resultCount: 0 });
      return false;
    };
    const find2 = new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, cancelable: true });
    handler(find2);
    const input2 = await screen.findByRole('textbox', { name: 'Find in terminal' });
    fireEvent.change(input2, { target: { value: 'zzz' } });
    expect(await screen.findByText('No results')).toBeInTheDocument();
  });

  it('copies the selection and pastes from the clipboard, reporting denied access', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    attachSocket('sess-1');
    await waitFor(() => expect(terminals()).toHaveLength(1));
    const term = terminals()[0]!;
    const handler = term.keyHandler!;
    const writeText = vi.fn(async () => undefined);
    const readText = vi.fn(async () => 'pasted text');
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText, readText },
    });

    // Nothing selected → no clipboard write, a quiet toast instead.
    term.selection = null;
    const copy = new KeyboardEvent('keydown', { key: 'c', ctrlKey: true, shiftKey: true, cancelable: true });
    expect(handler(copy)).toBe(false);
    await waitFor(() => expect(screen.getByText('Nothing is selected.')).toBeInTheDocument());
    expect(writeText).not.toHaveBeenCalled();

    term.selection = 'hello world';
    const copy2 = new KeyboardEvent('keydown', { key: 'c', ctrlKey: true, shiftKey: true, cancelable: true });
    expect(handler(copy2)).toBe(false);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('hello world'));
    expect(await screen.findByText('Selection copied.')).toBeInTheDocument();

    // Paste goes through the clipboard API into xterm.paste (bracketed paste
    // is then applied by xterm itself).
    const paste = new KeyboardEvent('keydown', { key: 'v', ctrlKey: true, shiftKey: true, cancelable: true });
    expect(handler(paste)).toBe(false);
    await waitFor(() => expect(term.pasted).toEqual(['pasted text']));

    // Denied clipboard → actionable error, no crash.
    writeText.mockRejectedValueOnce(new Error('denied'));
    term.selection = 'again';
    handler(new KeyboardEvent('keydown', { key: 'c', ctrlKey: true, shiftKey: true, cancelable: true }));
    expect(await screen.findByText('Clipboard access was denied by the browser.')).toBeInTheDocument();

    readText.mockRejectedValueOnce(new Error('denied'));
    handler(new KeyboardEvent('keydown', { key: 'v', ctrlKey: true, shiftKey: true, cancelable: true }));
    await waitFor(() => expect(screen.getAllByText('Clipboard access was denied by the browser.').length).toBeGreaterThan(0));
  });
});

describe('terminal reconnect, suspend and end states', () => {
  it('shows the reconnecting banner with backoff and returns to attached after 4002', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    socket.sent = [];

    act(() => socket.serverClose(4002, 'heartbeat_timeout'));
    expect(await screen.findByText('Connection lost — reconnecting to atlas')).toBeInTheDocument();
    expect(screen.getByText('The connection missed a heartbeat.')).toBeInTheDocument();
    expect(screen.getByText(/attempt 1 · next retry in/)).toBeInTheDocument();

    // Let the 1s backoff elapse; a second socket opens and attaches.
    await waitFor(() => expect(sockets()).toHaveLength(2), { timeout: 3000 });
    (document.querySelector('[role="status"]') as HTMLElement) ?? null;
    const second = sockets()[1]!;
    act(() => {
      second.open();
      second.hello('sess-1');
    });
    await waitFor(() =>
      expect(screen.queryByText('Connection lost — reconnecting to atlas')).not.toBeInTheDocument(),
    );
    // The rejoin strip appears because this connection returned to an existing session.
    expect(await screen.findByText('Session rejoined')).toBeInTheDocument();
    expect(screen.getByText(/scrollback restored/)).toBeInTheDocument();
    // Outgoing resizes were not duplicated: the second socket received no
    // resize before hello with the same size as it announced.
    const secondResizes = second.sent
      .filter((item) => typeof item === 'string')
      .map((item) => JSON.parse(item as string))
      .filter((item) => item.type === 'resize');
    expect(secondResizes).toEqual([]);
  }, 10000);

  it('shows the suspended banner with Restore after 4000 and reattaches on click', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    act(() => socket.serverClose(4000, 'suspended'));
    expect(await screen.findByText('Session suspended')).toBeInTheDocument();
    expect(screen.getByText(/Restore it to continue/)).toBeInTheDocument();
    // No automatic retry for 4000.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1200));
    });
    expect(sockets()).toHaveLength(1);

    fireEvent.click(screen.getByRole('button', { name: 'Restore' }));
    await waitFor(() => expect(sockets()).toHaveLength(2));
    const second = sockets()[1]!;
    act(() => {
      second.open();
      second.hello('sess-1');
    });
    await waitFor(() => expect(screen.queryByText('Session suspended')).not.toBeInTheDocument());
    expect(await screen.findByText('Session rejoined')).toBeInTheDocument();
  });

  it('keeps the rejoin strip honest when the server had no full scrollback', async () => {
    const session = makeTerminalSession({
      id: 'sess-1',
      state: 'suspended',
      attached_at: new Date(Date.now() - 400000).toISOString(),
      updated_at: new Date(Date.now() - 180000).toISOString(),
    });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = sockets()[0]!;
    act(() => {
      socket.open();
      socket.hello('sess-1', {}, { replay_truncated: true });
    });
    expect(await screen.findByText('Session rejoined')).toBeInTheDocument();
    // The duration comes from the server's updated_at while suspended.
    expect(screen.getByText(/browser away 3m 0s · scrollback restored, earlier output trimmed/)).toBeInTheDocument();
  });

  it('shows the ended banner with a real reason and stops retrying', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    act(() => {
      socket.text({ type: 'ended', reason: 'connection_lost' });
      socket.serverClose(4003, 'ended');
    });
    expect(await screen.findByText('Session ended')).toBeInTheDocument();
    expect(screen.getByText('The SSH connection was lost.')).toBeInTheDocument();
    // The ended banner offers New session / Open Sessions / Close tab in
    // addition to the toolbar's New session button.
    expect(screen.getAllByRole('button', { name: 'New session' }).length).toBeGreaterThanOrEqual(2);
    expect(screen.getByRole('button', { name: 'Open Sessions' })).toBeInTheDocument();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1200));
    });
    expect(sockets()).toHaveLength(1);
  });

  it('shows server shutdown as ended and not restorable', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    act(() => socket.serverClose(4004, 'server_shutdown'));
    expect(await screen.findByText('Session ended')).toBeInTheDocument();
    expect(screen.getByText(/Dunlin shut down\. SSH sessions are not restored after a restart\./)).toBeInTheDocument();
  });

  it('stops openly on a protocol error and shows an error banner', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    act(() => {
      socket.text({ type: 'error', code: 'invalid_message', message: 'Unknown message type.' });
      socket.serverClose(1008, 'protocol_error');
    });
    expect(await screen.findByText('Terminal connection stopped')).toBeInTheDocument();
    expect(screen.getByText('The terminal connection hit a protocol error and was stopped.')).toBeInTheDocument();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1200));
    });
    expect(sockets()).toHaveLength(1);
  });

  it('shows the replaced banner without auto-retrying', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    act(() => socket.serverClose(4001, 'replaced'));
    expect(await screen.findByText('Taken over by another connection')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Reattach' }));
    await waitFor(() => expect(sockets()).toHaveLength(2));
  });
});

describe('terminal tabs, unread and the close-tab dialog', () => {
  it('marks a non-active tab as unread when it receives output and clears it when activated', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const b = makeTerminalSession({ id: 'sess-b', title: 'logs', created_at: '2026-03-01T11:00:00Z' });
    const { user } = await renderTerminal([a, b]);
    await waitFor(() => expect(sockets()).toHaveLength(2));
    const socketA = attachSocket('sess-a', 0);
    const socketB = attachSocket('sess-b', 1);
    socketA.binary(new Uint8Array([3, 0x41]));
    expect(socketA).toBeTruthy();
    socketB.binary(new Uint8Array([3, 0x42]));
    // Activity on the active tab must not mark it unread.
    expect(screen.queryByLabelText('New output')).not.toBeInTheDocument();
    expect(screen.queryByText('New output')).not.toBeInTheDocument();

    // Switch to the other tab: output arriving on the now-hidden tab is unread.
    const tabs = screen.getAllByRole('tab');
    await user.click(tabs[1]!);
    socketA.binary(new Uint8Array([3, 0x43]));
    await waitFor(() =>
      expect(screen.getAllByRole('tab')[0]!.parentElement!.querySelector('.term-tab-unread')).not.toBeNull(),
    );
    // Activating the tab clears its unread mark.
    await user.click(screen.getAllByRole('tab')[0]!);
    await waitFor(() =>
      expect(screen.getAllByRole('tab')[0]!.parentElement!.querySelector('.term-tab-unread')).toBeNull(),
    );
  });

  it('opens the close-tab dialog with Suspend selected by default, Escape closes it, and Suspend sends the socket close message', async () => {
    const session = makeTerminalSession({ id: 'sess-1', title: 'main' });
    const { user, calls } = await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = attachSocket('sess-1');
    socket.sent = [];

    await user.click(screen.getByRole('button', { name: 'Close main' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close the main tab?' });
    expect(within(dialog).getByRole('radio', { name: /Suspend the session/ })).toBeChecked();
    expect(within(dialog).getByRole('radio', { name: /End the SSH session/ })).not.toBeChecked();

    // Escape closes without closing the tab.
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByRole('tab', { name: /main/ })).toBeInTheDocument();
    expect(sockets()).toHaveLength(1);

    // Confirm with the default: Suspend goes over the socket as B8 asks.
    await user.click(screen.getByRole('button', { name: 'Close main' }));
    const dialog2 = await screen.findByRole('dialog', { name: 'Close the main tab?' });
    await user.click(within(dialog2).getByRole('button', { name: 'Close tab' }));
    await waitFor(() =>
      expect(socket.sent.map((item) => (typeof item === 'string' ? JSON.parse(item) : item))).toContainEqual({
        type: 'close',
        action: 'suspend',
      }),
    );
    // Server acknowledges with 4000; the tab goes away and the list refreshes.
    act(() => socket.serverClose(4000, 'suspended'));
    await waitFor(() => expect(screen.queryByRole('tab')).not.toBeInTheDocument());
    await waitFor(() => expect(jsonRequests(calls, 'GET', '/terminal/sessions').length).toBeGreaterThan(1));
    // No REST suspend was needed because the socket path worked.
    expect(jsonRequests(calls, 'POST', '/terminal/sessions/sess-1/suspend')).toHaveLength(0);
  });

  it('uses the REST end endpoint when the socket close handshake is unavailable', async () => {
    const session = makeTerminalSession({ id: 'sess-1', title: 'main' });
    let ended = makeTerminalSession({
      id: 'sess-1',
      title: 'main',
      state: 'ended',
      end_reason: 'user_requested',
      ended_at: '2026-03-01T12:05:00Z',
    });
    const { calls } = routes([session], {
      'POST /api/v1/terminal/sessions/sess-1/end': () => jsonResponse(200, ended),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = sockets()[0]!;
    act(() => {
      socket.open();
      socket.hello('sess-1');
    });
    await waitFor(() => expect(terminals()).toHaveLength(1));

    await user.click(screen.getByRole('button', { name: 'Close main' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close the main tab?' });
    await user.click(within(dialog).getByRole('radio', { name: /End the SSH session/ }));
    await user.click(within(dialog).getByRole('button', { name: 'Close tab' }));
    // The pane sends the end action over the socket; the server never acks in
    // this fake, so the close times out and falls back to REST.
    await waitFor(
      () => expect(jsonRequests(calls, 'POST', '/terminal/sessions/sess-1/end')).toHaveLength(1),
      { timeout: 5000 },
    );
    expect(ended.state).toBe('ended');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.queryByRole('tab')).not.toBeInTheDocument();
  }, 10000);
});

describe('Sessions drawer actions', () => {
  it('lists sessions by state with rename, suspend, restore, end, remove and clear ended', async () => {
    const running = makeTerminalSession({ id: 'run-1', title: 'main', state: 'running' });
    const suspended = makeTerminalSession({
      id: 'susp-1',
      title: 'build',
      state: 'suspended',
      updated_at: '2026-03-01T12:00:05Z',
    });
    const ended = makeTerminalSession({
      id: 'end-1',
      title: 'deploy',
      state: 'ended',
      end_reason: 'shell_exited',
      ended_at: '2026-03-01T12:02:00Z',
    });
    const { calls } = routes([running, suspended, ended], {
      'PUT /api/v1/terminal/sessions/susp-1': () => jsonResponse(200, { ...suspended, title: 'build logs' }),
      'POST /api/v1/terminal/sessions/susp-1/resume': () =>
        jsonResponse(200, { ...suspended, state: 'running' }),
      'DELETE /api/v1/terminal/sessions/end-1': () => new Response(null, { status: 204 }),
      'POST /api/v1/terminal/sessions/run-1/suspend': () =>
        jsonResponse(200, { ...running, state: 'suspended' }),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(2));
    // Attach both so the UI state is realistic.
    act(() => {
      for (const socket of sockets()) {
        socket.open();
      }
    });

    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    // Running summary, suspended summary and ended record all appear.
    expect(within(drawer).getByText('main')).toBeInTheDocument();
    expect(within(drawer).getByText('build')).toBeInTheDocument();
    expect(within(drawer).getByText('deploy')).toBeInTheDocument();
    expect(within(drawer).getAllByText('Running').length).toBeGreaterThanOrEqual(1);
    expect(within(drawer).getByText('Suspended')).toBeInTheDocument();
    expect(within(drawer).getByText('Ended')).toBeInTheDocument();
    expect(within(drawer).getByText(/shell exited/)).toBeInTheDocument();

    // The suspended card offers Restore, the running one Suspend, both End.
    const cards = within(drawer).getAllByRole('listitem');
    expect(cards).toHaveLength(3);
    const suspendedCard = cards.find((card) => card.textContent?.includes('build'))!;
    expect(within(suspendedCard).getByRole('button', { name: 'Restore' })).toBeInTheDocument();
    expect(within(suspendedCard).getByRole('button', { name: 'End' })).toBeInTheDocument();
    const endedCard = cards.find((card) => card.textContent?.includes('deploy'))!;
    expect(within(endedCard).getByRole('button', { name: 'Remove' })).toBeInTheDocument();
    expect(within(endedCard).queryByRole('button', { name: 'Rename' })).not.toBeInTheDocument;

    // Rename: local validation, then PUT with the trimmed title.
    await user.click(within(suspendedCard).getByRole('button', { name: 'Rename' }));
    const renameInput = within(suspendedCard).getByRole('textbox', { name: 'Session name' });
    await user.clear(renameInput);
    await user.type(renameInput, '   ');
    await user.click(within(suspendedCard).getByRole('button', { name: 'Save' }));
    expect(within(drawer).getByText(/Use 1–100 characters/)).toBeInTheDocument();
    expect(jsonRequests(calls, 'PUT', '/terminal/sessions/susp-1')).toHaveLength(0);

    await user.clear(renameInput);
    await user.type(renameInput, '  build logs  ');
    await user.click(within(suspendedCard).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(jsonRequests(calls, 'PUT', '/terminal/sessions/susp-1')).toHaveLength(1));
    expect(JSON.parse(jsonRequests(calls, 'PUT', '/terminal/sessions/susp-1')[0]!.body ?? '{}')).toEqual({
      title: 'build logs',
    });
    await waitFor(() => expect(within(drawer).getByText('build logs')).toBeInTheDocument());

    // Resume: POST resume.
    await user.click(within(drawer).getByRole('button', { name: 'Restore' }));
    await waitFor(() =>
      expect(jsonRequests(calls, 'POST', '/terminal/sessions/susp-1/resume')).toHaveLength(1),
    );

    // Remove the ended record: DELETE, and clear-ended count drops to zero.
    await user.click(within(drawer).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(jsonRequests(calls, 'DELETE', '/terminal/sessions/end-1')).toHaveLength(1));
    await waitFor(() =>
      expect(within(drawer).getByRole('button', { name: 'Clear ended' })).toBeInTheDocument(),
    );
    expect(within(drawer).getByRole('button', { name: 'Clear ended' })).toBeDisabled();
  });

  it('Escape inside the rename input cancels the rename without closing the drawer', async () => {
    const running = makeTerminalSession({ id: 'run-1', title: 'main', state: 'running' });
    routes([running]);
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    act(() => {
      sockets()[0]!.open();
      sockets()[0]!.hello('run-1');
    });
    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    await user.click(within(drawer).getByRole('button', { name: 'Rename' }));
    const input = within(drawer).getByRole('textbox', { name: 'Session name' });
    await user.type(input, ' draft');
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Session name' })).not.toBeInTheDocument());
    // The drawer itself is still open (Escape was consumed by the input).
    expect(screen.getByRole('dialog', { name: 'Sessions' })).toBeInTheDocument();
    // A second Escape closes the drawer.
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Sessions' })).not.toBeInTheDocument());
  });

  it('opens another host workspace when a session from that host is selected in the drawer', async () => {
    const otherHost = makeHost({ id: 2, name: 'shore', address: 'shore.lan', username: 'ops' });
    const otherSession = makeTerminalSession({
      id: 'shore-1',
      title: 'shore',
      host_id: 2,
      host_name: 'shore',
      address: 'shore.lan',
      username: 'ops',
    });
    const local = makeTerminalSession({ id: 'run-1', title: 'main', host_id: 1 });
    mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost(), otherHost]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions([local, otherSession]),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    act(() => {
      sockets()[0]!.open();
      sockets()[0]!.hello('run-1');
    });
    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    await user.click(within(drawer).getByRole('button', { name: 'shore' }));
    await waitFor(() => expect(window.location.pathname).toBe('/hosts/2'));
    expect(await screen.findByRole('heading', { name: 'shore' })).toBeInTheDocument();
  });

  it('clears all ended records with DELETE and closes on Escape/backdrop', async () => {
    const endedA = makeTerminalSession({
      id: 'end-a',
      title: 'a',
      state: 'ended',
      end_reason: 'user_requested',
      ended_at: '2026-03-01T12:05:00Z',
    });
    const endedB = makeTerminalSession({
      id: 'end-b',
      title: 'b',
      state: 'ended',
      end_reason: 'server_restart',
      ended_at: '2026-03-01T12:06:00Z',
    });
    const { calls } = routes([endedA, endedB], {
      'DELETE /api/v1/terminal/sessions/end-a': () => new Response(null, { status: 204 }),
      'DELETE /api/v1/terminal/sessions/end-b': () => new Response(null, { status: 204 }),
    });
    const { user } = renderApp('/hosts/1');
    await screen.findByText('No open sessions on atlas');
    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    await user.click(within(drawer).getByRole('button', { name: 'Clear ended (2)' }));
    await waitFor(() => expect(jsonRequests(calls, 'DELETE', '/terminal/sessions/end-a')).toHaveLength(1));
    expect(jsonRequests(calls, 'DELETE', '/terminal/sessions/end-b')).toHaveLength(1);
    // The mock list still returns both records; the UI refreshes from it.
    await waitFor(() => expect(jsonRequests(calls, 'GET', '/terminal/sessions').length).toBeGreaterThan(1));

    // Escape closes the drawer and returns focus.
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Sessions' })).not.toBeInTheDocument());
  });

  it('surfaces a failed action and keeps the drawer open', async () => {
    const running = makeTerminalSession({ id: 'run-1', title: 'main', state: 'running' });
    routes([running], {
      'POST /api/v1/terminal/sessions/run-1/suspend': () =>
        jsonResponse(409, { error: { code: 'session_ended', message: 'The terminal session has ended.' } }),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    act(() => {
      sockets()[0]!.open();
      sockets()[0]!.hello('run-1');
    });
    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    await user.click(within(drawer).getByRole('button', { name: 'Suspend' }));
    await waitFor(
      () => expect(within(drawer).getByRole('alert')).toHaveTextContent(/ended/i),
      { timeout: 5000 },
    );
    expect(screen.getByRole('dialog', { name: 'Sessions' })).toBeInTheDocument();
  }, 10000);
});

describe('terminal shortcuts and the help panel', () => {
  it('Alt+T creates a session, Alt+W opens the close dialog, Alt+Arrow switches tabs, and the help panel lists only real shortcuts', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const b = makeTerminalSession({ id: 'sess-b', title: 'logs', created_at: '2026-03-01T11:00:00Z' });
    const created = makeTerminalSession({ id: 'sess-c', title: 'atlas' });
    const { calls } = routes([a, b], {
      'POST /api/v1/terminal/sessions': () => jsonResponse(201, created),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(2));
    for (const socket of sockets()) {
      act(() => {
        socket.open();
        socket.hello(socket.url.includes('sess-a') ? 'sess-a' : 'sess-b');
      });
    }
    await waitFor(() => expect(terminals()).toHaveLength(2));

    // Alt+↓ switches to the next tab.
    await user.keyboard('{Alt>}{ArrowDown}{/Alt}');
    await waitFor(() =>
      expect(screen.getAllByRole('tab')[1]).toHaveAttribute('aria-selected', 'true'),
    );
    // Alt+↑ switches back.
    await user.keyboard('{Alt>}{ArrowUp}{/Alt}');
    await waitFor(() =>
      expect(screen.getAllByRole('tab')[0]).toHaveAttribute('aria-selected', 'true'),
    );

    // Alt+W opens the close dialog for the active tab.
    await user.keyboard('{Alt>}w{/Alt}');
    expect(await screen.findByRole('dialog', { name: 'Close the main tab?' })).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    // Alt+T creates a new session.
    await user.keyboard('{Alt>}t{/Alt}');
    await waitFor(() => expect(jsonRequests(calls, 'POST', '/terminal/sessions')).toHaveLength(1));

    // The help panel is reachable from the toolbar and lists the real shortcuts.
    await user.click(screen.getByRole('button', { name: 'Keyboard shortcuts' }));
    const help = await screen.findByRole('dialog', { name: 'Keyboard shortcuts' });
    expect(within(help).getByText('Copy selection')).toBeInTheDocument();
    expect(within(help).getByText('Paste')).toBeInTheDocument();
    expect(within(help).getByText('Search the scrollback')).toBeInTheDocument();
    expect(within(help).getByText('New session')).toBeInTheDocument();
    expect(within(help).getByText('Close active tab')).toBeInTheDocument();
    expect(within(help).getByText('Previous tab')).toBeInTheDocument();
    expect(within(help).getByText('Next tab')).toBeInTheDocument();
    expect(within(help).getByText('This shortcut list')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('shows a connect error banner with a Retry action and stops retrying a missing session', async () => {
    const session = makeTerminalSession({ id: 'sess-1' });
    const { user } = await renderTerminal([session]);
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const socket = sockets()[0]!;
    act(() => socket.open());
    // 404 on the next handshake: the socket cannot exist, so simulate a
    // network close twice; the REST probe reports the session gone.
    socket.serverClose(1006, '');
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1100));
    });
    expect(sockets().length).toBe(2);
    sockets()[1]!.open();
    // REST probe returns 404 → session gone.
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('/terminal/sessions/sess-1')) {
          return jsonResponse(404, { error: { code: 'not_found', message: 'The terminal session was not found.' } });
        }
        if (url.includes('/auth/status')) return requests.status(true);
        if (url.includes('/auth/me')) return requests.me();
        if (url.includes('/hosts')) return requests.hosts([makeHost()]);
        if (url.includes('/host-groups')) return requests.groups([makeGroup()]);
        return requests.terminalSessions([session]);
      }),
    );
    act(() => sockets()[1]!.serverClose(1006, ''));
    expect(await screen.findByText('Terminal connection stopped', {}, { timeout: 4000 })).toBeInTheDocument();
    expect(screen.getByText(/This session no longer exists/)).toBeInTheDocument();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 600));
    });
    expect(sockets()).toHaveLength(2);
    expect(user).toBeTruthy();
  }, 10000);
});

// ---------------------------------------------------------------------------
// C3: tab context menu, rename, drag reorder, groups, close semantics
// C27: pinch zoom and long-press selection actions
// ---------------------------------------------------------------------------

async function twoTabs() {
  const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
  const b = makeTerminalSession({ id: 'sess-b', title: 'logs', created_at: '2026-03-01T11:00:00Z' });
  const mock = routes([a, b]);
  const { user } = renderApp('/hosts/1');
  await waitFor(() => expect(sockets()).toHaveLength(2));
  for (const socket of sockets()) {
    act(() => {
      socket.open();
      socket.hello(socket.url.includes('sess-a') ? 'sess-a' : 'sess-b');
    });
  }
  await waitFor(() => expect(terminals()).toHaveLength(2));
  return { user, ...mock };
}

describe('terminal tab context menu (C3)', () => {
  it('opens from the keyboard, closes on Escape and outside click, and renames through PUT', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const b = makeTerminalSession({ id: 'sess-b', title: 'logs' });
    const renamed = makeTerminalSession({ id: 'sess-a', title: 'build logs' });
    const { calls } = routes([a, b], {
      'PUT /api/v1/terminal/sessions/sess-a': () => jsonResponse(200, renamed),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(2));
    const tabA = screen.getAllByRole('tab')[0]!;
    // Shift+F10 opens the menu for this tab.
    fireEvent.keyDown(tabA, { key: 'F10', shiftKey: true });
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: 'Rename…' })).toBeInTheDocument();
    expect(within(menu).getByRole('menuitem', { name: 'Close other tabs' })).toBeInTheDocument();
    // Escape closes it without changing the tab.
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    expect(screen.getByRole('tab', { name: /main/ })).toBeInTheDocument();

    // Context menu key path and rename entry.
    fireEvent.keyDown(tabA, { key: 'ContextMenu' });
    const menu2 = await screen.findByRole('menu');
    await user.click(within(menu2).getByRole('menuitem', { name: 'Rename…' }));
    const input = await screen.findByLabelText('Tab name');
    expect(input).toHaveValue('main');
    await user.clear(input);
    await user.type(input, 'build logs');
    await user.click(screen.getByRole('button', { name: 'Save name' }));
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: /build logs/ })).toBeInTheDocument(),
    );
    const put = calls.filter(
      (call) => call.method === 'PUT' && call.url === '/api/v1/terminal/sessions/sess-a',
    );
    expect(put).toHaveLength(1);
    expect(JSON.parse(put[0]!.body ?? '{}')).toEqual({ title: 'build logs' });

    // Outside click closes the menu.
    fireEvent.keyDown(screen.getAllByRole('tab')[1]!, { key: 'ContextMenu' });
    await screen.findByRole('menu');
    fireEvent.pointerDown(document.body);
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
  });

  it('shows the server error inline when a rename is rejected and keeps the editor open', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    routes([a], {
      'PUT /api/v1/terminal/sessions/sess-a': () =>
        jsonResponse(400, {
          error: { code: 'validation_error', message: 'title is too long' },
        }),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const tab = screen.getByRole('tab', { name: /main/ });
    fireEvent.doubleClick(tab);
    const input = await screen.findByLabelText('Tab name');
    await user.clear(input);
    await user.type(input, 'this name will fail');
    await user.click(screen.getByRole('button', { name: 'Save name' }));
    expect(await screen.findByText(/Could not rename: Check the form/)).toBeInTheDocument();
    // The editor stays open with the typed draft.
    expect(screen.getByLabelText('Tab name')).toHaveValue('this name will fail');
  });

  it('rejects an empty name locally without sending a request', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const { calls } = routes([a]);
    renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    fireEvent.doubleClick(screen.getByRole('tab', { name: /main/ }));
    const input = await screen.findByLabelText('Tab name');
    fireEvent.change(input, { target: { value: '   ' } });
    fireEvent.submit(input.closest('form')!);
    expect(
      await screen.findByText('Use 1–100 characters. Control characters are not allowed.'),
    ).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'PUT')).toBe(false);
  });

  it('reorders tabs by drag with a drop indicator and by Alt+Shift+Arrow', async () => {
    await twoTabs();
    const before = screen.getAllByRole('tab').map((tab) => tab.textContent);
    expect(before).toEqual(['main', 'logs']);

    // Drag "logs" before "main": the drop line paints on the target tab.
    const source = screen.getByRole('tab', { name: /logs/ }).parentElement!;
    const target = screen.getByRole('tab', { name: /main/ }).parentElement!;
    const dataTransfer = {
      data: {} as Record<string, string>,
      effectAllowed: '',
      dropEffect: '',
      setData(type: string, value: string) {
        dataTransfer.data[type] = value;
      },
      getData(type: string) {
        return dataTransfer.data[type] ?? '';
      },
    };
    fireEvent.dragStart(source, { dataTransfer });
    await waitFor(() => expect(source.className).toContain('is-dragging'));
    // jsdom has zero-size rects, so the drop side is "after"; assigning a real
    // rect exercises the clientX < midpoint half.
    target.getBoundingClientRect = () =>
      ({ left: 100, top: 0, width: 100, height: 35, right: 200, bottom: 35, x: 100, y: 0, toJSON: () => ({}) }) as DOMRect;
    const over = new Event('dragover', { bubbles: true, cancelable: true });
    Object.assign(over, { clientX: 120, dataTransfer });
    target.dispatchEvent(over);
    await waitFor(() => expect(target.className).toContain('is-drop-before'));
    expect(source.className).toContain('is-dragging');
    fireEvent.drop(target, { dataTransfer });
    await waitFor(() =>
      expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['logs', 'main']),
    );
    // A drag must not switch the active tab.
    expect(screen.getByRole('tab', { name: /main/ })).toHaveAttribute('aria-selected', 'true');

    // Keyboard alternative: Alt+Shift+Left moves the focused tab left.
    screen.getByRole('tab', { name: /main/ }).focus();
    fireEvent.keyDown(window, { key: 'ArrowLeft', altKey: true, shiftKey: true });
    await waitFor(() =>
      expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['main', 'logs']),
    );
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('tab', { name: /main/ })),
    );
  });

  it('creates a group, moves tabs in and out, collapses it, and deletes it', async () => {
    const { user } = await twoTabs();
    // Create a group from the tab menu, moving "logs" into it.
    fireEvent.contextMenu(screen.getByRole('tab', { name: /logs/ }));
    const menu = await screen.findByRole('menu');
    await user.click(within(menu).getByRole('menuitem', { name: 'New group…' }));
    const dialog = await screen.findByRole('dialog', { name: 'New tab group' });
    const nameInput = within(dialog).getByLabelText('Group name');
    await user.type(nameInput, 'Ops');
    await user.click(within(dialog).getByRole('button', { name: 'Create group' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    // Group header with a collapse toggle and a count; the tab is inside it.
    const toggle = await screen.findByRole('button', { name: 'Collapse group Ops' });
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getAllByRole('tab')).toHaveLength(2);
    await user.click(toggle);
    expect(await screen.findByRole('button', { name: 'Expand group Ops' })).toBeInTheDocument();
    // Collapsed: only the ungrouped tab remains visible.
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['main']);
    await user.click(screen.getByRole('button', { name: 'Expand group Ops' }));
    expect(await screen.findByRole('tab', { name: /logs/ })).toBeInTheDocument();

    // Move "main" into Ops through the menu.
    fireEvent.contextMenu(screen.getByRole('tab', { name: /main/ }));
    const moveMenu = await screen.findByRole('menu');
    await user.click(within(moveMenu).getByRole('menuitem', { name: 'Ops' }));
    await waitFor(() =>
      expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['main', 'logs']),
    );
    // Move it back to No group.
    fireEvent.contextMenu(screen.getByRole('tab', { name: /main/ }));
    const moveMenu2 = await screen.findByRole('menu');
    await user.click(within(moveMenu2).getByRole('menuitem', { name: 'No group' }));

    // Delete the group: tabs fall back to ungrouped, no group header remains.
    await user.click(screen.getByRole('button', { name: 'Actions for Ops' }));
    const groupMenu = await screen.findByRole('menu');
    await user.click(within(groupMenu).getByRole('menuitem', { name: 'Delete group' }));
    const confirm = await screen.findByRole('dialog', { name: 'Delete the Ops group?' });
    await user.click(within(confirm).getByRole('button', { name: 'Delete group' }));
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: /group Ops/ })).not.toBeInTheDocument(),
    );
    expect(screen.getAllByRole('tab')).toHaveLength(2);
  });

  it('renames a group from its header menu without touching sessions', async () => {
    const { user } = await twoTabs();
    fireEvent.contextMenu(screen.getByRole('tab', { name: /logs/ }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitem', { name: 'New group…' }),
    );
    let dialog = await screen.findByRole('dialog', { name: 'New tab group' });
    await user.type(within(dialog).getByLabelText('Group name'), 'Ops');
    await user.click(within(dialog).getByRole('button', { name: 'Create group' }));
    await screen.findByRole('button', { name: 'Collapse group Ops' });

    // The group header's own menu (not the tab menu) renames the group.
    await user.click(screen.getByRole('button', { name: 'Actions for Ops' }));
    const menu = await screen.findByRole('menu');
    await user.click(within(menu).getByRole('menuitem', { name: 'Rename group…' }));
    dialog = await screen.findByRole('dialog', { name: 'Rename group…' });
    const input = within(dialog).getByLabelText('Group name');
    await user.clear(input);
    await user.type(input, 'Work');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('button', { name: 'Collapse group Work' })).toBeInTheDocument();
  });

  it('closes other tabs only after the user picks Suspend all or End all', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const b = makeTerminalSession({ id: 'sess-b', title: 'logs' });
    const endedB = makeTerminalSession({ id: 'sess-b', title: 'logs', state: 'ended' });
    const { calls } = routes([a, b], {
      'POST /api/v1/terminal/sessions/sess-b/end': () => jsonResponse(200, endedB),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(2));
    for (const socket of sockets()) {
      act(() => {
        socket.open();
        socket.hello(socket.url.includes('sess-a') ? 'sess-a' : 'sess-b');
      });
    }
    await waitFor(() => expect(terminals()).toHaveLength(2));

    fireEvent.contextMenu(screen.getByRole('tab', { name: /main/ }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitem', { name: 'Close other tabs' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Close the other tabs?' });
    expect(within(dialog).getByRole('radio', { name: /Suspend all sessions/ })).toBeChecked();
    expect(within(dialog).getByRole('radio', { name: /End all SSH sessions/ })).not.toBeChecked();
    // Cancel leaves both tabs and sends nothing.
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getAllByRole('tab')).toHaveLength(2);
    expect(calls.some((call) => call.method === 'POST' && call.url.includes('/sess-b'))).toBe(false);

    // Confirm with End all: the other session ends over the socket handshake and
    // the run falls back to REST only if it is not acknowledged.
    fireEvent.contextMenu(screen.getByRole('tab', { name: /main/ }));
    await user.click(
      within(await screen.findByRole('menu')).getByRole('menuitem', { name: 'Close other tabs' }),
    );
    const dialog2 = await screen.findByRole('dialog', { name: 'Close the other tabs?' });
    await user.click(within(dialog2).getByRole('radio', { name: /End all SSH sessions/ }));
    await user.click(within(dialog2).getByRole('button', { name: 'Close tabs' }));
    // The socket receives the close frame for sess-b.
    await waitFor(() =>
      expect(
        sockets()
          .flatMap((socket) => socket.sent)
          .map((item) => (typeof item === 'string' ? JSON.parse(item) : item)),
      ).toContainEqual({ type: 'close', action: 'end' }),
    );
    const socketB = sockets().find((socket) => socket.url.includes('sess-b'))!;
    act(() => socketB.serverClose(4003, 'ended'));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() =>
      expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['main']),
    );
    // The active tab stays.
    expect(screen.getByRole('tab', { name: /main/ })).toBeInTheDocument();
  }, 15000);

  it('closes only ended tabs through DELETE after confirmation', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    const b = makeTerminalSession({ id: 'sess-b', title: 'old' });
    const { calls } = routes([b, a], {
      'DELETE /api/v1/terminal/sessions/sess-b': () => emptyResponse(204),
    });
    const { user } = renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(2));
    for (const socket of sockets()) {
      act(() => {
        socket.open();
        socket.hello(socket.url.includes('sess-a') ? 'sess-a' : 'sess-b');
      });
    }
    await waitFor(() => expect(terminals()).toHaveLength(2));
    // The server ends sess-b over the socket; its tab stays with an ended banner.
    const socketB = sockets().find((socket) => socket.url.includes('sess-b'))!;
    act(() => socketB.serverClose(4003, 'ended'));
    await waitFor(() => expect(screen.getByRole('tab', { name: /old/ })).toBeInTheDocument());

    fireEvent.contextMenu(screen.getByRole('tab', { name: /main/ }));
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: 'Close ended tabs' })).not.toBeDisabled();
    await user.click(within(menu).getByRole('menuitem', { name: 'Close ended tabs' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close the ended tabs?' });
    await user.click(within(dialog).getByRole('button', { name: 'Close ended tabs' }));
    await waitFor(() =>
      expect(calls.filter((call) => call.method === 'DELETE')).toHaveLength(1),
    );
    await waitFor(() =>
      expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['main']),
    );
    // The running tab was not deleted.
    expect(
      calls.some((call) => call.method === 'DELETE' && call.url.includes('sess-a')),
    ).toBe(false);
  });
});

describe('terminal touch gestures (C27)', () => {
  it('pinches to change the terminal font size and shows the size briefly', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    routes([a]);
    renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const term = terminals()[0]!;
    const stage = document.querySelector('.term-xterm') as HTMLElement;
    expect(stage).not.toBeNull();
    const start = term.options.fontSize as number;

    const down = (pointerId: number, clientX: number) => {
      const event = new Event('pointerdown', { bubbles: true, cancelable: true });
      Object.assign(event, { pointerId, pointerType: 'touch', clientX, clientY: 0 });
      stage.dispatchEvent(event);
    };
    const move = (pointerId: number, clientX: number) => {
      const event = new Event('pointermove', { bubbles: true, cancelable: true });
      Object.assign(event, { pointerId, pointerType: 'touch', clientX, clientY: 0 });
      stage.dispatchEvent(event);
    };
    act(() => {
      down(1, 100);
      down(2, 200);
      move(1, 50);
      move(2, 250);
    });
    await waitFor(() =>
      expect(term.options.fontSize as number).toBeGreaterThan(start),
    );
    const zoomed = term.options.fontSize as number;
    expect(zoomed).toBeLessThanOrEqual(20);
    expect(await screen.findByText(`Terminal font size: ${zoomed}px`)).toBeInTheDocument();

    // A mouse pointer never changes the size.
    const mouse = new Event('pointerdown', { bubbles: true, cancelable: true });
    Object.assign(mouse, { pointerId: 9, pointerType: 'mouse', clientX: 10, clientY: 0 });
    stage.dispatchEvent(mouse);
    act(() => {
      const up = new Event('pointerup', { bubbles: true });
      Object.assign(up, { pointerId: 1, pointerType: 'touch' });
      stage.dispatchEvent(up);
      const up2 = new Event('pointerup', { bubbles: true });
      Object.assign(up2, { pointerId: 2, pointerType: 'touch' });
      stage.dispatchEvent(up2);
    });
    expect(term.options.fontSize as number).toBe(zoomed);
  });

  it('long-presses to select the word under the finger and offers copy / select all / paste / cancel', async () => {
    const a = makeTerminalSession({ id: 'sess-a', title: 'main' });
    routes([a]);
    renderApp('/hosts/1');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    const term = terminals()[0]!;
    const stage = document.querySelector('.term-xterm') as HTMLElement;
    // jsdom has no layout: make the host report a real rect.
    stage.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 800, height: 400, right: 800, bottom: 400, x: 0, y: 0, toJSON: () => ({}) }) as DOMRect;
    const writeText = vi.fn(async () => undefined);
    const readText = vi.fn(async () => 'pasted');
    vi.stubGlobal('navigator', {
      ...navigator,
      clipboard: { writeText, readText },
      platform: 'Linux',
      userAgent: 'Linux',
    });
    vi.useFakeTimers();
    try {
      const start = new Event('touchstart', { bubbles: true, cancelable: true });
      Object.assign(start, {
        touches: [{ clientX: 34, clientY: 28 }],
      });
      act(() => {
        stage.dispatchEvent(start);
        vi.advanceTimersByTime(500);
      });
    } finally {
      vi.useRealTimers();
    }
    await waitFor(() => expect(term.selected.length).toBeGreaterThan(0));
    const [selection] = term.selected;
    expect(selection!.row).toBe(0);
    expect(term.getSelection()).toContain('teemo');
    const bar = await screen.findByRole('toolbar', { name: 'Selection actions' });
    expect(within(bar).getByRole('button', { name: 'Copy selected text' })).toBeInTheDocument();
    expect(within(bar).getByRole('button', { name: 'Select all visible' })).toBeInTheDocument();
    expect(within(bar).getByRole('button', { name: 'Paste' })).toBeInTheDocument();
    expect(within(bar).getByRole('button', { name: 'Cancel selection' })).toBeInTheDocument();

    // Copy selection uses the clipboard API.
    fireEvent.click(within(bar).getByRole('button', { name: 'Copy selected text' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(expect.stringContaining('teemo')));
    expect(screen.queryByRole('toolbar', { name: 'Selection actions' })).not.toBeInTheDocument();

    // Long-press again (real timers now), then Select all marks the whole buffer.
    act(() => {
      const start = new Event('touchstart', { bubbles: true, cancelable: true });
      Object.assign(start, { touches: [{ clientX: 34, clientY: 28 }] });
      stage.dispatchEvent(start);
    });
    const bar2 = await screen.findByRole('toolbar', { name: 'Selection actions' }, { timeout: 2000 });
    fireEvent.click(within(bar2).getByRole('button', { name: 'Select all visible' }));
    expect(term.selectAllCalls).toBe(1);

    // Escape dismisses the bar.
    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() =>
      expect(screen.queryByRole('toolbar', { name: 'Selection actions' })).not.toBeInTheDocument(),
    );
  });
});

// ---------------------------------------------------------------------------
// A15 quick connect: no saved host, credentials in memory only.
// ---------------------------------------------------------------------------

describe('quick connect (A15)', () => {
  function quickRoutes(
    sessions = [] as ReturnType<typeof makeTerminalSession>[],
    overrides: Record<string, (input: RequestInfo | URL, init?: RequestInit) => Response | Promise<Response>> = {},
  ) {
    return mockApi({
      'GET /api/v1/auth/status': () => requests.status(true),
      'GET /api/v1/auth/me': () => requests.me(),
      'GET /api/v1/hosts': () => requests.hosts([makeHost()]),
      'GET /api/v1/host-groups': () => requests.groups([makeGroup()]),
      'GET /api/v1/terminal/sessions': () => requests.terminalSessions(sessions),
      ...overrides,
    });
  }


  async function openQuickDialog() {
    const { user } = renderApp('/quick');
    expect(await screen.findByText('No quick connections')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Connect' }));
    const dialog = await screen.findByRole('dialog', { name: 'Quick connect' });
    return { user, dialog };
  }

  it('renders the /quick page, empty state and rail entry without saved hosts', async () => {
    quickRoutes([], {
      'GET /api/v1/hosts': () => requests.hosts([]),
    });
    renderApp('/quick');
    expect(await screen.findByRole('heading', { name: 'Quick connect' })).toBeInTheDocument();
    expect(await screen.findByText('No quick connections')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'New connection' })).toBeInTheDocument();
    const rail = screen.getByRole('complementary', { name: 'Hosts' });
    expect(within(rail).getByRole('link', { name: 'Quick connect' })).toHaveAttribute('href', '/quick');
  });

  it('shows a real empty state with Quick connect and Sessions, and creates a quick session that opens a tab', async () => {
    const created = makeTerminalSession({
      id: 'quick-1',
      title: 'deploy@192.0.2.10:2222',
      host_id: null,
      host_name: 'deploy@192.0.2.10:2222',
      address: '192.0.2.10',
      port: 2222,
      username: 'deploy',
      quick: true,
    });
    const { calls } = quickRoutes([], {
      'POST /api/v1/terminal/sessions/quick': () => jsonResponse(201, created),
    });
    const { user } = renderApp('/quick');
    expect(await screen.findByText('No quick connections')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sessions' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Connect' }));
    const dialog = await screen.findByRole('dialog', { name: 'Quick connect' });
    await user.type(within(dialog).getByLabelText('Host'), '192.0.2.10');
    await user.clear(within(dialog).getByLabelText('Port'));
    await user.type(within(dialog).getByLabelText('Port'), '2222');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 's3cret');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));

    await waitFor(() => expect(jsonRequests(calls, 'POST', '/terminal/sessions/quick')).toHaveLength(1));
    const post = jsonRequests(calls, 'POST', '/terminal/sessions/quick')[0]!;
    expect(JSON.parse(post.body ?? '{}')).toEqual({
      address: '192.0.2.10',
      port: 2222,
      username: 'deploy',
      auth_type: 'password',
      password: 's3cret',
      jump_host_id: null,
      proxy_type: 'none',
    });
    expect(post.headers['X-CSRF-Token']).toBe('csrf-token-123');
    await waitFor(() => expect(sockets()).toHaveLength(1));
    expect(sockets()[0]!.url).toContain('/sessions/quick-1/ws');
    expect(await screen.findByRole('tab', { name: /deploy@192\.0\.2\.10:2222/ })).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: 'Quick connect' })).not.toBeInTheDocument();
  });

  it('validates the form before calling the API', async () => {
    const { calls } = quickRoutes();
    const { user, dialog } = await openQuickDialog();
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));
    expect(await within(dialog).findByText(/Enter a host name or IP address/)).toBeInTheDocument();
    expect(within(dialog).getByText(/Enter a username without spaces/)).toBeInTheDocument();
    expect(within(dialog).getByText('Enter the SSH password.')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'POST')).toBe(false);
  });

  it('switches to key auth and sends private key + passphrase, clearing the other credential', async () => {
    const created = makeTerminalSession({
      id: 'quick-key',
      title: 'deploy@host:22',
      host_id: null,
      host_name: 'deploy@host:22',
      address: 'host',
      username: 'deploy',
      quick: true,
    });
    const { calls } = quickRoutes([], {
      'POST /api/v1/terminal/sessions/quick': () => jsonResponse(201, created),
    });
    const { user, dialog } = await openQuickDialog();
    await user.type(within(dialog).getByLabelText('Host'), 'host');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 'will-be-cleared');
    await user.selectOptions(within(dialog).getByLabelText('Authentication'), 'private_key');
    expect(within(dialog).queryByLabelText('Password')).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Private key'), '-----BEGIN KEY-----');
    await user.type(within(dialog).getByLabelText(/Passphrase/), 'phrase');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));
    await waitFor(() => expect(jsonRequests(calls, 'POST', '/terminal/sessions/quick')).toHaveLength(1));
    expect(JSON.parse(jsonRequests(calls, 'POST', '/terminal/sessions/quick')[0]!.body!)).toMatchObject({
      auth_type: 'private_key',
      private_key: '-----BEGIN KEY-----',
      passphrase: 'phrase',
    });
    expect(JSON.parse(jsonRequests(calls, 'POST', '/terminal/sessions/quick')[0]!.body!)).not.toHaveProperty(
      'password',
    );
  });

  it('jump host and proxy clear each other and the payload carries the proxy fields', async () => {
    const saved = makeHost({ id: 7, name: 'bastion', address: 'bastion.lan', port: 22 });
    const created = makeTerminalSession({
      id: 'quick-proxy',
      title: 'deploy@192.0.2.10:22',
      host_id: null,
      host_name: 'deploy@192.0.2.10:22',
      address: '192.0.2.10',
      username: 'deploy',
      quick: true,
    });
    const { calls } = quickRoutes([], {
      'GET /api/v1/hosts': () => requests.hosts([saved]),
      'POST /api/v1/terminal/sessions/quick': () => jsonResponse(201, created),
    });
    const { user } = renderApp('/quick');
    await user.click(await screen.findByRole('button', { name: 'Connect' }));
    const dialog = await screen.findByRole('dialog', { name: 'Quick connect' });

    await user.selectOptions(within(dialog).getByLabelText('Jump host'), '7');
    await user.selectOptions(within(dialog).getByLabelText('Proxy'), 'socks5');
    expect(within(dialog).getByLabelText('Jump host')).toHaveValue('');
    expect(within(dialog).getByLabelText('Proxy port')).toHaveValue('1080');

    await user.selectOptions(within(dialog).getByLabelText('Jump host'), '7');
    expect(within(dialog).getByLabelText('Proxy')).toHaveValue('none');
    expect(within(dialog).queryByLabelText('Proxy port')).not.toBeInTheDocument();

    await user.selectOptions(within(dialog).getByLabelText('Proxy'), 'http');
    await user.type(within(dialog).getByLabelText('Host'), '192.0.2.10');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 'pw');
    await user.type(within(dialog).getByLabelText('Proxy host'), 'proxy.lan');
    await user.clear(within(dialog).getByLabelText('Proxy port'));
    await user.type(within(dialog).getByLabelText('Proxy port'), '3128');
    await user.type(within(dialog).getByLabelText(/Proxy username/), 'px');
    await user.type(within(dialog).getByLabelText('Proxy password'), 'pxpw');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));

    await waitFor(() => expect(jsonRequests(calls, 'POST', '/terminal/sessions/quick')).toHaveLength(1));
    expect(JSON.parse(jsonRequests(calls, 'POST', '/terminal/sessions/quick')[0]!.body!)).toMatchObject({
      jump_host_id: null,
      proxy_type: 'http',
      proxy_host: 'proxy.lan',
      proxy_port: 3128,
      proxy_username: 'px',
      proxy_password: 'pxpw',
    });
  });

  it('confirms an unverified host key, trusts it, retries the same request and opens the session', async () => {
    let attempts = 0;
    const created = makeTerminalSession({
      id: 'quick-trusted',
      title: 'deploy@192.0.2.10:22',
      host_id: null,
      host_name: 'deploy@192.0.2.10:22',
      address: '192.0.2.10',
      username: 'deploy',
      quick: true,
    });
    const hostKey = {
      host_key: '192.0.2.10:22',
      algorithm: 'ssh-ed25519',
      fingerprint_sha256: 'SHA256:observed',
      public_key: 'ssh-ed25519 AAAA',
      trusted: false,
    };
    const { calls } = quickRoutes([], {
      'POST /api/v1/terminal/sessions/quick': () => {
        attempts += 1;
        if (attempts === 1) {
          return jsonResponse(409, {
            error: {
              code: 'host_key_unverified',
              message: 'SSH host key is not trusted yet',
              host_key: hostKey,
              pending_token: 'pending-token-1',
            },
          });
        }
        return jsonResponse(201, created);
      },
      'POST /api/v1/known-hosts/trust': () =>
        jsonResponse(200, {
          known_host: {
            id: 3,
            host_key: hostKey.host_key,
            algorithm: hostKey.algorithm,
            fingerprint_sha256: hostKey.fingerprint_sha256,
            public_key: hostKey.public_key,
            created_at: '2026-03-01T12:00:00Z',
            updated_at: '2026-03-01T12:00:00Z',
          },
        }),
    });
    const { user } = renderApp('/quick');
    await user.click(await screen.findByRole('button', { name: 'Connect' }));
    const dialog = await screen.findByRole('dialog', { name: 'Quick connect' });
    await user.type(within(dialog).getByLabelText('Host'), '192.0.2.10');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 'pw');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));

    const keyDialog = await screen.findByRole('dialog', { name: /Confirm 192\.0\.2\.10:22’s host key/ });
    expect(within(keyDialog).getByText('SHA256:observed')).toBeInTheDocument();
    await user.click(within(keyDialog).getByRole('button', { name: 'Trust key and connect' }));

    await waitFor(() => expect(attempts).toBe(2));
    const trust = calls.find((call) => call.url === '/api/v1/known-hosts/trust');
    expect(JSON.parse(trust!.body!)).toEqual({ token: 'pending-token-1' });
    // Retried with the exact same input (credentials were kept in memory).
    const posts = jsonRequests(calls, 'POST', '/terminal/sessions/quick');
    expect(JSON.parse(posts[1]!.body!)).toEqual(JSON.parse(posts[0]!.body!));
    await waitFor(() => expect(sockets()).toHaveLength(1));
    await screen.findByRole('tab', { name: /deploy@192\.0\.2\.10:22/ });

    // The quick error code is shown instead of the generic copy.
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('refuses a changed host key, finds the pinned record and offers Forget host key', async () => {
    const observed = {
      host_key: '192.0.2.10:22',
      algorithm: 'ssh-ed25519',
      fingerprint_sha256: 'SHA256:new',
      public_key: 'ssh-ed25519 NEW',
      trusted: false,
    };
    const expected = {
      ...observed,
      fingerprint_sha256: 'SHA256:old',
      public_key: 'ssh-ed25519 OLD',
      trusted: true,
    };
    const { calls } = quickRoutes([], {
      'POST /api/v1/terminal/sessions/quick': () =>
        jsonResponse(409, {
          error: {
            code: 'host_key_mismatch',
            message: 'host key changed',
            host_key: observed,
            expected,
          },
        }),
      'GET /api/v1/known-hosts': () =>
        jsonResponse(200, {
          known_hosts: [
            {
              id: 11,
              ...expected,
              created_at: '2026-03-01T12:00:00Z',
              updated_at: '2026-03-01T12:00:00Z',
            },
          ],
        }),
      'DELETE /api/v1/known-hosts/11': () => new Response(null, { status: 204 }),
    });
    const { user } = renderApp('/quick');
    await user.click(await screen.findByRole('button', { name: 'Connect' }));
    const dialog = await screen.findByRole('dialog', { name: 'Quick connect' });
    await user.type(within(dialog).getByLabelText('Host'), '192.0.2.10');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 'pw');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));

    const keyDialog = await screen.findByRole('dialog', { name: /Host key mismatch for 192\.0\.2\.10:22/ });
    expect(within(keyDialog).getByText('SHA256:new')).toBeInTheDocument();
    expect(within(keyDialog).getByText('SHA256:old')).toBeInTheDocument();
    expect(within(keyDialog).queryByRole('button', { name: 'Trust key and connect' })).not.toBeInTheDocument();
    const forget = await within(keyDialog).findByRole('button', { name: 'Forget host key' });
    await user.click(forget);
    await waitFor(() =>
      expect(calls.some((call) => call.method === 'DELETE' && call.url === '/api/v1/known-hosts/11')).toBe(true),
    );
    expect(await within(keyDialog).findByText('Pinned key removed')).toBeInTheDocument();
  });

  it('shows a mapped error for too many sessions and keeps the dialog open with the values', async () => {
    quickRoutes([], {
      'POST /api/v1/terminal/sessions/quick': () =>
        jsonResponse(409, {
          error: { code: 'too_many_sessions', message: 'session limit reached' },
        }),
    });
    const { user, dialog } = await openQuickDialog();
    await user.type(within(dialog).getByLabelText('Host'), '192.0.2.10');
    await user.type(within(dialog).getByLabelText('Username'), 'deploy');
    await user.type(within(dialog).getByLabelText('Password'), 'pw');
    await user.click(within(dialog).getByRole('button', { name: 'Connect' }));
    expect(await within(dialog).findByText('Too many open sessions')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('Host')).toHaveValue('192.0.2.10');
  });

  it('lists quick sessions in Sessions from a saved-host workspace and navigates to /quick', async () => {
    const quick = makeTerminalSession({
      id: 'quick-9',
      title: 'deploy@192.0.2.10:22',
      host_id: null,
      host_name: 'deploy@192.0.2.10:22',
      address: '192.0.2.10',
      username: 'deploy',
      quick: true,
    });
    routes([quick]);
    const { user } = renderApp('/hosts/1');
    await screen.findByText('No open sessions on atlas');
    await user.click(screen.getByRole('button', { name: 'Sessions' }));
    const drawer = await screen.findByRole('dialog', { name: 'Sessions' });
    await user.click(within(drawer).getByRole('button', { name: 'deploy@192.0.2.10:22' }));
    expect(window.location.pathname).toBe('/quick');
    // The quick page lists and attaches to the live quick session.
    await waitFor(() => expect(sockets().some((s) => s.url.includes('/sessions/quick-9/ws'))).toBe(true));
  });

  it('restores quick sessions (not saved-host ones) on /quick and opens quick sessions from the drawer', async () => {
    const quick = makeTerminalSession({
      id: 'quick-live',
      title: 'deploy@192.0.2.10:22',
      host_id: null,
      host_name: 'deploy@192.0.2.10:22',
      address: '192.0.2.10',
      username: 'deploy',
      quick: true,
    });
    const saved = makeTerminalSession({ id: 'saved-1', title: 'atlas' });
    quickRoutes([quick, saved]);
    renderApp('/quick');
    expect(await screen.findByRole('tab', { name: /deploy@192\.0\.2\.10:22/ })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: /atlas/ })).not.toBeInTheDocument();
    await waitFor(() => expect(sockets()).toHaveLength(1));
    expect(sockets()[0]!.url).toContain('/sessions/quick-live/ws');
  });
});
