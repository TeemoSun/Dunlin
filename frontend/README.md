# Dunlin frontend

React + TypeScript + Vite implementation of the **Tideline** design system for
Dunlin: a self-hosted web terminal whose SSH sessions live on the server, not in
the browser tab.

The first phase delivered the application skeleton: design tokens and base components,
a typed API client with CSRF handling, the full authentication lifecycle, the
app shell with the real host list, bilingual copy, three-way theme preference,
responsive layout, and tests.

The management pages replaced the four control-page placeholders with real,
API-backed features: **Servers** (host CRUD, groups, write-only
credentials, jump hosts, proxies, connection tests, host-key confirmation and
recovery), **API keys** (one-time secrets, per-key permissions, revocation),
**Audit log** (server-side filters, cursor paging, event detail), and
**Settings** (password change, TOTP enrollment with QR and one-time recovery
codes, active sessions, account facts).

**The terminal workspace** at `/hosts/:id/terminal` adds: xterm.js
rendering, the session REST API, the terminal WebSocket protocol (replay, VT
snapshot, live output, heartbeat, resize, close-tab handshake), automatic
reattach and backoff reconnect, multi-session tabs with status/unread marks,
the Sessions drawer (rename/suspend/restore/end/remove/clear ended), the
close-tab dialog, the `Session rejoined` strip, search, copy/paste, safe
http(s) links, the mobile key bar, and a keyboard-shortcut help panel. Terminal
**Files** adds the SFTP workbench at `/hosts/:id/files` (browse, F4 operations,
upload, resumable single-file download, streaming zip, previews, client-driven
transfer queue), and **Monitor** adds the real **Host signals** view at
`/hosts/:id/monitor` (CPU / memory / network tide chart with 1h / 24h / 7d,
Top processes, Now readings, collection status and failure notices). All three
host views are now real; nothing on them is synthetic.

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
`theme-init.js`, `mark.svg`). It is served by the Go backend from the same
origin under `/`; run `make build` from the repository root (or use the Docker
image) to embed the built bundle. See
[Embedding in the Go binary](#embedding-in-the-go-binary).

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
`/setup`, `/totp`, `/`, `/servers`, `/keys`, `/audit`, `/settings`, `/quick`,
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
  entries (plus **Quick connect** for one-off sessions), and the account block
  with the settings gear.
- The topbar shows the host title, `user@address · auth type`, the Terminal /
  Files / Monitor view links (control pages hide them and show “Back to
  hosts”), the latency/status indicator when a probe exists, language, and theme
  controls.
- Host refresh is by navigation; the host data is fetched once per session and
  re-fetched on retry. There is no polling; host data is fetched once per session.
- The empty host list is a real empty state pointing at `/servers`; errors show
  a retry action.
- Mobile drawer: menu button with `aria-expanded`/`aria-controls`, backdrop and
  Escape close, focus moved into the drawer on open and restored to the menu
  button on close, Tab cycling inside the open drawer, and the drawer closes
  when the viewport widens past 980px.

### Pages and routes

| Route | Status |
| --- | --- |
| `/login`, `/setup`, `/totp` | Implemented: full authentication flows on the real API |
| `/hosts/:id/terminal` | Implemented: terminal workspace — see below |
| `/hosts/:id/files` | Implemented: browse, select, F4 operations, upload, download/resume, zip, client-driven transfer queue, previews, host-key error guidance (see Files section) |
| `/servers` | Implemented: host list with groups/status/latency, create/edit/delete, groups dialog, write-only credentials, jump host/proxy, env vars, connection test, host-key trust and mismatch handling, Forget host key |
| `/keys` | Implemented: list, create with one-time secret dialog, edit name/permissions, revoke; revoked keys stay listed read-only |
| `/audit` | Implemented: real list, action/outcome filters, cursor pagination, expandable detail, empty/error states |
| `/settings` | Implemented: password change, TOTP enrollment (QR + setup key + one-time recovery codes) and disable, active sessions, account facts, theme and language, sign-out |
| `/quick` | Implemented: quick-connect workspace (A15) — one-off SSH sessions with no saved host; connection form, host-key trust/retry, mismatch recovery, session tabs and Sessions drawer |
| `/` | Opens the first host workspace or the empty-host state |
| unknown paths | Friendly 404 page |

`/` opens the first host workspace when hosts exist (sorted by `sort_order`,
`id`); otherwise it shows the empty-host state.

## Management pages

All four control pages talk to the real API documented in
[`../backend/API.md`](../backend/API.md). Field names and request shapes come from
the API; nothing is invented by the UI.

### Servers (`/servers`)

- **List**: real hosts with group, `user@host[:port]`, connection (direct / via
  jump host / via proxy), auth type, status dot and latency from `last_probe`.
  A host that has never been probed shows “Not probed yet”, never a fake value.
  The list is ordered by group `sort_order`, then host `sort_order`, then `id`.
  Rows open the edit form; row actions run Test / Edit / Delete.
- **Form**: name, group (+ Manage groups), host, port, username, auth type,
  password or private key + passphrase, fixed host key (when pinned), TERM,
  jump host, proxy (none/SOCKS5/HTTP + host/port/username/password), environment
  variables, notes and sort order. Saves use `POST /hosts` or `PUT /hosts/{id}`
  (full replace). The form keeps the draft on any failure and shows the
  server's `ApiError` code/message, with localized copy for the common codes.
  Client validation covers obvious cases only; the backend stays authoritative.
- **Credentials are write-only**: the form never receives a stored value. An
  existing credential shows “Stored ••••••••” with Replace / Remove; new values
  are sent to `PUT /hosts/{id}/credential` (and `PUT /hosts/{id}/proxy-credential`)
  after the host record is created/updated. Proxy passwords use their own
  endpoint. A new host may be created without a credential and its credential
  saved later.
- **Connection test** (`POST /hosts/{id}/test`): `ok:true` shows latency and
  server version. `host_key_unverified` opens the trust dialog with host:port,
  algorithm, SHA-256 fingerprint, public key and the 10-minute window, stating
  that no credentials were sent before trust; **Trust key and connect** calls
  `POST /known-hosts/trust`, then re-tests. `host_key_mismatch` shows the pinned
  and observed fingerprints side by side, offers **no trust action**, and gives
  the recovery path: Forget host key (`DELETE /known-hosts/{id}`), then test
  again to confirm the new key as a first connection. Other result codes
  (`credential_missing`, `auth_failed`, `connection_failed`, …) map to readable
  causes and next steps. Trusting never overwrites a mismatch.
- **Groups**: create / rename / delete from the Manage groups dialog. Deleting a
  group leaves its hosts ungrouped (stated in the confirmation); the backend
  enforces uniqueness (`group_name_taken`).
- **Delete** asks for confirmation and states that deleting a server does not
  remove its pinned host key from `known_hosts`.
- **Multi-step saves**: when a new server is created but the follow-up
  credential write fails, the created host is remembered and a retry updates it
  instead of creating a duplicate; no typed input is lost.
- Jump-host candidates exclude the edited host, any host whose chain loops
  through it, and chains that would exceed 5 hops; choosing a proxy clears the
  jump host and vice versa, mirroring the API's mutual exclusion.

### API keys (`/keys`)

- **List**: name, prefix…last4, permission summary, created, last used, status.
  Full secrets are never listed or re-fetched.
- **Create**: name and the seven permissions (`hosts`, `sessions`,
  `terminal_io`, `commands`, `sftp`, `metrics`, `audit`) with the demo's
  labels/descriptions. The create response's `key` is shown **once** in a dialog
  with a copy button and a clear “only shown once” warning. It lives only in
  component state — never in `localStorage`/`sessionStorage`, never re-requested;
  closing the dialog discards it. If it is lost, revoke and create a new key.
- **Edit**: `PUT /api-keys/{id}` with name and permissions. **Revoke** asks for
  confirmation (`POST /api-keys/{id}/revoke`); revoked keys stay in the list,
  open read-only, and their fields/save/revoke actions are disabled. Name
  conflicts (`api_key_name_taken`) and key limits surface as readable copy.

### Audit log (`/audit`)

- Real `GET /audit-logs` list: time, readable action label (raw action string
  kept beneath), actor, outcome badge, source IP, target (`type:id`).
- Filters send `action` and `outcome` to the API (the action list is the known
  set from API §6 plus an “All actions” option); Clear filters restores the full
  list. Unknown actions keep their raw string — no fabricated labels.
- Selecting an event expands its `details` as key/value items plus request ID
  and user agent. Values are rendered as text by React (no HTML injection);
  the backend already redacts sensitive fields.
- Cursor pagination with `before=<next_before>`; duplicates are de-duplicated
  by `id`. Distinct empty states for “no audit events yet” vs “no events match
  these filters”, plus a load error with retry.

### Settings (`/settings`)

- **Password**: current + new + confirmation. Client checks length (12–256) and
  confirmation; the server checks `invalid_current_password` and rate limits.
  Success states that other sessions were signed out (count) while this session
  stays signed in, and refreshes `/auth/me` and the session list.
- **Two-factor authentication**: status row from `/auth/me`. Enrollment starts
  with the current password (`POST /auth/totp/setup`), shows the real QR code
  generated locally by `qrcode` as a PNG `data:` URL (CSP `img-src data:`), the
  formatted setup key, the `otpauth://` URI and manual-entry guidance, then
  confirms with current password + 6-digit code (`POST /auth/totp/enable`).
  The 10 recovery codes are shown **once** in a dialog with Copy all / Download
  `.txt`, and are discarded when the dialog closes; they are never persisted or
  re-requested. A rejected enable code keeps the QR/form so the user can retry
  without a new secret. Disable uses password + current code or recovery code
  (`POST /auth/totp/disable`) after confirmation.
- **Active sessions**: `GET /auth/sessions` list (device/user agent, IP,
  created, last seen, expires, “This device” marker). Revoking another session
  asks for confirmation (`DELETE /auth/sessions/{id}`); the current session has
  no revoke action here (sign out from the account panel). Empty, loading and
  error states included.
- **Account**: username, role, password-changed time, TOTP status; sign-out
  unchanged. Theme and language reuse the existing `ThemeOptions` /
  `LanguageOptions`. The two-column settings layout is preserved and collapses
  to one column below 980px.

### Shared management building blocks

- `src/components/Dialog.tsx` — modal dialog (52% ink backdrop, 1px line, no
  shadow) with Escape/backdrop close, initial focus inside, Tab trap and focus
  restore to the opener.
- `src/components/Checkbox.tsx` — labelled checkbox with optional description
  (used by the permission grid).
- `src/components/Field.tsx` gained `TextareaField`; `Icon.tsx` gained
  `chevron-right`.
- `src/styles/management.css` — all new management-page styles; shared
  `components.css` is unchanged.
- `src/api/endpoints.ts` / `types.ts` — appended management endpoints and types
  per API.md; `src/i18n/errors.ts` maps the new error codes; `messages.ts` gained
  `en`/`zh` keys at the end of each object.
- `src/lib/format.ts` (dates) and `src/lib/browser.ts` (clipboard/download, no
  persistence).
- `AuthProvider` gained `refreshSession()` (re-read `/auth/me` after account
  changes); `HostsProvider` gained `setHosts`/`setGroups` for immediate list
  updates after mutations, and `reload()` for a consistent refresh.

## Terminal workspace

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

### Known limits (terminal workspace)

- **Search highlighting** uses the search addon's decorations, which rely on
  xterm's proposed `registerDecoration` API — hence `allowProposedApi: true` for
  the terminal instance. No other proposed API or renderer is used. Without it
  the addon reports no match count. This is a deliberate, documented trade-off;
  if a future xterm makes decorations stable, remove the flag.
  - **C3** is implemented in the follow-up polish phase: tabs can be dragged,
    reordered, renamed (double-click / F2 / context menu) and grouped; group
    management, collapse/expand and right-click menus are available. Tab order
    and grouping remain client-side only (not persisted).
  - **C27** is implemented in the follow-up polish phase: pinch-to-zoom adjusts
    the terminal font size (9–20px, pointerType-filtered), long-press selects a
    word and opens the Copy / Select all / Paste / Cancel bar, and mobile
    safe-area padding is applied. These gestures are verified by jsdom tests,
    not on real touch hardware.
- **C13**: scrollback is fixed at 5000 client-side and not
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
  (accessibility is out of scope).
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

## Quick connect (`/quick`, A15)

`/quick` is the terminal workspace for sessions that do not belong to a saved
host. It reuses `TerminalWorkspace` with `host={null}`; `/quick` is a rail
entry (the plug icon; also in the mobile bottom bar when no host is open) and
a button on the no-host empty state.

- The connection form (`src/terminal/QuickConnectDialog.tsx`) collects host,
  port, username, password or private key + passphrase, an optional tab name,
  a saved jump host and a SOCKS5/HTTP proxy. It validates the same obvious
  rules as the Servers form; the backend remains authoritative. A jump host and
  a proxy are mutually exclusive and clear each other in the form.
- **Credentials are memory-only**: they are sent once to
  `POST /api/v1/terminal/sessions/quick` and never written to storage; the
  dialog drops every value on close. On success the created session
  (`host_id: null`, `quick: true`) becomes a tab and connects over the same
  WebSocket protocol as saved-host sessions.
- **Host key**: a 409 `host_key_unverified` opens the shared `HostKeyDialog`
  on top of the form. After **Trust key and connect** the same request is
  retried with the still-present input, so a multi-hop jump chain is confirmed
  hop by hop. A `host_key_mismatch` opens the mismatch view with no trust
  action; the dialog lists `GET /known-hosts` to find the pinned record and
  offers **Forget host key** (DELETE), after which the user connects again and
  confirms the new key. If the record cannot be found, the existing Servers
  recovery path applies.
- **Workspace**: the tab bar, xterm pane, close dialog, shortcuts, Sessions
  drawer and reconnect/rejoin banners are the same components as the terminal workspace.
  Sessions created later elsewhere can be opened from the drawer; selecting a
  saved-host session from the quick workspace navigates to that host. Reloading
  `/quick` restores the live quick sessions only (not saved-host sessions).
- **Errors**: result codes are mapped to `/quick`-specific copy
  (`quick.error.*`) with retry kept in the dialog; there is no fake trust
  action. The form notes that nothing is stored, and the empty state explains
  that a service restart ends quick sessions.

Limits: no separate connection-test button for unsaved targets (`POST
/ssh/test` has no UI); quick sessions have no `env` (API rule) and are not
available through the Agent API (API rule); there is no per-quick-session
credential editing.

### How to exercise it

Start the backend and Vite as in "Development against the backend", add a host
with Server editing (or `PUT /api/v1/hosts/{id}/credential` + a connection test
to trust the key), then open `/hosts/:id`. Sessions created elsewhere (another
browser) are listed by `GET /api/v1/terminal/sessions`; use the Sessions
drawer. To test reattach: run a command that produces output, reload the page,
and confirm the tab comes back with `Session rejoined` and the scrollback. To
test the close dialog: close the tab and choose Suspend (session appears as
Suspended in the drawer; Restore brings it back) or End.

## Files (SFTP) view

`/hosts/:id/files` is the real SFTP workbench, against the API in
[`../backend/API.md`](../backend/API.md) §5C. Components live in
`src/pages/host/FilesWorkspace.tsx` plus `src/pages/host/files/`; pure logic
is in `src/lib/sftp.ts`, `src/lib/transferQueue.ts`, `src/lib/sftpUpload.ts`
and `src/lib/download.ts`; the
streaming transports are in `src/api/sftp.ts`; styles are in
`src/styles/files.css` (imported once at the end of `main.tsx`).

### Browsing

- Opening the view lists the host's home directory with no `path` query
  (`GET /api/v1/sftp/hosts/{id}/list`); later navigations pass `path`, always
  URL-encoded (`encodeURIComponent`). Every request opens its own SSH
  connection, so the view re-lists after each mutation and on Refresh.
- Breadcrumbs from the host name and the absolute `path` returned by the
  server (`host / srv / backups`); the `home` field drives the Home button.
  The current folder, the previous folder (when a navigation fails) and the
  re-listing after a mutation all go through the same `load` call.
- Columns: Name, Size, Modified, and a per-row Actions menu. Folders show an
  em dash for size; names are mono in the details pane and use the list
  font in the table. The default sort is the server's name-ascending order
  (kept as-is, no locale collation); Name/Size/Modified headers offer a
  stable client-side sort. Nothing the API does not return is displayed.
- States: a loading row, the dashed empty-folder state with Upload and New
  folder actions, a permission-denied/error state with Retry and Home, the
  `truncated=true` notice, and a dedicated host-key state: `host_key_unverified`
  and `host_key_mismatch` show the required next step and a link to
  `/servers` (no trust button here; the Servers Test flow is the only path to
  confirm/forget a key). Unknown codes fall back to the server message.
- Rows support click-to-select (Ctrl/Cmd toggles), a checkbox column with a
  select-all header (indeterminate when partial), a toolbar selected count
  with Clear selection, double-click to enter a folder / preview a file, and
  a per-row menu for Preview, Download, Rename, Copy to…, Move to…,
  Permissions and Delete. The Details pane mirrors the selected file and
  hides file-only actions (Preview, Download) for folders.

### File operations (F4)

- New folder (`POST .../mkdir`), Rename (`.../rename` with `new_name`),
  Copy to… (`.../copy` with `recursive`), Move to… (`.../move`), Delete
  (`.../delete` with a `paths` array and `recursive`) and Permissions
  (`.../chmod`) each use a focused `Dialog` that keeps the typed input on
  failure and shows the localized cause beside it.
- Client validation covers only obvious cases (empty name, `/` or `\` in a
  name, name > 255 bytes, non-absolute destination, destination equal to or
  inside a folder source, and 3–4 octal digits in 0000–0777); the server
  remains authoritative. Deleting folders sends `recursive: true` and the
  dialog states that folder contents are removed recursively; deleting files
  sends `recursive: false`. After a successful mutation the folder is listed
  again; Rename/Copy/Move select the resulting entry, Delete clears the
  selection.

### Upload (F2)

- `Upload files` opens `<input type="file" multiple>`; `Upload folder` opens a
  second input with `webkitdirectory`. Both target the current folder:
  each file is sent as one raw `application/octet-stream` POST to
  `/upload?path=<current>/<file>` (no multipart, no JSON wrapper).
- Folder uploads enumerate `webkitRelativePath`, create each missing
  directory shallowest-first with `mkdir` (a `file_exists` reply is treated
  as success), then queue every file. A folder drop uses
  `webkitGetAsEntry()` recursively and falls back to `DataTransfer.files`
  when the entry API is unavailable. Dragging files over the table shows a
  restrained drop overlay; the drop is ignored outside a loaded folder.
- Upload progress comes from `XMLHttpRequest.upload` (`withCredentials =
  true`, CSRF header from the shared in-memory token); Cancel aborts the XHR
  (the server cancels the request and removes its temporary part file).
  `409 file_exists` puts the item in the Failed state with explicit
  Overwrite and retry / Skip actions — the retry sends `overwrite=true`.
  `422 not_supported` (server lacks atomic rename) and `413 file_too_large`
  map to readable copy; the item stays for removal. There is no resumable
  upload (API §5C.4): every retry starts from the beginning and the card
  says so.

### Download (F3)

- **Single file**: a streaming `fetch` (`GET /download?path=`) with
  `credentials: 'same-origin'`; bytes accumulate as chunks in memory until a
  `Blob` is saved through an object URL and `<a download>`. Pause aborts the
  fetch while keeping the chunks and the ETag; Resume sends
  `Range: bytes=<received>-` with `If-Range: <ETag>`. A `206` appends, a `200`
  discards the partial bytes and restarts (with a "file changed" notice), and
  a `416 invalid_range` restarts from zero once with a notice.
- **Memory bound**: above **128 MiB** (`MAX_IN_MEMORY_DOWNLOAD_BYTES`) — or
  when `Content-Length` is absent and the received bytes cross the same
  limit — the partial stream is dropped and the same URL is handed to the
  browser's own downloader. That path shows no progress and cannot pause or
  resume, and the card says so (`fallback`). A browser without a readable
  response stream takes the same fallback, as does any `stream_unsupported`
  outcome. In other words, pause/resume is real only for single-file downloads
  that fit the in-memory bound; large files are downloaded by the browser
  directly. A File System Access API (`showSaveFilePicker`) writer was not
  implemented.
- **Multi-file / folder zip**: `POST /download/zip` with JSON `{paths}` and
  CSRF; the streamed response has no `Content-Length` and
  `Accept-Ranges: none`, so progress is shown as bytes received and the queue
  card states plainly that the zip **cannot be resumed** — Start again
  re-downloads the whole selection. `X-Dunlin-Zip-Files` / `-Bytes` and the
  `Content-Disposition` filename are read when present. Cancel aborts the
  request; a failure keeps the item for retry. A folder selected alone is
  zipped (a single-file download is never attempted for a directory).

### Transfer queue (F8)

- Client-only state in `useFileTransfers`: `queued / active / paused /
  failed / interrupted / done`, with at most **2** concurrent transfers
  (`TRANSFER_CONCURRENCY`); the rest wait. Entries carry name, destination
  (upload folder or "to this computer"), progress bar, bytes, percentage and a
  computed rate; the Transfers tab count reflects the queue.
- Retry policy: a `429 too_many_sftp_requests` re-queues after
  `Retry-After` (clamped 1–60 s) at most twice (`MAX_RETRIES_429`), showing
  the wait; a `416 invalid_range` restarts a single download once
  (`MAX_RANGE_RESETS`); network errors/timeouts become `interrupted` and can
  be retried; hard API failures (`permission_denied`, `file_too_large`, …)
  become `failed` with localized cause and next step. Paused downloads free
  their slot; Resume requeues from the kept offset.
- Leaving Files (or unmounting the hook) aborts every active request; the
  queue is cleared and a notice is shown when the host changes. Nothing is
  persisted: a refresh loses the queue, matching the server's stateless
  design. The queue never uploads to the server.

### Preview (F6)

- `GET .../preview?path=` returns a manifest. `kind=text` renders the string
  as React text in a `<pre>` (HTML/SVG/XML are text; nothing is parsed,
  `innerHTML`/`dangerouslySetInnerHTML`/`srcdoc` are not used anywhere in
  this view); `truncated=true` shows a notice. `kind=image` uses
  `<img src={content_url}>`; `kind=pdf` uses `<iframe src={content_url}>` on
  the response that carries `Content-Security-Policy: default-src 'none';
  sandbox`; `binary`/non-previewable shows the reason
  (`too_large`/`binary`/`not_text`) plus the Download action. Both content
  responses are same-origin; the dialog closes on Escape/backdrop and restores
  focus through the shared `Dialog`. No preview content is cached or stored.

### Host colour and icon (D10)

The Servers edit form now exposes the host **Colour** and **Icon** fields the API already accepted
(previously the form preserved the stored values but could not change them):

- Colour presets use the Tideline palette (`sea-glass` → `--accent`, `tide-blue` → `--chart-memory`,
  `buoy-yellow` → `--chart-network`, `kelp-green` → `--success`, `signal-red` → `--danger`); the icon
  presets (`server`, `archive`, `home`, `folder`, `file-text`, `chart`) map to the existing inline icon
  set. Both are optional and default to no colour / no icon.
- The chosen colour appears as a dot beside the host name in the Servers table and in the rail; the
  icon shows beside the name in both places. Unknown stored values are kept untouched and displayed as
  "Custom colour (kept)" / "Custom icon (kept)" rather than being silently cleared.
- The API stores colour/icon as short free-form strings (32 / 64 chars); the UI intentionally offers a
  small fixed set instead of a free-text or arbitrary colour picker.

## Monitor (`/hosts/:id/monitor`)

The **Host signals** view reads the monitoring read API (API.md 5D). It never
invents a value: a missing metric is an em dash, a gap in the history breaks
the line, and an empty range says so instead of drawing a zero line.

### Requests and data

- `GET /hosts/{id}/monitoring/latest` on mount, on manual Refresh, on each poll
  and when the tab becomes visible again. It supplies the status block
  (`status`, `last_error_code`, `last_error`, `last_success_at`,
  `last_failure_at`, `consecutive_failures`, `backoff`, `backoff_until`,
  `never_sampled`), the latest successful sample (`sample`, nullable) and the
  Top-N list (`processes`, nullable: `null` means no sample, `[]` means the
  host has samples but Top N is 0/unreadable).
- `GET /hosts/{id}/monitoring/history?range=<1h|24h|7d>&bucket=<seconds>&max_points=<n>`
  for the selected range. The request uses whole-minute buckets so the header
  can state the real aggregation: 1h → 60s / max 120, 24h → 300s / max 320,
  7d → 1800s / max 360. These stay inside the server's max_points limit
  (61 / 289 / 337 aligned buckets worst case).
- The Top processes panel uses `latest.processes`; it makes **no** separate
  `/processes` request. Process history and per-process detail are not fetched
  (the API exposes the process list, but the UI shows only the latest Top list).
- All values come from the response. The header's `Sampled every 60s` and
  `default retention 1 year` are labelled **defaults** (their `title` names
  `DUNLIN_MONITORING_INTERVAL` / `DUNLIN_MONITORING_RETENTION`); the UI does not
  read the server's configured values. The bucket line uses the response's
  `bucket_seconds` and says `1 sample per bucket` when every point has
  `sample_count === 1`, otherwise `aggregated to 1m / 5m / 30m`.

### Chart

- Three stacked rows (CPU %, memory used, network inbound) share one bottom
  time axis of five local-time labels (month-day for 7d, HH:MM otherwise).
  The x axis maps real timestamps into `[from, to]`, so data that only fills
  part of the window sits at its real position rather than being stretched.
- Each row is an SVG (`viewBox 0 0 100 100`, `preserveAspectRatio="none"`,
  `role="img"` plus an aria label with the range, current value and peak) with
  a smooth Catmull-Rom line and a filled area to the baseline. Only real
  non-null buckets are plotted; a null bucket **or** a timestamp gap longer
  than 1.5 buckets breaks the line into a new subpath. A single bucket still
  renders as a short visible dash. No zero-filling.
- Row readouts: current CPU % and peak; memory used and its total (the
  window's maximum `memory_total_bytes`, from the snapshot or buckets, so the
  scale is stable); network inbound and `out` (transmit) rate, scaled to its
  observed peak. The current reading prefers `latest.sample`, falls back to
  the last non-null bucket in range and notes `last in range`.
- Scale: CPU 0–100; memory 0–total RAM; network 0–peak. Units are formatted as
  KiB/MiB/GiB/TiB (1 KiB steps), rates per second, and percentages; em dash
  when absent.
- A range with zero points shows a panel-empty state instead of three empty
  rows; the copy distinguishes collection disabled from waiting for the first
  collection. An all-null series keeps the rows but overlays `No data in
  range` and emits no path.

### Now panel and Top processes

- **Now** is a definition grid built from `latest.sample` only: load avg
  (1/5/15), disk used (`% · used / total`; `used / —` when total is unknown,
  `— / total` when only total exists), disk read/write rates, disk IOPS
  (read / write), swap used/total, temperature (`CPU … · disk …`, one em dash
  when both are missing), process count, uptime (at most two units) and the
  sample time. A host with no sample shows `No readings yet` rather than a
  grid of zeros.
- **Top processes** lists the `latest.processes` rows with name (pid in the
  row title), an SVG ratio bar relative to the busiest process in that
  snapshot (an SVG `<rect>`, not an inline style — CSP `style-src 'self'`
  forbids inline styles), CPU % and RSS. Empty array → `No process snapshot
  in this sample` (mentions `DUNLIN_MONITORING_TOP_N=0`); no sample → `No
  sample yet`.

### Status, notices and errors

- Status labels from `latest.status`: `ok` → Collecting, `pending` → Pending,
  `failing` → Failing, `backoff` → Backing off, `disabled` → Collection off,
  each with the shared status dot tones. The Now panel header repeats the
  label and last sample time.
- Closed-form notices: `disabled` (collection off; stored history stays
  readable — the UI still shows history when `status=disabled` and samples
  exist), `pending` (waiting for the first collection), `failing` and
  `backoff` (last attempt time, classified failure label and a per-category
  hint; backoff also shows `backoff_until` or that Dunlin retries on its own).
  Key / credential / connection / unsupported failures show an **Open
  Servers** link; there is no fake “collect now” button (collection is
  server-scheduled).
- `last_error_code` mapping covers the API's codes
  (`host_key_unverified`, `host_key_mismatch`, `credential_missing`,
  `credential_unreadable`, `private_key_invalid`,
  `private_key_passphrase_required`, `auth_failed`, `connection_failed`,
  `timeout`, `exec_failed`, `parse_failed`, `unsupported_host`, `canceled`,
  `internal_error`). Unknown codes stay visible verbatim as `Collection
  failed ({code})`.
- Request errors: `monitoring_unavailable` → “Monitoring is not available”
  (not shown as zero), `not_found` → Host not found, `validation_error` →
  the history request was rejected; other codes reuse the shared `errorCopy`.
  A failed **initial** latest load shows a full ViewState with Retry and Back
  to hosts. A failed **refresh** keeps the previous data and adds a danger
  notice with Retry. A failed history load with no data shows an inline error
  with Retry inside the signal panel.

### Refresh, polling and races

- Manual **Refresh** reloads latest and history together (button shows a
  spinner/`Refreshing…`); it is disabled while in flight.
- Automatic polling every 30s while the page is visible (collection defaults
  to 60s). `visibilitychange` pauses the interval while hidden and an immediate
  refresh runs when the tab becomes visible again. The interval and in-flight
  requests are cleaned up on unmount.
- History range switches abort the previous request and use a monotonically
  increasing sequence number, so a slow response for an old range can never
  overwrite the newly selected one. Old data is kept visible while a new range
  loads.

### Accessibility and responsive layout

- Charts are `role="img"` with a descriptive label; the time axis is
  `aria-hidden` (its labels are decorative duplicates of the range);
  range buttons use `aria-pressed` inside a labelled group; notices use
  `role="status"` / `role="alert"`; panels are labelled regions. Text, not
  color alone, carries status.
- Below 980px the side panels stack under the chart; below 720px the signal
  rows narrow (the plot keeps a 64px height) and axis labels 2 and 4 are
  hidden. No horizontal overflow at 390×844. No shadows or gradients; all
  Monitor classes are `monitor-*` in `src/styles/monitor.css`, using the
  existing tokens.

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

Note: the Go server's CSP allows `img-src 'self' data: blob:`; the
frontend currently needs only `self` and one `data:` background. The stylesheet
uses a `data:image/svg+xml` URL for the select caret; if the CSP is tightened
later, replace it with a CSS mask/border caret rather than adding a CDN.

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

## Embedding in the Go binary

The built assets are embedded and served by the Go backend
(`backend/internal/webui`, `make build` / Docker). The flow:

1. `npm run build` in `frontend/` → `frontend/dist/` (hashed JS/CSS, `fonts/`,
   `theme-init.js`, `mark.svg`, `index.html`).
2. From the repository root, `make build` runs `make sync-web`, which copies
   `frontend/dist/` into `backend/internal/webui/dist/` (the `go:embed`
   directory; only `.gitkeep` is tracked) and builds the single binary
   `./dunlin`. `make frontend && make build` does the same explicitly, and
   `make build` builds the front-end automatically when `dist/` is missing.
3. The Go server serves `index.html` for `/` and every non-`/api`,
   non-`/healthz` path so client-side routes survive a refresh, while
   `/assets/*`, `/fonts/*`, `/theme-init.js` and `/mark.svg` are served with
   their real content and cache headers. Unknown `/api/...` paths keep returning
   JSON 404s. The Dockerfile runs the same Vite build in a Node stage and
   embeds the result; the runtime image has no Node.
4. A binary built from a clean checkout without `make build` serves an
   explanatory "frontend not built" placeholder page (it never fakes the app).
5. The existing CSP and security headers are unchanged: no `unsafe-inline`,
   no `unsafe-eval`, no `<style>` or inline scripts in `index.html`.

No `base` change is needed: the build uses `base: '/'` and assumes the app is
served from the deployment root (sub-path deployments are not supported).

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
- `src/pages/shell.test.tsx` — grouped host rail with status/address/latency,
  empty host state, retry on host failure, Terminal/Files/Monitor switches,
  unknown host state, 404, Servers list + edit form, API keys and Audit empty
  states, settings theme and language switches, topbar theme cycling, mobile
  drawer open/focus/Escape/focus restore.
- `src/api/endpoints.test.ts` — management endpoint wrappers: methods, paths,
  bodies, CSRF headers and audit query-string construction (host CRUD,
  credential/proxy-credential, test/trust/known-host delete, groups, API keys,
  audit, password, TOTP, sessions).
- `src/pages/servers.test.tsx` — list (status/latency/group, unknown when never
  probed), onboarding empty state, create → credential write, failed save keeps
  the draft and shows the API error, client-side validation, delete confirmation
  and known_hosts note, connection test success, host-key trust dialog →
  `known-hosts/trust` → retest, pinned-key Forget action, mismatch dialog with
  no trust action, auth failure guidance, private key/env save, jump/proxy
  exclusivity and loop filtering, credential/proxy removal, group create/rename/
  delete and name conflict.
- `src/pages/keys.test.tsx` — list with prefix/last4 and revoked state, one-time
  key dialog (copy, closes, discarded, nothing in `localStorage`), permission
  validation, name-conflict keeping the form, PUT name/permission edit, revoke
  confirmation disabling further edits, revoked key read-only view.
- `src/pages/audit.test.tsx` — real rows with readable labels and raw action
  fallback, XSS-safe detail expansion, filters hitting the API, empty filtered
  state with Clear filters, cursor pagination and de-duplication, empty and
  retryable error states.
- `src/pages/settings.test.tsx` — password change validation and
  `sessions_revoked` notice, `invalid_current_password`, TOTP enrollment (QR,
  setup key, no persistence, enable → recovery codes shown once → discarded,
  status refresh), rejected enable code keeping the QR, malformed code, disable
  with confirmation and error retention, active sessions list/current marker/
  revoke, session load error with refresh, account facts.
- `src/lib/sftp.test.ts` — remote path joining/parent/breadcrumbs, byte/size
  formatting, octal mode rendering, name/mode validation, stable sorting,
  Content-Disposition parsing, zip naming, the queue model (summary, percent,
  tones, retry clamp, Content-Range), and folder-upload directory planning.
- `src/api/sftp.test.ts` — upload/download/zip URLs with special characters
  (`#`, `?`, spaces), upload XHR (raw octet-stream body, CSRF, credentials,
  progress, 409/413/422/429/401, network failure, abort), streaming download
  headers (Range / If-Range on resume, absent at zero), 416/429 mapping, zip
  JSON + CSRF, network failure, chunk reading and abort.
- `src/pages/host/files/files.test.tsx` — home listing with name/size/modified
  /folders, folder navigation and breadcrumbs, refresh, empty folder,
  truncated notice, permission-denied retry, host_key_unverified/mismatch
  guidance with the `/servers` link and no trust action, selection + details
  (folders without file-only actions), select all/clear, mkdir/rename/delete
  (recursive for folders, not for files)/copy/move/chmod request bodies and
  refresh, validation and API errors keeping the dialog input, HTML preview as
  plain text (nothing parsed or executed), truncated warning, image `<img>`
  content_url, PDF sandboxed iframe without `srcdoc`, binary explanation,
  upload via file/folder inputs (mkdir hierarchy, `file_exists` treated as
  success), upload failure handling, download and zip through the queue, and
  the 409 overwrite prompt.
- `src/pages/host/files/transferQueue.test.tsx` — concurrency (2 at a time),
  XHR progress, overwrite retry, 413/422 mapping, 429 retry-after with bounded
  attempts, cancel = abort, download pause/resume with Range/If-Range, 200
  restart, 416 restart-once, the in-memory-limit browser fallback, zip
  non-resumable + Start again, too_many_files, download retry from a kept
  offset, host-switch clearing, unmount aborting active transfers.
- `src/api/endpoints.test.ts` gained SFTP wrappers (list path encoding, each
  file operation's method/body, CSRF on writes and not on reads).
- `src/pages/host/monitor.test.ts` — pure Monitor helpers: byte / rate /
  percent / temperature / load / IOPS / integer / uptime / bucket
  formatting; local sample-time labels; chart paths (smooth Catmull-Rom path
  and baseline-closed area, null/time-gap breaks, single-bucket dash, all-null
  empty series), CPU/memory/network scales; current-reading precedence
  (snapshot over last bucket); five local axis ticks; failure-code mapping
  (unknown code kept verbatim) and the `monitoring_unavailable` / `not_found`
  / `validation_error` copy.
- `src/pages/monitor.test.tsx` — Monitor view against the real API shape:
  header meta and three signal rows, Top processes and Now built from
  `latest.sample`/`latest.processes`; history requests with the per-range
  bucket + max_points and re-request on range switch; real empty state with no
  paths; never zero-filling an all-null series; line break at a null bucket
  and em dashes for missing Now fields; waiting-for-first-collection;
  empty-range vs empty-process states; failing notice with classified code and
  Open Servers; key-failure hint; backoff with the real `backoff_until`;
  disabled collection keeping stored history readable; unknown error code;
  Top N = 0; unavailable retry → recovery; history-only failure retry;
  failed refresh keeping previous data + error notice; manual refresh with no
  full-page loading state; 30s polling with hidden pause / visible resume;
  unmount cleanup; stale range response ignored.

## Current scope and limitations

Implemented (all wired to the real API unless stated): scaffold, design system
and base components, API client, auth lifecycle (setup / login / MFA / logout /
session restore / guards), app shell with real host list, three-way theme,
bilingual copy, responsive shell, Servers (CRUD, groups, color/icon, write-only
credentials, jump hosts, proxies, connection tests, host-key trust and
mismatch recovery), API keys (one-time secrets, per-key permissions,
revocation), Audit log, Settings (password, TOTP and recovery codes, active
sessions, theme/language), the terminal workspace (xterm.js, server-held
sessions, reattach, tabs/groups/drag/rename/context menu, search, copy/paste,
mobile key bar, pinch-zoom and long-press selection, shortcut help), the
`/quick` quick-connect workspace (A15, one-off sessions, host-key trust/retry,
mismatch recovery), Files (SFTP browse, F4 operations, upload, resumable
single-file download, streaming zip, previews, transfer queue), and Monitor
(real CPU / memory / network signals, 1h / 24h / 7d, Top processes, Now
readings, collection state and failure hints), with 337 Vitest tests and this
README.

Known limitations (remaining, intentional or not implemented):

- **Quick connect test without saving** (`POST /ssh/test`) still has no UI of
  its own; `/quick` opens terminal sessions via `POST /terminal/sessions/quick`
  and shares the same host-key trust flow, but there is no separate
  connection-test button for unsaved targets.
- **Server list drag-to-reorder** is not implemented; ordering uses the API's
  `sort_order` (editable per host and per group in the forms). The list itself
  is not draggable.
- Host color/icon are editable in the Servers form from preset swatches/icons,
  and unknown custom values are preserved on edit. The API still accepts
  color/icon as free-form strings.
- **Audit time-range filters** (`since`/`until`) are supported by the API and
  the endpoint wrapper, but the UI only exposes action and outcome; no date
  picker.
- **Audit action filter** is a fixed list of known API §6 actions; an action
  not on the list cannot be selected (unknown actions still render if returned).
- **TOTP recovery-code count**: `/auth/me` does not expose remaining recovery
  codes, so Settings states that codes were shown once and does not show a
  remaining count (unlike the static demo).
- Revoking the **current** session is not offered in Settings (sign-out is the
  explicit way out), matching the API's “current clears the cookie” behavior.
- **Monitor** is implemented; see the Monitor section for its limits (no
  tooltip/zoom, no process history, collection cannot be triggered from the UI).
- **Files view limits**: the transfer queue is in-memory only (refresh or
  leaving the view aborts active transfers; the server keeps no transfer
  state); uploads have no resume; multi-file zips cannot resume; single-file
  pause/resume only applies within the 128 MiB in-memory bound (larger files
  and browsers without a readable response body are handed to the browser's
  own downloader with progress/pause/resume unavailable). The queue starts at
  most two transfers at a time. `showSaveFilePicker` direct-to-disk writing was
  not implemented. File operations are per-row or per-selection from the
  Details pane; the row menu offers the same actions for single entries.
- **No drag-to-terminal / uploads to a subfolder chosen separately**: uploads
  always target the folder currently open; folder uploads recreate their
  relative hierarchy beneath it.
- **Preview**: binary files are not previewed; HTML/SVG are text only; PDF
  preview uses an iframe whose response carries the sandbox CSP. No file
  content is cached.
- **Monitor limits**: there is no way to trigger a collection from the UI
  (collection is server-scheduled; the UI only reports status); Top processes
  are a snapshot only — no process history, per-process detail or jump to a
  process; history is returned as server buckets, not individual samples; the
  header's interval and retention lines are labelled defaults rather than read
  from the running configuration; charts have no tooltip, zoom or crosshair;
  and all times are shown in the browser's local timezone.
- Accessibility is baseline (labels, focus, dialog Escape/trap/restore), not a
  dedicated audit; PWA/native/WebGL/custom themes/additional languages remain
  out of scope.

## Manual visual check performed

Against a real backend on a temporary port with a temporary data directory,
via the Vite dev server and Chrome headless (CDP) at 1440×900 and 390×844,
dark and light, English and Chinese:

- shell `/hosts/1` dark/light/Chinese, mobile at 390×844;
- login `/login` dark/light/mobile (unauthenticated), setup `/setup`;
- Servers dark (desktop) and mobile light;
- Settings light and dark;
- Files view states, 404 page.

Findings acted on: removed a duplicate logout control from the rail (sign-out is
in Settings only) and removed the theme-mode text next to the topbar icon to
match the demo; made the Settings sign-out description reflect that SSH
sessions keep running. No shadows, no glow, no overflow at 390px, the rail
stays dark in light mode, and the notched ring/fonts render from the local
files. Mobile Servers horizontal-scrolls its table by design.

### Management-page check

Against the real backend (temporary port 18089, temporary data directory,
random `DUNLIN_ENCRYPTION_KEY`) through the Vite dev server, driven with
headless Chrome over CDP at 1440×900 and 390×844, dark and light, English and
Chinese:

- Servers list + edit form, group dialog, real `host_key_unverified` trust
  dialog against a temporary user-mode `sshd` (trust → re-test succeeded),
  host_key mismatch dialog, API keys (create → one-time dialog, revoke
  confirmation), Audit list + expanded detail, Settings (TOTP enrollment with a
  real QR and one-time recovery codes, active sessions, account panel),
  password-change validation, key one-time dialog on mobile, trust dialog on
  mobile.
- Chinese and light-theme renders for Servers, API keys, Audit and Settings;
  mobile renders for Servers, API keys, Audit, Settings and the dialogs.
- The TOTP secret and recovery codes were verified absent from
  `localStorage` after the flow.

Findings acted on: made the audit event label and raw action a two-line row and
kept the time column on one line; put the scroll containers in a containing
block so visually hidden table labels no longer widened the document on narrow
screens (all pages now report `scrollWidth === clientWidth` at 390px); moved
the current-session explanation into the section description and shortened its
note; ordered mobile dialog actions Cancel-first; surfaced “Never used” and
“last used {date}” consistently in the key panel.

Screenshots were for inspection only and are not committed. `impeccable detect`
over `frontend/src` reported 0 findings.

### Files view check

Against the real backend (temporary port 18093, temporary data directory,
random `DUNLIN_ENCRYPTION_KEY`) plus a temporary user-mode `sshd` on localhost
with a temporary ed25519 key, through the Vite dev server, driven with
headless Chrome over CDP at 1440×900 and 390×844, dark and light, English and
Chinese:

- Home listing with real remote entries (folders, files, sizes, times,
  sorting), breadcrumb navigation, folder enter via double-click, row click
  selection, Details pane, row action menu, download (single file and
  multi-select zip) and upload through the toolbar; the queue showed
  `Done` with byte counts; the zip card stated it cannot be resumed.
  For the automated check, the file was saved through the browser's normal
  download path (`a[download]` with an object URL).
- Empty folder state, HTML preview as text (script tag not executed:
  `window.__pwned` stayed undefined), truncated preview of a 280 kB log at the
  server's 256 KiB limit, and the `host_key_unverified` state with the
  Open Servers link (a second temporary sshd gave an untrusted key).
- Light and dark themes, Chinese and English; `documentElement.scrollWidth ===
  clientWidth` at 390px on the Files layout.
- The temporary sshd, data directory, Vite, backend and Chrome profile were
  removed afterwards; screenshots were for inspection only and are not
  committed. `impeccable detect` over `frontend/src` reported 0 findings.

### Monitor check

Against a real backend (temporary port 18093, temporary data directory, random
`DUNLIN_ENCRYPTION_KEY`) through the Vite dev server at port 5193, driven with
headless Chrome over CDP at 1440×900 and 390×844, dark and light, English and
Chinese:

- `DUNLIN_MONITORING_ENABLED=false` with no samples: disabled notice + `No
  readings yet` Now panel + disabled empty-state copy in the signal panel.
- 52 real-format samples inserted into the temporary SQLite database (a
  deliberate 41–48 minute gap, plus process rows and host state), backend
  restarted with collection still off: three segmented signal rows with the
  gap broken, memory total and network rx/tx, Top processes and all Now facts
  rendered; 1h/24h/7d switches and the 7d axis labels (Dec 24–Dec 31 with only
  1h of data, positioned at the real right edge).
- Backend restarted with `DUNLIN_MONITORING_ENABLED=true` and
  `DUNLIN_MONITORING_INTERVAL=5s` for a host with no stored credential: real
  `status=failing`, `last_error_code=credential_missing`; the UI showed the
  Failing notice, the credential hint, the Open Servers link and the Failing
  status dot, with the previously stored history still readable.
- Document `scrollWidth === clientWidth` at 1440 and 390; no console errors on
  the final runs.

Findings acted on: disabled + never-sampled used to show “Waiting for the
first collection”, now has its own `Collection is off — no samples stored`
copy; disk used with an unknown total now reads `used / —` instead of a bare
value; byte formatting keeps one decimal for large units; the Top-process
list uses a fixed 7px gap instead of space-between so the rows sit under the
panel heading.

## Frontend polish phase (C3, C27, I5, I6, I23)

This phase closes the confirmed v1 polish items on top of the existing
terminal, files and monitor views. No new runtime dependency was added; the
new styles live in `src/styles/polish.css` (imported once at the end of
`src/main.tsx`) so `components.css`, `terminal.css` and the other feature
stylesheets stay untouched.

### Tab order, rename, groups and context menu (C3)

- **Rename on the tab itself**: double-click a tab, press **F2** on the
  focused tab, or use the menu's *Rename…* entry. The tab title turns into an
  inline input (Enter saves, Escape cancels; Save/Cancel buttons are also
  present). It calls the same `PUT /terminal/sessions/{id}` with
  `{"title": ...}` as the Sessions drawer. Empty/whitespace titles,
  control characters and >100 characters are rejected locally with the same
  copy as the drawer; a server rejection (for example `validation_error`)
  is shown inline under the input and the editor stays open with the typed
  draft. Titles still follow OSC 0/2 when the remote sets one.
- **Drag reorder**: HTML5 drag-and-drop within the tab bar. The target tab
  shows a 2px accent insertion line on the side the tab will land
  (`is-drop-before` / `is-drop-after`), and the dragged tab dims. Drop
  position is chosen from the pointer's position relative to the target
  midpoint. A drag never switches the active tab.
- **Keyboard alternative**: focus a tab and press **Alt+Shift+←/→** to move
  it one step within its own group (focus follows the tab). The menu also has
  Move left / right / start / end. **Shift+F10** or the ContextMenu key opens
  the menu from the focused tab.
- **Groups** are client-side only, named 1–40 characters, unique
  case-insensitively, created from the tab menu (*New group…*, moving the tab
  in), the group manager, or the group header menu. A group header appears
  inline at the start of its tabs with a count, a chevron collapse toggle
  (`aria-expanded`) and its own menu (Rename group… / Delete group / New
  group…). All ungrouped tabs render first, then groups in creation order;
  a group with no tabs renders no header, so an ungrouped tab bar looks
  exactly as before. Delete confirms ("its N tabs move back to No group")
  and never touches the sessions. A group deleted while collapsed is gone.
  The toolbar shows a Manage groups button only once a group exists.
- **Context menu** (`TabMenu.tsx`, `role="menu"`): Rename…, Move left/right,
  Move to start/end, Move to group submenu (No group + each group + New
  group…), Close other tabs, Close ended tabs, Close tab. Arrow Up/Down/Home/
  End move between items, Escape closes, a pointer-down outside closes,
  scroll/resize closes, Tab is trapped, focus starts on the first item and
  returns to the opener. Positioning is written with CSSOM custom properties
  (`--menu-left` / `--menu-top`), clamped to the viewport; no inline style
  attribute and no shadows. A per-tab "…" button next to Close opens the same
  menu on touch devices (hover-only affordances do not exist there), and
  group headers have their own "…" menu.
- **Close other tabs** asks once: *Suspend all sessions* (default) or *End all
  SSH sessions*, with the same copy as the single-tab close dialog. Each
  session goes through the same socket close handshake / REST fallback as
  the single-tab path; Cancel sends nothing; the active tab is kept; the run
  stops on the first failure and reports it inside the dialog (remaining tabs
  stay open). Nothing is closed silently.
- **Close ended tabs** deletes only ended records (`DELETE`, allowed for
  ended sessions only) after confirmation; it is disabled when there is no
  ended tab. A tab counts as ended when its session record says `ended` or
  its connection status is ended. No SSH session is touched.
- **Real limits**: tab order and group membership are **not persisted**.
  The API has no ordering/group fields, so a page reload returns to the
  server's order and drops all groups; these are view-only affordances for
  the current browser tab (no localStorage is used). Group names are not
  translated. Ended tabs are still not reopened on load. Rename does not
  update the tab's `remoteTitles` entry: a remote OSC title, when present,
  takes precedence over the session title as before.

### Touch: pinch zoom, long-press selection, safe areas (C27)

- **Pinch zoom** is bound to the terminal frame with Pointer Events filtered
  to `pointerType === 'touch'` (a mouse on desktop can never trigger it).
  Two touch pointers start a pinch; the distance ratio around the size at
  gesture start maps through a gentle exponent to a font size clamped to
  **9–20px**, applied as xterm's `options.fontSize` followed by fit and a
  resize notification. A short toast shows `Terminal font size: Npx`. Only
  multi-touch is `preventDefault`ed; single-finger scrolling is untouched.
  The chosen size is **not persisted** and is a per-pane runtime value; a
  viewport resize keeps the pinch-chosen size (until reload), while panes
  created earlier without a pinch still follow the responsive 13/12px rule.
  There is no font-size setting UI (C10 is out of scope).
- **Long press** (500 ms, single touch, cancelled by movement >10px or a
  second finger) computes the cell under the finger from the pane geometry,
  reads the buffer line through xterm's **public** `buffer.active.getLine()`
  and `translateToString()`, selects the word with the public
  `term.select(column, row, length)` (0-based column, absolute buffer row;
  non-word characters select a single character) and opens a small action
  bar: *Copy selected text*, *Select all visible*, *Paste*, *Cancel
  selection*, plus a character count. Copy uses the clipboard API with the
  existing denied/empty messages; Paste pastes into xterm (bracketed paste
  still applies); Select all calls `term.selectAll()`. Escape dismisses the
  bar. The bar is rendered at ≤720px only (it is a touch affordance); a
  long press on a desktop mouse does nothing. Cell geometry is approximated
  from the font size (`0.6em` width, line-height 1.65) and the pane's 12px
  padding — it is a word-grained selection, not pixel-perfect; the real
  xterm mouse-selection path is still the way to make an arbitrary range.
  No private xterm API is used; a missing method simply leaves the buffer
  text unselected (the bar still shows the line's word from the same public
  read).
- **Safe areas**: `index.html` viewport now includes `viewport-fit=cover`.
  The mobile key bar's bottom padding is `max(8px, env(safe-area-inset-bottom))`
  (unchanged), the new bottom tab bar and the main area's bottom padding
  respect the bottom inset, the topbar respects the top inset at ≤719px, and
  the key bar keeps its own safe-area padding inside the terminal frame so it
  never collides with the bottom bar. `height: 100dvh` was already in use
  for `.app` and the `<980px` rail; the terminal frame flexes inside it.
  Real notch devices were not available: this was verified by computed-style
  inspection and screenshots in a desktop viewport, not on hardware.
- **Not verified on a real touch device**: the gesture wiring is covered by
  jsdom tests that dispatch Pointer/Touch events and inspect the chosen font
  size, the selected word and the action bar. Real pinch feel, iOS Safari
  gesture conflicts and long-press timing on hardware are unverified; the
  implementation deliberately avoids `user-scalable=no` (page zoom stays
  available) and only prevents the two-finger move inside the terminal. The
  pane uses `touch-action: pan-y` (vertical one-finger scrolling stays native,
  browser pinch-zoom is disabled over the terminal so the two-finger gesture
  is the font zoom). A DOM `touchmove` handler is not registered, so the
  browser's native scrolling inside xterm is undisturbed. A pinch also
  dismisses an open long-press action bar; the action bar sits above the
  mobile key bar and the toast is raised clear of it.

### Collapsible, resizable rail (I5)

- On desktop (≥981px) a button at the left of the topbar collapses the rail
  (CSS hides it; the button stays and becomes *Expand host list*). The state
  is persisted under `dunlin.rail` (`open` / `collapsed`). The rail and its
  handle are hidden only at the desktop breakpoint — the <980px drawer and
  its focus handling are unchanged, and the mobile toggle is not shown.
- A `role="separator"` handle (focusable, `aria-orientation="vertical"`,
  `aria-valuemin=220`, `aria-valuemax=420`, `aria-valuenow`, `aria-valuetext`)
  sits on the rail's right edge. Dragging uses pointer capture and clamps
  220–420px (default 272), persisting to `dunlin.railWidth`; double-click
  resets to the default; ←/→ move by 16px, Home/End jump to the limits and
  Enter resets. While dragging, text selection is suppressed and the cursor
  is `col-resize`. The width is published as the CSS custom property
  `--rail-width` on the `.app` element via CSSOM (`style.setProperty`) —
  this is the only dynamic geometry value and is permitted under
  `style-src 'self'`; no inline style attribute is used. Terminal panes
  refit because the existing `ResizeObserver` sees the container change.
- Keyboard/AT: the separator is reachable and operable; the toggle has
  `aria-expanded`/`aria-controls`. Focus returns to the toggle when the rail
  is collapsed.

### Mobile bottom tab bar (I6)

- Below 720px a fixed bottom bar (`Main navigation`) contains **Quick connect**
  (when no host is open), **Servers**
  (with a host count), **Terminal / Files / Monitor** (only when a host is
  open), and **API keys**. The current target has `aria-current="page"` and
  an accent tint. The topbar's segmented view switch is hidden at the same
  breakpoint, so the two never compete. The bar respects
  `env(safe-area-inset-bottom)`; the main area gets bottom padding so the
  last row and the terminal key bar are not covered. The key bar stays
  inside the terminal frame above it. Control pages without a host show
  Quick connect, Servers and API keys. No session badge/notification was added (I10 is out
  of scope).
- Keyboard: links are ordinary anchors in DOM order; focus rings use the
  shared accent outline. Desktop layouts are untouched (the bar is
  `display: none` from 720px up).

### Loading skeletons (I23)

- A shared `Skeleton` component renders quiet `--panel-2` bars inside a
  `role="status"` + `aria-busy="true"` live region whose accessible name is
  the existing loading copy (the visible label is also rendered; the bars
  are `aria-hidden`). **Servers**, **API keys** and **Audit log** replace
  their dashed loading placeholder with a table-like skeleton (6/5/7 rows,
  column counts vary); the **terminal** initial session load, **Files**
  first folder load and **Monitor** first load use ink/pane-toned
  skeletons inside their own frames. Spinner-only loads that remain
  (history inline, refresh buttons, paused/loading-more) are unchanged.
  Data loading logic, error/empty states and the existing loading copy keys
  are untouched.
- Motion is one 160ms opacity fade on the label only, disabled under
  `prefers-reduced-motion: reduce`; there is no per-row entrance animation
  and no layout shift (rows reserve the same padding as the real tables).
  Tests assert the live-region/`aria-busy` contract and the reduced-motion
  rule in the stylesheet.
- **Not covered**: Settings' active-sessions list and account facts still
  show their existing quiet loading text (not a skeleton); Auth flows are
  unchanged; the sidebar host list keeps its text loading row.

### Tests and verification

- `npm run typecheck`, `npm run build` and `npm test` were run in the
  worktree. The suite at that phase was **21 files / 324 tests** (the
  pre-existing 20 files / 295 tests plus new tests below), all passing; the
  current suite is **21 files / 337 tests** after the quick-connect and
  host-switch work. The production build emits
  the same single JS/CSS bundle pair (bundle-size warning unchanged from the
  terminal phase).
- New tests: `src/terminal/tabModel.test.ts` (ordering, groups, validation,
  gesture math); terminal workspace tests for keyboard/context-menu open,
  Escape/outside close, rename success/failure/empty, drag reorder with the
  drop line, Alt+Shift+Arrow move, group create/move/collapse/delete,
  Close other tabs (Cancel/Suspend all/End all) and Close ended tabs;
  pinch and long-press tests (font-size option change, toast, `select`
  call, action bar, copy, select-all, Escape); shell tests for rail
  collapse/persist/restore, pointer drag with clamping, double-click reset,
  keyboard resize, bottom-nav `aria-current`, and the skeleton live region.
- jsdom cannot render real xterm or real touch hardware; the new tests mock
  xterm/WebSocket exactly like the existing terminal suite and dispatch
  Pointer/Touch events directly. Drag events in jsdom have no `clientX`, so
  the drop-side test constructs the event manually. The pre-existing
  `servers.test.tsx` "keeps the draft" test failed once during a full
  parallel run under memory pressure and passed on every re-run (including a
  full-suite re-run); it is unrelated to the new files.

### Known limits

- Client-side tab order/groups are not persisted (see above); group names
  are plain client strings and are not i18n keys.
- Pinch/long-press are unverified on real touch hardware; no pinch during a
  search bar open (the search box covers the tab/top region; the gestures
  only bind the terminal frame).
- The long-press action bar is deliberately limited to the terminal pane; it
  does not appear over the rejoin strip or banners.
- The rail width/collapse preferences are per-browser (localStorage), like
  theme and language; they are not sent to the server.
- Skeleton coverage stops at the lists named above (Settings/auth not
  changed).

## Dependencies

Runtime: `react@19.3.1`, `react-dom@19.3.1`, `@xterm/xterm@6.0.0`,
`@xterm/addon-fit@0.11.0`, `@xterm/addon-search@0.16.0`,
`@xterm/addon-web-links@0.12.0`, `qrcode@1.5.4` (QR for TOTP enrollment;
MIT).
Dev: `vite@7.3.8`, `@vitejs/plugin-react@5.2.0`, `typescript@5.9.3`,
`vitest@5.1.2`, `jsdom@31.3.0`, `@testing-library/react@16.3.3`,
`@testing-library/user-event@14.6.15`, `@testing-library/jest-dom@8.0.0`,
`@types/react`, `@types/react-dom`, `@types/node`.
No UI kit, CSS framework, chart library, CSS-in-JS or icon package.

Licences: MIT for React and the toolchain; Archivo and JetBrains Mono under
SIL OFL 1.1 (licence files shipped in `public/fonts/`). The project licence is
MIT; no Sshwifty/Nexus Terminal code or assets were used.

## Notes and deviations

- `@testing-library/jest-dom@8` requires Vitest 5, so the dev-dependency is
  pinned to Vitest 5.1.2 (the repo has Node 24; nothing else needed changing).
- `npm install` prints a warning that esbuild's postinstall script is not
  allow-listed by this npm; the build and tests run fine on the installed
  binary. If the lead's environment enforces install scripts, approve `esbuild`
  or run `npm rebuild esbuild`.
- Host probers populate `last_probe` only after a connection test; newly
  created hosts show “—” latency and an unknown status dot. There is no
  auto-refresh.
- The `theme-init.js` script sets `data-theme` and `lang` before React mounts;
  React then takes over and keeps them in sync with the stored preferences.
- Management pages use the API's `sort_order` rather than drag-and-drop for
  host/group ordering.
- `host_key_unverified` / `host_key_mismatch` are also rendered from the
  Servers form's Test action (no separate full-screen route);
  the same dialog covers both the first-connection and changed-key cases.
