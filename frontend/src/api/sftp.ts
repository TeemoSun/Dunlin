/**
 * Streaming SFTP transports: upload (XHR, for progress), raw single-file
 * download (fetch + ReadableStream, for pause/resume) and the multi-select zip
 * download. JSON file operations live in `api/endpoints.ts` and go through
 * `apiRequest`.
 *
 * These calls cannot use `apiRequest` because they do not speak JSON, but they
 * share its error-envelope parsing, CSRF header and 401 handling through
 * `apiErrorFromResponse` / `notifyUnauthorized` in `api/client.ts`.
 */

import {
  ApiError,
  apiErrorFromResponse,
  getCsrfToken,
  notifyUnauthorized,
} from './client';
import type { SftpUploadResult } from './types';

const API_PREFIX = '/api/v1';

function sftpHostBase(hostId: number): string {
  return `${API_PREFIX}/sftp/hosts/${hostId}`;
}

/** Exact upload URL: raw body upload, `path` as the target file path. */
export function sftpUploadUrl(hostId: number, targetPath: string, overwrite: boolean): string {
  const query = `path=${encodeURIComponent(targetPath)}${overwrite ? '&overwrite=true' : ''}`;
  return `${sftpHostBase(hostId)}/upload?${query}`;
}

/** Exact single-file download URL (also used for the browser-fallback path). */
export function sftpDownloadUrl(hostId: number, path: string): string {
  return `${sftpHostBase(hostId)}/download?path=${encodeURIComponent(path)}`;
}

export function sftpZipUrl(hostId: number): string {
  return `${sftpHostBase(hostId)}/download/zip`;
}

function abortError(): DOMException {
  return new DOMException('The operation was aborted.', 'AbortError');
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError';
}

function parseJson(text: string): unknown {
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return null;
  }
}

export interface SftpUploadOptions {
  signal?: AbortSignal;
  onProgress?: (loaded: number, total: number) => void;
}

/**
 * Uploads one file as a raw `application/octet-stream` body. Each call is one
 * file; the server ignores `multipart/form-data`. Progress comes from
 * `XMLHttpRequest.upload`; aborting the XHR cancels the server-side request
 * (and its temporary `.dunlin-upload-*.part` file).
 */
export function uploadSftpFile(
  hostId: number,
  targetPath: string,
  file: File,
  overwrite: boolean,
  options: SftpUploadOptions = {},
): Promise<SftpUploadResult> {
  return new Promise<SftpUploadResult>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    const { signal, onProgress } = options;
    let settled = false;

    const finish = (action: () => void) => {
      if (settled) return;
      settled = true;
      signal?.removeEventListener('abort', handleAbort);
      action();
    };

    const handleAbort = () => {
      // onabort also fires; settle from there so a synchronous mock abort works.
      try {
        xhr.abort();
      } catch {
        finish(() => reject(abortError()));
      }
    };

    if (signal?.aborted) {
      reject(abortError());
      return;
    }

    xhr.open('POST', sftpUploadUrl(hostId, targetPath, overwrite), true);
    xhr.withCredentials = true;
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.setRequestHeader('Accept', 'application/json');
    const token = getCsrfToken();
    if (token) xhr.setRequestHeader('X-CSRF-Token', token);

    xhr.upload.onprogress = (event: ProgressEvent) => {
      if (settled) return;
      const total = event.lengthComputable && event.total > 0 ? event.total : file.size;
      onProgress?.(Math.min(event.loaded, total), total);
    };
    xhr.onload = () => {
      finish(() => {
        if (xhr.status >= 200 && xhr.status < 300) {
          const payload = parseJson(xhr.responseText) as SftpUploadResult | null;
          if (payload && typeof payload === 'object' && 'entry' in payload) {
            resolve(payload);
          } else {
            reject(new ApiError('unexpected', 'The upload response was not understood.', xhr.status));
          }
          return;
        }
        if (xhr.status === 401) notifyUnauthorized();
        reject(
          apiErrorFromResponse(
            xhr.status,
            xhr.statusText,
            parseJson(xhr.responseText),
            xhr.getResponseHeader('Retry-After'),
          ),
        );
      });
    };
    xhr.onerror = () => {
      finish(() => reject(new ApiError('network_error', 'The upload could not reach the Dunlin server.', 0)));
    };
    xhr.ontimeout = () => {
      finish(() => reject(new ApiError('sftp_timeout', 'The upload timed out.', 504)));
    };
    xhr.onabort = () => {
      finish(() => reject(abortError()));
    };

    signal?.addEventListener('abort', handleAbort, { once: true });
    try {
      xhr.send(file);
    } catch {
      finish(() => reject(new ApiError('network_error', 'The upload could not start.', 0)));
    }
  });
}

/** Parses an error body from a streaming response, tolerating a non-JSON body. */
async function errorFromStreamResponse(response: Response): Promise<ApiError> {
  let payload: unknown = null;
  try {
    const text = await response.text();
    payload = parseJson(text);
  } catch {
    payload = null;
  }
  return apiErrorFromResponse(
    response.status,
    response.statusText,
    payload,
    response.headers.get('Retry-After'),
  );
}

export interface SftpDownloadOptions {
  signal?: AbortSignal;
  /** When > 0, sends `Range: bytes=<offset>-`. */
  rangeStart?: number;
  /** Sends `If-Range: <etag>` when a previous ETag is known. */
  ifRange?: string | null;
}

/**
 * Opens a single-file download stream. Non-2xx responses are converted into an
 * {@link ApiError} (including `416 invalid_range` and `429` with `Retry-After`).
 * The caller reads `response.body` and must handle the range semantics:
 * `206` appends, `200` restarts from byte zero, `416` means the saved offset is
 * no longer valid.
 */
export async function openSftpDownload(
  hostId: number,
  path: string,
  options: SftpDownloadOptions = {},
): Promise<Response> {
  const headers: Record<string, string> = { Accept: 'application/octet-stream' };
  const start = options.rangeStart ?? 0;
  if (start > 0) {
    headers.Range = `bytes=${start}-`;
    if (options.ifRange) headers['If-Range'] = options.ifRange;
  }
  let response: Response;
  try {
    response = await fetch(sftpDownloadUrl(hostId, path), {
      method: 'GET',
      headers,
      credentials: 'same-origin',
      signal: options.signal,
    });
  } catch (error) {
    if (isAbortError(error) || options.signal?.aborted) throw abortError();
    throw new ApiError('network_error', 'The download could not reach the Dunlin server.', 0);
  }
  if (!response.ok) {
    if (response.status === 401) notifyUnauthorized();
    throw await errorFromStreamResponse(response);
  }
  return response;
}

/**
 * Opens the streamed zip for the selected paths. The request is a JSON POST
 * (CSRF-protected); the response is a chunked zip with no `Content-Length`
 * and `Accept-Ranges: none`, so it cannot be resumed.
 */
export async function openSftpZip(
  hostId: number,
  paths: string[],
  options: { signal?: AbortSignal } = {},
): Promise<Response> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    Accept: 'application/zip',
  };
  const token = getCsrfToken();
  if (token) headers['X-CSRF-Token'] = token;
  let response: Response;
  try {
    response = await fetch(sftpZipUrl(hostId), {
      method: 'POST',
      headers,
      body: JSON.stringify({ paths }),
      credentials: 'same-origin',
      signal: options.signal,
    });
  } catch (error) {
    if (isAbortError(error) || options.signal?.aborted) throw abortError();
    throw new ApiError('network_error', 'The zip download could not reach the Dunlin server.', 0);
  }
  if (!response.ok) {
    if (response.status === 401) notifyUnauthorized();
    throw await errorFromStreamResponse(response);
  }
  return response;
}

/** Read `n` bytes as a `Uint8Array[]`; kept in lib so tests can exercise it. */
export async function readResponseChunks(
  response: Response,
  onChunk: (chunk: Uint8Array) => void,
  signal?: AbortSignal,
): Promise<void> {
  const body = response.body;
  if (!body || typeof body.getReader !== 'function') {
    throw new ApiError('stream_unsupported', 'This browser cannot stream responses.', 0);
  }
  const reader = body.getReader();
  try {
    for (;;) {
      if (signal?.aborted) throw abortError();
      const { done, value } = await reader.read();
      if (done) break;
      if (value && value.byteLength > 0) onChunk(value);
    }
  } catch (error) {
    if (isAbortError(error) || signal?.aborted) throw abortError();
    if (error instanceof ApiError) throw error;
    throw new ApiError('network_error', 'The download was interrupted.', 0);
  } finally {
    try {
      reader.releaseLock();
    } catch {
      /* The lock may already be released after an abort. */
    }
  }
}

/** True when the browser can stream a response body for pause/resume. */
export function supportsStreamingDownload(): boolean {
  return typeof ReadableStream !== 'undefined' && typeof Response !== 'undefined';
}
