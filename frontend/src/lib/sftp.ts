/**
 * Pure helpers for the Files (SFTP) view. Path handling here is only string
 * arithmetic over the remote POSIX paths returned by the API — Dunlin never
 * maps these paths onto the local filesystem, and the server stays the
 * authority on whether a path exists or is allowed.
 */

import type { SftpEntry } from '../api/types';

/**
 * Joins a remote directory and a single name. A trailing `/` on the directory
 * is collapsed; the root directory yields `/name`. The name is not validated
 * here — the API rejects names containing `/` or `\`.
 */
export function joinRemotePath(directory: string, name: string): string {
  if (directory === '' || directory === '/') return `/${name}`;
  const base = directory.endsWith('/') ? directory.slice(0, -1) : directory;
  return `${base}/${name}`;
}

/** The parent of a remote path; `/` stays `/`. Used only for display hints. */
export function parentRemotePath(path: string): string {
  if (path === '' || path === '/') return '/';
  const trimmed = path.endsWith('/') ? path.slice(0, -1) : path;
  const index = trimmed.lastIndexOf('/');
  if (index <= 0) return '/';
  return trimmed.slice(0, index);
}

/** The last component of a remote path. */
export function baseName(path: string): string {
  const trimmed = path.endsWith('/') && path.length > 1 ? path.slice(0, -1) : path;
  const index = trimmed.lastIndexOf('/');
  return index >= 0 ? trimmed.slice(index + 1) : trimmed;
}

export interface Crumb {
  /** Remote path for this crumb; the root crumb is `/`. */
  path: string;
  label: string;
}

/**
 * Builds breadcrumbs from the host name and the absolute remote path:
 * `host / srv / backups`. `/` itself produces only the host crumb. Labels are
 * the path segments exactly as the server returned them.
 */
export function pathCrumbs(hostName: string, path: string): Crumb[] {
  const crumbs: Crumb[] = [{ path: '/', label: hostName }];
  if (path === '' || path === '/') return crumbs;
  const segments = path.split('/').filter(Boolean);
  let current = '';
  for (const segment of segments) {
    current = `${current}/${segment}`;
    crumbs.push({ path: current, label: segment });
  }
  return crumbs;
}

/**
 * Formats a byte count for the file table. Binary units (1024), matching the
 * API's byte figures; directories are rendered by the caller as an em dash.
 */
export function formatBytes(bytes: number | null | undefined): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) {
    return '—';
  }
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB', 'TB', 'PB'];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  // One decimal below 10, whole numbers above — stable column widths.
  const digits = value >= 10 || Number.isInteger(value) ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

export function formatTransferRate(bytesPerSecond: number | null | undefined): string {
  if (!bytesPerSecond || !Number.isFinite(bytesPerSecond) || bytesPerSecond <= 0) {
    return '';
  }
  return `${formatBytes(bytesPerSecond)}/s`;
}

/**
 * Formats a file modification time. The table shows a compact `Mon DD HH:mm`
 * (with the year when it differs from the current year); the details pane
 * shows the full date and time. Values are rendered as the server sent them,
 * never paraphrased into a fake “x minutes ago”.
 */
export function formatFileTime(iso: string, lang: 'en' | 'zh', now = new Date()): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const locale = lang === 'zh' ? 'zh-CN' : 'en-US';
  const sameYear = date.getFullYear() === now.getFullYear();
  return new Intl.DateTimeFormat(locale, {
    month: 'short',
    day: 'numeric',
    ...(sameYear ? {} : { year: 'numeric' }),
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date);
}

export function formatFileTimeLong(iso: string, lang: 'en' | 'zh'): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(lang === 'zh' ? 'zh-CN' : 'en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date);
}

/**
 * Renders the API's `mode` (four-digit octal permission string) as a
 * conventional `-rw-r--r--` display in the details pane. The leading type
 * character reflects the entry type; setuid/setgid/sticky are not part of the
 * API, so no `s`/`t` characters are produced.
 */
export function formatMode(mode: string, type: SftpEntry['type']): string {
  const prefix =
    type === 'directory' ? 'd' : type === 'symlink' ? 'l' : type === 'other' ? '?' : '-';
  const digits = mode.replace(/^0+/, '').padStart(3, '0').slice(-3);
  if (!/^[0-7]{3}$/.test(digits)) return mode;
  const bits = Number.parseInt(digits, 8);
  const triplet = (shift: number) => {
    const value = (bits >> shift) & 7;
    return `${value & 4 ? 'r' : '-'}${value & 2 ? 'w' : '-'}${value & 1 ? 'x' : '-'}`;
  };
  return `${prefix}${triplet(6)}${triplet(3)}${triplet(0)}`;
}

export type FileSortKey = 'name' | 'size' | 'modified';
export type SortDirection = 'asc' | 'desc';

/**
 * Stable column sorting. The API already returns entries sorted by name; this
 * sort is stable (`Array.prototype.sort` is stable in ES2019+) so equal keys
 * keep that server order. Directories are not special-cased — the API's name
 * order is preserved by identity when `key` is `name` and direction asc.
 */
export function sortEntries(
  entries: SftpEntry[],
  key: FileSortKey,
  direction: SortDirection,
): SftpEntry[] {
  const sorted = [...entries];
  const factor = direction === 'asc' ? 1 : -1;
  sorted.sort((a, b) => {
    if (key === 'name') {
      return factor * a.name.localeCompare(b.name);
    }
    if (key === 'size') {
      return factor * (a.size - b.size) || a.name.localeCompare(b.name);
    }
    const aTime = Date.parse(a.modified_at);
    const bTime = Date.parse(b.modified_at);
    return factor * (aTime - bTime) || a.name.localeCompare(b.name);
  });
  return sorted;
}

/** A single path segment (name) must not contain separators or be empty. */
export function validateRemoteName(name: string): 'empty' | 'separator' | 'too_long' | null {
  if (name.length === 0) return 'empty';
  if (name.includes('/') || name.includes('\\')) return 'separator';
  // The API limit is 255 bytes; count UTF-8 bytes rather than code units.
  if (new TextEncoder().encode(name).length > 255) return 'too_long';
  return null;
}

/** A 3–4 digit octal mode in the 0000–0777 range, as the API accepts it. */
export function validateOctalMode(mode: string): boolean {
  return /^[0-7]{3,4}$/.test(mode) && Number.parseInt(mode, 8) <= 0o777;
}

/** True for an entry the file-only actions (download, preview) apply to. */
export function isDownloadable(entry: SftpEntry): boolean {
  return entry.type !== 'directory';
}

export function isDirectory(entry: SftpEntry): boolean {
  return entry.type === 'directory';
}

/**
 * Extracts a filename from a `Content-Disposition` header as `mime.FormatMediaType`
 * emits it. Supports the plain `filename=` form and the RFC 5987
 * `filename*=utf-8''` form; returns `null` when neither is present so the
 * caller can fall back to a name derived from the path.
 */
export function filenameFromDisposition(header: string | null | undefined): string | null {
  if (!header) return null;
  const extended = /filename\*\s*=\s*([^;]+)/i.exec(header);
  if (extended) {
    const value = extended[1].trim().replace(/^"|"$/g, '');
    const match = /^([^']*)'[^']*'(.*)$/.exec(value);
    const encoded = match ? match[2] : value;
    try {
      return decodeURIComponent(encoded);
    } catch {
      return encoded;
    }
  }
  const plain = /filename\s*=\s*("([^"]*)"|([^;]+))/i.exec(header);
  if (!plain) return null;
  return (plain[2] ?? plain[3] ?? '').trim() || null;
}

/** The zip filename the API uses for a selection: `<name>.zip` for one path. */
export function zipFileNameFor(paths: string[]): string {
  if (paths.length === 1) {
    const name = baseName(paths[0]) || 'dunlin-files';
    return `${name}.zip`;
  }
  return 'dunlin-files.zip';
}
