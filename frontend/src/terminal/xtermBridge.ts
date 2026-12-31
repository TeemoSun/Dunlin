/**
 * CSP bridge for xterm.js.
 *
 * Production CSP is `style-src 'self'` with no `'unsafe-inline'`. xterm 6
 * themes itself by writing `<style>` elements into the DOM (ANSI colours,
 * row metrics, cursor/selection, scrollbar) and by setting `style="..."`
 * attributes on cells (minimum-contrast adjustments). Chrome blocks both
 * under that CSP: the terminal renders, but with default black-on-white
 * styling and broken row metrics (verified with headless Chrome probing the
 * exact production CSP).
 *
 * The bridge below leaves xterm's DOM untouched, observes the `<style>`
 * nodes it creates, and mirrors their text into a constructable stylesheet
 * attached through `document.adoptedStyleSheets`. Constructable stylesheets
 * are not subject to `style-src`, so the exact same rules apply. This is a
 * single MutationObserver for the whole document and one CSSStyleSheet; it
 * is started once, lazily, when the first terminal opens.
 *
 * Known limitation (reported to the lead): the `style="..."` attributes xterm
 * sets for minimum-contrast cell colours are still dropped by CSP. The default
 * `minimumContrastRatio` of 1 means xterm normally never adjusts colours, and
 * we keep it at 1, so this path is not exercised. Other inline styles xterm
 * sets (scrollbar geometry, cursor position) via `element.style.*` are CSSOM
 * property writes, which CSP permits.
 */

interface StyleState {
  element: HTMLStyleElement;
  text: string;
  /** Mirror document that received an adopted clone (same-document only). */
  mirrors: Set<Document>;
}

let installed = false;
let sheet: CSSStyleSheet | null = null;
let observer: MutationObserver | null = null;
const states = new Map<HTMLStyleElement, StyleState>();
let refreshTimer: ReturnType<typeof setTimeout> | null = null;

function collectCss(): string {
  let css = '';
  for (const state of states.values()) {
    css += `${state.text}\n`;
  }
  return css;
}

function refresh(): void {
  refreshTimer = null;
  if (!sheet) return;
  try {
    sheet.replaceSync(collectCss());
  } catch {
    /* A stylesheet with a syntax error is ignored rather than throwing. */
  }
}

function scheduleRefresh(): void {
  if (refreshTimer !== null) return;
  // Coalesce the burst of style writes xterm performs while opening, so the
  // stylesheet is parsed once per frame instead of once per node.
  refreshTimer = setTimeout(refresh, 0);
}

function readText(node: HTMLStyleElement): string {
  return node.textContent ?? '';
}

function adopt(node: HTMLStyleElement): void {
  if (states.has(node)) return;
  states.set(node, { element: node, text: readText(node), mirrors: new Set() });
}

function release(node: HTMLStyleElement): void {
  if (!states.delete(node)) return;
}

function onMutations(mutations: MutationRecord[]): void {
  let dirty = false;
  for (const mutation of mutations) {
    if (mutation.type === 'characterData') {
      const parent = mutation.target.parentNode;
      if (parent && parent.nodeName === 'STYLE') {
        const style = parent as HTMLStyleElement;
        const state = states.get(style);
        if (state && state.text !== readText(style)) {
          state.text = readText(style);
          dirty = true;
        } else if (!state) {
          adopt(style);
          dirty = true;
        }
      }
      continue;
    }
    const target = mutation.target;
    if (target.nodeName === 'STYLE') {
      const style = target as HTMLStyleElement;
      const state = states.get(style);
      if (!state) {
        adopt(style);
        dirty = true;
      } else if (state.text !== readText(style)) {
        state.text = readText(style);
        dirty = true;
      }
    }
    for (const added of Array.from(mutation.addedNodes)) {
      if (added.nodeName === 'STYLE') {
        adopt(added as HTMLStyleElement);
        dirty = true;
      } else if (added.parentNode && added.parentNode.nodeName === 'STYLE') {
        const style = added.parentNode as HTMLStyleElement;
        const state = states.get(style);
        if (state) {
          state.text = readText(style);
        } else {
          adopt(style);
        }
        dirty = true;
      }
    }
    for (const removed of Array.from(mutation.removedNodes)) {
      if (removed.nodeName === 'STYLE') {
        release(removed as HTMLStyleElement);
        dirty = true;
      }
    }
  }
  if (dirty) scheduleRefresh();
}

function constructableStylesheetsSupported(): boolean {
  if (typeof CSSStyleSheet === 'undefined') return false;
  if (typeof CSSStyleSheet.prototype.replaceSync !== 'function') return false;
  return 'adoptedStyleSheets' in Document.prototype;
}

/**
 * Installs the bridge once. Safe to call on every terminal open; returns true
 * when stylesheets are mirrored (supported browser), false otherwise (jsdom,
 * or browsers without constructable stylesheets — xterm still renders, just
 * with whatever styling the CSP permits).
 */
export function installXtermStyleBridge(): boolean {
  if (installed) return sheet !== null;
  installed = true;
  if (typeof document === 'undefined' || typeof MutationObserver === 'undefined') {
    return false;
  }
  if (!constructableStylesheetsSupported()) return false;
  try {
    sheet = new CSSStyleSheet();
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  } catch {
    sheet = null;
    return false;
  }
  observer = new MutationObserver(onMutations);
  observer.observe(document.documentElement, {
    childList: true,
    subtree: true,
    characterData: true,
  });
  // Styles that were already present before the observer started.
  for (const node of Array.from(document.querySelectorAll('style'))) {
    adopt(node);
  }
  // One-shot sweep for styles xterm added synchronously between the observer
  // starting and the first mutation delivery.
  queueMicrotask(() => {
    if (!observer) return;
    for (const node of Array.from(document.querySelectorAll('style'))) {
      const state = states.get(node);
      if (!state) {
        adopt(node);
        scheduleRefresh();
      } else if (state.text !== readText(node)) {
        state.text = readText(node);
        scheduleRefresh();
      }
    }
  });
  return true;
}

/** Test hook: tears down the observer and stylesheet. Not used in the app. */
export function uninstallXtermStyleBridge(): void {
  observer?.disconnect();
  observer = null;
  if (refreshTimer !== null) {
    clearTimeout(refreshTimer);
    refreshTimer = null;
  }
  states.clear();
  if (sheet) {
    try {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter((item) => item !== sheet);
    } catch {
      /* ignore */
    }
  }
  sheet = null;
  installed = false;
}

/** Test hook: current mirrored stylesheet rule count (0 in unsupported envs). */
export function xtermBridgeSheet(): CSSStyleSheet | null {
  return sheet;
}
