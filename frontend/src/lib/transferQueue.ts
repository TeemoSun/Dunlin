/**
 * Client-driven transfer queue model (API.md §5C.8). The server keeps no
 * transfer state, so the queue, progress, pause/resume and retry policy all
 * live in the Files view's component state. Nothing is persisted: refreshing
 * the page or leaving the Files view drops the queue and aborts active
 * requests.
 *
 * Pause/resume is only meaningful for a single-file download, which the API
 * supports via `Range` + `If-Range`; uploads restart from zero and the zip
 * stream cannot be resumed. The helpers below keep those facts explicit so the
 * UI never claims a resume that cannot happen.
 */

import type { ApiError } from '../api/client';

export type TransferKind = 'upload' | 'download' | 'zip';

export type TransferStatus =
  | 'queued'
  | 'active'
  | 'paused'
  | 'failed'
  | 'interrupted'
  | 'done';

export interface TransferItem {
  id: string;
  kind: TransferKind;
  /** Display name: file name, `N files → name.zip`, or folder depth. */
  name: string;
  /** Remote file path (upload target or download source); zip uses the selection. */
  remotePath: string;
  /** Directory shown as “to …” for uploads, or the current directory. */
  directory: string;
  totalBytes: number;
  transferredBytes: number;
  status: TransferStatus;
  /** Only single-file downloads can be resumed (Range/If-Range). */
  resumable: boolean;
  etag: string | null;
  errorCode?: string;
  errorMessage?: string;
  /** Upload source; kept until the item is removed so retries can restart. */
  file?: File;
  fileCount?: number;
  overwrite: boolean;
  /** How many automatic retries (429 or range reset) have been used. */
  retryCount: number;
  /** Transient, non-error note: `restarted`, `range_reset`, `browser`, … */
  notice?: string;
  /** Large file handed to the browser's own downloader; no pause/progress. */
  fallback?: boolean;
  /** Paths for a zip request; kept for "Start again". */
  paths?: string[];
  /** Last computed rate, bytes/second. */
  rate: number;
  /** Waiting out a `Retry-After` before the next automatic attempt. */
  waiting?: boolean;
  /** Server-requested wait for the pending retry, milliseconds. */
  retryWaitMs?: number;
  /** Number of selected paths in a zip request. */
  selectionCount?: number;
  /** `X-Dunlin-Zip-Files` / `X-Dunlin-Zip-Bytes` once the zip response starts. */
  zipFiles?: number;
  zipBytes?: number;
}

/** At most this many uploads/downloads run at once; the rest wait in line. */
export const TRANSFER_CONCURRENCY = 2;

/** Above this size the download hands off to the browser instead of buffering. */
export const MAX_IN_MEMORY_DOWNLOAD_BYTES = 128 * 1024 * 1024;

/** Automatic re-queues per transfer after a `429 too_many_sftp_requests`. */
export const MAX_RETRIES_429 = 2;

/** Auto-restarts allowed after a `416 invalid_range`. */
export const MAX_RANGE_RESETS = 1;

export function isActiveStatus(status: TransferStatus): boolean {
  return status === 'active';
}

export function isFinished(item: TransferItem): boolean {
  return item.status === 'done' || item.status === 'failed' || item.status === 'interrupted';
}

export function canPause(item: TransferItem): boolean {
  return item.status === 'active' && item.kind === 'download' && item.resumable && !item.fallback;
}

export function canResume(item: TransferItem): boolean {
  return item.status === 'paused' && item.kind === 'download' && item.resumable && !item.fallback;
}

/** Badge tone for the status pill. Mirrors `Badge`'s tone names. */
export function statusTone(status: TransferStatus): 'neutral' | 'success' | 'warn' | 'danger' {
  switch (status) {
    case 'active':
      return 'success';
    case 'paused':
    case 'queued':
    case 'interrupted':
      return 'warn';
    case 'failed':
      return 'danger';
    case 'done':
      return 'success';
    default:
      return 'neutral';
  }
}

export interface QueueSummary {
  active: number;
  queued: number;
  paused: number;
  failed: number;
  interrupted: number;
  done: number;
}

export function summarizeQueue(items: TransferItem[]): QueueSummary {
  const summary: QueueSummary = {
    active: 0,
    queued: 0,
    paused: 0,
    failed: 0,
    interrupted: 0,
    done: 0,
  };
  for (const item of items) {
    if (item.status === 'active') summary.active += 1;
    else if (item.status === 'queued') summary.queued += 1;
    else if (item.status === 'paused') summary.paused += 1;
    else if (item.status === 'failed') summary.failed += 1;
    else if (item.status === 'interrupted') summary.interrupted += 1;
    else if (item.status === 'done') summary.done += 1;
  }
  return summary;
}

export function percentOf(item: TransferItem): number | null {
  if (!item.totalBytes || item.totalBytes <= 0) return null;
  const value = Math.floor((item.transferredBytes / item.totalBytes) * 100);
  return Math.max(0, Math.min(100, value));
}

/**
 * Wait time from a 429. Prefers the parsed body `retry_after` (ApiError) and
 * falls back to the `Retry-After` header, which the SFTP concurrency error
 * sends; both are clamped to a sane 1–60 s so a broken server cannot stall the
 * queue indefinitely.
 */
export function retryAfterSeconds(error: unknown): number {
  const wait = (error as Partial<ApiError> | null)?.retryAfter;
  if (typeof wait === 'number' && Number.isFinite(wait)) {
    return Math.min(60, Math.max(1, Math.ceil(wait)));
  }
  return 1;
}

/** Stable id for queue items; no crypto dependency is needed for display. */
let transferSequence = 0;
export function nextTransferId(): string {
  transferSequence += 1;
  return `transfer-${Date.now().toString(36)}-${transferSequence.toString(36)}`;
}

/**
 * Total size from a `Content-Range: bytes start-end/total` header. The SFTP
 * download sends this on 206 responses; `*` or a malformed header yields
 * `null`, so progress stays indeterminate instead of inventing a total.
 */
export function parseContentRangeTotal(header: string | null | undefined): number | null {
  if (!header) return null;
  const match = /^bytes\s+\d+-\d+\/(\d+|\*)$/i.exec(header.trim());
  if (!match) return null;
  const total = Number(match[1]);
  return Number.isFinite(total) && total > 0 ? total : null;
}
