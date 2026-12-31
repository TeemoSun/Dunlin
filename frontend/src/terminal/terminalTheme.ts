/**
 * xterm options and colors derived from the Tideline terminal tokens
 * (DESIGN.md "Terminal ink", dark in both themes).
 */
import type { ITheme } from '@xterm/xterm';

const FALLBACKS = {
  bg: '#061012',
  bar: '#0b2023',
  line: '#18353a',
  text: '#d6e5e0',
  strong: '#f2faf7',
  muted: '#819894',
  accent: '#8fe0d2',
  blue: '#8ab7e4',
  green: '#8fd2a6',
  yellow: '#d9bc85',
  red: '#e28674',
} as const;

function readToken(name: string, fallback: string): string {
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function') return fallback;
  try {
    const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return value || fallback;
  } catch {
    return fallback;
  }
}

/** ANSI palette mapped onto the terminal ink tokens. */
export function terminalTheme(): ITheme {
  const bg = readToken('--term-bg', FALLBACKS.bg);
  const text = readToken('--term-text', FALLBACKS.text);
  const accent = readToken('--term-accent', FALLBACKS.accent);
  const muted = readToken('--term-muted', FALLBACKS.muted);
  const blue = readToken('--term-blue', FALLBACKS.blue);
  const green = readToken('--term-green', FALLBACKS.green);
  const yellow = readToken('--term-yellow', FALLBACKS.yellow);
  const red = readToken('--term-red', FALLBACKS.red);
  const strong = readToken('--term-strong', FALLBACKS.strong);
  return {
    background: bg,
    foreground: text,
    cursor: accent,
    cursorAccent: bg,
    selectionBackground: 'rgba(143, 224, 210, 0.28)',
    selectionForeground: strong,
    selectionInactiveBackground: 'rgba(143, 224, 210, 0.16)',
    scrollbarSliderBackground: 'rgba(129, 152, 148, 0.28)',
    scrollbarSliderHoverBackground: 'rgba(129, 152, 148, 0.45)',
    scrollbarSliderActiveBackground: 'rgba(129, 152, 148, 0.6)',
    black: '#0a1517',
    red,
    green,
    yellow,
    blue,
    // No magenta token exists in DESIGN.md; this is a quiet violet that sits
    // in the same ink family (recommend adding --term-magenta if adopted).
    magenta: '#c79bd6',
    cyan: accent,
    white: text,
    brightBlack: muted,
    brightRed: red,
    brightGreen: green,
    brightYellow: yellow,
    brightBlue: blue,
    brightMagenta: '#d9b3e4',
    brightCyan: accent,
    brightWhite: strong,
  };
}

export const TERMINAL_FONT_FAMILY =
  "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";

export const TERMINAL_FONT_SIZE = 13;
export const TERMINAL_FONT_SIZE_MOBILE = 12;
export const TERMINAL_LINE_HEIGHT = 1.65;
export const TERMINAL_SCROLLBACK = 5000;
export const TERMINAL_CURSOR_BLINK = true;

export function isMobileViewport(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
  try {
    return window.matchMedia('(max-width: 720px)').matches;
  } catch {
    return false;
  }
}

export function terminalFontSize(): number {
  return isMobileViewport() ? TERMINAL_FONT_SIZE_MOBILE : TERMINAL_FONT_SIZE;
}

/** Waits for the JetBrains Mono face used by the terminal, best-effort. */
export async function waitForTerminalFont(): Promise<void> {
  if (typeof document === 'undefined' || !('fonts' in document)) return;
  const fonts = (document as Document & { fonts?: FontFaceSet }).fonts;
  if (!fonts) return;
  try {
    await Promise.race([
      fonts.load(`${TERMINAL_FONT_SIZE}px "JetBrains Mono"`).then(() => fonts.ready),
      new Promise<void>((resolve) => setTimeout(resolve, 1500)),
    ]);
  } catch {
    /* Font loading is best-effort; xterm falls back to the mono stack. */
  }
}
