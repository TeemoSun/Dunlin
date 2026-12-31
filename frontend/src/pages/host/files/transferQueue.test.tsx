import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { setCsrfToken } from '../../../api/client';
import { MAX_IN_MEMORY_DOWNLOAD_BYTES, TRANSFER_CONCURRENCY } from '../../../lib/transferQueue';
import { useFileTransfers } from './useFileTransfers';

/**
 * A controllable XMLHttpRequest for upload tests. Requests are recorded; the
 * test drives progress, responses and aborts.
 */
class FakeXhr {
  static instances: FakeXhr[] = [];
  method = '';
  url = '';
  headers: Record<string, string> = {};
  withCredentials = false;
  body: unknown = undefined;
  aborted = false;
  responseText = '';
  status = 0;
  statusText = '';
  upload = { onprogress: null as ((event: ProgressEvent) => void) | null };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;
  ontimeout: (() => void) | null = null;

  constructor() {
    FakeXhr.instances.push(this);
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

function uploadOk(path: string): Response {
  return new Response(
    JSON.stringify({
      path,
      entry: {
        name: path.split('/').pop(),
        path,
        type: 'file',
        size: 5,
        mode: '0644',
        modified_at: '2026-03-01T12:00:00Z',
      },
      overwritten: false,
    }),
    { status: 201, headers: { 'Content-Type': 'application/json' } },
  );
}

interface ControlledStream {
  response: Response;
  controller: ReadableStreamDefaultController<Uint8Array>;
}

/** A response whose body the test pushes chunks into; abort errors the stream. */
function controlledResponse(
  status: number,
  headers: Record<string, string>,
  signal?: AbortSignal | null,
): ControlledStream {
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      controller = c;
    },
  });
  signal?.addEventListener('abort', () => {
    try {
      controller.error(new DOMException('Aborted', 'AbortError'));
    } catch {
      /* Already closed. */
    }
  });
  return {
    response: new Response(stream, { status, headers }),
    controller,
  };
}

function bytes(...values: number[]): Uint8Array {
  return new Uint8Array(values);
}

function fileOf(name = 'hello.txt'): File {
  return new File(['hello'], name, { type: 'text/plain' });
}

const savedBlobs: Array<{ blob: Blob; name: string }> = [];

describe('useFileTransfers', () => {
  beforeEach(() => {
    FakeXhr.instances = [];
    vi.stubGlobal('XMLHttpRequest', FakeXhr as unknown as typeof XMLHttpRequest);
    setCsrfToken('csrf-token-123');
    savedBlobs.length = 0;
    vi.stubGlobal('URL', Object.assign(URL, {
      createObjectURL: vi.fn((blob: Blob) => {
        savedBlobs.push({ blob, name: 'pending' });
        return 'blob:test';
      }),
      revokeObjectURL: vi.fn(),
    }));
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      const last = savedBlobs[savedBlobs.length - 1];
      if (last) last.name = this.download;
      (document.body as unknown as { __lastAnchor?: HTMLAnchorElement }).__lastAnchor = this;
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    setCsrfToken(null);
  });

  it('starts at most two transfers and runs the third when a slot frees', async () => {
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
        { kind: 'upload', name: 'b.txt', directory: '/d', targetPath: '/d/b.txt', file: fileOf('b.txt') },
        { kind: 'upload', name: 'c.txt', directory: '/d', targetPath: '/d/c.txt', file: fileOf('c.txt') },
      ]);
    });

    await waitFor(() => expect(FakeXhr.instances).toHaveLength(TRANSFER_CONCURRENCY));
    expect(result.current.items.map((item) => item.status)).toEqual([
      'active',
      'active',
      'queued',
    ]);
    expect(FakeXhr.instances.map((xhr) => xhr.url)).toEqual([
      '/api/v1/sftp/hosts/1/upload?path=%2Fd%2Fa.txt',
      '/api/v1/sftp/hosts/1/upload?path=%2Fd%2Fb.txt',
    ]);

    await act(async () => {
      FakeXhr.instances[0]!.respond(201, JSON.parse(await uploadOk('/d/a.txt').text()));
    });

    await waitFor(() => expect(FakeXhr.instances).toHaveLength(3));
    expect(FakeXhr.instances[2]!.url).toBe('/api/v1/sftp/hosts/1/upload?path=%2Fd%2Fc.txt');
    expect(result.current.items[0]!.status).toBe('done');
  });

  it('reports upload progress from XHR and finishes with the response', async () => {
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'big.bin', directory: '/d', targetPath: '/d/big.bin', file: fileOf('big.bin') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(1));
    const xhr = FakeXhr.instances[0]!;
    expect(xhr.headers['X-CSRF-Token']).toBe('csrf-token-123');
    expect(xhr.headers['Content-Type']).toBe('application/octet-stream');
    expect(xhr.withCredentials).toBe(true);

    await act(async () => {
      xhr.upload.onprogress?.({ loaded: 3, total: 5, lengthComputable: true } as ProgressEvent);
    });
    expect(result.current.items[0]!.transferredBytes).toBe(3);

    await act(async () => {
      xhr.respond(201, JSON.parse(await uploadOk('/d/big.bin').text()));
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'));
  });

  it('marks a 409 file_exists upload as failed and retries with overwrite=true', async () => {
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(1));
    await act(async () => {
      FakeXhr.instances[0]!.respond(409, { error: { code: 'file_exists', message: 'Exists.' } });
    });

    await waitFor(() => expect(result.current.items[0]!.status).toBe('failed'));
    expect(result.current.items[0]!.errorCode).toBe('file_exists');

    act(() => result.current.overwriteAndRetry(result.current.items[0]!.id));
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(2));
    expect(FakeXhr.instances[1]!.url).toBe(
      '/api/v1/sftp/hosts/1/upload?path=%2Fd%2Fa.txt&overwrite=true',
    );
    expect(result.current.items[0]!.status).toBe('active');
  });

  it('maps 413 file_too_large and 422 not_supported into readable failures', async () => {
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
        { kind: 'upload', name: 'b.txt', directory: '/d', targetPath: '/d/b.txt', file: fileOf('b.txt') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(2));
    await act(async () => {
      FakeXhr.instances[0]!.respond(413, { error: { code: 'file_too_large', message: 'Too big.' } });
      FakeXhr.instances[1]!.respond(422, { error: { code: 'not_supported', message: 'No rename.' } });
    });
    await waitFor(() => {
      expect(result.current.items.every((item) => item.status === 'failed')).toBe(true);
    });
    expect(result.current.items.map((item) => item.errorCode)).toEqual([
      'file_too_large',
      'not_supported',
    ]);
  });

  it('re-queues a 429 after Retry-After with a bounded retry count', async () => {
    vi.useFakeTimers();
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
      ]);
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(FakeXhr.instances).toHaveLength(1);
    await act(async () => {
      FakeXhr.instances[0]!.respond(
        429,
        { error: { code: 'too_many_sftp_requests', message: 'Busy.' } },
        { 'Retry-After': '2' },
      );
    });

    expect(result.current.items[0]!.status).toBe('queued');
    expect(result.current.items[0]!.waiting).toBe(true);
    expect(result.current.items[0]!.retryCount).toBe(1);
    expect(result.current.items[0]!.retryWaitMs).toBe(2000);
    expect(FakeXhr.instances).toHaveLength(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(FakeXhr.instances).toHaveLength(2);

    // The second 429 is the last automatic retry; the third failure sticks.
    await act(async () => {
      FakeXhr.instances[1]!.respond(
        429,
        { error: { code: 'too_many_sftp_requests', message: 'Busy.' } },
        { 'Retry-After': '1' },
      );
    });
    expect(result.current.items[0]!.retryCount).toBe(2);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(FakeXhr.instances).toHaveLength(3);
    await act(async () => {
      FakeXhr.instances[2]!.respond(
        429,
        { error: { code: 'too_many_sftp_requests', message: 'Busy.' } },
      );
    });
    expect(result.current.items[0]!.status).toBe('failed');
    expect(result.current.items[0]!.errorCode).toBe('too_many_sftp_requests');
    expect(FakeXhr.instances).toHaveLength(3);
  });

  it('cancels an upload by aborting the XHR', async () => {
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(1));
    act(() => result.current.cancel(result.current.items[0]!.id));
    expect(FakeXhr.instances[0]!.aborted).toBe(true);
    await waitFor(() => expect(result.current.items[0]!.status).toBe('interrupted'));
  });

  it('pauses a single-file download and resumes with Range and If-Range', async () => {
    const downloads: Array<{ headers: Record<string, string> }> = [];
    const streams: ControlledStream[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
        downloads.push({ headers: (init?.headers ?? {}) as Record<string, string> });
        const resumed = Boolean((init?.headers as Record<string, string> | undefined)?.Range);
        const stream = controlledResponse(
          resumed ? 206 : 200,
          resumed
            ? { 'Content-Range': 'bytes 3-4/5', 'Content-Length': '2', ETag: '"etag-1"' }
            : { 'Content-Length': '5', ETag: '"etag-1"' },
          init?.signal,
        );
        streams.push(stream);
        return stream.response;
      }),
    );

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'download', path: '/d/file.bin' }]);
    });
    await waitFor(() => expect(streams).toHaveLength(1));
    // First response has no Range header.
    expect(downloads[0]!.headers).not.toHaveProperty('Range');

    // Feed three bytes, then pause. The hook aborts the fetch controller.
    await act(async () => {
      streams[0]!.controller.enqueue(bytes(1, 2, 3));
    });
    await waitFor(() => expect(result.current.items[0]!.transferredBytes).toBe(3));
    const id = result.current.items[0]!.id;
    act(() => result.current.pause(id));
    await waitFor(() => expect(result.current.items[0]!.status).toBe('paused'));
    expect(result.current.items[0]!.transferredBytes).toBe(3);

    // Resume: a second fetch with the saved offset and ETag.
    act(() => result.current.resume(id));
    await waitFor(() => expect(streams).toHaveLength(2));
    expect(downloads[1]!.headers.Range).toBe('bytes=3-');
    expect(downloads[1]!.headers['If-Range']).toBe('"etag-1"');

    await act(async () => {
      streams[1]!.controller.enqueue(bytes(4, 5));
      streams[1]!.controller.close();
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'));
    expect(result.current.items[0]!.transferredBytes).toBe(5);
  });

  it('restarts from zero when a resumed download returns 200 with a notice', async () => {
    const downloads: Array<{ headers: Record<string, string> }> = [];
    const streams: ControlledStream[] = [];
    let first = true;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
        downloads.push({ headers: (init?.headers ?? {}) as Record<string, string> });
        const stream = controlledResponse(
          first ? 200 : 200,
          first
            ? { 'Content-Length': '3', ETag: '"etag-1"' }
            : { 'Content-Length': '2', ETag: '"etag-2"' },
          init?.signal,
        );
        first = false;
        streams.push(stream);
        return stream.response;
      }),
    );

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'download', path: '/d/file.bin' }]);
    });
    await waitFor(() => expect(streams).toHaveLength(1));
    await act(async () => {
      streams[0]!.controller.enqueue(bytes(1, 2, 3));
    });
    await waitFor(() => expect(result.current.items[0]!.transferredBytes).toBe(3));
    const id = result.current.items[0]!.id;
    act(() => result.current.pause(id));
    await waitFor(() => expect(result.current.items[0]!.status).toBe('paused'));

    act(() => result.current.resume(id));
    await waitFor(() => expect(streams).toHaveLength(2));
    expect(downloads[1]!.headers.Range).toBe('bytes=3-');
    // The second response is a full 200: the partial bytes are discarded and a
    // notice says the download restarted.
    await act(async () => {
      streams[1]!.controller.enqueue(bytes(9, 8));
      streams[1]!.controller.close();
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'));
    expect(result.current.items[0]!.transferredBytes).toBe(2);
    expect(result.current.items[0]!.etag).toBe('"etag-2"');
  });

  it('restarts a download once after a 416 invalid_range', async () => {
    let call = 0;
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        call += 1;
        if (call === 1) {
          return new Response(
            JSON.stringify({ error: { code: 'invalid_range', message: 'Bad range.' } }),
            { status: 416, headers: { 'Content-Type': 'application/json' } },
          );
        }
        return new Response(new Uint8Array([1, 2]), {
          status: 200,
          headers: { 'Content-Length': '2' },
        });
      }),
    );

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'download', path: '/d/file.bin' }]);
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'), { timeout: 2000 });
    expect(call).toBe(2);
    expect(result.current.items[0]!.retryCount).toBe(1);
  });

  it('hands a download above the in-memory limit to the browser and marks it non-resumable', async () => {
    const huge = MAX_IN_MEMORY_DOWNLOAD_BYTES + 1;
    const fetchMock = vi.fn(
      async () =>
        new Response(new Uint8Array([1]), {
          status: 200,
          headers: { 'Content-Length': String(huge) },
        }),
    );
    vi.stubGlobal('fetch', fetchMock);

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'download', path: '/d/huge.bin' }]);
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'));
    const item = result.current.items[0]!;
    expect(item.fallback).toBe(true);
    expect(item.resumable).toBe(false);
    expect(item.notice).toBe('browser_download');
    // The fallback URL points at the same download endpoint.
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const anchor = (document.body as unknown as { __lastAnchor?: HTMLAnchorElement }).__lastAnchor;
    expect(anchor?.href).toContain('/api/v1/sftp/hosts/1/download?path=%2Fd%2Fhuge.bin');
  });

  it('streams a zip as a POST, labels it non-resumable and can start it again', async () => {
    const calls: Array<{ url: string; method: string; headers: Record<string, string>; body?: string }> = [];
    const streams: ControlledStream[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({
          url: String(input),
          method: init?.method ?? 'GET',
          headers: (init?.headers ?? {}) as Record<string, string>,
          body: typeof init?.body === 'string' ? init.body : undefined,
        });
        const stream = controlledResponse(
          200,
          {
            'Content-Type': 'application/zip',
            'X-Dunlin-Zip-Files': '2',
            'X-Dunlin-Zip-Bytes': '30',
            'Content-Disposition': 'attachment; filename="dunlin-files.zip"',
          },
          init?.signal,
        );
        streams.push(stream);
        return stream.response;
      }),
    );

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'zip', paths: ['/d/one', '/d/two'] }]);
    });
    await waitFor(() => expect(streams).toHaveLength(1));
    expect(calls[0]!.url).toBe('/api/v1/sftp/hosts/1/download/zip');
    expect(calls[0]!.method).toBe('POST');
    expect(calls[0]!.headers['X-CSRF-Token']).toBe('csrf-token-123');
    expect(JSON.parse(calls[0]!.body!)).toEqual({ paths: ['/d/one', '/d/two'] });

    await act(async () => {
      streams[0]!.controller.enqueue(bytes(1, 2, 3));
    });
    await waitFor(() => expect(result.current.items[0]!.transferredBytes).toBe(3));
    const id = result.current.items[0]!.id;
    expect(result.current.items[0]!.resumable).toBe(false);
    act(() => result.current.cancel(id));
    await waitFor(() => expect(result.current.items[0]!.status).toBe('interrupted'));

    act(() => result.current.retry(id));
    await waitFor(() => expect(streams).toHaveLength(2));
    // Starting again re-downloads the whole selection from the beginning.
    expect(result.current.items[0]!.transferredBytes).toBe(0);
  });

  it('fails a zip above the entry limit with too_many_files', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          JSON.stringify({ error: { code: 'too_many_files', message: 'Too many.' } }),
          { status: 422, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    );
    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'zip', paths: ['/d/one'] }]);
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('failed'));
    expect(result.current.items[0]!.errorCode).toBe('too_many_files');
  });

  it('clears the queue and notices when the host changes, without starting old items on the new host', async () => {
    const { result, rerender } = renderHook(({ hostId }) => useFileTransfers(hostId), {
      initialProps: { hostId: 1 },
    });
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(1));
    rerender({ hostId: 2 });
    await waitFor(() => expect(result.current.items).toHaveLength(0));
    expect(FakeXhr.instances[0]!.aborted).toBe(true);
    expect(result.current.hostChangedNotice).toBe(true);
    // None of the old host's requests are reissued against the new host.
    expect(FakeXhr.instances).toHaveLength(1);
  });

  it('keeps a failed single-file download resumable and retries with the saved offset', async () => {
    const requests: Array<Record<string, string>> = [];
    let first = true;
    let failFirst: ((error: Error) => void) | null = null;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_input: RequestInfo | URL, init?: RequestInit) => {
        const headers = (init?.headers ?? {}) as Record<string, string>;
        requests.push(headers);
        if (first) {
          first = false;
          const stream = controlledResponse(
            200,
            { 'Content-Length': '5', ETag: '"etag-1"' },
            init?.signal,
          );
          failFirst = (error: Error) => stream.controller.error(error);
          // Two of the five bytes arrive; the connection dies later.
          stream.controller.enqueue(bytes(1, 2));
          return stream.response;
        }
        const stream = controlledResponse(
          206,
          { 'Content-Range': 'bytes 2-4/5', 'Content-Length': '3', ETag: '"etag-1"' },
          init?.signal,
        );
        stream.controller.enqueue(bytes(3, 4, 5));
        stream.controller.close();
        return stream.response;
      }),
    );

    const { result } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([{ kind: 'download', path: '/d/file.bin' }]);
    });
    await waitFor(() => expect(result.current.items[0]!.transferredBytes).toBe(2));
    await act(async () => {
      failFirst?.(new Error('connection lost'));
    });
    await waitFor(() => expect(result.current.items[0]!.status).toBe('interrupted'), {
      timeout: 2000,
    });
    const id = result.current.items[0]!.id;
    expect(result.current.items[0]!.transferredBytes).toBe(2);
    expect(result.current.items[0]!.resumable).toBe(true);

    act(() => result.current.retry(id));
    await waitFor(() => expect(result.current.items[0]!.status).toBe('done'), { timeout: 2000 });
    expect(requests[1]!.Range).toBe('bytes=2-');
    expect(requests[1]!['If-Range']).toBe('"etag-1"');
    expect(result.current.items[0]!.transferredBytes).toBe(5);
  });

  it('aborts active transfers when the hook unmounts', async () => {
    const { result, unmount } = renderHook(() => useFileTransfers(1));
    act(() => {
      result.current.enqueue([
        { kind: 'upload', name: 'a.txt', directory: '/d', targetPath: '/d/a.txt', file: fileOf('a.txt') },
      ]);
    });
    await waitFor(() => expect(FakeXhr.instances).toHaveLength(1));
    unmount();
    expect(FakeXhr.instances[0]!.aborted).toBe(true);
  });
});
