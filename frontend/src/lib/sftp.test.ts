import { describe, expect, it } from 'vitest';
import {
  baseName,
  filenameFromDisposition,
  formatBytes,
  formatMode,
  formatTransferRate,
  joinRemotePath,
  parentRemotePath,
  pathCrumbs,
  sortEntries,
  validateOctalMode,
  validateRemoteName,
  zipFileNameFor,
} from './sftp';
import {
  MAX_RANGE_RESETS,
  MAX_RETRIES_429,
  TRANSFER_CONCURRENCY,
  parseContentRangeTotal,
  percentOf,
  retryAfterSeconds,
  statusTone,
  summarizeQueue,
  type TransferItem,
} from './transferQueue';
import {
  filesFromDrop,
  filesFromRelativePaths,
  requiredDirectories,
} from './sftpUpload';
import type { SftpEntry } from '../api/types';

function entry(overrides: Partial<SftpEntry> = {}): SftpEntry {
  return {
    name: 'a.txt',
    path: '/home/u/a.txt',
    type: 'file',
    size: 10,
    mode: '0644',
    modified_at: '2026-03-01T12:00:00Z',
    ...overrides,
  };
}

describe('remote path helpers', () => {
  it('joins a directory and a name without doubling slashes', () => {
    expect(joinRemotePath('/home/u', 'notes.txt')).toBe('/home/u/notes.txt');
    expect(joinRemotePath('/home/u/', 'notes.txt')).toBe('/home/u/notes.txt');
    expect(joinRemotePath('/', 'etc')).toBe('/etc');
    expect(joinRemotePath('', 'x')).toBe('/x');
  });

  it('derives parent and base names', () => {
    expect(parentRemotePath('/home/u/a.txt')).toBe('/home/u');
    expect(parentRemotePath('/home')).toBe('/');
    expect(parentRemotePath('/')).toBe('/');
    expect(baseName('/home/u/a.txt')).toBe('a.txt');
    expect(baseName('/a.txt')).toBe('a.txt');
  });

  it('builds breadcrumbs from the host name and the absolute path', () => {
    expect(pathCrumbs('atlas', '/srv/backups')).toEqual([
      { path: '/', label: 'atlas' },
      { path: '/srv', label: 'srv' },
      { path: '/srv/backups', label: 'backups' },
    ]);
    expect(pathCrumbs('atlas', '/')).toEqual([{ path: '/', label: 'atlas' }]);
  });
});

describe('formatting', () => {
  it('formats byte counts with binary units and a dash for unknown sizes', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1023)).toBe('1023 B');
    expect(formatBytes(1024)).toBe('1 KB');
    expect(formatBytes(1024 * 1024)).toBe('1 MB');
    expect(formatBytes(2.4 * 1024 * 1024 * 1024)).toBe('2.4 GB');
    expect(formatBytes(null)).toBe('—');
    expect(formatBytes(undefined)).toBe('—');
  });

  it('formats transfer rates only when positive', () => {
    expect(formatTransferRate(0)).toBe('');
    expect(formatTransferRate(1024 * 1024)).toBe('1 MB/s');
  });

  it('renders the octal mode as a conventional permission string', () => {
    expect(formatMode('0644', 'file')).toBe('-rw-r--r--');
    expect(formatMode('0755', 'file')).toBe('-rwxr-xr-x');
    expect(formatMode('0755', 'directory')).toBe('drwxr-xr-x');
    expect(formatMode('0777', 'symlink')).toBe('lrwxrwxrwx');
    expect(formatMode('0640', 'other')).toBe('?rw-r-----');
    // A malformed value is shown as the API sent it, not guessed at.
    expect(formatMode('not-a-mode', 'file')).toBe('not-a-mode');
  });
});

describe('name and mode validation', () => {
  it('rejects empty names, separators and names above 255 bytes', () => {
    expect(validateRemoteName('')).toBe('empty');
    expect(validateRemoteName('a/b')).toBe('separator');
    expect(validateRemoteName('a\\b')).toBe('separator');
    expect(validateRemoteName('a'.repeat(255))).toBeNull();
    expect(validateRemoteName('a'.repeat(256))).toBe('too_long');
    // Multi-byte names count UTF-8 bytes, not code units.
    expect(validateRemoteName('é'.repeat(128))).toBe('too_long');
  });

  it('accepts only 3–4 octal digits in 0000–0777', () => {
    expect(validateOctalMode('755')).toBe(true);
    expect(validateOctalMode('0755')).toBe(true);
    expect(validateOctalMode('0000')).toBe(true);
    expect(validateOctalMode('0777')).toBe(true);
    expect(validateOctalMode('7777')).toBe(false);
    expect(validateOctalMode('0788')).toBe(false);
    expect(validateOctalMode('75')).toBe(false);
    expect(validateOctalMode('abc')).toBe(false);
  });
});

describe('sorting', () => {
  const entries = [
    entry({ name: 'b.txt', size: 20, modified_at: '2026-03-02T00:00:00Z' }),
    entry({ name: 'a.txt', size: 100, modified_at: '2026-03-01T00:00:00Z' }),
    entry({ name: 'Floder', size: 5, modified_at: '2026-03-03T00:00:00Z' }),
  ];

  it('sorts by name, size and modification in both directions', () => {
    expect(sortEntries(entries, 'name', 'asc').map((e) => e.name)).toEqual([
      'a.txt',
      'b.txt',
      'Floder',
    ]);
    expect(sortEntries(entries, 'size', 'asc').map((e) => e.name)).toEqual([
      'Floder',
      'b.txt',
      'a.txt',
    ]);
    expect(sortEntries(entries, 'modified', 'desc').map((e) => e.name)).toEqual([
      'Floder',
      'b.txt',
      'a.txt',
    ]);
  });

  it('is stable: equal keys keep the server order', () => {
    const ties = [
      entry({ name: 'first', size: 1, modified_at: '2026-01-01T00:00:00Z' }),
      entry({ name: 'second', size: 1, modified_at: '2026-01-01T00:00:00Z' }),
      entry({ name: 'third', size: 1, modified_at: '2026-01-01T00:00:00Z' }),
    ];
    expect(sortEntries(ties, 'size', 'asc').map((e) => e.name)).toEqual([
      'first',
      'second',
      'third',
    ]);
  });
});

describe('content-disposition and zip names', () => {
  it('reads plain and RFC 5987 filenames', () => {
    expect(filenameFromDisposition('attachment; filename="file.txt"')).toBe('file.txt');
    expect(filenameFromDisposition('attachment; filename=dunlin-files.zip')).toBe(
      'dunlin-files.zip',
    );
    expect(
      filenameFromDisposition("attachment; filename*=utf-8''na%C3%AFve%20file.txt"),
    ).toBe('naïve file.txt');
    expect(filenameFromDisposition('inline')).toBeNull();
    expect(filenameFromDisposition(null)).toBeNull();
  });

  it('derives the zip name from the selection', () => {
    expect(zipFileNameFor(['/a/dir'])).toBe('dir.zip');
    expect(zipFileNameFor(['/a/one', '/a/two'])).toBe('dunlin-files.zip');
  });
});

describe('transfer queue model', () => {
  const base: TransferItem = {
    id: 't1',
    kind: 'download',
    name: 'file.bin',
    remotePath: '/a/file.bin',
    directory: '',
    totalBytes: 100,
    transferredBytes: 40,
    status: 'active',
    resumable: true,
    etag: 'etag-1',
    overwrite: false,
    retryCount: 0,
    rate: 0,
  };

  it('summarizes statuses and computes percentages', () => {
    expect(
      summarizeQueue([
        base,
        { ...base, id: 't2', status: 'paused' },
        { ...base, id: 't3', status: 'failed' },
        { ...base, id: 't4', status: 'done' },
        { ...base, id: 't5', status: 'interrupted' },
        { ...base, id: 't6', status: 'queued' },
      ]),
    ).toEqual({ active: 1, queued: 1, paused: 1, failed: 1, interrupted: 1, done: 1 });
    expect(percentOf(base)).toBe(40);
    expect(percentOf({ ...base, totalBytes: 0 })).toBeNull();
    expect(percentOf({ ...base, transferredBytes: 200 })).toBe(100);
  });

  it('maps statuses to badge tones', () => {
    expect(statusTone('active')).toBe('success');
    expect(statusTone('paused')).toBe('warn');
    expect(statusTone('failed')).toBe('danger');
    expect(statusTone('interrupted')).toBe('warn');
    expect(statusTone('done')).toBe('success');
  });

  it('clamps retry waits between 1 and 60 seconds', () => {
    expect(retryAfterSeconds({ retryAfter: 0.2 })).toBe(1);
    expect(retryAfterSeconds({ retryAfter: 5 })).toBe(5);
    expect(retryAfterSeconds({ retryAfter: 300 })).toBe(60);
    expect(retryAfterSeconds(new Error('x'))).toBe(1);
    expect(MAX_RETRIES_429).toBeGreaterThan(0);
    expect(MAX_RANGE_RESETS).toBeGreaterThan(0);
    expect(TRANSFER_CONCURRENCY).toBeGreaterThan(1);
  });

  it('parses Content-Range totals and ignores wildcards', () => {
    expect(parseContentRangeTotal('bytes 100-199/1000')).toBe(1000);
    expect(parseContentRangeTotal('bytes 100-199/*')).toBeNull();
    expect(parseContentRangeTotal('bytes */1000')).toBeNull();
    expect(parseContentRangeTotal(null)).toBeNull();
  });
});

describe('folder upload planning', () => {
  it('keeps the folder name as the first remote directory', () => {
    const file = new File(['hello'], 'notes.txt', { type: 'text/plain' });
    const withPath = Object.defineProperty(file, 'webkitRelativePath', {
      value: 'restore/sub/notes.txt',
    });
    const uploads = filesFromRelativePaths([withPath]);
    expect(uploads[0]?.name).toBe('restore/sub/notes.txt');
    expect(uploads[0]?.relativeDirs).toEqual(['restore', 'sub']);
    expect(requiredDirectories(uploads)).toEqual([['restore'], ['restore', 'sub']]);
  });

  it('creates each directory once, shallowest first', () => {
    const a = new File(['a'], 'a.txt');
    const b = new File(['b'], 'b.txt');
    Object.defineProperty(a, 'webkitRelativePath', { value: 'dir/one/a.txt' });
    Object.defineProperty(b, 'webkitRelativePath', { value: 'dir/two/b.txt' });
    expect(requiredDirectories(filesFromRelativePaths([a, b]))).toEqual([
      ['dir'],
      ['dir', 'one'],
      ['dir', 'two'],
    ]);
  });
});

describe('drag-and-drop enumeration', () => {
  function dataTransferWith(entries: unknown[]): DataTransfer {
    return {
      items: entries.map((entry) => ({
        kind: 'file',
        webkitGetAsEntry: () => entry,
      })),
      files: [],
    } as unknown as DataTransfer;
  }

  it('returns null when the entry API is unavailable so the caller can fall back', async () => {
    const transfer = { items: [{ kind: 'file' }], files: [] } as unknown as DataTransfer;
    expect(await filesFromDrop(transfer)).toBeNull();
    const empty = { items: [], files: [] } as unknown as DataTransfer;
    expect(await filesFromDrop(empty)).toBeNull();
  });

  it('walks a dropped directory recursively and keeps the folder path', async () => {
    const file = (name: string) => new File([name], name);
    const fileEntry = (name: string) => ({
      isFile: true,
      isDirectory: false,
      name,
      file: (ok: (f: File) => void) => ok(file(name)),
    });
    let read = 0;
    const dirEntry = {
      isFile: false,
      isDirectory: true,
      name: 'restore',
      createReader: () => ({
        readEntries: (ok: (entries: unknown[]) => void) => {
          read += 1;
          // The entry API returns batches; the second call must be empty.
          ok(read === 1 ? [fileEntry('readme.md')] : []);
        },
      }),
    };
    const uploads = await filesFromDrop(dataTransferWith([dirEntry]));
    expect(uploads).toHaveLength(1);
    expect(uploads![0]!.name).toBe('restore/readme.md');
    expect(uploads![0]!.relativeDirs).toEqual(['restore']);
    expect(requiredDirectories(uploads!)).toEqual([['restore']]);
  });

  it('accepts a dropped plain file at the top level', async () => {
    const file = new File(['x'], 'note.txt');
    const uploads = await filesFromDrop(
      dataTransferWith([
        {
          isFile: true,
          isDirectory: false,
          name: 'note.txt',
          file: (ok: (f: File) => void) => ok(file),
        },
      ]),
    );
    expect(uploads).toHaveLength(1);
    expect(uploads![0]!.name).toBe('note.txt');
    expect(uploads![0]!.relativeDirs).toEqual([]);
  });
});
