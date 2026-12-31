export type ApiMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

/**
 * The single error type thrown by the API layer. `code` is the stable,
 * machine-readable value from the backend's `{"error":{...}}` envelope.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly retryAfter?: number;

  constructor(code: string, message: string, status: number, retryAfter?: number) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.retryAfter = retryAfter;
  }
}

export interface ApiRequestOptions {
  method?: ApiMethod;
  body?: unknown;
  headers?: Record<string, string>;
  /**
   * `notify` (the default) reports 401 responses to the registered session
   * handler so the app can drop back to the sign-in screen. Auth entry points
   * and the session probe pass `ignore` and interpret the 401 themselves.
   */
  unauthorized?: 'notify' | 'ignore';
  signal?: AbortSignal;
}

interface ErrorEnvelope {
  error?: {
    code?: unknown;
    message?: unknown;
    retry_after?: unknown;
  };
}

const API_PREFIX = '/api/v1';

// The CSRF token lives in module memory for the lifetime of the tab. It is
// never written to localStorage or sessionStorage, and the session cookie
// itself is HttpOnly so JavaScript cannot read it.
let csrfToken: string | null = null;
let unauthorizedHandler: (() => void) | null = null;

export function getCsrfToken(): string | null {
  return csrfToken;
}

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
}

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

function isUnsafe(method: ApiMethod): boolean {
  return method === 'POST' || method === 'PUT' || method === 'PATCH' || method === 'DELETE';
}

function parseErrorEnvelope(payload: unknown): { code?: string; message?: string; retryAfter?: number } {
  if (!payload || typeof payload !== 'object') {
    return {};
  }
  const envelope = payload as ErrorEnvelope;
  const error = envelope.error;
  if (!error || typeof error !== 'object') {
    return {};
  }
  const code = typeof error.code === 'string' ? error.code : undefined;
  const message = typeof error.message === 'string' ? error.message : undefined;
  const retryAfter =
    typeof error.retry_after === 'number' && Number.isFinite(error.retry_after)
      ? error.retry_after
      : undefined;
  return { code, message, retryAfter };
}

export async function apiRequest<T>(path: string, options: ApiRequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET';
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  };

  let body: string | undefined;
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(options.body);
  }

  if (isUnsafe(method) && csrfToken) {
    headers['X-CSRF-Token'] = csrfToken;
  }

  let response: Response;
  try {
    response = await fetch(`${API_PREFIX}${path}`, {
      method,
      headers,
      body,
      credentials: 'same-origin',
      signal: options.signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw error;
    }
    throw new ApiError(
      'network_error',
      'The request could not reach the Dunlin server.',
      0,
    );
  }

  if (response.status === 204) {
    return undefined as T;
  }

  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!response.ok) {
    const { code, message, retryAfter } = parseErrorEnvelope(payload);
    const error = new ApiError(
      code ?? 'unexpected',
      message ?? (response.statusText || 'The request did not complete.'),
      response.status,
      retryAfter,
    );
    if (response.status === 401 && options.unauthorized !== 'ignore') {
      unauthorizedHandler?.();
    }
    throw error;
  }

  return payload as T;
}

/**
 * Builds the shared {@link ApiError} from a raw error response for transports
 * that cannot use {@link apiRequest}: the XHR upload and the streaming
 * download/zip requests in `api/sftp.ts`. `retryAfterHeader` lets those
 * transports honour the `Retry-After` response header (SFTP concurrency
 * errors send it without a body field).
 */
export function apiErrorFromResponse(
  status: number,
  statusText: string,
  payload: unknown,
  retryAfterHeader?: string | null,
): ApiError {
  const { code, message, retryAfter } = parseErrorEnvelope(payload);
  let headerWait: number | undefined;
  if (retryAfterHeader) {
    const parsed = Number(retryAfterHeader);
    if (Number.isFinite(parsed) && parsed >= 0) {
      headerWait = parsed;
    }
  }
  return new ApiError(
    code ?? 'unexpected',
    message ?? (statusText || 'The request did not complete.'),
    status,
    retryAfter ?? headerWait,
  );
}

/**
 * Reports a 401 from a non-JSON transport (upload XHR / streaming fetch) to the
 * registered session handler, matching apiRequest's behaviour.
 */
export function notifyUnauthorized(): void {
  unauthorizedHandler?.();
}
