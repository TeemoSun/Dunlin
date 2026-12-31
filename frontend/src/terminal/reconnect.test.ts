import { describe, expect, it } from 'vitest';
import { backoffDelay, decideOnClose, decideOnHandshakeFailure, normalizeEndReason } from './reconnect';
import { applyCtrlModifier, binaryStringToBytes, encodeText, keyBarSequence } from './keybar';

describe('close code policy', () => {
  it('never auto-reconnects 4000 (suspended)', () => {
    expect(decideOnClose(4000, { attempt: 3 })).toEqual({ kind: 'suspended', reason: 'suspended' });
  });

  it('never auto-reconnects 4001 (replaced)', () => {
    expect(decideOnClose(4001, { attempt: 0 })).toEqual({ kind: 'suspended', reason: 'replaced' });
  });

  it('never auto-reconnects 4003 (ended)', () => {
    expect(decideOnClose(4003, { attempt: 0 })).toEqual({ kind: 'ended', reason: 'ended' });
  });

  it('never auto-reconnects 4004 (server shutdown)', () => {
    expect(decideOnClose(4004, { attempt: 0 })).toEqual({ kind: 'ended', reason: 'server_shutdown' });
  });

  it('stops on 1008 protocol errors', () => {
    expect(decideOnClose(1008, { attempt: 0 })).toEqual({ kind: 'fatal', reason: 'protocol' });
  });

  it('backs off for 4002 (heartbeat/slow consumer) and abnormal closes', () => {
    expect(decideOnClose(4002, { attempt: 0 })).toEqual({ kind: 'reconnect', attempt: 1, delayMs: 1000 });
    expect(decideOnClose(4002, { attempt: 1 })).toEqual({ kind: 'reconnect', attempt: 2, delayMs: 2000 });
    expect(decideOnClose(1006, { attempt: 2 })).toEqual({ kind: 'reconnect', attempt: 3, delayMs: 4000 });
    expect(decideOnClose(1000, { attempt: 0 })).toEqual({ kind: 'reconnect', attempt: 1, delayMs: 1000 });
    expect(decideOnClose(null, { attempt: 0 })).toEqual({ kind: 'reconnect', attempt: 1, delayMs: 1000 });
  });

  it('does not reconnect when the view no longer wants the connection', () => {
    expect(decideOnClose(1006, { attempt: 0 }, { wanted: false })).toEqual({
      kind: 'fatal',
      reason: 'session_gone',
    });
  });

  it('caps the exponential delay', () => {
    expect(backoffDelay(1)).toBe(1000);
    expect(backoffDelay(2)).toBe(2000);
    expect(backoffDelay(3)).toBe(4000);
    expect(backoffDelay(4)).toBe(8000);
    expect(backoffDelay(5)).toBe(15000);
    expect(backoffDelay(40)).toBe(15000);
    expect(backoffDelay(0)).toBe(1000);
  });

  it('classifies handshake failures: session gone stops, shutdown stops, rest retries', () => {
    expect(decideOnHandshakeFailure(404, { attempt: 1 })).toMatchObject({ kind: 'fatal' });
    expect(decideOnHandshakeFailure(409, { attempt: 1 })).toMatchObject({ kind: 'fatal' });
    expect(decideOnHandshakeFailure(403, { attempt: 1 })).toMatchObject({ kind: 'fatal' });
    expect(decideOnHandshakeFailure(503, { attempt: 1 })).toEqual({
      kind: 'ended',
      reason: 'server_shutdown',
    });
    expect(decideOnHandshakeFailure(0, { attempt: 1 })).toEqual({
      kind: 'reconnect',
      attempt: 2,
      delayMs: 2000,
    });
    expect(decideOnHandshakeFailure(null, { attempt: 0 })).toEqual({
      kind: 'reconnect',
      attempt: 1,
      delayMs: 1000,
    });
  });

  it('normalizes end reasons', () => {
    expect(normalizeEndReason('shell_exited')).toBe('shell_exited');
    expect(normalizeEndReason(undefined)).toBe('unknown');
    expect(normalizeEndReason('weird')).toBe('unknown');
  });
});

describe('key bar and modifiers', () => {
  const plain = { applicationCursorKeysMode: false };
  const app = { applicationCursorKeysMode: true };

  it('sends the expected bytes for each key', () => {
    expect(keyBarSequence('esc', plain)).toBe('\x1b');
    expect(keyBarSequence('tab', plain)).toBe('\t');
    expect(keyBarSequence('up', plain)).toBe('\x1b[A');
    expect(keyBarSequence('down', plain)).toBe('\x1b[B');
    expect(keyBarSequence('left', plain)).toBe('\x1b[D');
    expect(keyBarSequence('right', plain)).toBe('\x1b[C');
    expect(keyBarSequence('home', plain)).toBe('\x1b[H');
    expect(keyBarSequence('end', plain)).toBe('\x1b[F');
  });

  it('honours application cursor key mode', () => {
    expect(keyBarSequence('up', app)).toBe('\x1bOA');
    expect(keyBarSequence('down', app)).toBe('\x1bOB');
    expect(keyBarSequence('home', app)).toBe('\x1bOH');
    expect(keyBarSequence('end', app)).toBe('\x1bOF');
    expect(keyBarSequence('tab', app)).toBe('\t');
  });

  it('applies the Ctrl modifier to the next key', () => {
    expect(applyCtrlModifier('c')).toBe('\x03');
    expect(applyCtrlModifier('C')).toBe('\x03');
    expect(applyCtrlModifier('a')).toBe('\x01');
    expect(applyCtrlModifier('z')).toBe('\x1a');
    expect(applyCtrlModifier('[')).toBe('\x1b');
    expect(applyCtrlModifier(' ')).toBe('\x00');
    expect(applyCtrlModifier('?')).toBe('\x7f');
    // Only the first character is modified; the rest passes through.
    expect(applyCtrlModifier('cab')).toBe('\x03ab');
    // Unmapped characters are sent unchanged.
    expect(applyCtrlModifier('1')).toBe('1');
    expect(applyCtrlModifier('中')).toBe('中');
    expect(applyCtrlModifier('')).toBe('');
  });

  it('encodes UTF-8 text and binary strings', () => {
    expect(Array.from(encodeText('a中'))).toEqual([0x61, 0xe4, 0xb8, 0xad]);
    // onBinary strings are raw bytes, not UTF-8.
    expect(Array.from(binaryStringToBytes('\x1b[<35;10;20M'))).toEqual([
      0x1b, 0x5b, 0x3c, 0x33, 0x35, 0x3b, 0x31, 0x30, 0x3b, 0x32, 0x30, 0x4d,
    ]);
  });
});
