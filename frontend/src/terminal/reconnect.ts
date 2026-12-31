/**
 * Reconnect policy for the terminal WebSocket (backend/API.md §5B.4 close
 * codes). Pure and unit-tested; the terminal view owns the timers.
 */

export type ReconnectDecision =
  | { kind: 'reconnect'; delayMs: number; attempt: number }
  | { kind: 'suspended'; reason: 'suspended' | 'replaced' }
  | { kind: 'ended'; reason: 'ended' | 'server_shutdown' }
  | { kind: 'fatal'; reason: 'protocol' | 'session_gone' };

export interface ReconnectState {
  /** How many consecutive reconnect attempts have been scheduled. */
  attempt: number;
}

/** Base delay for the first retry. */
export const RECONNECT_BASE_MS = 1000;
/** Upper bound for the exponential delay. */
export const RECONNECT_MAX_MS = 15000;

export function backoffDelay(attempt: number): number {
  const safe = Math.max(1, Math.floor(attempt));
  const raw = RECONNECT_BASE_MS * 2 ** (safe - 1);
  return Math.min(RECONNECT_MAX_MS, raw);
}

/**
 * Maps a WebSocket close code (or a pre-upgrade HTTP failure) to the next
 * action. Per API.md:
 * - 4000 suspended / 4001 replaced: do NOT auto-reconnect.
 * - 4002 heartbeat timeout or slow consumer: reconnect with backoff.
 * - 4003 ended / 4004 server shutdown: do NOT reconnect.
 * - 1008 protocol error: do NOT reconnect, tell the user.
 * - 1000 normal: reconnect if the view is still supposed to be attached.
 * - 1006/abnormal or a network error: reconnect with backoff.
 */
export function decideOnClose(
  code: number | null,
  state: ReconnectState,
  options: { wanted: boolean } = { wanted: true },
): ReconnectDecision {
  if (code === 4000) return { kind: 'suspended', reason: 'suspended' };
  if (code === 4001) return { kind: 'suspended', reason: 'replaced' };
  if (code === 4003) return { kind: 'ended', reason: 'ended' };
  if (code === 4004) return { kind: 'ended', reason: 'server_shutdown' };
  if (code === 1008) return { kind: 'fatal', reason: 'protocol' };
  if (!options.wanted) return { kind: 'fatal', reason: 'session_gone' };
  const attempt = Math.max(1, state.attempt + 1);
  return { kind: 'reconnect', delayMs: backoffDelay(attempt), attempt };
}

/**
 * Maps the outcome of a failed reconnect attempt to the next action. A failed
 * handshake surfaces as an HTTP status in the close handler; here it is
 * classified before the socket exists.
 */
export function decideOnHandshakeFailure(
  status: number | null,
  state: ReconnectState,
): ReconnectDecision {
  // 404 not_found / 409 session_ended: the session is gone for good.
  if (status === 404 || status === 409 || status === 403) {
    return { kind: 'fatal', reason: 'session_gone' };
  }
  // 503 server_shutting_down / 502 shutdown: stop, the server is going away.
  if (status === 503) return { kind: 'ended', reason: 'server_shutdown' };
  // 0 = network failure, 500 = transient; back off.
  const attempt = Math.max(1, state.attempt + 1);
  return { kind: 'reconnect', delayMs: backoffDelay(attempt), attempt };
}

/** Human labels for the `ended` event reasons (used by the UI). */
export const END_REASONS = [
  'user_requested',
  'shell_exited',
  'connection_lost',
  'server_shutdown',
  'server_restart',
] as const;

export type EndReason = (typeof END_REASONS)[number];

export function normalizeEndReason(value: string | undefined): EndReason | 'unknown' {
  return (END_REASONS as readonly string[]).includes(value ?? '') ? (value as EndReason) : 'unknown';
}
