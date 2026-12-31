import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError } from '../../../api/client';
import {
  openSftpDownload,
  openSftpZip,
  readResponseChunks,
  sftpDownloadUrl,
  supportsStreamingDownload,
  uploadSftpFile,
} from '../../../api/sftp';
import { baseName } from '../../../lib/sftp';
import { handToBrowser, saveBlob } from '../../../lib/download';
import {
  MAX_IN_MEMORY_DOWNLOAD_BYTES,
  MAX_RANGE_RESETS,
  MAX_RETRIES_429,
  TRANSFER_CONCURRENCY,
  nextTransferId,
  parseContentRangeTotal,
  retryAfterSeconds,
  type TransferItem,
  type TransferStatus,
} from '../../../lib/transferQueue';

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError';
}

interface ActiveHandle {
  controller: AbortController;
  /** Set when the user pauses: the bytes stay and the item becomes `paused`. */
  paused: boolean;
  /** Set when the user cancels: the bytes are dropped. */
  canceled: boolean;
}

export interface EnqueueUpload {
  kind: 'upload';
  name: string;
  directory: string;
  targetPath: string;
  file: File;
}

export interface EnqueueDownload {
  kind: 'download';
  path: string;
}

export interface EnqueueZip {
  kind: 'zip';
  paths: string[];
}

export type EnqueueRequest = EnqueueUpload | EnqueueDownload | EnqueueZip;

/**
 * The client-driven transfer queue for the Files view (API.md §5C.8). It owns
 * the queue, starts at most `TRANSFER_CONCURRENCY` transfers at a time, and
 * applies the documented retry policy: a `429 too_many_sftp_requests` is
 * re-queued after `Retry-After` a bounded number of times, a `416 invalid_range`
 * restarts a single-file download from zero once, and every other failure
 * waits for a manual retry.
 *
 * Active requests are aborted when the view unmounts or the host changes, so
 * a transfer never keeps running invisibly after leaving Files. The queue is
 * not persisted; refreshing loses it.
 */
export function useFileTransfers(hostId: number) {
  const [items, setItems] = useState<TransferItem[]>([]);
  const [hostChangedNotice, setHostChangedNotice] = useState(false);
  const itemsRef = useRef<TransferItem[]>([]);
  const handles = useRef(new Map<string, ActiveHandle>());
  const timers = useRef(new Map<string, number>());
  const partials = useRef(new Map<string, Uint8Array[]>());
  const mounted = useRef(true);
  const hostIdRef = useRef(hostId);
  const previousHostRef = useRef(hostId);

  const commit = useCallback((next: TransferItem[]) => {
    itemsRef.current = next;
    if (mounted.current) setItems(next);
  }, []);

  const update = useCallback(
    (id: string, patch: Partial<TransferItem>) => {
      commit(itemsRef.current.map((item) => (item.id === id ? { ...item, ...patch } : item)));
    },
    [commit],
  );

  const abortAll = useCallback((keepQueue: boolean) => {
    for (const handle of handles.current.values()) {
      handle.canceled = true;
      try {
        handle.controller.abort();
      } catch {
        /* Already settled. */
      }
    }
    handles.current.clear();
    for (const timer of timers.current.values()) window.clearTimeout(timer);
    timers.current.clear();
    partials.current.clear();
    if (!keepQueue) commit([]);
  }, [commit]);

  // Abort everything when the view goes away so no request keeps running.
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      abortAll(true);
    };
  }, [abortAll]);

  // A host switch replaces the queue: the old host's transfers address the
  // old host and must not be retried against the new one. The initial mount is
  // not a switch.
  useEffect(() => {
    const previous = previousHostRef.current;
    if (previous === hostId) return;
    previousHostRef.current = hostId;
    hostIdRef.current = hostId;
    abortAll(false);
    setHostChangedNotice(true);
  }, [abortAll, hostId]);

  const schedule = useCallback(() => {
    if (!mounted.current) return;
    const current = itemsRef.current;
    let free = TRANSFER_CONCURRENCY - current.filter((item) => item.status === 'active').length;
    if (free <= 0) return;
    for (const item of current) {
      if (free <= 0) break;
      if (item.status !== 'queued' || item.waiting) continue;
      free -= 1;
      // Mark active before launching so a second schedule tick cannot start
      // the same item twice; the runners read the item from the ref.
      update(item.id, { status: 'active', rate: 0 });
      if (item.kind === 'upload') void runUploadRef.current(item.id);
      else if (item.kind === 'download') void runDownloadRef.current(item.id);
      else void runZipRef.current(item.id);
    }
  }, [update]);

  // The runners are defined below; the scheduler reaches them through refs so
  // there is no circular useCallback dependency.
  const runUploadRef = useRef<(id: string) => Promise<void>>(async () => {});
  const runDownloadRef = useRef<(id: string) => Promise<void>>(async () => {});
  const runZipRef = useRef<(id: string) => Promise<void>>(async () => {});

  const handleFailure = useCallback(
    async (id: string, error: unknown, handle: ActiveHandle | null) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item) return;
      if (isAbortError(error)) {
        if (handle?.paused) {
          update(id, { status: 'paused', rate: 0 });
        } else {
          update(id, {
            status: 'interrupted',
            rate: 0,
            notice: handle?.canceled ? 'canceled' : undefined,
          });
        }
        return;
      }
      const apiError = error instanceof ApiError ? error : null;
      const code = apiError?.code ?? 'network_error';

      if (code === 'too_many_sftp_requests' && item.retryCount < MAX_RETRIES_429) {
        const seconds = retryAfterSeconds(error);
        update(id, {
          status: 'queued',
          waiting: true,
          retryCount: item.retryCount + 1,
          rate: 0,
          errorCode: undefined,
          errorMessage: undefined,
          notice: 'queue_busy',
          retryWaitMs: seconds * 1000,
        });
        const existing = timers.current.get(id);
        if (existing) window.clearTimeout(existing);
        const timer = window.setTimeout(() => {
          timers.current.delete(id);
          // Clearing `waiting` makes the scheduler pick the item up again.
          update(id, { waiting: false });
        }, seconds * 1000);
        timers.current.set(id, timer);
        return;
      }

      // Network loss and timeouts keep the item so it can be retried; they read
      // as `interrupted` rather than a hard failure.
      const soft =
        code === 'network_error' || code === 'sftp_timeout' || apiError === null;
      update(id, {
        status: soft ? 'interrupted' : 'failed',
        rate: 0,
        errorCode: code,
        errorMessage: apiError?.message ?? (error instanceof Error ? error.message : ''),
        waiting: false,
      });
    },
    [update],
  );

  const runUpload = useCallback(
    async (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item || !item.file) return;
      const controller = new AbortController();
      const handle: ActiveHandle = { controller, paused: false, canceled: false };
      handles.current.set(id, handle);
      try {
        const started = performance.now();
        await uploadSftpFile(hostIdRef.current, item.remotePath, item.file, item.overwrite, {
          signal: controller.signal,
          onProgress: (loaded, total) => {
            if (!mounted.current) return;
            const elapsed = Math.max(1, performance.now() - started) / 1000;
            update(id, {
              transferredBytes: loaded,
              totalBytes: total || item.totalBytes,
              rate: loaded / elapsed,
            });
          },
        });
        if (!mounted.current) return;
        // An overwrite upload can be larger than the entry recorded before;
        // the server's response is the final word on what was stored.
        update(id, {
          status: 'done',
          transferredBytes: item.totalBytes,
          notice: undefined,
          rate: 0,
          waiting: false,
        });
      } catch (error) {
        if (!mounted.current) return;
        await handleFailure(id, error, handle);
      } finally {
        if (handles.current.get(id) === handle) handles.current.delete(id);
      }
    },
    [handleFailure, update],
  );

  const runDownload = useCallback(
    async (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item) return;

      // Browsers without a readable response stream (or files above the
      // in-memory limit) hand the URL to the browser's own downloader. That
      // path cannot show progress, pause or resume, and it is labelled as such.
      if (!supportsStreamingDownload()) {
        const handed = handToBrowser(sftpDownloadUrl(hostIdRef.current, item.remotePath), item.name);
        update(id, {
          status: handed ? 'done' : 'failed',
          fallback: true,
          resumable: false,
          transferredBytes: 0,
          totalBytes: 0,
          rate: 0,
          notice: handed ? 'browser_download' : 'save_failed',
          errorCode: handed ? undefined : 'save_failed',
          errorMessage: handed ? undefined : 'The browser could not start the download.',
        });
        return;
      }

      const controller = new AbortController();
      const handle: ActiveHandle = { controller, paused: false, canceled: false };
      handles.current.set(id, handle);
      const overLimit = { current: false };
      const offset = item.transferredBytes;
      // A range request is only safe with the ETag from the first response.
      const resuming = offset > 0 && Boolean(item.etag);
      if (offset > 0 && !item.etag) {
        partials.current.delete(id);
        update(id, { transferredBytes: 0 });
      }
      try {
        const response = await openSftpDownload(hostIdRef.current, item.remotePath, {
          signal: controller.signal,
          rangeStart: resuming ? offset : 0,
          ifRange: resuming ? item.etag : null,
        });

        let totalBytes = item.totalBytes;
        let etag = item.etag;
        let parts = resuming ? (partials.current.get(id) ?? []) : [];
        let received = resuming ? offset : 0;
        let notice: string | undefined;

        if (response.status === 206) {
          totalBytes = parseContentRangeTotal(response.headers.get('content-range')) ?? totalBytes;
        } else {
          // 200: the server ignored Range (file changed or If-Range did not
          // match, or this is the first request). Discard partial bytes.
          if (resuming) {
            parts = [];
            received = 0;
            notice = 'range_reset';
          }
          const length = Number(response.headers.get('content-length'));
          if (Number.isFinite(length) && length > 0) totalBytes = length;
          const responseTag = response.headers.get('etag');
          if (responseTag) etag = responseTag;
        }

        // Let the user know the file is too large to hold in memory before
        // reading it: abort this response and let the browser download it.
        const limit = totalBytes > 0 ? totalBytes : 0;
        if (limit > MAX_IN_MEMORY_DOWNLOAD_BYTES) {
          handle.canceled = true;
          controller.abort();
          partials.current.delete(id);
          handToBrowser(sftpDownloadUrl(hostIdRef.current, item.remotePath), item.name);
          update(id, {
            status: 'done',
            fallback: true,
            resumable: false,
            transferredBytes: 0,
            totalBytes: limit,
            rate: 0,
            etag,
            notice: 'browser_download',
          });
          return;
        }

        partials.current.set(id, parts);
        update(id, {
          totalBytes,
          etag,
          resumable: true,
          notice,
          transferredBytes: received,
        });

        const started = performance.now();
        const base = received;
        await readResponseChunks(
          response,
          (chunk) => {
            if (!mounted.current) return;
            // A server that omits Content-Length cannot be pre-checked, so the
            // in-memory limit is enforced as bytes arrive. Crossing it drops the
            // buffer and hands the same URL to the browser's downloader.
            if (received + chunk.byteLength > MAX_IN_MEMORY_DOWNLOAD_BYTES) {
              overLimit.current = true;
              controller.abort();
              return;
            }
            parts.push(chunk);
            received += chunk.byteLength;
            const elapsed = Math.max(1, performance.now() - started) / 1000;
            update(id, {
              transferredBytes: received,
              rate: (received - base) / elapsed,
            });
          },
          controller.signal,
        );

        if (!mounted.current) return;
        partials.current.delete(id);
        const blob = new Blob(parts as unknown as BlobPart[], {
          type: 'application/octet-stream',
        });
        if (!saveBlob(blob, item.name)) {
          update(id, {
            status: 'failed',
            rate: 0,
            errorCode: 'save_failed',
            errorMessage: 'The browser could not start the download.',
          });
          return;
        }
        update(id, {
          status: 'done',
          transferredBytes: blob.size,
          totalBytes: totalBytes > 0 ? Math.max(totalBytes, blob.size) : blob.size,
          rate: 0,
          notice: undefined,
          waiting: false,
        });
      } catch (error) {
        if (!mounted.current) return;
        const current = itemsRef.current.find((entry) => entry.id === id);
        // Crossing the in-memory limit aborted the stream on purpose: hand the
        // download to the browser and mark it non-resumable.
        if (current && overLimit.current) {
          partials.current.delete(id);
          handToBrowser(sftpDownloadUrl(hostIdRef.current, current.remotePath), current.name);
          update(id, {
            status: 'done',
            fallback: true,
            resumable: false,
            transferredBytes: 0,
            rate: 0,
            notice: 'browser_download',
            waiting: false,
          });
          return;
        }
        // A browser without a readable response body (body.getReader missing)
        // falls back to its own downloader instead of showing a hard failure.
        if (current && error instanceof ApiError && error.code === 'stream_unsupported') {
          partials.current.delete(id);
          handToBrowser(sftpDownloadUrl(hostIdRef.current, current.remotePath), current.name);
          update(id, {
            status: 'done',
            fallback: true,
            resumable: false,
            transferredBytes: 0,
            rate: 0,
            notice: 'browser_download',
            waiting: false,
          });
          return;
        }
        if (
          error instanceof ApiError &&
          error.code === 'invalid_range' &&
          current &&
          current.retryCount < MAX_RANGE_RESETS
        ) {
          // The saved offset no longer matches the remote file: restart once
          // from zero and tell the user the partial bytes were discarded.
          partials.current.delete(id);
          update(id, {
            transferredBytes: 0,
            etag: null,
            retryCount: current.retryCount + 1,
            status: 'queued',
            notice: 'range_expired',
            errorCode: undefined,
            errorMessage: undefined,
          });
          return;
        }
        await handleFailure(id, error, handle);
      } finally {
        if (handles.current.get(id) === handle) handles.current.delete(id);
      }
    },
    [handleFailure, update],
  );

  const runZip = useCallback(
    async (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item || !item.paths) return;
      const controller = new AbortController();
      const handle: ActiveHandle = { controller, paused: false, canceled: false };
      handles.current.set(id, handle);
      try {
        const response = await openSftpZip(hostIdRef.current, item.paths, {
          signal: controller.signal,
        });
        const zipFiles = Number(response.headers.get('x-dunlin-zip-files'));
        const zipBytes = Number(response.headers.get('x-dunlin-zip-bytes'));
        const chunks: Uint8Array[] = [];
        let received = 0;
        const started = performance.now();
        await readResponseChunks(
          response,
          (chunk) => {
            if (!mounted.current) return;
            chunks.push(chunk);
            received += chunk.byteLength;
            const elapsed = Math.max(1, performance.now() - started) / 1000;
            update(id, {
              transferredBytes: received,
              rate: received / elapsed,
              zipFiles: Number.isFinite(zipFiles) && zipFiles > 0 ? zipFiles : item.zipFiles,
              zipBytes: Number.isFinite(zipBytes) && zipBytes > 0 ? zipBytes : item.zipBytes,
            });
          },
          controller.signal,
        );
        if (!mounted.current) return;
        const blob = new Blob(chunks as unknown as BlobPart[], { type: 'application/zip' });
        if (!saveBlob(blob, item.name)) {
          update(id, {
            status: 'failed',
            rate: 0,
            errorCode: 'save_failed',
            errorMessage: 'The browser could not start the download.',
          });
          return;
        }
        update(id, {
          status: 'done',
          transferredBytes: blob.size,
          totalBytes: blob.size,
          rate: 0,
          notice: undefined,
          waiting: false,
        });
      } catch (error) {
        if (!mounted.current) return;
        await handleFailure(id, error, handle);
      } finally {
        if (handles.current.get(id) === handle) handles.current.delete(id);
      }
    },
    [handleFailure, update],
  );

  runUploadRef.current = runUpload;
  runDownloadRef.current = runDownload;
  runZipRef.current = runZip;

  // Any queue change can free a slot or clear a wait, so the scheduler runs
  // after every render of the queue.
  useEffect(() => {
    schedule();
  }, [items, schedule]);

  const pause = useCallback(
    (id: string) => {
      const handle = handles.current.get(id);
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!handle || !item || !item.resumable || item.fallback) return;
      handle.paused = true;
      update(id, { status: 'paused', rate: 0 });
      try {
        handle.controller.abort();
      } catch {
        /* Already settled. */
      }
    },
    [update],
  );

  const resume = useCallback(
    (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item || !item.resumable || item.fallback) return;
      update(id, { status: 'queued', waiting: false, notice: undefined, rate: 0 });
    },
    [update],
  );

  const cancel = useCallback(
    (id: string) => {
      const handle = handles.current.get(id);
      if (handle) {
        handle.canceled = true;
        try {
          handle.controller.abort();
        } catch {
          /* Already settled. */
        }
        handles.current.delete(id);
      }
      partials.current.delete(id);
      update(id, {
        status: 'interrupted',
        rate: 0,
        notice: 'canceled',
        waiting: false,
        transferredBytes: 0,
        etag: null,
      });
    },
    [update],
  );

  /** Start a failed/interrupted item again, per its kind. */
  const retry = useCallback(
    (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item || item.status === 'active') return;
      const restart = item.kind !== 'download' || item.fallback;
      if (restart) {
        if (item.kind !== 'download') partials.current.delete(id);
        update(id, {
          status: 'queued',
          transferredBytes: 0,
          retryCount: 0,
          etag: null,
          errorCode: undefined,
          errorMessage: undefined,
          notice: undefined,
          waiting: false,
          rate: 0,
        });
        return;
      }
      // A single-file download resumes from the bytes kept in memory when it
      // has a partial buffer and an ETag; otherwise it starts from zero.
      if (partials.current.size > 0 && partials.current.get(id) && item.etag) {
        update(id, {
          status: 'queued',
          errorCode: undefined,
          errorMessage: undefined,
          notice: undefined,
          waiting: false,
          rate: 0,
        });
      } else {
        partials.current.delete(id);
        update(id, {
          status: 'queued',
          transferredBytes: 0,
          etag: null,
          retryCount: 0,
          errorCode: undefined,
          errorMessage: undefined,
          notice: undefined,
          waiting: false,
          rate: 0,
        });
      }
    },
    [update],
  );

  /** Retry an upload with `overwrite=true` after a 409 `file_exists`. */
  const overwriteAndRetry = useCallback(
    (id: string) => {
      const item = itemsRef.current.find((entry) => entry.id === id);
      if (!item || item.kind !== 'upload') return;
      update(id, {
        status: 'queued',
        overwrite: true,
        transferredBytes: 0,
        retryCount: 0,
        errorCode: undefined,
        errorMessage: undefined,
        notice: undefined,
        waiting: false,
        rate: 0,
      });
    },
    [update],
  );

  const remove = useCallback(
    (id: string) => {
      const handle = handles.current.get(id);
      if (handle) {
        handle.canceled = true;
        try {
          handle.controller.abort();
        } catch {
          /* Already settled. */
        }
      }
      handles.current.delete(id);
      partials.current.delete(id);
      const timer = timers.current.get(id);
      if (timer) {
        window.clearTimeout(timer);
        timers.current.delete(id);
      }
      commit(itemsRef.current.filter((item) => item.id !== id));
    },
    [commit],
  );

  const clearCompleted = useCallback(() => {
    commit(itemsRef.current.filter((item) => item.status !== 'done'));
  }, [commit]);

  const dismissHostChanged = useCallback(() => setHostChangedNotice(false), []);

  /** Adds uploads/downloads/zip to the queue. Returns the new ids. */
  const enqueue = useCallback(
    (requests: EnqueueRequest[]): string[] => {
      if (requests.length === 0) return [];
      const created: TransferItem[] = requests.map((request) => {
        const id = nextTransferId();
        const common = {
          id,
          status: 'queued' as TransferStatus,
          transferredBytes: 0,
          totalBytes: 0,
          resumable: false,
          etag: null,
          overwrite: false,
          retryCount: 0,
          rate: 0,
          directory: '',
        };
        if (request.kind === 'upload') {
          return {
            ...common,
            kind: 'upload',
            name: request.name,
            remotePath: request.targetPath,
            directory: request.directory,
            totalBytes: request.file.size,
            file: request.file,
          };
        }
        if (request.kind === 'download') {
          return {
            ...common,
            kind: 'download',
            name: baseName(request.path),
            remotePath: request.path,
            resumable: true,
          };
        }
        return {
          ...common,
          kind: 'zip',
          name:
            request.paths.length === 1
              ? `${baseName(request.paths[0])}.zip`
              : 'dunlin-files.zip',
          remotePath: '',
          paths: request.paths,
          selectionCount: request.paths.length,
        };
      });
      commit([...created, ...itemsRef.current]);
      return created.map((item) => item.id);
    },
    [commit],
  );

  return {
    items,
    hostChangedNotice,
    dismissHostChanged,
    enqueue,
    pause,
    resume,
    cancel,
    retry,
    overwriteAndRetry,
    remove,
    clearCompleted,
  };
}
