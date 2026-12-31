import { describe, expect, it } from 'vitest';
import {
  FrameCollector,
  TAG_OUTPUT,
  TAG_REPLAY,
  TAG_SNAPSHOT,
  binaryToBytes,
  concatBytes,
  decodeBinaryFrame,
  encodeControl,
  parseServerEvent,
} from './protocol';

function bytes(...values: number[]): Uint8Array {
  return new Uint8Array(values);
}

describe('binary frame decoding', () => {
  it('decodes tags 1/2/3 and strips the tag byte', () => {
    expect(decodeBinaryFrame(bytes(TAG_REPLAY, 0x61, 0x62))).toMatchObject({
      tag: 'replay',
      rawTag: 1,
    });
    expect(decodeBinaryFrame(bytes(TAG_REPLAY, 0x61, 0x62))?.payload).toEqual(bytes(0x61, 0x62));
    expect(decodeBinaryFrame(bytes(TAG_SNAPSHOT, 0x1b))?.tag).toBe('snapshot');
    expect(decodeBinaryFrame(bytes(TAG_OUTPUT, 0x68, 0x69))?.tag).toBe('output');
    expect(decodeBinaryFrame(bytes(TAG_OUTPUT, 0x68, 0x69))?.payload).toEqual(bytes(0x68, 0x69));
  });

  it('returns null for unknown tags, empty frames and a tag-only frame', () => {
    expect(decodeBinaryFrame(bytes(0))).toBeNull();
    expect(decodeBinaryFrame(bytes(4, 1, 2))).toBeNull();
    expect(decodeBinaryFrame(bytes())).toBeNull();
    const tagOnly = decodeBinaryFrame(bytes(TAG_REPLAY));
    expect(tagOnly?.tag).toBe('replay');
    expect(tagOnly?.payload.byteLength).toBe(0);
  });

  it('accepts ArrayBuffer, any TypedArray view and Blob payloads', async () => {
    const source = new Uint8Array([TAG_OUTPUT, 0x41, 0x42]);
    expect(await binaryToBytes(source.buffer)).toEqual(source);
    expect(await binaryToBytes(source)).toEqual(source);
    // A view into the middle of a larger buffer must not include the prefix.
    const bigger = new Uint8Array([9, 9, TAG_OUTPUT, 0x41, 0x42, 9]);
    const view = bigger.subarray(2, 5);
    expect(await binaryToBytes(view)).toEqual(source);
    expect(await binaryToBytes(new DataView(bigger.buffer, 2, 3))).toEqual(source);
    expect(await binaryToBytes(new Blob([source as BlobPart]))).toEqual(source);
    expect(await binaryToBytes('not binary')).toBeNull();
    expect(await binaryToBytes(42)).toBeNull();
  });

  it('does not let a tag byte leak into another frame payload', async () => {
    // Two back-to-back frames delivered as separate messages.
    const first = decodeBinaryFrame(bytes(TAG_REPLAY, 0x6c, 0x73))!;
    const second = decodeBinaryFrame(bytes(TAG_OUTPUT, 0x65, 0x63, 0x68, 0x6f))!;
    expect(Array.from(first.payload)).toEqual([0x6c, 0x73]);
    expect(Array.from(second.payload)).toEqual([0x65, 0x63, 0x68, 0x6f]);
    // A Blob split into chunks still reassembles the same bytes.
    const payload = new Uint8Array(70000).fill(0x2e);
    const frame = new Uint8Array(1 + payload.length);
    frame[0] = TAG_OUTPUT;
    frame.set(payload, 1);
    const blob = new Blob([new Uint8Array(frame.subarray(0, 40000)), new Uint8Array(frame.subarray(40000))]);
    const resolved = await binaryToBytes(blob);
    expect(resolved).not.toBeNull();
    const decoded = decodeBinaryFrame(resolved as Uint8Array);
    expect(decoded?.tag).toBe('output');
    expect(decoded?.payload.byteLength).toBe(payload.length);
    expect(decoded?.payload[0]).toBe(0x2e);
    expect(decoded?.payload[payload.length - 1]).toBe(0x2e);
  });

  it('reassembles payloads split across frames and resets on a tag change', () => {
    const collector = new FrameCollector();
    collector.push({ tag: 'output', payload: bytes(0x61, 0x62), rawTag: TAG_OUTPUT });
    collector.push({ tag: 'output', payload: bytes(0x63), rawTag: TAG_OUTPUT });
    expect(collector.take()).toMatchObject({ tag: 'output' });
    expect(Array.from(collector.take()?.payload ?? [])).toEqual([]);
    // The taken payload is the concatenation in order.
    const c2 = new FrameCollector();
    c2.push({ tag: 'replay', payload: bytes(1, 2), rawTag: TAG_REPLAY });
    c2.push({ tag: 'replay', payload: bytes(3, 4), rawTag: TAG_REPLAY });
    expect(Array.from(c2.take()?.payload ?? [])).toEqual([1, 2, 3, 4]);
    // A tag change starts over rather than gluing mismatched data together.
    const c3 = new FrameCollector();
    c3.push({ tag: 'replay', payload: bytes(1, 2), rawTag: TAG_REPLAY });
    c3.push({ tag: 'snapshot', payload: bytes(9), rawTag: TAG_SNAPSHOT });
    expect(c3.take()).toMatchObject({ tag: 'snapshot' });
    expect(Array.from(c3.take()?.payload ?? [9])).toEqual([9]);
  });

  it('concatenates chunks in order', () => {
    expect(Array.from(concatBytes([bytes(1, 2), bytes(3), bytes()]))).toEqual([1, 2, 3]);
  });
});

describe('control messages', () => {
  it('parses hello with protocol fields and snapshot metadata', () => {
    const event = parseServerEvent(
      JSON.stringify({
        type: 'hello',
        protocol: 1,
        session: { id: 'abc', state: 'running', attached: true, cols: 80, rows: 24, title: 't' },
        heartbeat_interval_ms: 15000,
        heartbeat_timeout_ms: 45000,
        replay_bytes: 2048,
        replay_truncated: true,
        snapshot: {
          cols: 80,
          rows: 24,
          alternate_screen: true,
          cursor_hidden: false,
          cursor_x: 5,
          cursor_y: 12,
          title: 'user@host: ~',
        },
      }),
    );
    expect(event).toMatchObject({
      type: 'hello',
      protocol: 1,
      heartbeat_interval_ms: 15000,
      heartbeat_timeout_ms: 45000,
      replay_bytes: 2048,
      replay_truncated: true,
    });
    if (event?.type === 'hello') {
      expect(event.session).toMatchObject({ id: 'abc', state: 'running' });
      expect(event.snapshot).toEqual({
        cols: 80,
        rows: 24,
        alternate_screen: true,
        cursor_hidden: false,
        cursor_x: 5,
        cursor_y: 12,
        title: 'user@host: ~',
      });
    }
  });

  it('parses ping/pong with and without ts', () => {
    expect(parseServerEvent('{"type":"ping","ts":123}')).toEqual({ type: 'ping', ts: 123 });
    expect(parseServerEvent('{"type":"pong"}')).toEqual({ type: 'pong' });
    expect(parseServerEvent('{"type":"pong","ts":9}')).toEqual({ type: 'pong', ts: 9 });
    expect(parseServerEvent('{"type":"ping","ts":"x"}')).toEqual({ type: 'ping' });
  });

  it('parses title, state, ended and error events', () => {
    expect(parseServerEvent('{"type":"title","title":"build"}')).toEqual({ type: 'title', title: 'build' });
    expect(parseServerEvent('{"type":"state","state":"suspended","reason":"manual"}')).toEqual({
      type: 'state',
      state: 'suspended',
      reason: 'manual',
    });
    expect(parseServerEvent('{"type":"state","state":"suspended"}')).toEqual({
      type: 'state',
      state: 'suspended',
    });
    expect(parseServerEvent('{"type":"ended","reason":"shell_exited"}')).toEqual({
      type: 'ended',
      reason: 'shell_exited',
    });
    expect(parseServerEvent('{"type":"error","code":"invalid_message","message":"bad"}')).toEqual({
      type: 'error',
      code: 'invalid_message',
      message: 'bad',
    });
    expect(parseServerEvent('{"type":"error","code":"invalid_resize"}')).toEqual({
      type: 'error',
      code: 'invalid_resize',
    });
  });

  it('ignores malformed, unknown and wrongly typed events', () => {
    expect(parseServerEvent('not json')).toBeNull();
    expect(parseServerEvent('[]')).toBeNull();
    expect(parseServerEvent('"hello"')).toBeNull();
    expect(parseServerEvent('{"type":"unknown"}')).toBeNull();
    expect(parseServerEvent('{"type":"hello","session":"nope"}')).toBeNull();
    expect(parseServerEvent('{"type":"title"}')).toBeNull();
    expect(parseServerEvent('{"type":"ended"}')).toBeNull();
    expect(parseServerEvent('{"type":"error"}')).toBeNull();
    expect(parseServerEvent('{"type":42}')).toBeNull();
    expect(parseServerEvent('')).toBeNull();
  });

  it('encodes client control messages as JSON', () => {
    expect(JSON.parse(encodeControl({ type: 'pong', ts: 5 }))).toEqual({ type: 'pong', ts: 5 });
    expect(JSON.parse(encodeControl({ type: 'resize', cols: 100, rows: 30 }))).toEqual({
      type: 'resize',
      cols: 100,
      rows: 30,
    });
    expect(JSON.parse(encodeControl({ type: 'close', action: 'suspend' }))).toEqual({
      type: 'close',
      action: 'suspend',
    });
    expect(JSON.parse(encodeControl({ type: 'ping', ts: 1 }))).toEqual({ type: 'ping', ts: 1 });
  });
});
