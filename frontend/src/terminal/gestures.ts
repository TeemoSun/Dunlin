/**
 * Pure helpers for the touch gestures in the terminal pane (C27): pinch to
 * change the terminal font size and long-press to select a word. Keeping the
 * math here makes it testable without real touch hardware.
 */

export const TERMINAL_FONT_MIN = 9;
export const TERMINAL_FONT_MAX = 20;
export const TERMINAL_FONT_DEFAULT = 13;
export const TERMINAL_FONT_DEFAULT_MOBILE = 12;

export function clampFontSize(value: number): number {
  if (!Number.isFinite(value)) return TERMINAL_FONT_DEFAULT;
  return Math.min(TERMINAL_FONT_MAX, Math.max(TERMINAL_FONT_MIN, Math.round(value)));
}

/** Distance between two touch points, or null when fewer than two exist. */
export function pointerDistance(
  a: { clientX: number; clientY: number },
  b: { clientX: number; clientY: number },
): number {
  const dx = a.clientX - b.clientX;
  const dy = a.clientY - b.clientY;
  return Math.hypot(dx, dy);
}

/**
 * New font size for a pinch. The ratio is applied to the size at gesture
 * start, then multiplied by a gentle factor so a two-finger pinch does not
 * jump several points at once.
 */
export function pinchFontSize(
  startSize: number,
  startDistance: number,
  currentDistance: number,
): number {
  if (!Number.isFinite(startDistance) || startDistance <= 0 || !Number.isFinite(currentDistance)) {
    return clampFontSize(startSize);
  }
  const ratio = currentDistance / startDistance;
  // 1.0 of ratio = unchanged; half/double distance moves ~±5px at 13px.
  return clampFontSize(startSize * Math.pow(ratio, 0.55));
}

/**
 * Character cell geometry for a terminal with the given font size. xterm's
 * default cell is roughly 0.6em wide and the line height 1.65 (the pane sets
 * lineHeight 1.65), so these are good enough to pick a word.
 */
export function cellGeometry(fontSize: number, lineHeight: number): { cellWidth: number; cellHeight: number } {
  return { cellWidth: fontSize * 0.6, cellHeight: fontSize * lineHeight };
}

export interface TextSelectionRange {
  column: number;
  row: number;
  length: number;
}

/**
 * Find the word around a column in a buffer line. Returns a single character
 * when the position is whitespace or punctuation, so a long-press always
 * selects something visible.
 */
export function wordSelectionInLine(line: string, column: number): { start: number; length: number } {
  if (line.length === 0) return { start: 0, length: 0 };
  const col = Math.min(Math.max(0, column), line.length - 1);
  const isWordChar = (char: string) => /[A-Za-z0-9_\-./~:@]/.test(char);
  if (!isWordChar(line[col] ?? '')) return { start: col, length: 1 };
  let start = col;
  while (start > 0 && isWordChar(line[start - 1] ?? '')) start -= 1;
  let end = col + 1;
  while (end < line.length && isWordChar(line[end] ?? '')) end += 1;
  return { start, length: end - start };
}
