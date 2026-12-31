# Dunlin — Tideline UI demo

Static HTML/CSS/JS visual demo for the **Tideline** direction: a quiet product shell borrowed from coastal field-station records and tide tables. This is a style exploration, not the final frontend implementation. Every host, metric, file listing, terminal line, fingerprint, TOTP secret and recovery code is **synthetic demo data**. No backend is connected.

## Open it

```bash
cd design/demo
python3 -m http.server 4173
```

Then open `http://localhost:4173/`.

### Query parameters

| Parameter | Values | Effect |
| --- | --- | --- |
| `theme` | `light`, `dark` | Overrides the stored / system theme. Without it the page follows the system color scheme. |
| `flow` | `setup`, `login`, `totp`, `enroll`, `recovery`, `hostkey`, `hostkey-mismatch` | Shows a full-screen access / host-key flow. The app rail and topbar are hidden while a flow is open. |
| `error` | `credentials`, `locked`, `rate-limited` (login); `invalid`, `exhausted` (totp); `invalid-code` (enroll) | Reveals that flow's static error state. Only meaningful together with `flow`. |
| `mode` | `recovery` | Opens the TOTP step in recovery-code mode (use with `flow=totp`). |
| `setup_token` | `1` | Shows the setup-token field on the setup screen (use with `flow=setup`), as if `DUNLIN_SETUP_TOKEN` were configured. |
| `view` | `terminal`, `files`, `monitor` | Host workspace view. |
| `session` | `main`, `logs` | Active terminal session tab. |
| `range` | `1h`, `24h`, `7d` | Monitor time range. |
| `page` | `servers`, `keys`, `audit`, `settings` | Control page. |
| `panel` | `sessions`, `file-details`, `transfers` | Opens the session drawer, or shows Files with the Details / Transfers side panel selected. |
| `dialog` | `close-tab` | Opens the close-tab dialog (Suspend is selected by default). |
| `state` | `empty-servers`, `empty-keys`, `empty-audit`, `empty-sessions`, `empty-folder`, `permission-denied`, `reconnecting`, `host-unreachable` | Shows an empty, filtered, failed or disconnected state. The relevant page or view opens automatically. |

Examples:

```text
/?flow=login&error=locked&theme=dark
/?flow=setup&setup_token=1
/?flow=totp&mode=recovery
/?flow=enroll
/?flow=hostkey-mismatch
/?panel=sessions
/?dialog=close-tab
/?view=files&panel=transfers
/?view=files&panel=file-details
/?state=empty-servers
/?state=empty-audit
/?state=reconnecting
```

## What is in this round

### Access and host-key flows (full-screen)

- **Setup (`flow=setup`)** — create the single admin: username (3–32 characters: letters, numbers, `.` `_` `-`), password (12–256 characters, spaces count), and a conditional setup-token field when `DUNLIN_SETUP_TOKEN` is configured. The token field is hidden unless `setup_token=1`; a note explains the deployment default. Submitting simulates automatic sign-in and returns to the workspace.
- **Sign in (`flow=login`)** — username and password, with static `error=credentials`, `error=locked` and `error=rate-limited` alerts. The lock copy states the default 5 failures / 15 minutes and automatic expiry; the IP-block copy states 20 failures / 15 minutes and that restarting Dunlin clears it.
- **Two-step verification (`flow=totp`)** — 6-digit authenticator code, switchable to a 16-character recovery code (dashes and spaces optional, case-insensitive). The 5-minute challenge window and 5-attempt limit are stated. `error=invalid` keeps the form available; `error=exhausted` removes the code form and offers **Sign in again**.
- **TOTP enrollment (`flow=enroll`)** — a **real, scannable QR code** generated from the synthetic `otpauth://totp/Dunlin:teemo?...&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP` URI (`assets/qr-enroll.svg`), plus the setup key, the URI, manual-entry guidance, current-password re-authentication and a 6-digit confirmation. The secret, QR and account name are synthetic.
- **Recovery codes (`flow=recovery`)** — ten synthetic one-time codes shown once, with Copy all / Download `.txt` buttons, a warning that they are displayed once, and a **continue** control.
- **Host key confirmation (`flow=hostkey`)** — host:port, observed algorithm (`ssh-ed25519`), SHA-256 fingerprint, public key, the 10-minute confirmation window, and the explicit statement that no credentials are sent before the key is trusted. **Trust key and connect** or **Cancel**.
- **Host key mismatch (`flow=hostkey-mismatch`)** — danger styling, the pinned and observed fingerprints side by side, and **no trust button**. The copy explains the connection is refused, how to verify out of band, and the recovery path: remove the pinned record in **Servers → atlas → Forget host key**, reconnect, then confirm the new key as a first connection. A **Forget host key** control now appears in the Servers edit form as that recovery path.

Flow navigation is wired in-page: the login button moves to the TOTP step, setup and TOTP complete to the workspace, enrollment moves to recovery codes, recovery continues to the workspace, and the host-key actions return to the workspace (the mismatch screen can open Servers). All transitions are demo simulations; no request is made.

### Session management (host workspace)

- **`panel=sessions`** opens a right-hand Sessions drawer grouped by state (running / suspended / ended) with host, last-activity time, Rename / Suspend / Restore / End / Remove actions and **Clear ended**. Copy states that Dunlin never reclaims sessions automatically and that a service restart ends sessions without restoring them.
- **`dialog=close-tab`** — or clicking a tab's close icon — opens the close-tab dialog. **Suspend** is the default; **End SSH session** is the alternative. Copy states that closing the browser tab alone does not end a session and that a service restart does not restore sessions.
- The **Sessions** button beside the session tabs opens the drawer in the workspace.

### SFTP

- File rows now have checkboxes and selection state. Selecting a row updates the **Details** pane: location, size, modified time, permissions, plus Preview / Download / Rename / Delete entry points. A folder shows its metadata without file-only Preview / Download. Selecting two or more rows reveals the selection summary and the fact that a multi-file download is a streamed zip.
- The **Transfers** pane shows four synthetic queue items: an upload at 61% (Pause / Cancel), a paused single-file download (Resume continues from the last byte), a failed upload with **Permission denied** guidance, and an interrupted multi-file zip download with an explicit **cannot be resumed — start again** note.
- **`state=empty-folder`** shows the empty `/srv/backups/restore` folder inside the Files panel with Upload files / New folder actions.
- **`state=permission-denied`** shows the read-only notice and removes the write controls (Upload, New folder, Rename, Delete); browsing and downloads remain.

### Empty, filtered, disconnected and failed states

- **`state=empty-servers`** — “No servers yet” onboarding with an Add server primary action and a three-step next-steps list. The host list in the rail is hidden for this state.
- **`state=empty-keys`** — “No API keys yet”, Create API key, and the shown-once note.
- **`state=empty-audit`** — the action/outcome filters are preset to Sessions / Failure, producing “No audit events match these filters”, with Clear filters.
- **`state=empty-sessions`** — “No open sessions on atlas”, a New session action, and the service-restart caveat.
- **`state=empty-folder`** and **`state=permission-denied`** — see the SFTP section.
- **`state=reconnecting`** — a connection-lost banner, attempt/retry detail, amber status dot, rail “reconnecting” latency and topbar “reconnecting” while the terminal keeps its scrollback.
- **`state=host-unreachable`** — a danger-styled error inside the workspace with the timeout reason, Retry connection, Open server settings, last-successful-connection note, and offline indicators in the rail and topbar.

## What is wired, what is a placeholder

**Wired in this static demo:** theme toggles (app and flow screens), flow switching and simulated step transitions, TOTP / recovery-code mode switch, error/state URL variants, setup-token field toggle, Sessions drawer open/close, close-tab dialog open/close from a tab icon or URL, SFTP row selection and detail updates, multi-select count, Details/Transfers tabs, Files states, and the empty-state URL variants. The tab close icon and both Escape / backdrop closes are functional.

**Visual placeholders:** actual authentication, API requests, SSH connections and SFTP transfers. Setup / sign-in / TOTP / enrollment forms do not validate or submit data; their buttons only move to the next demo step. The recovery-code Copy all / Download buttons, the setup-key and fingerprint copy buttons, all transfer controls (Pause / Resume / Cancel / Start again / Clear completed / Open folder / Remove), session Rename / Suspend / Restore / End / Remove / Clear ended, the SFTP file actions (New folder, Upload, Download as zip, Preview, Download, Rename, Delete, Download selection), host-key trust/cancel/Forget host key, the empty-state CTAs, and the audit **Clear filters** button are visual only. The audit filter `<select>` values are set by `state=empty-audit` but do not filter the table. The close-tab dialog's chosen action does not close a session. The login and enrollment form values are not sent anywhere.

The existing demo vocabulary is preserved: same tokens, radii, type steps, `.button` / `.button-primary` / `.button-danger` / `.input` / `.field` / `.panel` / `.data-panel` / `.badge` classes, light and dark themes, and the existing responsive rules. Empty and error states use the same dashed-panel treatment rather than a second visual system.

## Direction notes

- **World**: coastal observation station / tide-table ledger — deep petrol rails, chart-paper light surfaces, sea-glass teal as the live signal, Archivo for UI type with JetBrains Mono for data and terminal content.
- **Signature move**: the notched ring mark returns as the state mark for a **rejoined session**, backed by the `Session rejoined / browser away 2m 14s / scrollback restored` strip. On the monitor page, the stacked signal traces read like a tide record on one shared time axis.
- **Palette**: Restrained. The accent only marks selection, live/connected state and primary action; amber is reserved for a metric that needs attention or a recoverable warning; signal red marks refused or failed states.
- **Density**: compact but breathable; the terminal is never crowded out by side panels.
- **Access flows**: full-screen. A dark petrol brand column carries the product statement and a few station facts on desktop; the form column stays quiet and uses the same inputs and buttons as the app. On mobile the brand column collapses to a compact top strip.

## Files

- `index.html` — structure and demo content
- `styles.css` — tokens, layout, new flow/panel/state styles, responsive rules and both themes
- `app.js` — theme, view/session switching, flow transitions, dialogs, panels, file selection, states, mobile drawer and monitor charts
- `assets/fonts/` — self-hosted Archivo and JetBrains Mono, with OFL licenses
- `assets/mark.svg` — demo mark / favicon
- `assets/qr-enroll.svg` — static QR code generated from the synthetic enrollment `otpauth://` URI (qrcode CLI)
- `preview/` — captured desktop and mobile previews (dark and light)

## Preview images

New in this round: `login-dark`, `login-light`, `login-mobile-dark`, `login-invalid-dark`, `login-locked-dark`, `setup-dark`, `setup-token-dark`, `totp-dark`, `totp-mobile-dark`, `totp-exhausted-dark`, `totp-recovery-dark`, `enroll-dark`, `enroll-mobile-dark`, `recovery-dark`, `recovery-mobile-light`, `hostkey-dark`, `hostkey-mobile-dark`, `hostkey-mismatch-dark`, `hostkey-mismatch-light`, `session-list-dark`, `session-list-light`, `session-list-mobile-dark`, `close-tab-dark`, `close-tab-mobile-dark`, `transfers-dark`, `transfers-light`, `transfers-mobile-dark`, `file-details-dark`, `file-details-light`, `servers-hostkey-dark`, `empty-servers-dark`, `empty-servers-light`, `empty-keys-dark`, `empty-audit-dark`, `empty-sessions-dark`, `empty-folder-dark`, `permission-denied-dark`, `reconnecting-dark`, `host-unreachable-dark`. Existing previews are kept and refreshed where the shared shell changed (terminal, files, monitor, servers, keys, audit, settings).
