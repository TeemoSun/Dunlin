import { SearchAddon } from '@xterm/addon-search';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';
import { Terminal } from '@xterm/xterm';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { TerminalSession } from '../api/types';
import { BrandMark } from '../components/BrandMark';
import { Button } from '../components/Button';
import { Icon } from '../components/Icon';
import { IconButton } from '../components/IconButton';
import { Spinner } from '../components/Spinner';
import { StatusDot } from '../components/StatusDot';
import { useI18n } from '../i18n/I18nProvider';
import { cx } from '../lib/cx';
import { TerminalSocket, type ConnectionStatus, type RejoinInfo } from './connection';
import {
  applyCtrlModifier,
  binaryStringToBytes,
  encodeText,
  keyBarSequence,
  type KeyBarKey,
} from './keybar';
import type { BinaryTag, ServerHello } from './protocol';
import {
  TERMINAL_CURSOR_BLINK,
  TERMINAL_LINE_HEIGHT,
  TERMINAL_SCROLLBACK,
  TERMINAL_FONT_FAMILY,
  terminalFontSize,
  terminalTheme,
  waitForTerminalFont,
} from './terminalTheme';
import {
  cellGeometry,
  clampFontSize,
  pinchFontSize,
  pointerDistance,
  wordSelectionInLine,
} from './gestures';
import { normalizeEndReason } from './reconnect';
import { installXtermStyleBridge } from './xtermBridge';

export interface PaneApi {
  openSearch(): void;
  focusTerminal(): void;
  refit(): void;
  sendKey(key: KeyBarKey): void;
  /** Close-tab handshake (B8) over the live socket; false when not attached. */
  requestClose(action: 'suspend' | 'end'): Promise<boolean>;
}

export interface TerminalPaneProps {
  session: TerminalSession;
  active: boolean;
  /** True when this attach returns to a session that was already open. */
  startedAsRejoin: boolean;
  initialAwayMs: number | null;
  onStatus(sessionId: string, status: ConnectionStatus | null): void;
  onTitle(sessionId: string, title: string): void;
  onUnread(sessionId: string): void;
  onRegisterApi(sessionId: string, api: PaneApi | null): void;
  onNewSession(): void;
  onOpenSessions(): void;
  onCloseTab(sessionId: string): void;
}

interface ToastState {
  tone: 'info' | 'danger';
  text: string;
}

interface SearchState {
  open: boolean;
  query: string;
  resultIndex: number;
  resultCount: number;
  searched: boolean;
}

/** Match highlighting for the search bar (terminal ink palette). */
const SEARCH_DECORATIONS = {
  matchBackground: '#1f4a4e',
  matchBorder: '#2c6a6b',
  matchOverviewRuler: '#2c6a6b',
  activeMatchBackground: '#8fe0d2',
  activeMatchBorder: '#f2faf7',
  activeMatchColorOverviewRuler: '#f2faf7',
} as const;

const EMPTY_SEARCH: SearchState = {
  open: false,
  query: '',
  resultIndex: 0,
  resultCount: 0,
  searched: false,
};

function formatAway(ms: number, lang: 'en' | 'zh'): string {
  const totalSeconds = Math.max(0, Math.round(ms / 1000));
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  if (lang === 'zh') {
    if (hours > 0) return `${hours} 小时 ${minutes} 分`;
    if (minutes > 0) return `${minutes} 分 ${seconds} 秒`;
    return `${seconds} 秒`;
  }
  if (hours > 0) return `${hours}h ${minutes}m`;
  if (minutes > 0) return `${minutes}m ${seconds}s`;
  return `${seconds}s`;
}

function formatClock(ms: number, lang: 'en' | 'zh'): string {
  const date = new Date(ms);
  const hh = String(date.getHours()).padStart(2, '0');
  const mm = String(date.getMinutes()).padStart(2, '0');
  const ss = String(date.getSeconds()).padStart(2, '0');
  return lang === 'zh' ? `${hh}:${mm}:${ss}` : `${hh}:${mm}:${ss}`;
}

/**
 * One terminal session: an xterm instance, its WebSocket, the rejoin and
 * reconnect strips, the search bar and the mobile key bar. Inactive panes stay
 * mounted (hidden) so their sockets keep receiving output for the unread dot.
 */
export function TerminalPane({
  session,
  active,
  startedAsRejoin,
  initialAwayMs,
  onStatus,
  onTitle,
  onUnread,
  onRegisterApi,
  onNewSession,
  onOpenSessions,
  onCloseTab,
}: TerminalPaneProps) {
  const { t, lang } = useI18n();
  const hostRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const searchRef = useRef<SearchAddon | null>(null);
  const socketRef = useRef<TerminalSocket | null>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const activeRef = useRef(active);
  const ctrlArmedRef = useRef(false);
  const toastTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [status, setStatus] = useState<ConnectionStatus | null>(null);
  const [rejoin, setRejoin] = useState<RejoinInfo | null>(null);
  const [hello, setHello] = useState<ServerHello | null>(null);
  const [search, setSearch] = useState<SearchState>(EMPTY_SEARCH);
  const [ctrlArmed, setCtrlArmed] = useState(false);
  const [toast, setToast] = useState<ToastState | null>(null);
  const [now, setNow] = useState(() => Date.now());
  // C27: pinch-to-zoom state and the long-press selection action bar. The
  // font size is a per-pane runtime value: it is not persisted (C10 asks for
  // no settings UI).
  const [fontSize, setFontSize] = useState<number>(() => terminalFontSize());
  const fontSizeRef = useRef(fontSize);
  fontSizeRef.current = fontSize;
  // True once the user pinched; a viewport resize must not reset their size.
  const customFontRef = useRef(false);
  const [longPress, setLongPress] = useState<{ x: number; y: number; text: string } | null>(null);

  activeRef.current = active;

  const showToast = useCallback((tone: ToastState['tone'], text: string) => {
    setToast({ tone, text });
    if (toastTimerRef.current) clearTimeout(toastTimerRef.current);
    toastTimerRef.current = setTimeout(() => setToast(null), 4000);
  }, []);

  const openSearch = useCallback(() => {
    setSearch((previous) => ({ ...previous, open: true }));
    // Focus after render; the input mounts in the same commit.
    setTimeout(() => {
      searchInputRef.current?.focus();
      searchInputRef.current?.select();
    }, 0);
  }, []);

  const closeSearch = useCallback(() => {
    searchRef.current?.clearDecorations();
    setSearch(EMPTY_SEARCH);
    termRef.current?.focus();
  }, []);

  const copySelection = useCallback(async () => {
    const term = termRef.current;
    if (!term) return;
    if (!term.hasSelection()) {
      showToast('info', t('terminal.clipboard.empty'));
      return;
    }
    const text = term.getSelection();
    try {
      if (!navigator.clipboard || typeof navigator.clipboard.writeText !== 'function') {
        showToast('danger', t('terminal.clipboard.copyFailed'));
        return;
      }
      await navigator.clipboard.writeText(text);
      showToast('info', t('terminal.clipboard.copied'));
    } catch {
      showToast('danger', t('terminal.clipboard.copyFailed'));
    }
  }, [showToast, t]);

  const pasteFromClipboard = useCallback(async () => {
    const term = termRef.current;
    if (!term) return;
    if (!navigator.clipboard || typeof navigator.clipboard.readText !== 'function') {
      showToast('danger', t('terminal.clipboard.pasteUnavailable'));
      return;
    }
    try {
      const text = await navigator.clipboard.readText();
      if (text) term.paste(text);
    } catch {
      showToast('danger', t('terminal.clipboard.pasteFailed'));
    }
  }, [showToast, t]);

  const copyRef = useRef(copySelection);
  const pasteRef = useRef(pasteFromClipboard);
  const openSearchRef = useRef(openSearch);
  copyRef.current = copySelection;
  pasteRef.current = pasteFromClipboard;
  openSearchRef.current = openSearch;

  // ---------------------------------------------------------------------
  // xterm + socket lifecycle. Runs once per pane (per session id).
  // ---------------------------------------------------------------------
  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;

    installXtermStyleBridge();
    const term = new Terminal({
      cols: session.cols > 0 ? session.cols : 80,
      rows: session.rows > 0 ? session.rows : 24,
      scrollback: TERMINAL_SCROLLBACK,
      fontFamily: TERMINAL_FONT_FAMILY,
      fontSize: terminalFontSize(),
      lineHeight: TERMINAL_LINE_HEIGHT,
      letterSpacing: 0,
      cursorBlink: TERMINAL_CURSOR_BLINK,
      cursorStyle: 'block',
      cursorInactiveStyle: 'outline',
      drawBoldTextInBrightColors: true,
      minimumContrastRatio: 1,
      allowTransparency: false,
      // The search addon's match highlighting and result count use
      // registerDecoration (a proposed API in xterm 6). No renderer or other
      // proposed API is used; see README "xterm search".
      allowProposedApi: true,
      macOptionIsMeta: false,
      scrollOnUserInput: true,
      theme: terminalTheme(),
      overviewRuler: { width: 0 },
      screenReaderMode: false,
    });
    const fit = new FitAddon();
    const searchAddon = new SearchAddon({ highlightLimit: 1000 });
    const webLinks = new WebLinksAddon((event, uri) => {
      event.preventDefault();
      let url: URL;
      try {
        url = new URL(uri);
      } catch {
        return;
      }
      // Only http(s); never javascript:, file: or data:.
      if (url.protocol !== 'http:' && url.protocol !== 'https:') return;
      window.open(url.href, '_blank', 'noopener,noreferrer');
    });
    term.loadAddon(fit);
    term.loadAddon(searchAddon);
    term.loadAddon(webLinks);
    term.open(host);

    termRef.current = term;
    fitRef.current = fit;
    searchRef.current = searchAddon;

    const searchSubscription = searchAddon.onDidChangeResults((result) => {
      setSearch((previous) => {
        if (!previous.open) return previous;
        return {
          ...previous,
          resultIndex: result.resultIndex,
          resultCount: result.resultCount,
          searched: true,
        };
      });
    });

    const fitSoon = () => {
      try {
        if (host.clientWidth === 0 || host.clientHeight === 0) return;
        fit.fit();
        if (term.cols > 0 && term.rows > 0) {
          socketRef.current?.requestResize(term.cols, term.rows);
        }
      } catch {
        /* A hidden or detached container cannot be fitted. */
      }
    };

    term.onData((data) => {
      let payload = data;
      if (ctrlArmedRef.current) {
        ctrlArmedRef.current = false;
        setCtrlArmed(false);
        payload = applyCtrlModifier(data);
      }
      socketRef.current?.sendInput(encodeText(payload));
    });
    term.onBinary((data) => {
      socketRef.current?.sendInput(binaryStringToBytes(data));
    });
    term.onTitleChange((title) => {
      if (title) onTitle(session.id, title);
    });

    term.attachCustomKeyEventHandler((event) => {
      if (event.type !== 'keydown') return true;
      // Never interfere with an IME composition.
      if (event.isComposing || event.keyCode === 229) return true;
      const key = event.key.toLowerCase();
      const ctrlOrMeta = event.ctrlKey || event.metaKey;
      if (!ctrlOrMeta) return true;

      // Copy: Ctrl+Shift+C, or Cmd+C on macOS.
      if ((event.ctrlKey && event.shiftKey && key === 'c') || (event.metaKey && !event.ctrlKey && key === 'c')) {
        event.preventDefault();
        void copyRef.current();
        return false;
      }
      // Paste: Ctrl+Shift+V, or Cmd+V on macOS.
      if ((event.ctrlKey && event.shiftKey && key === 'v') || (event.metaKey && !event.ctrlKey && key === 'v')) {
        event.preventDefault();
        void pasteRef.current();
        return false;
      }
      // Search: Ctrl/Cmd+F.
      if (key === 'f' && !event.shiftKey && !event.altKey) {
        event.preventDefault();
        openSearchRef.current();
        return false;
      }
      return true;
    });

    const textarea = term.textarea;
    const onPaste = (event: ClipboardEvent) => {
      // The native paste event (browser menu, Cmd+V on some platforms) is
      // handled by xterm itself; nothing to do here. This listener only
      // exists so that paste from the native menu pastes text when xterm is
      // focused; xterm registers its own listener too.
      void event;
    };
    textarea?.addEventListener('paste', onPaste);

    const observer =
      typeof ResizeObserver !== 'undefined'
        ? new ResizeObserver(() => {
            // Ignore sizes while hidden; the activation effect fits instead.
            if (host.clientWidth === 0 || host.clientHeight === 0) return;
            window.requestAnimationFrame(fitSoon);
          })
        : null;
    observer?.observe(host);
    const onWindowResize = () => {
      // A pinch-chosen size wins over the responsive default until reload.
      if (!customFontRef.current) {
        const nextSize = terminalFontSize();
        if (term.options.fontSize !== nextSize) {
          term.options.fontSize = nextSize;
        }
      }
      if (host.clientWidth === 0) return;
      window.requestAnimationFrame(fitSoon);
    };
    window.addEventListener('resize', onWindowResize);

    // The socket is created after xterm so every frame has somewhere to go.
    const socket = new TerminalSocket({
      sessionId: session.id,
      wsUrl: session.ws_url,
      startedAsRejoin,
      initialAwayMs,
      onFrame: (tag: BinaryTag, payload: Uint8Array) => {
        if (payload.byteLength === 0) return;
        term.write(payload);
        if (tag === 'output' && !activeRef.current) {
          onUnread(session.id);
        }
      },
      onHello: (helloEvent, rejoinInfo) => {
        setHello(helloEvent);
        setRejoin(rejoinInfo);
        if (helloEvent.snapshot.title) onTitle(session.id, helloEvent.snapshot.title);
      },
      onStatus: (nextStatus) => {
        setStatus(nextStatus);
        onStatus(session.id, nextStatus);
      },
    });
    socketRef.current = socket;

    let cancelled = false;
    const start = async () => {
      // Creating xterm before the webfont lands gives wrong cell metrics; wait
      // for JetBrains Mono (best-effort, bounded), then fit and connect.
      await waitForTerminalFont();
      if (cancelled) return;
      fitSoon();
      socket.connect();
    };
    void start();

    onRegisterApi(session.id, {
      openSearch,
      focusTerminal: () => term.focus(),
      refit: fitSoon,
      sendKey: (key) => {
        const sequence = keyBarSequence(key, term.modes);
        socketRef.current?.sendInput(encodeText(sequence));
        term.focus();
      },
      requestClose: (action) => socket.requestClose(action),
    });
    (host as HTMLElement & { __dunlinTerminal?: Terminal }).__dunlinTerminal = term;

    return () => {
      cancelled = true;
      observer?.disconnect();
      window.removeEventListener('resize', onWindowResize);
      textarea?.removeEventListener('paste', onPaste);
      onRegisterApi(session.id, null);
      searchSubscription.dispose();
      socket.dispose();
      socketRef.current = null;
      termRef.current = null;
      fitRef.current = null;
      searchRef.current = null;
      webLinks.dispose();
      searchAddon.dispose();
      fit.dispose();
      term.dispose();
    };
    // The pane is keyed by session id; reconnect parameters are read once at
    // mount on purpose.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session.id]);

  // Fit and focus when this pane becomes the active tab.
  useEffect(() => {
    if (!active) return;
    const term = termRef.current;
    if (!term) return;
    const frame = window.requestAnimationFrame(() => {
      try {
        fitRef.current?.fit();
        if (term.cols > 0 && term.rows > 0) {
          socketRef.current?.requestResize(term.cols, term.rows);
        }
      } catch {
        /* ignore */
      }
      const searchInput = searchInputRef.current;
      if (search.open && searchInput) {
        searchInput.focus();
      } else {
        term.focus();
      }
    });
    return () => window.cancelAnimationFrame(frame);
    // Only re-run on activation changes, not on search keystrokes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);

  // Tick the "next retry in Ns" countdown only while a reconnect is pending.
  useEffect(() => {
    if (status?.kind !== 'reconnecting') return;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(timer);
  }, [status?.kind]);

  useEffect(() => {
    return () => {
      if (toastTimerRef.current) clearTimeout(toastTimerRef.current);
    };
  }, []);

  const runSearch = useCallback(
    (direction: 'next' | 'previous') => {
      const addon = searchRef.current;
      if (!addon || !searchRef.current) return;
      const query = searchInputRef.current?.value ?? '';
      if (!query) {
        addon.clearDecorations();
        setSearch((previous) => ({ ...previous, query: '', resultCount: 0, resultIndex: 0, searched: false }));
        return;
      }
      setSearch((previous) => ({ ...previous, query, searched: true }));
      const options = { incremental: direction === 'next', decorations: SEARCH_DECORATIONS };
      const found =
        direction === 'next' ? addon.findNext(query, options) : addon.findPrevious(query, options);
      if (!found) {
        setSearch((previous) => ({ ...previous, resultCount: 0, resultIndex: 0, searched: true }));
      }
    },
    [],
  );

  const onSearchKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      event.stopPropagation();
      runSearch(event.shiftKey ? 'previous' : 'next');
    } else if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      closeSearch();
    }
  };

  const onSearchChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const query = event.target.value;
    setSearch((previous) => ({ ...previous, query }));
    const addon = searchRef.current;
    if (!addon) return;
    if (!query) {
      addon.clearDecorations();
      setSearch((previous) => ({ ...previous, resultCount: 0, resultIndex: 0, searched: false }));
      return;
    }
    addon.findNext(query, { incremental: true, decorations: SEARCH_DECORATIONS });
  };

  const toggleCtrl = () => {
    const next = !ctrlArmedRef.current;
    ctrlArmedRef.current = next;
    setCtrlArmed(next);
    termRef.current?.focus();
  };

  const useKey = (key: KeyBarKey) => {
    const term = termRef.current;
    const modes = term ? term.modes : { applicationCursorKeysMode: false };
    socketRef.current?.sendInput(encodeText(keyBarSequence(key, modes)));
    term?.focus();
  };

  // Apply a pinch-chosen font size to xterm and refit the grid. xterm's
  // fontSize option is a JS value, so no CSS and no CSP concern.
  const applyFontSize = useCallback(
    (next: number) => {
      const term = termRef.current;
      const size = clampFontSize(next);
      customFontRef.current = true;
      setFontSize(size);
      // Starting a pinch leaves selection mode; the action bar must not linger.
      setLongPress((previous) => (previous ? null : previous));
      if (term && term.options.fontSize !== size) {
        term.options.fontSize = size;
      }
      try {
        fitRef.current?.fit();
        if (term && term.cols > 0 && term.rows > 0) {
          socketRef.current?.requestResize(term.cols, term.rows);
        }
      } catch {
        /* A hidden pane cannot be fitted. */
      }
      showToast('info', t('terminal.pinch.zoom', { size }));
    },
    [showToast, t],
  );

  // Keep the pane's stored size applied whenever the pane mounts again.
  useEffect(() => {
    const term = termRef.current;
    if (term && term.options.fontSize !== fontSize) {
      term.options.fontSize = fontSize;
    }
  }, [fontSize]);

  const selectAllVisible = useCallback(() => {
    const term = termRef.current;
    if (!term) return;
    term.selectAll();
    const selected = term.getSelection();
    setLongPress((previous) =>
      previous ? { ...previous, text: selected } : previous,
    );
  }, []);

  const copyLongPressSelection = useCallback(async () => {
    const term = termRef.current;
    if (!term || !term.hasSelection()) {
      showToast('info', t('terminal.touch.noSelection'));
      return;
    }
    const text = term.getSelection();
    try {
      if (!navigator.clipboard || typeof navigator.clipboard.writeText !== 'function') {
        showToast('danger', t('terminal.clipboard.copyFailed'));
        return;
      }
      await navigator.clipboard.writeText(text);
      setLongPress(null);
      showToast('info', t('terminal.clipboard.copied'));
    } catch {
      showToast('danger', t('terminal.clipboard.copyFailed'));
    }
  }, [showToast, t]);

  const pasteIntoTerminal = useCallback(async () => {
    const term = termRef.current;
    if (!term) return;
    if (!navigator.clipboard || typeof navigator.clipboard.readText !== 'function') {
      showToast('danger', t('terminal.clipboard.pasteUnavailable'));
      return;
    }
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        term.paste(text);
        setLongPress(null);
        showToast('info', t('terminal.touch.sent'));
      }
    } catch {
      showToast('danger', t('terminal.clipboard.pasteFailed'));
    }
  }, [showToast, t]);

  // Escape dismisses the long-press action bar (keyboard users of a touch device).
  useEffect(() => {
    if (!longPress) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setLongPress(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [longPress]);

  // Touch gestures (C27) are bound to the terminal frame host, not to xterm's
  // internals. Pointer events are used with touch-only filtering so a mouse
  // on a desktop never triggers a pinch or a long-press.
  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;

    // ---- Pinch to zoom ----
    const pointers = new Map<number, { clientX: number; clientY: number }>();
    let pinchStart: { distance: number; size: number } | null = null;
    const handlePinchMove = () => {
      if (!pinchStart || pointers.size < 2) return;
      const [a, b] = Array.from(pointers.values());
      if (!a || !b) return;
      const distance = pointerDistance(a, b);
      applyFontSize(pinchFontSize(pinchStart.size, pinchStart.distance, distance));
    };
    const onPointerDown = (event: PointerEvent) => {
      if (event.pointerType !== 'touch') return;
      pointers.set(event.pointerId, { clientX: event.clientX, clientY: event.clientY });
      if (pointers.size === 2) {
        const [a, b] = Array.from(pointers.values());
        if (a && b) {
          pinchStart = {
            distance: pointerDistance(a, b),
            size: fontSizeRef.current,
          };
          // A second finger means the gesture is a pinch, not a selection.
          setLongPress((previous) => (previous ? null : previous));
          cancelLongPress();
          // Only multi-touch is prevented; a one-finger drag keeps scrolling.
          event.preventDefault();
        }
      }
    };
    const onPointerMove = (event: PointerEvent) => {
      if (event.pointerType !== 'touch') return;
      if (!pointers.has(event.pointerId)) return;
      pointers.set(event.pointerId, { clientX: event.clientX, clientY: event.clientY });
      if (pinchStart && pointers.size >= 2) {
        event.preventDefault();
        handlePinchMove();
      }
    };
    const endPointer = (event: PointerEvent) => {
      if (event.pointerType !== 'touch') return;
      pointers.delete(event.pointerId);
      if (pointers.size < 2) pinchStart = null;
    };

    // ---- Long press: select the word under the finger ----
    let longPressTimer: ReturnType<typeof setTimeout> | null = null;
    let downAt: { x: number; y: number } | null = null;
    const cancelLongPress = () => {
      if (longPressTimer) {
        clearTimeout(longPressTimer);
        longPressTimer = null;
      }
      downAt = null;
    };
    const onTouchStart = (event: TouchEvent) => {
      if (event.touches.length !== 1) {
        cancelLongPress();
        return;
      }
      const touch = event.touches[0];
      if (!touch) return;
      cancelLongPress();
      downAt = { x: touch.clientX, y: touch.clientY };
      longPressTimer = setTimeout(() => {
        longPressTimer = null;
        const start = downAt;
        downAt = null;
        if (!start) return;
        const term = termRef.current;
        if (!term) return;
        const rect = host.getBoundingClientRect();
        const x = Math.max(0, Math.min(start.x - rect.left, rect.width));
        const y = Math.max(0, Math.min(start.y - rect.top, rect.height));
        const { cellWidth, cellHeight } = cellGeometry(
          fontSizeRef.current,
          TERMINAL_LINE_HEIGHT,
        );
        // The visual padding of .term-xterm inside the host.
        const padding = 12;
        const column = Math.max(0, Math.floor((x - padding) / cellWidth));
        const screenRow = Math.max(0, Math.floor((y - padding) / cellHeight));
        const buffer = term.buffer.active;
        const row = Math.min(buffer.length - 1, buffer.viewportY + screenRow);
        const line = buffer.getLine(row);
        if (!line) return;
        const text = line.translateToString(true);
        const word = wordSelectionInLine(text, column);
        if (word.length > 0) {
          // Public selection API: 0-based column and buffer row.
          term.select(word.start, row, word.length);
        }
        const selected = term.getSelection() || text.slice(word.start, word.start + word.length);
        setLongPress({ x: start.x, y: start.y, text: selected });
      }, 500);
    };
    const onTouchMove = (event: TouchEvent) => {
      const touch = event.touches[0];
      const start = downAt;
      // A finger that wanders is a scroll, not a press; keep the press armed
      // until it moves more than 10px so tiny jitter does not cancel it.
      if (!start || !touch) return;
      if (Math.hypot(touch.clientX - start.x, touch.clientY - start.y) > 10) {
        cancelLongPress();
      }
    };
    const onTouchEnd = () => cancelLongPress();

    // Capture phase: multi-touch pinch must be preventable before xterm's own
    // touch handling sees it; one-finger scrolling is never prevented.
    host.addEventListener('pointerdown', onPointerDown, { capture: true });
    host.addEventListener('pointermove', onPointerMove, { capture: true });
    host.addEventListener('pointerup', endPointer, { capture: true });
    host.addEventListener('pointercancel', endPointer, { capture: true });
    host.addEventListener('touchstart', onTouchStart, { passive: true, capture: true });
    host.addEventListener('touchmove', onTouchMove, { passive: true, capture: true });
    host.addEventListener('touchend', onTouchEnd, { passive: true, capture: true });
    host.addEventListener('touchcancel', onTouchEnd, { passive: true, capture: true });
    return () => {
      cancelLongPress();
      host.removeEventListener('pointerdown', onPointerDown, { capture: true });
      host.removeEventListener('pointermove', onPointerMove, { capture: true });
      host.removeEventListener('pointerup', endPointer, { capture: true });
      host.removeEventListener('pointercancel', endPointer, { capture: true });
      host.removeEventListener('touchstart', onTouchStart, { capture: true });
      host.removeEventListener('touchmove', onTouchMove, { capture: true });
      host.removeEventListener('touchend', onTouchEnd, { capture: true });
      host.removeEventListener('touchcancel', onTouchEnd, { capture: true });
    };
  }, [applyFontSize]);

  const rejoinDetail = useMemo(() => {
    if (!rejoin) return '';
    const away = rejoin.awayMs;
    const truncated = rejoin.replayTruncated;
    if (away !== null) {
      return t(truncated ? 'terminal.rejoin.awayTruncated' : 'terminal.rejoin.away', {
        duration: formatAway(away, lang),
      });
    }
    return t(truncated ? 'terminal.rejoin.restoredTruncated' : 'terminal.rejoin.restored');
  }, [rejoin, t, lang]);

  const reconnecting = status?.kind === 'reconnecting' ? status : null;
  const retrySeconds =
    reconnecting && reconnecting.nextRetryAt > now
      ? Math.max(1, Math.ceil((reconnecting.nextRetryAt - now) / 1000))
      : 0;

  const snapshotTitle = hello?.snapshot.title ?? '';

  return (
    <div
      className={cx('term-pane', active && 'is-active')}
      role="tabpanel"
      id={`term-panel-${session.id}`}
      aria-labelledby={`term-tab-${session.id}`}
      hidden={!active}
    >
      {reconnecting ? (
        <div className="term-banner is-warn" role="status" aria-live="polite">
          <StatusDot tone="warn" />
          <div className="term-banner-copy">
            <p className="term-banner-title">
              {t('terminal.reconnect.title', { host: session.host_name })}
            </p>
            <p className="term-banner-text">{t('terminal.reconnect.detail')}</p>
            <p className="term-banner-text">{t(`terminal.reconnect.cause.${reconnecting.cause}`)}</p>
          </div>
          <div className="term-banner-side">
            <span className="term-banner-meta">
              {retrySeconds > 0
                ? t('terminal.reconnect.attempts', { attempt: reconnecting.attempt, seconds: retrySeconds })
                : t('terminal.reconnect.retrying', { attempt: reconnecting.attempt })}
            </span>
            <Button
              variant="secondary"
              className="term-banner-action"
              onClick={() => socketRef.current?.retryNow()}
            >
              {t('terminal.reconnect.manual')}
            </Button>
          </div>
        </div>
      ) : null}

      {status?.kind === 'suspended' ? (
        <div className="term-banner" role="status" aria-live="polite">
          <span className="term-banner-mark" aria-hidden="true">
            <BrandMark size={15} />
          </span>
          <div className="term-banner-copy">
            <p className="term-banner-title">
              {t(status.reason === 'replaced' ? 'terminal.replaced.title' : 'terminal.suspended.title')}
            </p>
            <p className="term-banner-text">
              {t(status.reason === 'replaced' ? 'terminal.replaced.detail' : 'terminal.suspended.detail')}
            </p>
          </div>
          <div className="term-banner-side">
            <Button
              variant="primary"
              className="term-banner-action"
              onClick={() => socketRef.current?.attach()}
            >
              {t(status.reason === 'replaced' ? 'terminal.replaced.reattach' : 'terminal.suspended.restore')}
            </Button>
          </div>
        </div>
      ) : null}

      {status?.kind === 'ended' ? (
        <div className="term-banner is-muted" role="status" aria-live="polite">
          <Icon name="info" />
          <div className="term-banner-copy">
            <p className="term-banner-title">{t('terminal.ended.title')}</p>
            <p className="term-banner-text">
              {t(`terminal.ended.reason.${normalizeEndReason(status.reason)}`)}
            </p>
          </div>
          <div className="term-banner-side">
            <Button variant="secondary" className="term-banner-action" onClick={onOpenSessions}>
              {t('terminal.ended.openSessions')}
            </Button>
            <Button variant="secondary" className="term-banner-action" onClick={onNewSession}>
              {t('terminal.ended.new')}
            </Button>
            <Button
              variant="secondary"
              className="term-banner-action"
              onClick={() => onCloseTab(session.id)}
            >
              {t('terminal.ended.closeTab')}
            </Button>
          </div>
        </div>
      ) : null}

      {status?.kind === 'error' ? (
        <div className="term-banner is-danger" role="alert">
          <Icon name="warn" />
          <div className="term-banner-copy">
            <p className="term-banner-title">{t('terminal.error.title')}</p>
            <p className="term-banner-text">
              {status.code === 'protocol_error' ||
              status.code === 'session_gone' ||
              status.code === 'connection_failed' ||
              status.code === 'unauthenticated'
                ? t(`terminal.error.${status.code}`)
                : status.message || t('terminal.error.connection_failed')}
            </p>
          </div>
          <div className="term-banner-side">
            {status.code !== 'session_gone' && status.code !== 'unauthenticated' ? (
              <Button
                variant="secondary"
                className="term-banner-action"
                onClick={() => socketRef.current?.attach()}
              >
                {t('terminal.error.reconnect')}
              </Button>
            ) : null}
            <Button
              variant="secondary"
              className="term-banner-action"
              onClick={() => onCloseTab(session.id)}
            >
              {t('terminal.error.remove')}
            </Button>
          </div>
        </div>
      ) : null}

      {status?.kind === 'connecting' && !rejoin ? (
        <div className="term-banner is-muted" role="status" aria-live="polite">
          <Spinner size={14} />
          <div className="term-banner-copy">
            <p className="term-banner-title">
              {t('terminal.connecting', { host: session.host_name })}
            </p>
          </div>
        </div>
      ) : null}

      {rejoin && status?.kind === 'attached' ? (
        <div className="rejoin-bar" role="status">
          <div className="rejoin-main">
            <BrandMark className="rejoin-mark" size={15} />
            <span className="rejoin-title">{t('terminal.rejoin.title')}</span>
            <span className="rejoin-detail">{rejoinDetail}</span>
          </div>
          <time
            className="rejoin-time"
            dateTime={new Date(rejoin.at).toISOString()}
            title={t('terminal.rejoin.at', { time: formatClock(rejoin.at, lang) })}
          >
            {formatClock(rejoin.at, lang)}
          </time>
        </div>
      ) : null}

      <div className="term-stage">
        {search.open ? (
          <div className="term-search" role="search" aria-label={t('terminal.search.label')}>
            <input
              ref={searchInputRef}
              className="term-search-input"
              type="text"
              value={search.query}
              onChange={onSearchChange}
              onKeyDown={onSearchKeyDown}
              placeholder={t('terminal.search.placeholder')}
              aria-label={t('terminal.search.label')}
              spellCheck={false}
              autoComplete="off"
            />
            <span className="term-search-count" aria-live="polite">
              {search.searched && search.query
                ? search.resultCount === 0
                  ? t('terminal.search.noResults')
                  : search.resultIndex >= 0
                    ? t('terminal.search.count', {
                        index: search.resultIndex + 1,
                        count: search.resultCount,
                      })
                    : t('terminal.search.countOnly', { count: search.resultCount })
                : ''}
            </span>
            <IconButton
              icon="chevron-down"
              label={t('terminal.search.previous')}
              className="term-search-button is-up"
              onClick={() => runSearch('previous')}
            />
            <IconButton
              icon="chevron-down"
              label={t('terminal.search.next')}
              className="term-search-button"
              onClick={() => runSearch('next')}
            />
            <IconButton
              icon="x"
              label={t('terminal.search.close')}
              className="term-search-button"
              onClick={closeSearch}
            />
          </div>
        ) : null}
        <div
          className="term-xterm"
          ref={hostRef}
          role="region"
          aria-label={`Terminal — ${session.host_name}, ${snapshotTitle || session.title}`}
        />
      </div>

      <div className="term-keys" role="toolbar" aria-label={t('terminal.keys.label')}>
        <button type="button" className="term-key" onClick={() => useKey('esc')}>
          {t('terminal.keys.esc')}
        </button>
        <button
          type="button"
          className={cx('term-key', ctrlArmed && 'is-armed')}
          aria-pressed={ctrlArmed}
          onClick={toggleCtrl}
          title={t('terminal.keys.ctrlArmed')}
        >
          {t('terminal.keys.ctrl')}
        </button>
        <button type="button" className="term-key" onClick={() => useKey('tab')}>
          {t('terminal.keys.tab')}
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.up')}
          onClick={() => useKey('up')}
        >
          ↑
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.down')}
          onClick={() => useKey('down')}
        >
          ↓
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.left')}
          onClick={() => useKey('left')}
        >
          ←
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.right')}
          onClick={() => useKey('right')}
        >
          →
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.home')}
          onClick={() => useKey('home')}
        >
          {t('terminal.keys.home')}
        </button>
        <button
          type="button"
          className="term-key"
          aria-label={t('terminal.keys.end')}
          onClick={() => useKey('end')}
        >
          {t('terminal.keys.end')}
        </button>
      </div>

      {longPress ? (
        <div
          className="term-touchbar"
          role="toolbar"
          aria-label={t('terminal.touch.label')}
        >
          <span className="term-touchbar-count" role="status">
            {t('terminal.touch.selected', { count: longPress.text.length })}
          </span>
          <div className="term-touchbar-actions">
            <button
              type="button"
              className="term-key"
              onClick={() => void copyLongPressSelection()}
            >
              {t('terminal.touch.select')}
            </button>
            <button type="button" className="term-key" onClick={selectAllVisible}>
              {t('terminal.touch.selectAll')}
            </button>
            <button
              type="button"
              className="term-key"
              onClick={() => void pasteIntoTerminal()}
            >
              {t('terminal.touch.paste')}
            </button>
            <button
              type="button"
              className="term-key"
              onClick={() => {
                termRef.current?.clearSelection();
                setLongPress(null);
              }}
            >
              {t('terminal.touch.cancel')}
            </button>
          </div>
        </div>
      ) : null}

      {toast ? (
        <div className={cx('term-toast', toast.tone === 'danger' && 'is-danger')} role="status">
          {toast.text}
        </div>
      ) : null}
    </div>
  );
}
