# Dunlin frontend — Phase 1 + terminal workspace (Phase 2A)

React + TypeScript + Vite implementation of the **Tideline** design system for
Dunlin: a self-hosted web terminal whose SSH sessions live on the server, not in
the browser tab.

Phase 1 delivered the application skeleton: design tokens and base components,
a typed API client with CSRF handling, the full authentication lifecycle, the
app shell with the real host list, bilingual copy, three-way theme preference,
responsive layout, and tests.

**Phase 2A adds the real terminal workspace** at `/hosts/:id/terminal`: xterm.js
rendering, the session REST API, the terminal WebSocket protocol (replay, VT
snapshot, live output, heartbeat, resize, close-tab handshake), automatic
reattach and backoff reconnect, multi-session tabs with status/unread marks,
the Sessions drawer (rename/suspend/restore/end/remove/clear ended), the
close-tab dialog, the `Session rejoined` strip, search, copy/paste, safe
http(s) links, the mobile key bar, and a keyboard-shortcut help panel. Files,
Monitor, Servers editing, API keys and Audit remain explicit placeholders.

Visual authority is [`../DESIGN.md`](../DESIGN.md); the approved static comp is
[`../design/demo/`](../design/demo/). Tokens, fonts, the notched-ring mark and
the icon paths come from there. The demo's CSS was not copied wholesale:
components are rebuilt with the design system's vocabulary.

## Requirements

- Node 24 (npm 11 is used for the committed `package-lock.json`)
- Go 1.27+ for running the real backend alongside the dev server

## Commands

```bash
cd frontend
npm install          # installs dependencies from package-lock.json
npm run dev          # Vite dev server (default http://localhost:5173)
npm run typecheck    # tsc --noEmit
npm run build        # typecheck + production build to dist/
npm run preview      # serve dist/ locally
npm test             # Vitest + Testing Library (jsdom), mocked fetch
```

The production build is a static `dist/` (index.html, hashed JS/CSS, fonts,
`theme-init.js`, `mark.svg`). It expects the Go backend to serve it from the
same origin under `/`; see [Embedding in the Go binary](#embedding-in-the-go-binary).

## Design system landing

- `src/styles/tokens.css` — complete dark and light token sets from `DESIGN.md`
  (surfaces, text, accent, semantic colours, rail, terminal ink, chart colours,
  radii, motion) plus the self-hosted `@font-face` declarations. The rail and
  terminal tokens stay dark in both themes (the Readable Rail Rule).
- `src/styles/base.css` — reset, body typography, selection, focus-visible ring,
  scrollbars, skip link, reduced-motion handling.
- `src/styles/components.css` — buttons, icon buttons, fields, panels,
  toolbars, badges, status dots, segmented controls, notices, empty/error
  states, the full-screen auth layout, the app shell/rail/topbar, tables,
  settings rows and responsive rules at 980 / 820 / 720 / 640 / 420px.
- `src/components/` — typed building blocks: `Button` (primary / secondary /
  danger), `IconButton`, `InputField` / `SelectField`, `Badge`, `Panel`,
  `ViewToolbar`, `Spinner`, `StatusDot`, `BrandMark`, `Icon` (inline SVG, no
  icon package), `Link`, and the `ThemeToggle` / `ThemeOptions` /
  `LanguageToggle` / `LanguageOptions` controls. There is no UI component
  library and no CSS-in-JS.
- `src/pages/ViewState.tsx` — the single dashed empty/error/placeholder
  treatment, used instead of illustrations.
- No shadows, glows, gradients or blurs were introduced; depth is the
  bg → panel → panel-2 ladder plus 1px lines.

## API client and authentication

### API client (`src/api/`)

- `apiRequest` prefixes `/api/v1`, sends JSON (`Content-Type: application/json`,
  `Accept: application/json`), uses `credentials: 'same-origin'`, and parses the
  documented error envelope `{"error":{"code","message","retry_after"?}}` into a
  typed `ApiError` with `code`, `status`, `retryAfter` and the server message.
  A non-JSON error body falls back to code `unexpected`; a network failure maps
  to `network_error` (status 0); 204 resolves to `undefined`.
- CSRF: after setup/login/MFA the returned `csrf_token` is stored **in module
  memory only** (`setCsrfToken`), never in `localStorage` or `sessionStorage`.
  Every `POST` / `PUT` / `PATCH` / `DELETE` carries `X-CSRF-Token` when a token
  is known; safe methods do not. The HttpOnly `dunlin_session` cookie is never
  touched by JavaScript.
- A 401 from any normal request invokes the registered session handler, which
  clears memory state and drops the app to the sign-in screen. Auth entry
  points (`/auth/status`, `/auth/me`, login, setup, MFA, logout) pass
  `unauthorized: 'ignore'` and interpret the 401 themselves.
- 429 responses preserve `retry_after`; the UI turns it into a concrete wait
  (for example “15 minutes”) in the error copy.
- Every failure shown to the user has a cause and a next step in both
  languages — see `src/i18n/errors.ts` for the code → title/text mapping
  (`invalid_credentials`, `account_locked`, `rate_limited`, `invalid_code`,
  `mfa_challenge_invalid`, `too_many_attempts`, `setup_token_required`,
  `invalid_setup_token`, `already_initialized`, `csrf_failed`,
  `origin_not_allowed`, `network_error`, …). Unknown codes fall back to a
  generic title plus the server message rather than only “Something went
  wrong”.

### Auth state machine (`src/auth/AuthProvider.tsx`)

Startup:

1. `GET /api/v1/auth/status` → `{initialized, setup_token_required}`.
2. If not initialized → **setup** state; otherwise `GET /api/v1/auth/me` probes
   the HttpOnly cookie.
3. Valid session → **authenticated** (user, session, CSRF token adopted).
   401 → **unauthenticated**. Network/5xx → boot error with a retry action.

Flows:

- **Setup** — username (3–32 chars, `A-Za-z0-9._-`) and password (12–256 chars)
  validated client-side, identical to the server rules. The Setup Token field
  appears when `/auth/status` reports `setup_token_required` and is sent as
  `X-Setup-Token`; without it the screen shows why no token is needed. On
  success the session is adopted and the app enters the workspace.
- **Sign in** — `invalid_credentials`, `account_locked` and `rate_limited` each
  render their own cause and recovery copy, including the wait derived from
  `retry_after`.
- **Two-step verification** — `mfa_required` stores `challenge_token` and
  `challenge_expires_at` in memory only. The challenge screen supports switching
  between the 6-digit TOTP code and a 16-character recovery code (dashes and
  spaces optional); both are sent as `code` to `/auth/login/totp`.
  `invalid_code` keeps the form available; `too_many_attempts` and
  `mfa_challenge_invalid` hide the form and offer “Sign in again”. A live
  countdown shows the 5-minute window; reaching zero offers a fresh sign-in.
- **Sign out** — `POST /api/v1/auth/logout` with the CSRF header; state is
  cleared and the browser lands on `/login`. A 401 still clears local state.

### Routes and guards

`src/router/router.ts` is a small history-based router (pushState/popstate,
`useSyncExternalStore`) with no dependency. `matchRoute` handles `/login`,
`/setup`, `/totp`, `/`, `/servers`, `/keys`, `/audit`, `/settings`,
`/hosts/:hostId` and `/hosts/:hostId/(terminal|files|monitor)`; anything else is
the friendly 404 page. All routes work when the server returns `index.html` for
any path (SPA fallback), including hard refreshes and deep links.

`src/router/guards.ts` is a pure function tested against the full
state × route matrix:

| Auth state | `/setup` | `/login` | `/totp` | protected pages |
| --- | --- | --- | --- | --- |
| uninitialized | allow | → `/setup` | → `/setup` | → `/setup` |
| unauthenticated | → `/login` | allow | allow only while a challenge is pending | → `/login` + remember target |
| authenticated | → `/` | → `/` | → `/` | allow |

The remembered post-login target is kept in memory only and consumed once
(`consumeReturnPath`). Refreshing restores the session through the cookie and
`/auth/me`. `navigate` rejects anything that is not an in-app absolute path
(including `//host` protocol-relative URLs).

## App shell

- `src/components/AppShell.tsx` implements the 272px Night Harbour rail, the
  topbar, and the `< 980px` drawer. The rail shows the brand, grouped hosts from
  the real `GET /api/v1/hosts` and `GET /api/v1/host-groups` (name, user@address,
  status dot, latency when a probe exists), the Servers / API keys / Audit log
  entries, and the account block with the settings gear.
- The topbar shows the host title, `user@address · auth type`, the Terminal /
  Files / Monitor view links (control pages hide them and show “Back to
  hosts”), the latency/status indicator when a probe exists, language, and theme
  controls.
- Host refresh is by navigation; the host data is fetched once per session and
  re-fetched on retry. There is no polling in this phase.
- The empty host list is a real empty state pointing at `/servers`; errors show
  a retry action.
- Mobile drawer: menu button with `aria-expanded`/`aria-controls`, backdrop and
  Escape close, focus moved into the drawer on open and restored to the menu
  button on close, Tab cycling inside the open drawer, and the drawer closes
  when the viewport widens past 980px.

### Pages in this phase

| Route | Status |
| --- | --- |
| `/setup`, `/login`, `/totp` | Implemented against the real API |
| `/hosts/:id` | Real terminal workspace (Phase 2A) — see below |
| `/hosts/:id/files`, `/hosts/:id/monitor` | Shell implemented; each view is an explicit “arrives in a later phase” placeholder with no fake data |
| `/servers` | Read-only list of real hosts/groups from the API, with a “Read-only in this phase” notice |
| `/settings` | Working theme (System/Light/Dark) and language (English/中文) preferences, account facts, real sign-out; security section is a labelled placeholder |
| `/keys`, `/audit` | Explicit placeholders |
| unknown paths | Friendly 404 page |

`/` opens the first host workspace when hosts exist (sorted by `sort_order`,
`id`); otherwise it shows the empty-host state.

## Theme, language and self-hosted assets

- **Theme**: System / Light / Dark, persisted under the browser-only key
  `dunlin.theme` and applied as `data-theme` on `<html>`. “System” listens to
  `prefers-color-scheme` changes. The first paint avoids a flash via
  `public/theme-init.js`, an external classic script (no inline script); the
  `index.html` default is dark.
- **Language**: English / 中文, defaulting from `navigator.language`, persisted
  under `dunlin.lang`. Every visible string, including errors, empty states,
  notices and aria labels, comes from `src/i18n/messages.ts`; there is no
  hardcoded UI copy. The `document.lang` attribute is updated on change and the
  document title stays the brand name “Dunlin”. Brand names and code tokens
  (DUNLIN_*, Dunlin, `admin`) are intentionally left untranslated.
- **Fonts**: Archivo and JetBrains Mono WOFF2 files are self-hosted in
  `public/fonts/`, with their SIL OFL 1.1 licence texts (`OFL-Archivo.txt`,
  `OFL-JetBrainsMono.txt`) and source note kept alongside. No CDN, no external
  requests, `font-display: swap`. Only the local `dunlin.*` preference keys are
  stored in the browser; no session, CSRF token or credential is persisted.

## CSP constraints

The production response header is
`default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self';`.
The frontend is built to fit it:

- No inline scripts or inline styles in `index.html`; `theme-init.js` and the
  hashed module entry are external files. Verified in the built `dist/index.html`
  (two `<script src=…>` tags, zero `<style>` tags, zero inline handlers).
- All CSS is in static files extracted by Vite (`src/styles/*.css`); no
  runtime-injected `<style>` and no CSS-in-JS. Class names and CSS variables
  are used for styling; React's `style` prop is not used for static styling.
- Fonts are served from the same origin under `/fonts/`; icons are inline SVG
  components, not external sprites or icon fonts. The only `data:` URL is the
  static select caret background image inside the stylesheet (permitted by
  `img-src 'self' data:`).
- No external network access at runtime.

Note for Phase 2: the Go server's CSP allows `img-src 'self' data: blob:`; the
frontend currently needs only `self` and one `data:` background. The stylesheet
uses a `data:image/svg+xml` URL for the select caret; if the CSP is tightened
later, replace it with a CSS mask/border caret rather than adding a CDN.

Terminal phase: xterm creates `<style>` elements at runtime; under this CSP
they are blocked and mirrored into a constructable stylesheet by
`src/terminal/xtermBridge.ts` (see "xterm and CSP" below). No CSP relaxation,
nonce or inline style is required. `dist/index.html` still contains no
`<style>` and no inline script/attribute.

## Development against the backend

The Vite dev server proxies `/api` and `/healthz` to `http://127.0.0.1:8080`
(override with `VITE_API_TARGET`, e.g. for an isolated test instance). The
backend's CSRF middleware requires unsafe requests to carry an `Origin`/`Referer`
that matches its own origin, so the proxy rewrites those headers to the backend
target on proxied `/api` requests; the browser's session cookie is still kept
for the Vite origin and forwarded unchanged. This is development-only behaviour
and does not change production, where the Go server serves the frontend and
the browser sends the same origin.

Start a backend on an isolated port and data directory (do not point this at
the real data directory):

```bash
cd backend
export DUNLIN_ENCRYPTION_KEY="$(openssl rand -base64 32)"   # keep it safe; do not commit
export DUNLIN_LISTEN_ADDR=127.0.0.1:18080
export DUNLIN_DATA_DIR=/tmp/dunlin-dev-data
go run ./cmd/dunlin
```

Then, in another shell:

```bash
cd frontend
VITE_API_TARGET=http://127.0.0.1:18080 npm run dev
# open http://localhost:5173/setup and create the admin account
```

`DUNLIN_SETUP_TOKEN` is optional; if set on the server, the setup screen asks
for it and sends `X-Setup-Token`. The first `GET /api/v1/auth/status` tells the
UI whether that field is needed. Do not commit `.env`, tokens, keys or data
directories (`.gitignore` already covers them).

Without a backend, the app shows a “Cannot reach the Dunlin server” screen
with retry; auth screens are not faked.

## Terminal workspace (Phase 2A)

### What is implemented

All of this is wired to the real backend (`backend/API.md` §5B); nothing on the
terminal view is synthetic.

- **xterm.js** (`@xterm/xterm` 6 + `addon-fit`, `addon-search`,
  `addon-web-links`; **no WebGL renderer**). True colour, Unicode/CJK and IME
  composition work through xterm defaults; composition is never intercepted by
  the page's key handling. Font is JetBrains Mono 13px (12px at ≤720px),
  line-height 1.65, scrollback 5000. The theme maps the Tideline terminal ink
  tokens (`--term-*`, dark in both light and dark UI themes); the only colour
  not in `DESIGN.md` is the ANSI magenta/bright magenta (`#c79bd6` / `#d9b3e4`)
  — see "Suggested DESIGN.md additions" below.
- **Sessions REST**: list (`GET /api/v1/terminal/sessions`), create
  (`POST`, saved hosts only with `host_id`), rename (`PUT`), `suspend` /
  `resume` / `end`, and `DELETE` only for ended records. Creating a session
  opens a WebSocket to its `ws_url`; the pending-token trust flow is never used
  here. Refresh/return re-lists and reattaches to this host's live sessions.
- **WebSocket protocol** (`src/terminal/protocol.ts`, `connection.ts`):
  text frames are parsed as JSON control events (`hello`, `ping`, `pong`,
  `title`, `state`, `ended`, `error`); binary frames carry a one-byte tag
  (`1` replay, `2` snapshot, `3` output) and are written to xterm in wire order.
  `hello` → replay frames → snapshot → live output are delivered in order;
  ArrayBuffer/TypedArray frames are handled synchronously and a Blob (browsers
  that ignore `binaryType`) is read asynchronously behind an ordered queue so
  it cannot overtake later frames. Unknown tags and empty frames are dropped.
  The client sends `pong` for every server `ping`; input is binary only; resize
  is debounced (120 ms), clamped to 1–1000 and sent only when the value changes.
- **Close codes**: 4000 → suspended banner with Restore (no auto-reconnect);
  4001 → taken-over banner with Reattach (no auto-reconnect); 4002 → reconnect
  with exponential backoff (1s, 2s, 4s, 8s, capped at 15s); 4003 → ended banner
  with the event's reason; 4004 → ended, "not restored after restart";
  1008 → error banner, no retry. A 404/409/403 on the post-failure REST probe
  stops retrying with "session no longer exists"; 503 reports server shutdown.
  Backoff resets after a successful `hello`. Visibilitychange and `online`
  nudge a pending retry / stalled heartbeat (browser background throttling).
- **Rejoin strip**: shown when a tab is restored from an existing suspended
  session or when a connection returns after a drop. "browser away X" is only
  shown when the client measured the gap or the server has both an attachment
  and a suspension (`updated_at` is the suspend time); otherwise the neutral
  "scrollback restored" copy is used. `replay_truncated` appends "earlier output
  trimmed". The timestamp is the client reattach time, hidden at ≤720px.
- **Tabs**: one tab per live session on the current host, status mark (online
  dot / suspended ring / ended), remote OSC title sync (fallback: session
  title), unread dot when a non-active pane receives live output (cleared on
  activation), close button opens the close-tab dialog. Ended records are not
  auto-opened as tabs; they stay in the Sessions drawer.
- **Sessions drawer**: all sessions ordered running → suspended → ended, host
  name, state badge, real timestamps and end reason, Rename (1–100 characters,
  control characters rejected, saves via `PUT`), Suspend, Restore, End, Remove
  (ended only), Clear ended (deletes all ended records). The drawer traps
  focus, closes on Escape/backdrop and restores focus. Failures are announced
  in the drawer; nothing is optimistically invented.
- **Close-tab dialog**: Suspend (default) / End SSH session; Suspend or End on
  a live attached pane is sent as `{"type":"close","action":...}` over the
  socket, falling back to `POST /suspend` / `POST /end` if the handshake is not
  acknowledged within 2.5 s or the session is not attached. Closing an ended
  tab only removes the pane.
- **Reconnect / error banners** with actions: Retry now, Restore, Reattach, New
  session, Open Sessions, Close tab. The topbar keeps the host's probe latency;
  the tab mark and banner show the terminal's connection state.
- **Creation failures** are mapped by the stable result codes
  (`host_key_unverified`, `host_key_mismatch`, `credential_missing`,
  `credential_unreadable`, `private_key_invalid`,
  `private_key_passphrase_required`, `auth_failed`, `connection_failed`,
  `too_many_sessions`, `not_found`, `server_shutting_down`, `network_error`,
  `validation_error`) to a cause and an action. Host-key and credential codes
  link to Servers ("Open Servers") and a Try again button; `too_many_sessions`
  points at Sessions; there is no invented "trust" button.
- **Copy/paste**: Ctrl+Shift+C / Cmd+C copies the selection to the clipboard
  API (with a "nothing selected" / denied-access message); Ctrl+Shift+V /
  Cmd+V reads the clipboard and hands it to xterm, so xterm's bracketed-paste
  mode still applies. Native menu paste keeps working through xterm's own
  paste listener. Denied clipboard permission shows an actionable message.
- **Search**: Ctrl/Cmd+F opens a Tideline search bar over the terminal (input,
  previous/next, result count or "No results", close, Esc closes, Enter / Shift
  + Enter navigate). Search covers the xterm scrollback on this page.
- **Links** (`addon-web-links`): only `http:`/`https:` URLs are opened; others
  are ignored; opened with `noopener,noreferrer`.
- **Mobile key bar** at ≤720px: Esc, Ctrl (arms a one-shot modifier for the next
  typed character or key: a–z → 0x01–0x1a, `[` etc. mapped as in a real
  terminal), Tab, arrows (honouring xterm's application-cursor-key mode),
  Home, End. Safe-area padding is respected; the bar scrolls horizontally.
- **Shortcuts**: Ctrl/Cmd+Shift+C/V (copy/paste), Ctrl/Cmd+F (search), Alt+T
  (new session), Alt+W (close active tab → dialog), Alt+↑/↓ (previous/next
  tab), Alt+? (shortcut help). The help panel is also reachable from the
  keyboard icon beside the tabs and lists only these shortcuts. Alt shortcuts
  are handled in the capture phase so they work while the terminal has focus;
  they do not fire while the search box or rename input is focused. Plain keys
  (`?` etc.) are never intercepted inside the terminal.

### How the pieces fit

- `src/terminal/protocol.ts` — pure frame decoder, control-event parser and
  client message encoder.
- `src/terminal/connection.ts` — `TerminalSocket`: one WebSocket, heartbeat
  `pong`, resize debounce, close-tab handshake, close-code policy, backoff,
  REST probe, visibility/login nudges. Framework-free and unit-tested.
- `src/terminal/reconnect.ts` — pure close-code → action and backoff policy.
- `src/terminal/TerminalPane.tsx` — one session: xterm, addons, socket, banners,
  rejoin strip, search bar, mobile key bar.
- `src/terminal/TerminalWorkspace.tsx` — tab bar, REST actions, drawer/dialog
  state, global shortcuts.
- `src/terminal/SessionsDrawer.tsx`, `CloseTabDialog.tsx`, `ShortcutsPanel.tsx`,
  `useModalFocus.ts`, `keybar.ts`, `terminalTheme.ts`, `format.ts`.
- `src/terminal/xtermBridge.ts` — the CSP bridge (see below).
- `src/styles/terminal.css` — all terminal-specific styles, every selector
  prefixed `term-` or using the demo's `rejoin-*` names; `components.css` is
  untouched.
- Appended, not reordered: `src/api/endpoints.ts`, `src/api/types.ts`,
  `src/i18n/messages.ts` (en then zh, both at the end), `src/components/Icon.tsx`.
  `src/pages/HostWorkspacePage.tsx` switches only the `terminal` view to the
  workspace; `src/main.tsx` imports the xterm CSS and `terminal.css`.

### xterm and CSP (important for embedding)

The production CSP is `style-src 'self'` with no `'unsafe-inline'`. xterm 6
themes itself by **creating `<style>` elements at runtime** (ANSI palette, row
metrics, cursor/selection, scrollbar) and by setting a few `style="..."`
attributes. Under the production CSP Chrome blocks both: the terminal renders,
but black-on-white and with broken row metrics (verified with headless Chrome
against the exact CSP above).

`src/terminal/xtermBridge.ts` fixes the `<style>` case without touching xterm:
a single MutationObserver mirrors the text of every `<style>` xterm creates
into a **constructable stylesheet** (`new CSSStyleSheet()`, `replaceSync`,
`document.adoptedStyleSheets`). Constructable stylesheets are not subject to
`style-src`, so the same rules apply. Verified under the production CSP:
794 rules adopted, ANSI colours/fonts/metrics correct, scrolling and selection
work. The bridge is installed lazily on the first terminal and is a no-op where
constructable stylesheets are unavailable (jsdom, old browsers) — xterm then
renders with whatever styling CSP permits.

Consequences for the lead / embed phase:

- **No CSP change is required.** `dist/index.html` has no inline script, no
  inline style and no `<style>`; the only JS/CSS/fonts are hashed same-origin
  assets. `style-src 'self'` stays.
- The browser still logs "Applying inline style violates ... style-src 'self'"
  for xterm's own `<style>` writes (and for the `style="..."` attributes on
  minimum-contrast cells). The former are harmless and mirrored; the latter are
  not used because `minimumContrastRatio` is 1. If CSP logging is considered
  noise, the only clean fix is adding a hash/nonce for xterm's runtime styles,
  which is not worth it for a self-hosted single-admin app — record it as a
  known limitation instead.
- Do **not** add a `style-src-attr` relaxation; nothing in this frontend needs
  inline style attributes. React `style` props are not used for static styling.
- The Vite dev proxy now forwards WebSocket upgrades (`ws: true`) and rewrites
  the upgrade `Origin` to the backend target, because the Go server rejects a
  WebSocket whose Origin is not the deployment origin. This is development-only;
  production is same-origin.

### Known limits and not done (Phase 2A)

- **Search highlighting** uses the search addon's decorations, which rely on
  xterm's proposed `registerDecoration` API — hence `allowProposedApi: true` for
  the terminal instance. No other proposed API or renderer is used. Without it
  the addon reports no match count. This is a deliberate, documented trade-off;
  if a future xterm makes decorations stable, remove the flag.
- **C3 partial**: tabs are not draggable, not reorderable and have no context
  menu; rename is in the Sessions drawer (not on the tab). Dividers: multi-tab
  works, grouping does not.
- **C27 partial**: pinch-zoom, long-press selection and touch-safety research
  were not implemented; the mobile key bar and safe-area padding are.
- **C13 partial**: scrollback is fixed at 5000 client-side and not
  user-configurable (server uses `DUNLIN_TERMINAL_SCROLLBACK_LINES`).
- **C11**: the terminal ink stays dark in both themes (per DESIGN.md); there is
  no per-terminal light palette or built-in theme picker beyond that.
- **Unread** is a per-tab dot; there is no title-bar flash or sound (C21 out of
  scope).
- Tab titles follow OSC 0/2 from the shell and fall back to the session title;
  the document title is still "Dunlin".
- "browser away X" can be shortened by a rename on a suspended session (the
  server's `updated_at` moves with any metadata change) — it is a lower bound,
  not an invented value; the neutral copy is used when no data exists.
- Ended sessions are not auto-opened as tabs; an ended tab stays until you
  close it, with a "Session ended" banner.
- No screen-reader optimisation beyond xterm's own accessibility manager
  (accessibility is out of scope this phase).
- The `tab` key bar button sends a plain TAB (the terminal's own key handling
  handles Shift+Tab); Ctrl arming applies to the next typed key or the next key
  bar key where mapped.

### Suggested DESIGN.md additions (for the lead)

- A `--term-magenta` / `--term-bright-magenta` token pair (currently
  `#c79bd6` / `#d9b3e4` inline in `terminalTheme.ts`), and selection colours
  (`rgba(143, 224, 210, 0.28)` / inactive `0.16`, with `--term-strong` as the
  selection foreground) so the ANSI selection is documented.
- A short "Terminal workspace / xterm CSP bridge" note: runtime `<style>` from
  xterm is mirrored into a constructable stylesheet; CSP stays `'self'`.
- Document the shortcut table (the set listed above) in the Terminal section;
  currently it is only in the app's help panel and this README.

### How to exercise it

Start the backend and Vite as in "Development against the backend", add a host
with Server editing (or `PUT /api/v1/hosts/{id}/credential` + a connection test
to trust the key), then open `/hosts/:id`. Sessions created elsewhere (another
browser) are listed by `GET /api/v1/terminal/sessions`; use the Sessions
drawer. To test reattach: run a command that produces output, reload the page,
and confirm the tab comes back with `Session rejoined` and the scrollback. To
test the close dialog: close the tab and choose Suspend (session appears as
Suspended in the drawer; Restore brings it back) or End.

## Embedding in the Go binary

Phase 2 (lead-owned) will embed the built assets and serve them from the Go
backend:

1. `npm run build` in `frontend/` → `frontend/dist/` (hashed JS/CSS, `fonts/`,
   `theme-init.js`, `mark.svg`, `index.html`).
2. Copy or embed `dist/` with `go:embed` (or point the embed at
   `frontend/dist`); serve `index.html` for `/` and for any non-`/api`,
   non-`/healthz` path so client-side routes survive a refresh, while keeping
   `/assets/*`, `/fonts/*`, `/theme-init.js`, `/mark.svg` served with their real
   content and long cache headers. Unknown `/api/...` paths must keep returning
   JSON 404s, not `index.html`.
3. Keep the existing CSP and security headers. `index.html` references only
   self-hosted assets.
4. No `base` change is needed: the build uses `base: '/'` and assumes the app is
   served from the deployment root (sub-path deployments are not supported).

The repo's `Dockerfile`/Go embed work is not part of this phase.

## Tests

```bash
npm test
```

Vitest 5 + Testing Library (jsdom), with all network calls stubbed — no real
backend is required. Covered:

- `src/api/client.test.ts` — `/api/v1` prefix, JSON headers/body,
  `credentials: 'same-origin'`, CSRF header only on unsafe methods and only
  when a token is known, no token persistence in `localStorage`/`sessionStorage`,
  error-envelope parsing including `retry_after`, non-JSON and network failures,
  401 handling with and without the opt-out, 403 CSRF not triggering the
  session handler, 204 handling.
- `src/router/guards.test.ts` — full auth-state × route guard matrix, return
  path memory, route matching (trailing slashes, query strings, host views,
  unknown paths).
- `src/router/router.test.tsx` — browser back/forward via history, rejection of
  non-in-app and protocol-relative targets.
- `src/auth/auth.test.tsx` — uninitialized → setup; initialized without session
  → login; session restored via `/auth/me`; boot error with retry; setup
  validation and `X-Setup-Token`; invalid setup token copy; sign-in with CSRF
  adoption and remembered target; invalid credentials, lockout and IP-limit
  copy; MFA challenge in memory; 6-digit and recovery-code submission and
  switching; local code validation; `invalid_code` keeping the form;
  `too_many_attempts` hiding the form with “Sign in again”; expired challenge;
  401 session loss; sign-out with CSRF; authenticated visitor redirected away
  from `/login`.
- `src/terminal/protocol.test.ts` — binary tag decoding (1/2/3), unknown/empty
  frames, ArrayBuffer/TypedArray/Blob payload resolution (including a view
  into a larger buffer), no tag-byte leakage between frames, chunk
  reassembly, hello/ping/pong/title/state/ended/error parsing, malformed/unknown
  events ignored, client message encoding.
- `src/terminal/reconnect.test.ts` — close-code policy (4000/4001/4003/4004 stop,
  1008 fatal, 4002/1006/1000 backoff), delay cap, handshake-failure
  classification, key-bar byte sequences (plain and application cursor mode),
  Ctrl modifier mapping, UTF-8 vs raw binary-string input.
- `src/terminal/connection.test.ts` — TerminalSocket against a scripted
  WebSocket: hello/ping/pong/title/state/ended/error, frame ordering, ordered
  Blob handling, input only while attached, resize debounce/change-only/
  clamping, 4002 backoff + reset after hello, all stop codes, ended reason
  preservation, REST probe after repeated failures (gone/shutdown/unauthorised/
  still running), close handshake resolve/timeout, retryNow, dispose, rejoin
  timing, visibility nudge.
- `src/terminal/terminal.test.tsx` — the workspace with mocked xterm/addons and
  a fake WebSocket: empty state; create → POST body/CSRF → WS → xterm options;
  restored sessions as tabs; ended records only in the drawer; every creation
  error code with its action; replay/snapshot/output order; server ping → pong;
  OSC title in the tab; onData → binary input; Ctrl arming and arrow modes;
  Ctrl+Shift+C/V and Ctrl+F (no interception during IME composition); search
  count/no-results/Escape; clipboard copy/paste/denied; reconnect banner and
  recovery; suspended Restore; rejoin strip with and without a measured gap and
  with truncated replay; ended/shutdown/protocol-error/replaced banners; unread
  dot lifecycle; close-tab dialog default/escape/socket close/REST fallback;
  drawer list order, rename validation/save, restore, remove, clear ended,
  failed action; Alt shortcuts while the terminal has focus; shortcut help
  content; session-gone probe path.
- `src/pages/shell.test.tsx` — grouped host rail with status/address/latency,
  empty host state, retry on host failure, Terminal/Files/Monitor switches,
  unknown host state, 404, Servers read-only list, API keys/Audit placeholders,
  settings theme and language switches, topbar theme cycling, mobile drawer
  open/focus/Escape/focus restore.

## Current scope and placeholders

Implemented: scaffold, design system and base components, API client, auth
lifecycle (setup / login / MFA / logout / session restore / guards), app shell
with real host list, three-way theme, bilingual copy, responsive shell, tests,
this README.

Placeholders (explicitly labelled on screen): Files and Monitor views; Servers
editing; API keys; Audit log; Settings security (password, TOTP, sessions).
Not started in this phase: host CRUD forms, TOTP enrollment and recovery codes,
host-key confirmation/pinning screens, SFTP, monitoring charts, PWA, WebGL,
font settings, custom themes, additional languages, accessibility audit,
Go embed.

Terminal workspace is implemented (see the Phase 2A section above); known
limits there include tab drag/reorder/context menu, pinch-zoom/long-press, a
scrollback setting, a light terminal palette and `allowProposedApi` for search
decorations.

## Manual visual check performed

Against a real backend on a temporary port with a temporary data directory,
via the Vite dev server and Chrome headless (CDP) at 1440×900 and 390×844,
dark and light, English and Chinese:

- shell `/hosts/1` dark/light/Chinese, mobile at 390×844;
- login `/login` dark/light/mobile (unauthenticated), setup `/setup`;
- Servers dark (desktop) and mobile light;
- Settings light and dark;
- Files placeholder, 404 page.

Findings acted on: removed a duplicate logout control from the rail (sign-out is
in Settings only) and removed the theme-mode text next to the topbar icon to
match the demo; made the Settings sign-out description reflect that SSH
sessions keep running. No shadows, no glow, no overflow at 390px, the rail
stays dark in light mode, and the notched ring/fonts render from the local
files. Mobile Servers horizontal-scrolls its table by design.

Terminal visual check (Phase 2A, production `dist/` served by a same-origin
proxy with the exact production CSP, plus the Vite dev server against a real
backend on a temporary port/data dir and a throwaway local sshd on port 2222):
desktop 1440×900 light and dark, mobile 390×844 dark, empty state, live shell
with colour output, search bar (with match count), Sessions drawer, close-tab
dialog, shortcut panel, rejoin strip. Confirmed under the production CSP that
the bridge adopts xterm's runtime styles (794 rules) and colours/fonts/metrics
match the tokens. Verified Alt+T/Alt+W/Alt+? while the terminal has focus,
Ctrl+F search, and the mobile key bar + drawer. CSP violations logged by Chrome
are only xterm's own `<style>` writes (mirrored) and minimum-contrast cell
styles (unused with ratio 1).

Screenshots were for inspection only and are not committed. `impeccable detect`
over `frontend/src`, `frontend/index.html` and `frontend/public/theme-init.js`
reported 0 findings; its URL scan could not launch Chromium under this
machine's sandbox, so the rendered checks above were done with Chrome headless
instead.

## Dependencies

Runtime: `react@19.3.1`, `react-dom@19.3.1`, `@xterm/xterm@6.0.0`,
`@xterm/addon-fit@0.11.0`, `@xterm/addon-search@0.16.0`,
`@xterm/addon-web-links@0.12.0`, `qrcode@1.5.4` (previous phase).
Dev: `vite@7.3.8`, `@vitejs/plugin-react@5.2.0`, `typescript@5.9.3`,
`vitest@5.1.2`, `jsdom@31.3.0`, `@testing-library/react@16.3.3`,
`@testing-library/user-event@14.6.15`, `@testing-library/jest-dom@8.0.0`,
`@types/react`, `@types/react-dom`, `@types/node`.
No UI kit, CSS framework, chart library, CSS-in-JS or icon package.

Licences: MIT for React and the toolchain, and MIT for xterm.js and its
addons (`@xterm/xterm` 6.0.0, `addon-fit` 0.11.0, `addon-search` 0.16.0,
`addon-web-links` 0.12.0 — all MIT, `addon-search`/`addon-web-links` added in
this phase; the search addon is ~860 KB unpacked, web-links ~84 KB, and both
tree-shake into the single bundle); Archivo and JetBrains Mono under SIL OFL
1.1 (licence files shipped in `public/fonts/`). The project licence is MIT; no
Sshwifty/Nexus Terminal code or assets were used. No WebGL renderer was added.

Bundle note: the terminal adds xterm to the single JS bundle, taking the build
main chunk to ~740 KB (gzip ~205 KB) with Vite's >500 KB warning. It is one
same-origin asset and loads before the terminal view renders; code-splitting
xterm behind a dynamic import is a possible later optimisation, not required
for correctness.

## Notes and deviations

- `@testing-library/jest-dom@8` requires Vitest 5, so the dev-dependency is
  pinned to Vitest 5.1.2 (the repo has Node 24; nothing else needed changing).
- `npm install` prints a warning that esbuild's postinstall script is not
  allow-listed by this npm; the build and tests run fine on the installed
  binary. If the lead's environment enforces install scripts, approve `esbuild`
  or run `npm rebuild esbuild`.
- Host probers populate `last_probe` only after a connection test; newly
  created hosts show “—” latency and an unknown status dot. There is no
  auto-refresh in this phase.
- The `theme-init.js` script sets `data-theme` and `lang` before React mounts;
  React then takes over and keeps them in sync with the stored preferences.
