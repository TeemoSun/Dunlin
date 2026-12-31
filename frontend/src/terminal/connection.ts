/**
 * Terminal WebSocket controller (backend/API.md §5B.4).
 *
 * One TerminalSocket owns one WebSocket for one session. It is deliberately
 * framework-free so the protocol, heartbeat, resize debounce, close-code
 * handling and reconnect policy can be unit-tested with a fake WebSocket.
 *
 * The caller (TerminalPane) owns the xterm instance: frames are delivered
 * through `onFrame` in wire order, and every control event through `onEvent`.
 */
import { ApiError } from '../api/client';
import { getTerminalSession } from '../api/endpoints';
import {
  binaryToBytes,
  decodeBinaryFrame,
  encodeControl,
  parseServerEvent,
  type BinaryTag,
  type ControlMessage,
  type ServerHello,
  type ServerTextEvent,
} from './protocol';
import { decideOnClose, type ReconnectState } from './reconnect';

export type ReconnectCause = 'network' | 'heartbeat' | 'slow_consumer';

export interface RejoinInfo {
  /** Milliseconds the browser was away, when this client measured it. */
  awayMs: number | null;
  replayTruncated: boolean;
  /** Client timestamp of the reattach. */
  at: number;
}

export type ConnectionStatus =
  | { kind: 'connecting'; attempt: number }
  | { kind: 'attached'; hello: ServerHello; rejoin: RejoinInfo | null }
  | { kind: 'reconnecting'; attempt: number; nextRetryAt: number; cause: ReconnectCause }
  | { kind: 'suspended'; reason: 'suspended' | 'replaced' }
  | { kind: 'ended'; reason: string }
  | { kind: 'error'; code: string; message?: string };

export interface ProbeResult {
  /** running | suspended | ended | server_shutdown | unauthorised | unknown */
  state: string;
  end_reason?: string;
}

export interface TerminalSocketOptions {
  sessionId: string;
  wsUrl: string;
  /**
   * True when this attach returns to an existing session (a restored tab or a
   * page refresh) rather than a session this page just created. Controls
   * whether the first hello shows the "Session rejoined" strip.
   */
  startedAsRejoin?: boolean;
  /**
   * How long before mount the server last saw this session (used only for
   * the first rejoined hello when the client did not witness the disconnect;
   * derived from the session's updated_at while suspended, never invented).
   */
  initialAwayMs?: number | null;
  onFrame?: (tag: BinaryTag, payload: Uint8Array) => void;
  onEvent?: (event: ServerTextEvent) => void;
  onHello?: (hello: ServerHello, rejoin: RejoinInfo | null) => void;
  onStatus?: (status: ConnectionStatus) => void;
  createSocket?: (url: string) => WebSocket;
  probeSession?: (sessionId: string) => Promise<ProbeResult | null>;
  now?: () => number;
  /** Test seam; production uses document/window. */
  visibilityDocument?: Document | null;
  onlineWindow?: Window | null;
}

export const RESIZE_DEBOUNCE_MS = 120;
export const DEFAULT_HEARTBEAT_INTERVAL_MS = 15000;
export const CLOSE_CONFIRM_TIMEOUT_MS = 2500;

const WS_OPEN = 1;

export function resolveWsUrl(wsUrl: string): string {
  if (/^wss?:\/\//i.test(wsUrl)) return wsUrl;
  const origin =
    typeof window !== 'undefined' && window.location
      ? `${window.location.protocol === 'https:' ? 'wss' : 'ws'}://${window.location.host}`
      : '';
  return `${origin}${wsUrl.startsWith('/') ? wsUrl : `/${wsUrl}`}`;
}

async function defaultProbe(sessionId: string): Promise<ProbeResult | null> {
  try {
    const session = await getTerminalSession(sessionId);
    return { state: session.state, end_reason: session.end_reason };
  } catch (error) {
    if (error instanceof ApiError) {
      if (error.status === 404 || error.status === 403) return null;
      if (error.status === 503) return { state: 'server_shutdown' };
      if (error.status === 401) return { state: 'unauthorised' };
    }
    return { state: 'unknown' };
  }
}

export class TerminalSocket {
  readonly sessionId: string;
  private readonly wsUrl: string;
  private readonly options: TerminalSocketOptions;
  private readonly now: () => number;
  private readonly createSocket: (url: string) => WebSocket;
  private readonly probeSession: (sessionId: string) => Promise<ProbeResult | null>;
  private readonly visibilityDocument: Document | null;
  private readonly onlineWindow: Window | null;

  private ws: WebSocket | null = null;
  private disposed = false;
  private wanted = true;
  /** Consecutive reconnect attempts since the last successful hello. */
  private attempt = 0;
  private everAttached = false;
  private attachRequestedRejoin = false;
  private startedAsRejoin: boolean;
  /** When the session went away by itself (close, suspend); cleared on hello. */
  private awaySince: number | null = null;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private resizeTimer: ReturnType<typeof setTimeout> | null = null;
  private pendingResize: { cols: number; rows: number } | null = null;
  private lastResize: { cols: number; rows: number } | null = null;
  private heartbeatIntervalMs = DEFAULT_HEARTBEAT_INTERVAL_MS;
  private lastServerActivity = 0;
  private closeAction: 'suspend' | 'end' | null = null;
  private endedReason: string | null = null;
  private closeWaiters: Array<(sent: boolean) => void> = [];
  private chain: Promise<void> | null = null;
  private status: ConnectionStatus | null = null;
  private readonly onVisibilityChange: () => void;
  private readonly onOnline: () => void;

  constructor(options: TerminalSocketOptions) {
    this.options = options;
    this.sessionId = options.sessionId;
    this.wsUrl = options.wsUrl;
    this.startedAsRejoin = options.startedAsRejoin === true;
    this.now = options.now ?? (() => Date.now());
    if (this.startedAsRejoin && typeof options.initialAwayMs === 'number' && options.initialAwayMs >= 0) {
      this.awaySince = this.now() - options.initialAwayMs;
    }
    this.createSocket =
      options.createSocket ??
      ((url: string) => {
        const socket = new WebSocket(url);
        socket.binaryType = 'arraybuffer';
        return socket;
      });
    this.probeSession = options.probeSession ?? defaultProbe;
    this.visibilityDocument =
      options.visibilityDocument !== undefined ? options.visibilityDocument : typeof document !== 'undefined' ? document : null;
    this.onlineWindow =
      options.onlineWindow !== undefined ? options.onlineWindow : typeof window !== 'undefined' ? window : null;

    this.onVisibilityChange = () => {
      if (this.visibilityDocument?.visibilityState === 'visible') {
        this.nudge();
      }
    };
    this.onOnline = () => this.nudge();
  }

  /** The initial attach. */
  connect(): void {
    if (this.disposed) return;
    this.attachListeners();
    this.wanted = true;
    this.openSocket();
  }

  /** Manual reattach after a suspend (4000) or replaced (4001) or error. */
  attach(): void {
    if (this.disposed) return;
    if (this.ws && this.ws.readyState === WS_OPEN) return;
    if (this.status && this.status.kind === 'attached') return;
    this.attachRequestedRejoin = true;
    this.wanted = true;
    this.attempt = 0;
    this.clearRetry();
    this.attachListeners();
    this.openSocket();
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.wanted = false;
    this.clearRetry();
    this.clearResizeTimer();
    this.resolveCloseWaiters(false);
    this.detachListeners();
    this.disposeSocket();
    this.ws = null;
  }

  /** Sends raw terminal input as a binary frame (keyboard, paste, key bar). */
  sendInput(data: Uint8Array): void {
    if (this.disposed || this.closeAction) return;
    const ws = this.ws;
    if (!ws || ws.readyState !== WS_OPEN) return;
    try {
      ws.send(data);
    } catch {
      /* The close handler will decide what to do next. */
    }
  }

  /**
   * Debounced, change-only resize. Values outside 1–1000 are clamped (the
   * server rejects out-of-range values with invalid_resize and ignores them).
   */
  requestResize(cols: number, rows: number): void {
    if (this.disposed) return;
    const next = {
      cols: Math.min(1000, Math.max(1, Math.round(cols))),
      rows: Math.min(1000, Math.max(1, Math.round(rows))),
    };
    if (this.lastResize && this.lastResize.cols === next.cols && this.lastResize.rows === next.rows) {
      this.pendingResize = null;
      return;
    }
    if (this.pendingResize && this.pendingResize.cols === next.cols && this.pendingResize.rows === next.rows) {
      return;
    }
    this.pendingResize = next;
    if (this.resizeTimer !== null) return;
    this.resizeTimer = setTimeout(() => {
      this.resizeTimer = null;
      this.flushResize();
    }, RESIZE_DEBOUNCE_MS);
  }

  /** Immediately sends the pending size if it differs from the last sent one. */
  flushResize(): void {
    this.clearResizeTimer();
    const pending = this.pendingResize;
    if (!pending) return;
    if (this.lastResize && this.lastResize.cols === pending.cols && this.lastResize.rows === pending.rows) {
      this.pendingResize = null;
      return;
    }
    if (!this.isAttachedOpen()) return;
    if (!this.send({ type: 'resize', cols: pending.cols, rows: pending.rows })) return;
    this.lastResize = pending;
    this.pendingResize = null;
  }

  /**
   * Close-tab flow (B8): sends `{"type":"close","action":...}` and resolves
   * true once the server closed the connection. Resolves false when the
   * socket is not open (the caller should use the REST fallback) or when the
   * server did not close within the timeout.
   */
  requestClose(action: 'suspend' | 'end'): Promise<boolean> {
    if (this.disposed) return Promise.resolve(false);
    const ws = this.ws;
    if (!ws || ws.readyState !== WS_OPEN) return Promise.resolve(false);
    this.closeAction = action;
    this.wanted = false;
    this.clearRetry();
    return new Promise<boolean>((resolve) => {
      const timer = setTimeout(() => {
        const index = this.closeWaiters.indexOf(waiter);
        if (index >= 0) this.closeWaiters.splice(index, 1);
        resolve(false);
      }, CLOSE_CONFIRM_TIMEOUT_MS);
      const waiter = (sent: boolean) => {
        clearTimeout(timer);
        resolve(sent);
      };
      this.closeWaiters.push(waiter);
      if (!this.send({ type: 'close', action })) {
        this.closeAction = null;
        this.wanted = true;
        const index = this.closeWaiters.indexOf(waiter);
        if (index >= 0) this.closeWaiters.splice(index, 1);
        clearTimeout(timer);
        resolve(false);
      }
    });
  }

  /** "Retry now" from the reconnect strip: skip the wait and reconnect. */
  retryNow(): void {
    if (this.disposed || !this.wanted) return;
    if (this.ws && this.ws.readyState === WS_OPEN) return;
    this.clearRetry();
    this.attachRequestedRejoin = true;
    this.emitStatus({
      kind: 'reconnecting',
      attempt: Math.max(1, this.attempt),
      nextRetryAt: this.now(),
      cause: 'network',
    });
    this.openSocket();
  }

  /** Current status, for late subscribers. */
  getStatus(): ConnectionStatus | null {
    return this.status;
  }

  /**
   * Called when the page becomes visible or the network comes back. Browser
   * background throttling can delay timers; this makes the retry or the
   * heartbeat proactive instead of waiting for a throttled timer.
   */
  nudge(): void {
    if (this.disposed || !this.wanted) return;
    if (this.retryTimer !== null) {
      this.clearRetry();
      void this.tryReconnect(this.attempt);
      return;
    }
    if (this.status?.kind === 'attached') {
      const idle = this.now() - this.lastServerActivity;
      if (idle > this.heartbeatIntervalMs * 1.2 || !this.ws || this.ws.readyState !== WS_OPEN) {
        if (this.ws && this.ws.readyState === WS_OPEN) {
          this.send({ type: 'ping', ts: this.now() });
        }
      }
    }
  }

  // -------------------------------------------------------------------------
  // Internals
  // -------------------------------------------------------------------------

  private attachListeners(): void {
    this.visibilityDocument?.addEventListener('visibilitychange', this.onVisibilityChange);
    this.onlineWindow?.addEventListener('online', this.onOnline);
  }

  private detachListeners(): void {
    this.visibilityDocument?.removeEventListener('visibilitychange', this.onVisibilityChange);
    this.onlineWindow?.removeEventListener('online', this.onOnline);
  }

  private emitStatus(status: ConnectionStatus): void {
    this.status = status;
    this.options.onStatus?.(status);
  }

  private isAttachedOpen(): boolean {
    return this.status?.kind === 'attached' && this.ws !== null && this.ws.readyState === WS_OPEN;
  }

  private send(message: ControlMessage): boolean {
    const ws = this.ws;
    if (!ws || ws.readyState !== WS_OPEN) return false;
    try {
      ws.send(encodeControl(message));
      return true;
    } catch {
      return false;
    }
  }

  private clearRetry(): void {
    if (this.retryTimer !== null) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }

  private clearResizeTimer(): void {
    if (this.resizeTimer !== null) {
      clearTimeout(this.resizeTimer);
      this.resizeTimer = null;
    }
  }

  private resolveCloseWaiters(sent: boolean): void {
    const waiters = this.closeWaiters;
    this.closeWaiters = [];
    for (const waiter of waiters) waiter(sent);
  }

  private disposeSocket(): void {
    const ws = this.ws;
    if (!ws) return;
    try {
      ws.onopen = null;
      ws.onmessage = null;
      ws.onerror = null;
      ws.onclose = null;
      ws.close();
    } catch {
      /* already closed */
    }
  }

  private openSocket(): void {
    if (this.disposed) return;
    this.disposeSocket();
    this.ws = null;
    let ws: WebSocket;
    try {
      ws = this.createSocket(resolveWsUrl(this.wsUrl));
    } catch {
      this.ws = null;
      this.handleSocketFailure(null);
      return;
    }
    this.ws = ws;
    try {
      ws.binaryType = 'arraybuffer';
    } catch {
      /* not all fakes allow setting it */
    }
    if (!this.everAttached && this.attempt === 0) {
      this.emitStatus({ kind: 'connecting', attempt: 0 });
    }
    ws.onopen = () => {
      if (this.ws !== ws) return;
      this.lastServerActivity = this.now();
    };
    ws.onmessage = (event: MessageEvent) => {
      if (this.ws !== ws) return;
      const data: unknown = event.data;
      // Text frames and ArrayBuffer/TypedArray binary frames are handled
      // synchronously, in delivery order. Only a Blob (a browser that ignored
      // binaryType) needs an await; it is queued to keep frame order intact.
      if (typeof data === 'string') {
        this.handleText(data);
        return;
      }
      if (data instanceof ArrayBuffer || ArrayBuffer.isView(data)) {
        const bytes =
          data instanceof ArrayBuffer
            ? new Uint8Array(data)
            : new Uint8Array(
                (data as ArrayBufferView).buffer,
                (data as ArrayBufferView).byteOffset,
                (data as ArrayBufferView).byteLength,
              );
        this.enqueue(() => this.deliverFrame(bytes));
        return;
      }
      // A Blob is read asynchronously; it is queued so that ordering with
      // later frames and with a close event is preserved.
      this.enqueue(() => this.handleMessage(ws, data));
    };
    ws.onerror = () => {
      /* A close event follows; nothing to do here. */
    };
    ws.onclose = (event: CloseEvent) => {
      if (this.ws !== ws) return;
      // If a Blob decode is still pending, let it finish first so the last
      // frame is not lost behind the close.
      this.enqueue(() => this.handleClose(event));
    };
  }

  /**
   * Runs `task` immediately when nothing is pending, otherwise behind the
   * pending async work (Blob decoding). Synchronous frames therefore keep
   * their delivery order relative to an async frame.
   */
  private enqueue(task: () => void | Promise<void>): void {
    const run = () => {
      try {
        const result = task();
        if (result instanceof Promise) {
          return result.catch(() => {
            /* A malformed frame must never break the queue. */
          });
        }
      } catch {
        /* ignore */
      }
      return undefined;
    };
    if (this.chain === null) {
      const result = run();
      if (result) {
        this.chain = result.finally(() => {
          this.chain = null;
        });
      }
      return;
    }
    this.chain = this.chain.then(run).finally(() => {
      this.chain = null;
    });
  }

  private deliverFrame(bytes: Uint8Array): void {
    const frame = decodeBinaryFrame(bytes);
    if (!frame || frame.payload.byteLength === 0) return;
    this.lastServerActivity = this.now();
    this.options.onFrame?.(frame.tag, frame.payload);
  }

  private async handleMessage(ws: WebSocket, data: unknown): Promise<void> {
    if (this.ws !== ws || this.disposed) return;
    const bytes = await binaryToBytes(data);
    if (!bytes || this.ws !== ws || this.disposed) return;
    this.deliverFrame(bytes);
  }

  private handleText(raw: string): void {
    const event = parseServerEvent(raw);
    if (!event) return;
    this.lastServerActivity = this.now();
    this.options.onEvent?.(event);
    switch (event.type) {
      case 'hello': {
        const wasRejoin =
          this.startedAsRejoin || this.attachRequestedRejoin || this.everAttached;
        const awaySince = this.awaySince;
        const rejoin: RejoinInfo | null = wasRejoin
          ? {
              awayMs: awaySince === null ? null : Math.max(0, this.now() - awaySince),
              replayTruncated: event.replay_truncated,
              at: this.now(),
            }
          : null;
        this.startedAsRejoin = false;
        this.attachRequestedRejoin = false;
        this.everAttached = true;
        this.attempt = 0;
        this.awaySince = null;
        this.heartbeatIntervalMs =
          event.heartbeat_interval_ms > 0 ? event.heartbeat_interval_ms : DEFAULT_HEARTBEAT_INTERVAL_MS;
        const cols = event.snapshot.cols;
        const rows = event.snapshot.rows;
        if (cols > 0 && rows > 0) {
          this.lastResize = { cols, rows };
        } else {
          this.lastResize = null;
        }
        this.options.onHello?.(event, rejoin);
        this.emitStatus({ kind: 'attached', hello: event, rejoin });
        // A resize that happened while the socket was down is sent now.
        this.flushResize();
        break;
      }
      case 'ping':
        this.send({ type: 'pong', ts: event.ts });
        break;
      case 'state':
        if (event.state === 'suspended') {
          this.emitStatus({ kind: 'suspended', reason: 'suspended' });
        }
        break;
      case 'ended':
        this.endedReason = event.reason;
        this.emitStatus({ kind: 'ended', reason: event.reason });
        break;
      case 'error':
        if (event.code !== 'invalid_resize') {
          this.emitStatus({ kind: 'error', code: event.code, message: event.message });
        }
        break;
      default:
        break;
    }
  }

  private handleClose(event: CloseEvent): void {
    const code = event.code;
    const wasRequested = this.closeAction;
    this.ws = null;

    if (wasRequested) {
      this.resolveCloseWaiters(true);
      this.closeAction = null;
      this.wanted = false;
      if (code === 4000) this.emitStatus({ kind: 'suspended', reason: 'suspended' });
      else if (code === 4003) this.emitStatus({ kind: 'ended', reason: this.endedReason ?? 'user_requested' });
      else this.emitStatus(wasRequested === 'end' ? { kind: 'ended', reason: 'user_requested' } : { kind: 'suspended', reason: 'suspended' });
      return;
    }

    if (this.disposed || !this.wanted) {
      return;
    }

    if (this.awaySince === null) this.awaySince = this.now();

    // A protocol error event may already have set the error status; 1008 is
    // final regardless.
    if (code === 1008) {
      this.emitStatus({ kind: 'error', code: 'protocol_error' });
      return;
    }

    const state: ReconnectState = { attempt: this.attempt };
    if (code === 4003) {
      this.emitStatus({ kind: 'ended', reason: this.endedReason ?? 'unknown' });
      return;
    }
    if (code === 4004) {
      this.emitStatus({ kind: 'ended', reason: 'server_shutdown' });
      return;
    }
    if (code === 4000) {
      this.emitStatus({ kind: 'suspended', reason: 'suspended' });
      return;
    }
    if (code === 4001) {
      this.emitStatus({ kind: 'suspended', reason: 'replaced' });
      return;
    }
    const decision = decideOnClose(code, state, { wanted: true });
    if (decision.kind === 'reconnect') {
      const cause: ReconnectCause =
        code === 4002
          ? event.reason === 'slow_consumer'
            ? 'slow_consumer'
            : 'heartbeat'
          : 'network';
      this.attempt = Math.max(this.attempt + 1, 1);
      this.scheduleRetry(this.attempt, decision.delayMs, cause);
      return;
    }
    if (decision.kind === 'ended') {
      this.emitStatus({ kind: 'ended', reason: 'server_shutdown' });
      return;
    }
    if (decision.kind === 'suspended') {
      this.emitStatus({ kind: 'suspended', reason: 'suspended' });
      return;
    }
    this.emitStatus({ kind: 'error', code: 'connection_failed' });
  }

  /** A socket could not even be constructed (bad URL, blocked by policy). */
  private handleSocketFailure(status: number | null): void {
    if (this.attempt === 0) this.emitStatus({ kind: 'connecting', attempt: 0 });
    this.attempt += 1;
    if (this.attempt >= 2) {
      void this.probeBeforeRetry(this.attempt, status);
      return;
    }
    this.scheduleRetry(this.attempt, 1000, 'network');
  }

  private scheduleRetry(attempt: number, delayMs: number, cause: ReconnectCause): void {
    if (this.disposed || !this.wanted) return;
    this.clearRetry();
    const nextRetryAt = this.now() + delayMs;
    this.emitStatus({ kind: 'reconnecting', attempt, nextRetryAt, cause });
    this.retryTimer = setTimeout(() => {
      this.retryTimer = null;
      void this.tryReconnect(attempt);
    }, delayMs);
  }

  private async tryReconnect(attempt: number): Promise<void> {
    if (this.disposed || !this.wanted) return;
    if (attempt >= 2) {
      await this.probeBeforeRetry(attempt, null);
      return;
    }
    this.emitStatus({ kind: 'reconnecting', attempt, nextRetryAt: this.now(), cause: 'network' });
    this.openSocket();
  }

  /**
   * After repeated failures, ask REST whether the session still exists. The
   * browser WebSocket API does not expose the HTTP status of a failed
   * handshake, so this is the only way to stop retrying a session that was
   * deleted, ended, or lost to a server restart.
   */
  private async probeBeforeRetry(attempt: number, _status: number | null): Promise<void> {
    let result: ProbeResult | null;
    try {
      result = await this.probeSession(this.sessionId);
    } catch {
      result = { state: 'unknown' };
    }
    if (this.disposed || !this.wanted) return;
    if (result === null) {
      this.emitStatus({ kind: 'error', code: 'session_gone' });
      return;
    }
    if (result.state === 'ended') {
      this.emitStatus({ kind: 'ended', reason: result.end_reason ?? 'unknown' });
      return;
    }
    if (result.state === 'server_shutdown') {
      this.emitStatus({ kind: 'ended', reason: 'server_shutdown' });
      return;
    }
    if (result.state === 'unauthorised') {
      this.emitStatus({ kind: 'error', code: 'unauthenticated' });
      return;
    }
    this.emitStatus({ kind: 'reconnecting', attempt, nextRetryAt: this.now(), cause: 'network' });
    this.openSocket();
  }
}
