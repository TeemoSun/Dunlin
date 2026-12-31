import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { setCsrfToken, setUnauthorizedHandler } from './client';
import {
  openSftpDownload,
  openSftpZip,
  readResponseChunks,
  sftpDownloadUrl,
  sftpUploadUrl,
  sftpZipUrl,
  uploadSftpFile,
} from './sftp';

/** Minimal XMLHttpRequest stand-in that records the last request. */
class FakeXhr {
  static latest: FakeXhr | null = null;
  method = '';
  url = '';
  headers: Record<string, string> = {};
  withCredentials = false;
  body: unknown = undefined;
  aborted = false;
  responseText = '';
  status = 0;
  statusText = '';
  upload = {
    onprogress: null as ((event: ProgressEvent) => void) | null,
  };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;
  ontimeout: (() => void) | null = null;

  constructor() {
    FakeXhr.latest = this;
  }

  open(method: string, url: string): void {
    this.method = method;
    this.url = url;
  }
  setRequestHeader(name: string, value: string): void {
    this.headers[name] = value;
  }
  getResponseHeader(name: string): string | null {
    return this.headers[`response:${name}`] ?? null;
  }
  send(body: unknown): void {
    this.body = body;
  }
  abort(): void {
    this.aborted = true;
    this.onabort?.();
  }
  /** Test helper: simulates the server response. */
  respond(status: number, body: unknown, headers: Record<string, string> = {}): void {
    this.status = status;
    this.statusText = status >= 400 ? 'Error' : 'OK';
    this.responseText = typeof body === 'string' ? body : JSON.stringify(body);
    for (const [name, value] of Object.entries(headers)) {
      this.headers[`response:${name}`] = value;
    }
    this.onload?.();
  }
}

function installXhr(): void {
  vi.stubGlobal('XMLHttpRequest', FakeXhr as unknown as typeof XMLHttpRequest);
}

describe('SFTP stream URLs', () => {
  it('encodes special characters in the remote path', () => {
    const path = '/home/u/a b#c?d&e.txt';
    expect(sftpUploadUrl(7, path, false)).toBe(
      '/api/v1/sftp/hosts/7/upload?path=%2Fhome%2Fu%2Fa%20b%23c%3Fd%26e.txt',
    );
    expect(sftpUploadUrl(7, path, true)).toBe(
      '/api/v1/sftp/hosts/7/upload?path=%2Fhome%2Fu%2Fa%20b%23c%3Fd%26e.txt&overwrite=true',
    );
    expect(sftpDownloadUrl(7, path)).toBe(
      '/api/v1/sftp/hosts/7/download?path=%2Fhome%2Fu%2Fa%20b%23c%3Fd%26e.txt',
    );
    expect(sftpZipUrl(7)).toBe('/api/v1/sftp/hosts/7/download/zip');
  });
});

describe('uploadSftpFile (XHR)', () => {
  beforeEach(() => {
    setCsrfToken('csrf-token-123');
    installXhr();
  });
  afterEach(() => {
    setCsrfToken(null);
    FakeXhr.latest = null;
  });

  it('sends a raw octet-stream body with CSRF and observes upload progress', async () => {
    const file = new File(['hello world'], 'hello.txt', { type: 'text/plain' });
    const progress: Array<[number, number]> = [];
    const promise = uploadSftpFile(1, '/home/u/hello.txt', file, false, {
      onProgress: (loaded, total) => progress.push([loaded, total]),
    });

    const xhr = FakeXhr.latest!;
    expect(xhr.method).toBe('POST');
    expect(xhr.url).toBe('/api/v1/sftp/hosts/1/upload?path=%2Fhome%2Fu%2Fhello.txt');
    expect(xhr.body).toBe(file);
    expect(xhr.withCredentials).toBe(true);
    expect(xhr.headers['Content-Type']).toBe('application/octet-stream');
    expect(xhr.headers['X-CSRF-Token']).toBe('csrf-token-123');
    // It must not be multipart or JSON.
    expect(xhr.headers['Content-Type']).not.toContain('multipart');

    xhr.upload.onprogress?.({
      loaded: 5,
      total: 11,
      lengthComputable: true,
    } as ProgressEvent);
    expect(progress).toEqual([[5, 11]]);

    xhr.respond(201, {
      path: '/home/u/hello.txt',
      entry: {
        name: 'hello.txt',
        path: '/home/u/hello.txt',
        type: 'file',
        size: 11,
        mode: '0644',
        modified_at: '2026-03-01T12:00:00Z',
      },
      overwritten: false,
    });

    await expect(promise).resolves.toMatchObject({ overwritten: false });
  });

  it('omits the CSRF header when no token is known', () => {
    setCsrfToken(null);
    const file = new File(['x'], 'x.txt');
    void uploadSftpFile(1, '/x.txt', file, false);
    expect(FakeXhr.latest!.headers['X-CSRF-Token']).toBeUndefined();
  });

  it('parses an API error body into ApiError with the retry-after header', async () => {
    const file = new File(['x'], 'x.txt');
    const promise = uploadSftpFile(1, '/x.txt', file, true);
    FakeXhr.latest!.respond(
      429,
      { error: { code: 'too_many_sftp_requests', message: 'Busy.' } },
      { 'Retry-After': '1' },
    );
    await expect(promise).rejects.toMatchObject({
      code: 'too_many_sftp_requests',
      status: 429,
      retryAfter: 1,
    });
  });

  it('preserves file_exists and not_supported codes for the overwrite prompt', async () => {
    const file = new File(['x'], 'x.txt');

    const exists = uploadSftpFile(1, '/x.txt', file, false);
    FakeXhr.latest!.respond(409, { error: { code: 'file_exists', message: 'Exists.' } });
    await expect(exists).rejects.toMatchObject({ code: 'file_exists' });

    const unsupported = uploadSftpFile(1, '/x.txt', file, true);
    FakeXhr.latest!.respond(422, { error: { code: 'not_supported', message: 'No rename.' } });
    await expect(unsupported).rejects.toMatchObject({ code: 'not_supported' });
  });

  it('reports network failure as network_error', async () => {
    const promise = uploadSftpFile(1, '/x.txt', new File(['x'], 'x.txt'), false);
    FakeXhr.latest!.onerror?.();
    await expect(promise).rejects.toMatchObject({ code: 'network_error', status: 0 });
  });

  it('aborting the XHR rejects with AbortError', async () => {
    const controller = new AbortController();
    const promise = uploadSftpFile(1, '/x.txt', new File(['x'], 'x.txt'), false, {
      signal: controller.signal,
    });
    controller.abort();
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
    expect(FakeXhr.latest!.aborted).toBe(true);
  });

  it('notifies the session handler on 401', async () => {
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);
    const promise = uploadSftpFile(1, '/x.txt', new File(['x'], 'x.txt'), false);
    FakeXhr.latest!.respond(401, { error: { code: 'unauthenticated', message: 'No.' } });
    await expect(promise).rejects.toMatchObject({ code: 'unauthenticated' });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });
});

describe('streaming download and zip', () => {
  afterEach(() => {
    setCsrfToken(null);
    vi.unstubAllGlobals();
  });

  it('sends Range and If-Range for a resume request', async () => {
    const fetchMock = vi.fn(async () => new Response('abc', { status: 206 }));
    vi.stubGlobal('fetch', fetchMock);
    await openSftpDownload(2, '/home/u/a.txt', {
      rangeStart: 100,
      ifRange: '"etag-1"',
    });
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/sftp/hosts/2/download?path=%2Fhome%2Fu%2Fa.txt');
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('same-origin');
    expect(init.headers).toMatchObject({
      Range: 'bytes=100-',
      'If-Range': '"etag-1"',
    });
  });

  it('omits Range when starting from zero', async () => {
    const fetchMock = vi.fn(async () => new Response('abc', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await openSftpDownload(2, '/a.txt');
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(init.headers).not.toHaveProperty('Range');
  });

  it('maps a 416 invalid_range response to ApiError', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(JSON.stringify({ error: { code: 'invalid_range', message: 'Bad range.' } }), {
          status: 416,
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    );
    await expect(openSftpDownload(2, '/a.txt', { rangeStart: 50 })).rejects.toMatchObject({
      code: 'invalid_range',
      status: 416,
    });
  });

  it('maps a 429 with Retry-After', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(JSON.stringify({ error: { code: 'too_many_sftp_requests', message: 'Busy.' } }), {
          status: 429,
          headers: { 'Content-Type': 'application/json', 'Retry-After': '2' },
        }),
      ),
    );
    await expect(openSftpDownload(2, '/a.txt')).rejects.toMatchObject({
      code: 'too_many_sftp_requests',
      retryAfter: 2,
    });
  });

  it('sends the zip as JSON with CSRF and same-origin credentials', async () => {
    setCsrfToken('csrf-token-123');
    const fetchMock = vi.fn(async () => new Response('zip', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await openSftpZip(2, ['/a/one', '/a/two']);
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/sftp/hosts/2/download/zip');
    expect(init.method).toBe('POST');
    expect(init.credentials).toBe('same-origin');
    expect(init.headers).toMatchObject({
      'Content-Type': 'application/json',
      'X-CSRF-Token': 'csrf-token-123',
    });
    expect(JSON.parse(init.body as string)).toEqual({ paths: ['/a/one', '/a/two'] });
  });

  it('reports network failure on download as network_error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        throw new TypeError('fetch failed');
      }),
    );
    await expect(openSftpDownload(2, '/a.txt')).rejects.toMatchObject({ code: 'network_error' });
  });
});

describe('readResponseChunks', () => {
  it('reads chunks in order and reports the total', async () => {
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new Uint8Array([1, 2]));
        controller.enqueue(new Uint8Array([3]));
        controller.close();
      },
    });
    const chunks: number[] = [];
    await readResponseChunks(new Response(stream), (chunk) => chunks.push(...chunk));
    expect(chunks).toEqual([1, 2, 3]);
  });

  it('rejects with AbortError when the signal is aborted mid-stream', async () => {
    const controller = new AbortController();
    const stream = new ReadableStream<Uint8Array>({
      start(streamController) {
        streamController.enqueue(new Uint8Array([1]));
        // Never closes; the abort below ends the read.
      },
    });
    const promise = readResponseChunks(
      new Response(stream),
      () => controller.abort(),
      controller.signal,
    );
    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
  });

  it('rejects when the response has no readable body', async () => {
    const response = new Response('x');
    Object.defineProperty(response, 'body', { value: null });
    await expect(readResponseChunks(response, () => {})).rejects.toMatchObject({
      code: 'stream_unsupported',
    });
  });
});
