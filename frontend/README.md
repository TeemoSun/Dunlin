# Dunlin frontend — management pages and Monitor

React + TypeScript + Vite implementation of the **Tideline** design system for
Dunlin: a self-hosted web terminal whose SSH sessions live on the server, not in
the browser tab.

The first phase delivered the application skeleton: design tokens and base
components, a typed API client with CSRF handling, the full authentication
lifecycle, the app shell with the real host list, bilingual copy, three-way
theme preference, responsive layout, and tests.

The management-page phase (this worktree) replaces the four control-page
placeholders with real, API-backed features: **Servers** (host CRUD, groups,
write-only credentials, jump hosts, proxies, connection tests, host-key
confirmation and recovery), **API keys** (one-time secrets, per-key
permissions, revocation), **Audit log** (server-side filters, cursor paging,
event detail), and **Settings** (password change, TOTP enrollment with QR and
one-time recovery codes, active sessions, account facts).

The Monitor phase (this worktree) replaces the Monitor placeholder with a
real, API-backed **Host signals** view: CPU / memory / network history for
1h, 24h or 7d, the Top processes stored with the latest sample, and a “Now”
panel of facts from that same sample. Terminal and SFTP views remain explicit
placeholders for later phases and say so on screen.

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
| `/hosts/:id`, `/hosts/:id/files` | Shell implemented; each view is an explicit “arrives in a later phase” placeholder with no fake data |
| `/hosts/:id/monitor` | Implemented against the monitoring read API: 1h/24h/7d signal history, Top processes, Now facts, collection status/notices, polling and manual refresh (see “Monitor” below) |
| `/servers` | Implemented: host list with groups/status/latency, create/edit/delete, groups dialog, write-only credentials, jump host/proxy, env vars, connection test, host-key trust and mismatch handling, Forget host key |
| `/keys` | Implemented: list, create with one-time secret dialog, edit name/permissions, revoke; revoked keys stay listed read-only |
| `/audit` | Implemented: real list, action/outcome filters, cursor pagination, expandable detail, empty/error states |
| `/settings` | Implemented: password change, TOTP enrollment (QR + setup key + one-time recovery codes) and disable, active sessions, account facts, theme and language, sign-out |
| unknown paths | Friendly 404 page |

`/` opens the first host workspace when hosts exist (sorted by `sort_order`,
`id`); otherwise it shows the empty-host state.

## Management pages (this phase)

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
  (the API exposes them, the UI does not use them in this phase).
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

Note for Phase 2: the Go server's CSP allows `img-src 'self' data: blob:`; the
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

Implemented: scaffold, design system and base components, API client, auth
lifecycle (setup / login / MFA / logout / session restore / guards), app shell
with real host list, three-way theme, bilingual copy, responsive shell, and the
four management pages above (Servers, API keys, Audit log, Settings security)
plus the API-backed Monitor view, with tests and this README.

Known limitations / not implemented in this phase:

- **Quick connect** (connection test without saving, `POST /ssh/test`) has no
  UI; the Servers form creates/edits saved hosts only. The API supports it for
  connection testing but not for terminal sessions.
- **Server list drag-to-reorder** is not implemented; ordering uses the API's
  `sort_order` (editable per host and per group in the forms). The list itself
  is not draggable.
- **Host color/icon** are preserved on save but not editable in the form (the
  demo's color/icon swatches are not part of this phase); notes and sort_order
  are editable. The API accepts color/icon as free-form strings.
- **Audit time-range filters** (`since`/`until`) are supported by the API and
  the endpoint wrapper, but the UI only exposes action and outcome; no date
  picker in this phase.
- **Audit action filter** is a fixed list of known API §6 actions; an action
  not on the list cannot be selected (unknown actions still render if returned).
- **TOTP recovery-code count**: `/auth/me` does not expose remaining recovery
  codes, so Settings states that codes were shown once and does not show a
  remaining count (unlike the static demo).
- Revoking the **current** session is not offered in Settings (sign-out is the
  explicit way out), matching the API's “current clears the cookie” behavior.
- The **session drawer / terminal tabs**, Terminal and Files views are still
  labelled placeholders from the previous phase.
- **Monitor limits in this phase**: there is no way to trigger a collection
  from the UI (collection is server-scheduled; the UI only reports status);
  Top processes are a snapshot only — no process history, per-process detail
  or jump to a process; history is returned as server buckets, not individual
  samples; the header's interval and retention lines are labelled defaults
  rather than read from the running configuration; charts have no tooltip,
  zoom or crosshair; and all times are shown in the browser's local timezone.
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
- Files placeholder, 404 page.

Findings acted on: removed a duplicate logout control from the rail (sign-out is
in Settings only) and removed the theme-mode text next to the topbar icon to
match the demo; made the Settings sign-out description reflect that SSH
sessions keep running. No shadows, no glow, no overflow at 390px, the rail
stays dark in light mode, and the notched ring/fonts render from the local
files. Mobile Servers horizontal-scrolls its table by design.

### Management-page check (this phase)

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

### Monitor check (this phase)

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

## Dependencies

Runtime: `react@19.3.1`, `react-dom@19.3.1`, `qrcode@1.5.4` (used locally to
render the TOTP enrollment QR as a PNG data URL; MIT, already in the
package.json/lockfile for this phase — no new dependency was added).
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
  auto-refresh in this phase.
- The `theme-init.js` script sets `data-theme` and `lang` before React mounts;
  React then takes over and keeps them in sync with the stored preferences.
- Management pages use the API's `sort_order` rather than drag-and-drop for
  host/group ordering.
- `host_key_unverified` / `host_key_mismatch` are also rendered from the
  Servers form's Test action (no separate full-screen route in this phase);
  the same dialog covers both the first-connection and changed-key cases.
