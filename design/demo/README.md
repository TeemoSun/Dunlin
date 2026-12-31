# Dunlin — Tideline UI demo

Static HTML/CSS/JS visual demo for the **Tideline** direction: a quiet product shell borrowed from coastal field-station records and tide tables. This is a style exploration, not the final frontend implementation. Every host, metric, file listing and terminal line is **synthetic demo data**.

## Open it

```bash
cd design/demo
python3 -m http.server 4173
```

Then open `http://localhost:4173/`.

Preview query parameters (handy for comparing states):

| Parameter | Values |
| --- | --- |
| `theme` | `light`, `dark` |
| `view` | `terminal`, `files`, `monitor` |
| `session` | `main`, `logs` |
| `page` | `servers`, `keys`, `audit`, `settings` |

Without `theme`, the page follows the system color scheme.

## What is in this round

- **Terminal workbench** (primary): host rail, host header with view switch, session tabs, the rejoin bar, and a terminal with a truthful "session kept while the browser was away" state.
- **Files**: a provisional SFTP browser at `/srv/backups`.
- **Monitor**: a tide-record style signal chart for CPU, memory and network (1h / 24h / 7d switch), a Top processes list and a current-readings panel.
- **Control pages**: Servers management (list + edit form + add/delete controls), API keys (per-key permission editor), Audit log (filters + selected event detail), and Settings (security, active sessions, appearance).
- **Responsive**: desktop and mobile layouts; on small screens the host rail becomes a drawer and the terminal key bar appears.
- **Themes**: dark and light share one shell and token set.

The Files view, file actions, new-session button, close icons, mobile key buttons and the Add / Edit / Delete / Save / Revoke actions on the control pages are visual placeholders for this style round; the theme toggle, mode switch, session tabs, monitor time range, mobile host drawer, control navigation and Back-to-host control are wired up. No backend is connected here.

## Direction notes

- **World**: coastal observation station / tide-table ledger — deep petrol rails, chart-paper light surfaces, sea-glass teal as the live signal, Archaeo/Archivo-style grotesque UI type with JetBrains Mono for data and terminal content.
- **Signature move**: the notched ring mark returns as the state mark for a **rejoined session**, backed by the `Session rejoined / browser away 2m 14s / scrollback restored` strip. On the monitor page, the stacked signal traces read like a tide record on one shared time axis.
- **Palette**: Restrained. The accent only marks selection, live/connected state and primary action; amber is reserved for a metric that needs attention.
- **Density**: compact but breathable; the terminal is never crowded out by side panels.

## Files

- `index.html` — structure and demo content
- `styles.css` — tokens, layout, responsive rules and both themes
- `app.js` — theme toggle, mode/session switching, mobile drawer, control navigation and monitor charts
- `assets/fonts/` — self-hosted Archivo and JetBrains Mono, with OFL licenses
- `assets/mark.svg` — demo mark / favicon
- `preview/` — captured desktop and mobile previews
