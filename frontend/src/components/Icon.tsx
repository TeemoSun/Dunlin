import type { SVGProps } from 'react';

// These paths are Dunlin's own icon set, taken from the approved Tideline
// demo's inline <symbol> definitions. They are inlined as React components so
// no sprite file or external icon package is needed.
const ICON_PATHS = {
  plus: <path d="M12 5v14M5 12h14" />,
  x: <path d="m6.5 6.5 11 11M17.5 6.5l-11 11" />,
  menu: <path d="M4 7h16M4 12h16M4 17h16" />,
  folder: (
    <path d="M3.6 7.1a2 2 0 0 1 2-2h3.6l2.1 2.4h7.1a2 2 0 0 1 2 2v7.6a2 2 0 0 1-2 2H5.6a2 2 0 0 1-2-2Z" />
  ),
  'folder-plus': (
    <>
      <path d="M3.6 7.1a2 2 0 0 1 2-2h3.6l2.1 2.4h7.1a2 2 0 0 1 2 2v7.6a2 2 0 0 1-2 2H5.6a2 2 0 0 1-2-2Z" />
      <path d="M12 11.4v5.2M9.4 14h5.2" />
    </>
  ),
  file: (
    <>
      <path d="M7 3.8h6.1L18 8.7v10.3a1.2 1.2 0 0 1-1.2 1.2H7.2A1.2 1.2 0 0 1 6 19V5a1.2 1.2 0 0 1 1-1.2Z" />
      <path d="M13 4v4.8h4.8" />
    </>
  ),
  upload: (
    <path d="M12 15.2V4.6M8.2 8.4l3.8-3.8 3.8 3.8M5 14.8v3.2a1.8 1.8 0 0 0 1.8 1.8h10.4a1.8 1.8 0 0 0 1.8-1.8v-3.2" />
  ),
  sun: (
    <>
      <circle cx="12" cy="12" r="3.4" />
      <path d="M12 3v2.1M12 18.9V21M3 12h2.1M18.9 12H21M5.6 5.6l1.5 1.5M16.9 16.9l1.5 1.5M18.4 5.6l-1.5 1.5M7.1 16.9l-1.5 1.5" />
    </>
  ),
  moon: <path d="M20 14.4A8.4 8.4 0 0 1 9.6 4 8.4 8.4 0 1 0 20 14.4Z" />,
  settings: (
    <>
      <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
      <circle cx="12" cy="12" r="3" />
    </>
  ),
  server: (
    <>
      <path d="M4.5 4.8h15v5.4h-15zM4.5 13.8h15v5.4h-15z" />
      <path d="M7.3 7.5h.02M7.3 16.5h.02M10.3 7.5h.02M10.3 16.5h.02" />
    </>
  ),
  key: (
    <>
      <circle cx="8.8" cy="15.2" r="3.6" />
      <path d="M11.4 12.6 20 4M16.1 7.9l2.3 2.3M18.1 5.9 20 7.8" />
    </>
  ),
  audit: (
    <>
      <path d="M6.5 3.8h7.9l3 3v13.4h-11z" />
      <path d="M14.4 3.8v3h3M9 10.2h6M9 13.2h6M9 16.2h4" />
    </>
  ),
  'arrow-left': <path d="M19 12H5M11 6l-6 6 6 6" />,
  edit: (
    <>
      <path d="M4 20h4L18.4 9.6a2 2 0 0 0 0-2.8l-1.2-1.2a2 2 0 0 0-2.8 0L4 16z" />
      <path d="M13.5 6.5 17.5 10.5" />
    </>
  ),
  trash: <path d="M4.5 7h15M9.5 7V4.5h5V7M6.5 7l.8 12.5h9.4L17.5 7M10 10.5v6M14 10.5v6" />,
  'chevron-down': <path d="m6.5 9.5 5.5 5.5 5.5-5.5" />,
  sessions: (
    <>
      <rect x="3.6" y="4.4" width="16.8" height="12.6" rx="1.6" />
      <path d="m7.2 9 2.4 2-2.4 2M11.6 13h4.4M7.5 20.4h9" />
    </>
  ),
  download: <path d="M12 4.4v10.8M8.2 11.6l3.8 3.8 3.8-3.8M5 19.2h14" />,
  pause: <path d="M9 5v14M15 5v14" />,
  play: <path d="M8 5.2 18.4 12 8 18.8Z" />,
  refresh: <path d="M19.2 12a7.2 7.2 0 1 1-2.1-5.1M19.4 4.6v4.4h-4.4" />,
  copy: (
    <>
      <rect x="8.4" y="8.4" width="11" height="11" rx="1.4" />
      <path d="M5.6 15.6H5a1.2 1.2 0 0 1-1.2-1.2V5a1.2 1.2 0 0 1 1.2-1.2h9.4A1.2 1.2 0 0 1 15.6 5v.6" />
    </>
  ),
  eye: (
    <>
      <path d="M2.8 12s3.3-6.4 9.2-6.4S21.2 12 21.2 12s-3.3 6.4-9.2 6.4S2.8 12 2.8 12Z" />
      <circle cx="12" cy="12" r="2.8" />
    </>
  ),
  warn: (
    <>
      <path d="M12 4.2 21 19.4H3Z" />
      <path d="M12 9.4v4.8M12 16.9h.01" />
    </>
  ),
  check: <path d="m5 12.6 4.6 4.6L19 7.6" />,
  clock: (
    <>
      <circle cx="12" cy="12" r="8.2" />
      <path d="M12 7.4V12l3.2 2" />
    </>
  ),
  lock: (
    <>
      <rect x="5" y="10.4" width="14" height="9.8" rx="1.6" />
      <path d="M8.2 10.4V7.8a3.8 3.8 0 0 1 7.6 0v2.6M12 14.4v2.4" />
    </>
  ),
  info: (
    <>
      <circle cx="12" cy="12" r="8.4" />
      <path d="M12 10.8v5.2M12 7.7h.01" />
    </>
  ),
  logout: (
    <>
      <path d="M9.5 4.5H6.4A1.9 1.9 0 0 0 4.5 6.4v11.2a1.9 1.9 0 0 0 1.9 1.9h3.1" />
      <path d="M10 12h9.5M16.2 8.6 19.6 12l-3.4 3.4" />
    </>
  ),
  chart: (
    <>
      <path d="M4 19V5M4 19h16" />
      <path d="m7.2 14.8 3.4-4 3 2.4 4.9-5.4" />
    </>
  ),
  dot: <circle cx="12" cy="12" r="2.4" />,
  'chevron-right': <path d="m9.5 6.5 5.5 5.5-5.5 5.5" />,
  // Terminal phase additions (appended; own inline SVG paths).
  keyboard: (
    <>
      <rect x="2.8" y="6.4" width="18.4" height="11.2" rx="1.8" />
      <path d="M6.2 9.8h.02M9.2 9.8h.02M12.2 9.8h.02M15.2 9.8h.02M17.8 9.8h.02M8 13.9h8" />
    </>
  ),
  'arrow-up': <path d="M12 19V5M6 11l6-6 6 6" />,
  'arrow-down': <path d="M12 5v14M6 13l6 6 6-6" />,
  search: (
    <>
      <circle cx="11" cy="11" r="6.4" />
      <path d="m15.8 15.8 4.2 4.2" />
    </>
  ),

  'folder-open': (
    <>
      <path d="M3.6 7.1a2 2 0 0 1 2-2h3.6l2.1 2.4h7.1a2 2 0 0 1 2 2v7.6a2 2 0 0 1-2 2H5.6a2 2 0 0 1-2-2Z" />
      <path d="M3.6 10.6h16.8" />
    </>
  ),
  'file-text': (
    <>
      <path d="M7 3.8h6.1L18 8.7v10.3a1.2 1.2 0 0 1-1.2 1.2H7.2A1.2 1.2 0 0 1 6 19V5a1.2 1.2 0 0 1 1-1.2Z" />
      <path d="M13 4v4.8h4.8M9 13h6M9 16h4" />
    </>
  ),
  archive: (
    <>
      <rect x="3.8" y="4.6" width="16.4" height="4.2" rx="1" />
      <path d="M5.4 8.8v8.6a1.6 1.6 0 0 0 1.6 1.6h10a1.6 1.6 0 0 0 1.6-1.6V8.8M10 12.4h4" />
    </>
  ),
  home: (
    <>
      <path d="m4 11 8-6.6 8 6.6" />
      <path d="M6.2 9.6v8.2a1.4 1.4 0 0 0 1.4 1.4h8.8a1.4 1.4 0 0 0 1.4-1.4V9.6M10 19.2v-4.8h4v4.8" />
    </>
  ),
  image: (
    <>
      <rect x="4" y="5" width="16" height="14" rx="1.6" />
      <circle cx="9" cy="10" r="1.4" />
      <path d="m5 17 4.6-4.2 3.2 2.8 2.6-2.2L20 17" />
    </>
  ),
  'more-horizontal': (
    <>
      <circle cx="6" cy="12" r="1.1" />
      <circle cx="12" cy="12" r="1.1" />
      <circle cx="18" cy="12" r="1.1" />
    </>
  ),
  sort: <path d="M8 5v14M8 19l-3-3M8 19l3-3M16 19V5M16 5l-3 3M16 5l3 3" />,
  'file-plus': (
    <>
      <path d="M7 3.8h6.1L18 8.7v10.3a1.2 1.2 0 0 1-1.2 1.2H7.2A1.2 1.2 0 0 1 6 19V5a1.2 1.2 0 0 1 1-1.2Z" />
      <path d="M13 4v4.8h4.8M12 11.6v5M9.5 14.1h5" />
    </>
  ),
  'corner-up-left': <path d="M9 6 4.5 10.5 9 15M4.5 10.5H14a5 5 0 0 1 5 5V19" />,
  // Quick connect (A15): a plug, matching the 1.7px stroke of the set.
  plug: (
    <>
      <path d="M9 3.8v4.4M15 3.8v4.4" />
      <path d="M6.2 8.2h11.6v3.1a5.8 5.8 0 0 1-11.6 0Z" />
      <path d="M12 17.1v3.2" />
    </>
  ),
} as const;

export type IconName = keyof typeof ICON_PATHS;

interface IconProps extends Omit<SVGProps<SVGSVGElement>, 'name'> {
  name: IconName;
  size?: number;
}

export function Icon({ name, size, className, ...props }: IconProps) {
  return (
    <svg
      className={['icon', className].filter(Boolean).join(' ')}
      viewBox="0 0 24 24"
      aria-hidden="true"
      focusable="false"
      width={size}
      height={size}
      {...props}
    >
      {ICON_PATHS[name]}
    </svg>
  );
}
