/**
 * Wire protocol for the terminal WebSocket (backend/API.md §5B.4).
 *
 * Text frames are JSON control events; binary frames are terminal data. Every
 * server → client binary frame starts with a one-byte tag:
 *   1 = replay (raw output from the reconnect ring)
 *   2 = snapshot (one ANSI redraw of the server-side VT screen)
 *   3 = live output
 * Client → server binary frames are raw terminal input.
 *
 * This module is pure: no DOM, no WebSocket. It is unit-tested directly.
 */

import type { TerminalSession } from '../api/types';

export const TAG_REPLAY = 1;
export const TAG_SNAPSHOT = 2;
export const TAG_OUTPUT = 3;

export type BinaryTag = 'replay' | 'snapshot' | 'output';

export interface ServerSnapshotInfo {
  cols: number;
  rows: number;
  alternate_screen: boolean;
  cursor_hidden: boolean;
  cursor_x: number;
  cursor_y: number;
  title: string;
}

export interface ServerHello {
  type: 'hello';
  protocol: number;
  /** The session as of the attach moment (same shape as TerminalSession). */
  session: TerminalSession;
  heartbeat_interval_ms: number;
  heartbeat_timeout_ms: number;
  replay_bytes: number;
  replay_truncated: boolean;
  snapshot: ServerSnapshotInfo;
}

export interface ServerPing {
  type: 'ping';
  ts?: number;
}

export interface ServerPong {
  type: 'pong';
  ts?: number;
}

export interface ServerTitle {
  type: 'title';
  title: string;
}

export interface ServerState {
  type: 'state';
  state: string;
  reason?: string;
}

export interface ServerEnded {
  type: 'ended';
  reason: string;
}

export interface ServerError {
  type: 'error';
  code: string;
  message?: string;
}

export type ServerTextEvent =
  | ServerHello
  | ServerPing
  | ServerPong
  | ServerTitle
  | ServerState
  | ServerEnded
  | ServerError;

export type ControlMessage =
  | { type: 'ping'; ts?: number }
  | { type: 'pong'; ts?: number }
  | { type: 'resize'; cols: number; rows: number }
  | { type: 'close'; action: 'suspend' | 'end' };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function finiteNumber(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined;
}

/**
 * Parses one server text frame. Returns null for anything that is not a
 * recognized control event, including malformed JSON and unknown types; the
 * caller logs/ignores those rather than guessing.
 */
export function parseServerEvent(raw: string): ServerTextEvent | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!isRecord(parsed)) return null;
  const type = parsed.type;
  switch (type) {
    case 'hello': {
      const session = parsed.session;
      if (!isRecord(session)) return null;
      const snapshot = isRecord(parsed.snapshot) ? parsed.snapshot : {};
      const snap = {
        cols: finiteNumber(snapshot.cols) ?? 0,
        rows: finiteNumber(snapshot.rows) ?? 0,
        alternate_screen: snapshot.alternate_screen === true,
        cursor_hidden: snapshot.cursor_hidden === true,
        cursor_x: finiteNumber(snapshot.cursor_x) ?? 0,
        cursor_y: finiteNumber(snapshot.cursor_y) ?? 0,
        title: typeof snapshot.title === 'string' ? snapshot.title : '',
      };
      // `session` is passed through untouched; the session list owns its
      // shape (TerminalSession) and the terminal view re-reads it from REST
      // on the next refresh anyway.
      return {
        type: 'hello',
        protocol: finiteNumber(parsed.protocol) ?? 0,
        session: session as unknown as TerminalSession,
        heartbeat_interval_ms: finiteNumber(parsed.heartbeat_interval_ms) ?? 0,
        heartbeat_timeout_ms: finiteNumber(parsed.heartbeat_timeout_ms) ?? 0,
        replay_bytes: finiteNumber(parsed.replay_bytes) ?? 0,
        replay_truncated: parsed.replay_truncated === true,
        snapshot: snap,
      };
    }
    case 'ping': {
      const ts = finiteNumber(parsed.ts);
      return ts === undefined ? { type: 'ping' } : { type: 'ping', ts };
    }
    case 'pong': {
      const ts = finiteNumber(parsed.ts);
      return ts === undefined ? { type: 'pong' } : { type: 'pong', ts };
    }
    case 'title':
      return typeof parsed.title === 'string' ? { type: 'title', title: parsed.title } : null;
    case 'state':
      return typeof parsed.state === 'string'
        ? {
            type: 'state',
            state: parsed.state,
            ...(typeof parsed.reason === 'string' ? { reason: parsed.reason } : {}),
          }
        : null;
    case 'ended':
      return typeof parsed.reason === 'string' ? { type: 'ended', reason: parsed.reason } : null;
    case 'error':
      return typeof parsed.code === 'string'
        ? {
            type: 'error',
            code: parsed.code,
            ...(typeof parsed.message === 'string' ? { message: parsed.message } : {}),
          }
        : null;
    default:
      return null;
  }
}

export function encodeControl(message: ControlMessage): string {
  return JSON.stringify(message);
}

/**
 * Resolves any browser binary payload (ArrayBuffer, any TypedArray view, or
 * Blob — jsdom and some browsers deliver Blobs when binaryType is not
 * explicitly set) to a Uint8Array. The Blob path is async; the caller may
 * order frames between awaits with a serial promise chain.
 */
export async function binaryToBytes(data: unknown): Promise<Uint8Array | null> {
  if (data instanceof ArrayBuffer) {
    return new Uint8Array(data);
  }
  if (ArrayBuffer.isView(data)) {
    return new Uint8Array(data.buffer, data.byteOffset, data.byteLength);
  }
  if (typeof Blob !== 'undefined' && data instanceof Blob) {
    return new Uint8Array(await data.arrayBuffer());
  }
  return null;
}

export interface DecodedFrame {
  tag: BinaryTag;
  /** Payload without the one-byte tag. */
  payload: Uint8Array;
  /** The tag byte as received, for diagnostics/tests. */
  rawTag: number;
}

const TAGS: Record<number, BinaryTag> = {
  [TAG_REPLAY]: 'replay',
  [TAG_SNAPSHOT]: 'snapshot',
  [TAG_OUTPUT]: 'output',
};

/**
 * Decodes one WebSocket binary frame. The tag is the first byte; an unknown
 * tag returns null and is ignored (never rendered as output). An empty frame
 * also returns null — there is nothing to tag.
 *
 * `collector` is optional: when supplied, payload bytes are appended to it so
 * the caller can decode a frame that arrived in pieces.
 */
export function decodeBinaryFrame(bytes: Uint8Array): DecodedFrame | null {
  if (bytes.byteLength < 1) return null;
  const rawTag = bytes[0] as number;
  const tag = TAGS[rawTag];
  if (!tag) return null;
  return { tag, payload: bytes.subarray(1), rawTag };
}

/**
 * Reassembles payload bytes that were split across WebSocket frames. The
 * protocol sends one logical frame per WebSocket message, so a frame is
 * complete when its message completes; but the `payload` of a TypedArray view
 * may be a slice of a larger buffer, and a Blob is read asynchronously. This
 * collector exists to make the "never mix a tag byte with another frame's
 * payload" rule explicit and testable.
 */
export class FrameCollector {
  private pending: { tag: BinaryTag; chunks: Uint8Array[] } | null = null;

  /** Append a decoded frame; snapshot frames are replaced by a newer one? No — protocol sends exactly one snapshot. */
  push(frame: DecodedFrame): void {
    if (!this.pending) {
      this.pending = { tag: frame.tag, chunks: [] };
    }
    // A tag change mid-frame is a protocol inconsistency; drop what was held
    // and start over with the new tag rather than corrupting the stream.
    if (this.pending.tag !== frame.tag) {
      this.pending = { tag: frame.tag, chunks: [] };
    }
    this.pending.chunks.push(frame.payload);
  }

  /** Returns the concatenated payload if at least one byte was collected. */
  take(): { tag: BinaryTag; payload: Uint8Array } | null {
    const pending = this.pending;
    this.pending = null;
    if (!pending) return null;
    let length = 0;
    for (const chunk of pending.chunks) length += chunk.byteLength;
    if (length === 0) return null;
    // Fast path: a single chunk is returned as-is (no copy); xterm.write
    // copies synchronously, so a view is safe.
    if (pending.chunks.length === 1) {
      return { tag: pending.tag, payload: pending.chunks[0] as Uint8Array };
    }
    const out = new Uint8Array(length);
    let offset = 0;
    for (const chunk of pending.chunks) {
      out.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return { tag: pending.tag, payload: out };
  }
}

/** Concatenates arbitrary byte chunks in order (used for replay byte counts). */
export function concatBytes(chunks: Uint8Array[]): Uint8Array {
  let length = 0;
  for (const chunk of chunks) length += chunk.byteLength;
  const out = new Uint8Array(length);
  let offset = 0;
  for (const chunk of chunks) {
    out.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return out;
}

/** Renders raw terminal bytes as Latin-1 text for diagnostics/tests only. */
export function bytesToDebugString(bytes: Uint8Array): string {
  return Array.from(bytes, (byte) => String.fromCharCode(byte)).join('');
}
