# Dunlin frontend — Phase 1

React + TypeScript + Vite implementation of the **Tideline** design system for
Dunlin: a self-hosted web terminal whose SSH sessions live on the server, not in
the browser tab.

This phase delivers the application skeleton: design tokens and base
components, a typed API client with CSRF handling, the full authentication
lifecycle, the app shell with the real host list, bilingual copy, three-way
theme preference, responsive layout, and tests. Terminal, SFTP, monitoring and
host/API-key/audit management are **explicitly placeholders** for later phases
and say so on screen.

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
| `/hosts/:id`, `/hosts/:id/files`, `/hosts/:id/monitor` | Shell implemented; each view is an explicit “arrives in a later phase” placeholder with no fake data |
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
  unknown host state, 404, Servers read-only list, API keys/Audit placeholders,
  settings theme and language switches, topbar theme cycling, mobile drawer
  open/focus/Escape/focus restore.

## Current scope and placeholders

Implemented: scaffold, design system and base components, API client, auth
lifecycle (setup / login / MFA / logout / session restore / guards), app shell
with real host list, three-way theme, bilingual copy, responsive shell, tests,
this README.

Placeholders (explicitly labelled on screen): Terminal, Files and Monitor views;
Servers editing; API keys; Audit log; Settings security (password, TOTP,
sessions). Not started in this phase: host CRUD forms, TOTP enrollment and
recovery codes, host-key confirmation/pinning, session drawer and tabs,
terminal WebSocket, SFTP, monitoring charts, mobile terminal key bar, PWA,
WebGL, font settings, custom themes, additional languages, accessibility
audit, Go embed.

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

Screenshots were for inspection only and are not committed. `impeccable detect`
over `frontend/src`, `frontend/index.html` and `frontend/public/theme-init.js`
reported 0 findings; its URL scan could not launch Chromium under this
machine's sandbox, so the rendered checks above were done with Chrome headless
instead.

## Dependencies

Runtime: `react@19.3.1`, `react-dom@19.3.1`.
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
