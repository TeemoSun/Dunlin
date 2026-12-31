import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TerminalSocket, type ConnectionStatus, type ProbeResult } from './connection';
import { RESIZE_DEBOUNCE_MS } from './connection';

/** Minimal scriptable WebSocket stand-in (jsdom has no real one). */
class FakeSocket {
  static OPEN = 1;
  static instances: FakeSocket[] = [];
  readyState = 0;
  binaryType = 'blob';
  sent: Array<string | Uint8Array> = [];
  closedByClient = false;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  url: string;

  constructor(url: string) {
    this.url = url;
    FakeSocket.instances.push(this);
  }

  send(data: string | Uint8Array): void {
    if (this.readyState !== 1) throw new Error('socket not open');
    this.sent.push(data);
  }

  close(): void {
    this.closedByClient = true;
    this.readyState = 3;
  }

  // --- test helpers ---
  open(): void {
    this.readyState = 1;
    this.onopen?.(new Event('open'));
  }

  text(payload: unknown): void {
    this.onmessage?.(new MessageEvent('message', { data: JSON.stringify(payload) }));
  }

  binary(bytes: Uint8Array): void {
    this.onmessage?.(new MessageEvent('message', { data: bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) }));
  }

  blob(bytes: Uint8Array): void {
    this.onmessage?.(new MessageEvent('message', { data: new Blob([bytes as BlobPart]) }));
  }

  serverClose(code: number, reason = ''): void {
    this.readyState = 3;
    this.onclose?.(new CloseEvent('close', { code, reason }));
  }
}

function hello(sessionId: string, overrides: Record<string, unknown> = {}) {
  return {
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
    },
    ...overrides,
  };
}

interface Harness {
  socket: TerminalSocket;
  statuses: ConnectionStatus[];
  frames: Array<{ tag: string; payload: Uint8Array }>;
  hellos: Array<{ rejoin: unknown }>;
  errors: Array<{ code: string }>;
  probe: ReturnType<typeof vi.fn>;
}

function makeSocket(overrides: Partial<ConstructorParameters<typeof TerminalSocket>[0]> = {}): Harness {
  FakeSocket.instances = [];
  const statuses: ConnectionStatus[] = [];
  const frames: Array<{ tag: string; payload: Uint8Array }> = [];
  const hellos: Array<{ rejoin: unknown }> = [];
  const errors: Array<{ code: string }> = [];
  const probe = vi.fn(async (): Promise<ProbeResult | null> => ({ state: 'running' }));
  const socket = new TerminalSocket({
    sessionId: 'session-1',
    wsUrl: '/api/v1/terminal/sessions/session-1/ws',
    createSocket: (url) => new FakeSocket(url) as unknown as WebSocket,
    probeSession: probe,
    visibilityDocument: null,
    onlineWindow: null,
    onFrame: (tag, payload) => frames.push({ tag, payload }),
    onHello: (_hello, rejoin) => hellos.push({ rejoin }),
    onStatus: (status) => statuses.push(status),
    onEvent: (event) => {
      if (event.type === 'error') errors.push({ code: event.code });
    },
    ...overrides,
  });
  return { socket, statuses, frames, hellos, errors, probe };
}

async function flush(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

describe('TerminalSocket', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('resolves relative ws URLs against the page origin', () => {
    // jsdom default URL is http://localhost/
    const h = makeSocket({ wsUrl: '/api/v1/terminal/sessions/x/ws' });
    h.socket.connect();
    expect(FakeSocket.instances[0]?.url).toBe('ws://localhost/api/v1/terminal/sessions/x/ws');
    h.socket.dispose();
  });

  it('accepts an absolute ws URL unchanged', () => {
    const h = makeSocket({ wsUrl: 'wss://example.test/ws' });
    h.socket.connect();
    expect(FakeSocket.instances[0]?.url).toBe('wss://example.test/ws');
    h.socket.dispose();
  });

  it('sends pong on ping, answers hello with attached, and surfaces events', () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    expect(h.statuses.at(-1)?.kind).toBe('attached');
    expect(h.hellos[0]?.rejoin).toBeNull();

    ws.text({ type: 'ping', ts: 12345 });
    expect(JSON.parse(ws.sent.at(-1) as string)).toEqual({ type: 'pong', ts: 12345 });

    ws.text({ type: 'title', title: 'build' });
    ws.text({ type: 'state', state: 'suspended', reason: 'manual' });
    expect(h.statuses.at(-1)).toEqual({ kind: 'suspended', reason: 'suspended' });

    ws.text({ type: 'ended', reason: 'shell_exited' });
    expect(h.statuses.at(-1)).toEqual({ kind: 'ended', reason: 'shell_exited' });

    ws.text({ type: 'error', code: 'invalid_resize' });
    // invalid_resize is reported as an event but must not change the
    // connection status or stop retries.
    expect(h.statuses.at(-1)?.kind).toBe('ended');
    expect(h.errors).toEqual([{ code: 'invalid_resize' }]);

    ws.text({ type: 'error', code: 'invalid_message', message: 'bad' });
    expect(h.errors).toEqual([{ code: 'invalid_resize' }, { code: 'invalid_message' }]);
    expect(h.statuses.at(-1)).toEqual({ kind: 'error', code: 'invalid_message', message: 'bad' });
    h.socket.dispose();
  });

  it('delivers replay, snapshot and output frames in order with the tag stripped', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1', { replay_bytes: 4 }));
    ws.binary(new Uint8Array([1, 0x61, 0x62]));
    ws.binary(new Uint8Array([1, 0x63, 0x64]));
    ws.binary(new Uint8Array([2, 0x1b, 0x5b, 0x32, 0x4a]));
    ws.binary(new Uint8Array([3, 0x24]));
    await flush();
    expect(h.frames.map((frame) => frame.tag)).toEqual(['replay', 'replay', 'snapshot', 'output']);
    expect(Array.from(h.frames[0]!.payload)).toEqual([0x61, 0x62]);
    expect(Array.from(h.frames[2]!.payload)).toEqual([0x1b, 0x5b, 0x32, 0x4a]);
    expect(Array.from(h.frames[3]!.payload)).toEqual([0x24]);
    // Unknown tags are dropped, never rendered as output.
    ws.binary(new Uint8Array([9, 1, 2, 3]));
    ws.binary(new Uint8Array([1]));
    await flush();
    expect(h.frames).toHaveLength(4);
    h.socket.dispose();
  });

  it('handles Blob binary frames asynchronously without reordering', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.blob(new Uint8Array([3, 0x41]));
    ws.binary(new Uint8Array([3, 0x42]));
    ws.blob(new Uint8Array([3, 0x43]));
    // Blob reads in jsdom complete via a macrotask; let both the microtasks
    // and timers run while keeping the delivery order.
    for (let i = 0; i < 5; i += 1) {
      await flush();
      vi.advanceTimersByTime(0);
    }
    expect(h.frames.map((frame) => Array.from(frame.payload)[0])).toEqual([0x41, 0x42, 0x43]);
    h.socket.dispose();
  });

  it('sends input as binary only while attached', () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    // Not open yet: input is dropped rather than queued.
    h.socket.sendInput(new Uint8Array([0x61]));
    expect(ws.sent).toHaveLength(0);
    ws.open();
    // Once open, input is forwarded; before open it was dropped above.
    ws.text(hello('session-1'));
    h.socket.sendInput(new Uint8Array([0x61, 0x0d]));
    expect(ws.sent.at(-1)).toEqual(new Uint8Array([0x61, 0x0d]));
    h.socket.dispose();
  });

  it('debounces resize and only sends when the size changes', () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.sent = [];
    h.socket.requestResize(100, 30);
    h.socket.requestResize(101, 31);
    h.socket.requestResize(102, 32);
    vi.advanceTimersByTime(RESIZE_DEBOUNCE_MS - 1);
    expect(ws.sent).toHaveLength(0);
    vi.advanceTimersByTime(1);
    expect(ws.sent.map((item) => JSON.parse(item as string))).toEqual([
      { type: 'resize', cols: 102, rows: 32 },
    ]);
    // The same size again is not sent.
    h.socket.requestResize(102, 32);
    vi.advanceTimersByTime(RESIZE_DEBOUNCE_MS);
    expect(ws.sent).toHaveLength(1);
    // Clamped to 1–1000.
    h.socket.requestResize(5000, 0);
    vi.advanceTimersByTime(RESIZE_DEBOUNCE_MS);
    expect(JSON.parse(ws.sent.at(-1) as string)).toEqual({ type: 'resize', cols: 1000, rows: 1 });
    h.socket.dispose();
  });

  it('does not resend the hello dimensions as a resize', () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.sent = [];
    h.socket.requestResize(80, 24);
    vi.advanceTimersByTime(RESIZE_DEBOUNCE_MS);
    expect(ws.sent).toHaveLength(0);
    h.socket.dispose();
  });

  it('auto-reconnects with backoff on 4002 and abnormal closes, sending ping after hello', async () => {
    const h = makeSocket();
    h.socket.connect();
    const first = FakeSocket.instances[0]!;
    first.open();
    first.text(hello('session-1'));
    first.serverClose(4002, 'heartbeat_timeout');
    await flush();
    expect(h.statuses.at(-1)).toMatchObject({ kind: 'reconnecting', attempt: 1, cause: 'heartbeat' });
    vi.advanceTimersByTime(999);
    expect(FakeSocket.instances).toHaveLength(1);
    vi.advanceTimersByTime(1);
    await flush();
    expect(FakeSocket.instances).toHaveLength(2);
    const second = FakeSocket.instances[1]!;
    second.open();
    second.text(hello('session-1'));
    await flush();
    expect(h.statuses.at(-1)?.kind).toBe('attached');
    // The rejoin info records that this connection returned.
    expect(h.hellos.at(-1)?.rejoin).toMatchObject({ replayTruncated: false });

    // A successful attach reset the backoff, so the next drop starts at 1s.
    second.serverClose(4002, 'slow_consumer');
    await flush();
    expect(h.statuses.at(-1)).toMatchObject({ kind: 'reconnecting', attempt: 1, cause: 'slow_consumer' });
    vi.advanceTimersByTime(999);
    expect(FakeSocket.instances).toHaveLength(2);
    vi.advanceTimersByTime(1);
    await flush();
    expect(FakeSocket.instances).toHaveLength(3);
    h.socket.dispose();
  });

  it('stops immediately on 4000, 4001, 4003, 4004 and 1008', async () => {
    for (const [code, expected] of [
      [4000, { kind: 'suspended', reason: 'suspended' }],
      [4001, { kind: 'suspended', reason: 'replaced' }],
      [4003, { kind: 'ended', reason: 'unknown' }],
      [4004, { kind: 'ended', reason: 'server_shutdown' }],
      [1008, { kind: 'error', code: 'protocol_error' }],
    ] as const) {
      const h = makeSocket();
      h.socket.connect();
      const ws = FakeSocket.instances[0]!;
      ws.open();
      ws.text(hello('session-1'));
      ws.serverClose(code, '');
      await flush();
      expect(h.statuses.at(-1)).toEqual(expected);
      vi.advanceTimersByTime(60000);
      await flush();
      expect(FakeSocket.instances).toHaveLength(1);
      expect(h.probe).not.toHaveBeenCalled();
      h.socket.dispose();
    }
  });

  it('records the ended reason from an ended event before the close', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.text({ type: 'ended', reason: 'shell_exited' });
    ws.serverClose(4003, 'ended');
    await flush();
    expect(h.statuses.at(-1)).toEqual({ kind: 'ended', reason: 'shell_exited' });
    h.socket.dispose();
  });

  it('probes the session after two failed attempts and stops when it is gone', async () => {
    const probe = vi.fn(async (): Promise<ProbeResult | null> => ({ state: 'ended', end_reason: 'server_restart' }));
    const h = makeSocket({ probeSession: probe });
    h.socket.connect();
    const first = FakeSocket.instances[0]!;
    first.open();
    first.text(hello('session-1'));
    first.serverClose(1006, '');
    await flush();
    vi.advanceTimersByTime(1000);
    await flush();
    expect(FakeSocket.instances).toHaveLength(2);
    const second = FakeSocket.instances[1]!;
    second.open();
    second.serverClose(1006, '');
    await flush();
    expect(h.statuses.at(-1)).toMatchObject({ kind: 'reconnecting', attempt: 2 });
    vi.advanceTimersByTime(2000);
    await flush();
    await flush();
    expect(probe).toHaveBeenCalledWith('session-1');
    expect(FakeSocket.instances).toHaveLength(2);
    expect(h.statuses.at(-1)).toEqual({ kind: 'ended', reason: 'server_restart' });
    h.socket.dispose();
  });

  it('stops when the probe says the session is gone or the server is shutting down', async () => {
    for (const [probeResult, expected] of [
      [null, { kind: 'error', code: 'session_gone' }],
      [{ state: 'server_shutdown' }, { kind: 'ended', reason: 'server_shutdown' }],
      [{ state: 'unauthorised' }, { kind: 'error', code: 'unauthenticated' }],
    ] as const) {
      const probe = vi.fn(async (): Promise<ProbeResult | null> => probeResult as ProbeResult | null);
      const h = makeSocket({ probeSession: probe });
      h.socket.connect();
      const ws = FakeSocket.instances[0]!;
      ws.open();
      ws.text(hello('session-1'));
      ws.serverClose(1006, '');
      await flush();
      vi.advanceTimersByTime(1000);
      await flush();
      const second = FakeSocket.instances[1]!;
      second.open();
      second.serverClose(1006, '');
      await flush();
      vi.advanceTimersByTime(2000);
      await flush();
      await flush();
      expect(h.statuses.at(-1)).toEqual(expected);
      vi.advanceTimersByTime(60000);
      expect(FakeSocket.instances).toHaveLength(2);
      h.socket.dispose();
    }
  });

  it('continues retrying when the probe says the session is still running', async () => {
    const probe = vi.fn(async (): Promise<ProbeResult | null> => ({ state: 'running' }));
    const h = makeSocket({ probeSession: probe });
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.serverClose(1006, '');
    await flush();
    vi.advanceTimersByTime(1000);
    await flush();
    const second = FakeSocket.instances[1]!;
    second.open();
    second.serverClose(1006, '');
    await flush();
    vi.advanceTimersByTime(2000);
    await flush();
    await flush();
    expect(probe).toHaveBeenCalled();
    expect(FakeSocket.instances).toHaveLength(3);
    h.socket.dispose();
  });

  it('sends the close action and resolves once the server closes', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.sent = [];
    const pending = h.socket.requestClose('suspend');
    expect(JSON.parse(ws.sent[0] as string)).toEqual({ type: 'close', action: 'suspend' });
    ws.serverClose(4000, 'suspended');
    await expect(pending).resolves.toBe(true);
    await flush();
    expect(h.statuses.at(-1)).toEqual({ kind: 'suspended', reason: 'suspended' });
    // No reconnect after a requested close.
    vi.advanceTimersByTime(60000);
    expect(FakeSocket.instances).toHaveLength(1);
    h.socket.dispose();
  });

  it('sends close action end and resolves on 4003', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    const pending = h.socket.requestClose('end');
    expect(JSON.parse(ws.sent.at(-1) as string)).toEqual({ type: 'close', action: 'end' });
    ws.text({ type: 'ended', reason: 'user_requested' });
    ws.serverClose(4003, 'ended');
    await expect(pending).resolves.toBe(true);
    await flush();
    expect(h.statuses.at(-1)).toEqual({ kind: 'ended', reason: 'user_requested' });
    h.socket.dispose();
  });

  it('resolves false when the socket is not attached', async () => {
    const h = makeSocket();
    h.socket.connect();
    await expect(h.socket.requestClose('suspend')).resolves.toBe(false);
    h.socket.dispose();
  });

  it('retryNow skips the pending backoff', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.serverClose(1006, '');
    await flush();
    expect(FakeSocket.instances).toHaveLength(1);
    h.socket.retryNow();
    await flush();
    expect(FakeSocket.instances).toHaveLength(2);
    h.socket.dispose();
  });

  it('does not reconnect after dispose', async () => {
    const h = makeSocket();
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    h.socket.dispose();
    ws.serverClose(1006, '');
    await flush();
    vi.advanceTimersByTime(60000);
    await flush();
    expect(FakeSocket.instances).toHaveLength(1);
  });

  it('reports a rejoin on manual attach after 4000 with the elapsed time', async () => {
    let now = 1000;
    const h = makeSocket({ now: () => now, startedAsRejoin: false });
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.serverClose(4000, '');
    await flush();
    now = 1000 + 5 * 60 * 1000;
    h.socket.attach();
    await flush();
    const second = FakeSocket.instances[1]!;
    second.open();
    second.text(hello('session-1'));
    await flush();
    expect(h.hellos.at(-1)?.rejoin).toMatchObject({ awayMs: 300000 });
    h.socket.dispose();
  });

  it('marks a first hello as a rejoin when the pane was restored (initialAwayMs)', async () => {
    let now = 10000;
    const h = makeSocket({ startedAsRejoin: true, initialAwayMs: 134000, now: () => now });
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1', { replay_truncated: true }));
    await flush();
    expect(h.hellos[0]?.rejoin).toMatchObject({ awayMs: 134000, replayTruncated: true });
    h.socket.dispose();
  });

  it('nudges a stalled retry when the page becomes visible', async () => {
    const listeners = new Map<string, Set<() => void>>();
    const fakeDocument = {
      visibilityState: 'hidden',
      addEventListener: (type: string, handler: () => void) => {
        if (!listeners.has(type)) listeners.set(type, new Set());
        listeners.get(type)!.add(handler);
      },
      removeEventListener: (type: string, handler: () => void) => {
        listeners.get(type)?.delete(handler);
      },
    } as unknown as Document;
    const h = makeSocket({ visibilityDocument: fakeDocument });
    h.socket.connect();
    const ws = FakeSocket.instances[0]!;
    ws.open();
    ws.text(hello('session-1'));
    ws.serverClose(1006, '');
    await flush();
    expect(FakeSocket.instances).toHaveLength(1);
    (fakeDocument as unknown as { visibilityState: string }).visibilityState = 'visible';
    for (const handler of listeners.get('visibilitychange') ?? []) handler();
    await flush();
    expect(FakeSocket.instances).toHaveLength(2);
    h.socket.dispose();
  });
});
