/**
 * Mobile key bar and Ctrl-arming behaviour. Pure helpers so the byte values
 * can be tested without xterm.
 */

export type KeyBarKey =
  | 'esc'
  | 'tab'
  | 'up'
  | 'down'
  | 'left'
  | 'right'
  | 'home'
  | 'end';

const PLAIN: Record<Exclude<KeyBarKey, 'home' | 'end'>, string> = {
  esc: '\x1b',
  tab: '\t',
  up: '\x1b[A',
  down: '\x1b[B',
  left: '\x1b[D',
  right: '\x1b[C',
};

const APPLICATION: Record<Exclude<KeyBarKey, 'home' | 'end'>, string> = {
  esc: '\x1b',
  tab: '\t',
  up: '\x1bOA',
  down: '\x1bOB',
  left: '\x1bOD',
  right: '\x1bOC',
};

export interface KeyBarModes {
  applicationCursorKeysMode: boolean;
}

/** Returns the escape sequence for a key bar button. */
export function keyBarSequence(key: KeyBarKey, modes: KeyBarModes): string {
  if (key === 'home') return modes.applicationCursorKeysMode ? '\x1bOH' : '\x1b[H';
  if (key === 'end') return modes.applicationCursorKeysMode ? '\x1bOF' : '\x1b[F';
  const table = modes.applicationCursorKeysMode ? APPLICATION : PLAIN;
  return table[key];
}

const CTRL_MAP: Record<string, number> = {
  '@': 0,
  ' ': 0,
  '[': 27,
  '\\': 28,
  ']': 29,
  '^': 30,
  _: 31,
  '?': 127,
};

/**
 * Applies the "Ctrl armed" modifier to the next chunk of input. In a real
 * terminal, Ctrl followed by another key sends the control code for that key;
 * here the same is done for whichever key the user types next (including the
 * on-screen keyboard): a–z and A–Z become 0x01–0x1A, the punctuation in
 * CTRL_MAP becomes its control code, and anything else is left alone.
 */
export function applyCtrlModifier(data: string): string {
  if (data.length === 0) return data;
  const first = data[0] as string;
  const rest = data.slice(1);
  if (first.length === 1) {
    if (first >= 'a' && first <= 'z') {
      return String.fromCharCode(first.charCodeAt(0) - 96) + rest;
    }
    if (first >= 'A' && first <= 'Z') {
      return String.fromCharCode(first.charCodeAt(0) - 64) + rest;
    }
    const mapped = CTRL_MAP[first];
    if (mapped !== undefined) return String.fromCharCode(mapped) + rest;
  }
  return data;
}

/** Encodes a JS string as UTF-8 bytes for a binary WebSocket frame. */
export function encodeText(text: string): Uint8Array {
  if (typeof TextEncoder !== 'undefined') return new TextEncoder().encode(text);
  const out = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i += 1) out[i] = text.charCodeAt(i) & 0xff;
  return out;
}

/**
 * xterm's `onBinary` emits a string whose char codes are raw bytes (non-UTF-8
 * mouse reports). Convert it to bytes without UTF-8 encoding.
 */
export function binaryStringToBytes(data: string): Uint8Array {
  const out = new Uint8Array(data.length);
  for (let i = 0; i < data.length; i += 1) out[i] = data.charCodeAt(i) & 0xff;
  return out;
}
