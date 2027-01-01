import { apiRequest } from './client';
import type {
  ApiKey,
  ApiKeyCreateInput,
  ApiKeyCreateResponse,
  ApiKeyListResponse,
  AuditListResponse,
  AuditQuery,
  AuthSession,
  AuthSessionsResponse,
  AuthStatus,
  ChangePasswordResponse,
  Host,
  HostCredentialInput,
  HostGroup,
  HostGroupInput,
  HostGroupListResponse,
  HostInput,
  HostListResponse,
  KnownHostListResponse,
  LoginResponse,
  SftpDeleteResult,
  SftpEntry,
  SftpListResponse,
  SftpPreview,
  MonitoringHistoryResponse,
  MonitoringLatestResponse,
  MonitoringRange,
  TestResult,
  TotpEnableResponse,
  TotpSetupResponse,
  TrustHostKeyInput,
  TrustHostKeyResponse,
  CreateTerminalSessionInput,
  QuickConnectInput,
  TerminalSession,
  TerminalSessionListResponse,
  TerminalSessionState,
} from './types';

export function getAuthStatus(): Promise<AuthStatus> {
  return apiRequest<AuthStatus>('/auth/status', { unauthorized: 'ignore' });
}

export function getMe(): Promise<AuthSession> {
  return apiRequest<AuthSession>('/auth/me', { unauthorized: 'ignore' });
}

export function setupAdmin(
  input: { username: string; password: string },
  setupToken?: string,
): Promise<AuthSession> {
  const headers = setupToken ? { 'X-Setup-Token': setupToken } : undefined;
  return apiRequest<AuthSession>('/auth/setup', {
    method: 'POST',
    body: input,
    headers,
    unauthorized: 'ignore',
  });
}

export function login(input: { username: string; password: string }): Promise<LoginResponse> {
  return apiRequest<LoginResponse>('/auth/login', {
    method: 'POST',
    body: input,
    unauthorized: 'ignore',
  });
}

export function loginTotp(input: { challenge_token: string; code: string }): Promise<LoginResponse> {
  return apiRequest<LoginResponse>('/auth/login/totp', {
    method: 'POST',
    body: input,
    unauthorized: 'ignore',
  });
}

export function logout(): Promise<void> {
  return apiRequest<void>('/auth/logout', {
    method: 'POST',
    unauthorized: 'ignore',
  });
}

export function listHosts(): Promise<HostListResponse> {
  return apiRequest<HostListResponse>('/hosts');
}

export function listHostGroups(): Promise<HostGroupListResponse> {
  return apiRequest<HostGroupListResponse>('/host-groups');
}

/* ---------------------------------------------------------------------------
 * Management endpoints (hosts / groups / credentials / known_hosts, API keys,
 * audit, account security). Paths, methods and payloads follow backend/API.md.
 * ------------------------------------------------------------------------- */

export function getHost(id: number): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}`);
}

export function createHost(input: HostInput): Promise<Host> {
  return apiRequest<Host>('/hosts', { method: 'POST', body: input });
}

export function updateHost(id: number, input: HostInput): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}`, { method: 'PUT', body: input });
}

export function deleteHost(id: number): Promise<void> {
  return apiRequest<void>(`/hosts/${id}`, { method: 'DELETE' });
}

export function putHostCredential(id: number, input: HostCredentialInput): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}/credential`, { method: 'PUT', body: input });
}

export function deleteHostCredential(id: number): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}/credential`, { method: 'DELETE' });
}

export function putHostProxyCredential(id: number, password: string): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}/proxy-credential`, { method: 'PUT', body: { password } });
}

export function deleteHostProxyCredential(id: number): Promise<Host> {
  return apiRequest<Host>(`/hosts/${id}/proxy-credential`, { method: 'DELETE' });
}

export function testHost(id: number): Promise<TestResult> {
  return apiRequest<TestResult>(`/hosts/${id}/test`, { method: 'POST' });
}

export function trustHostKey(token: string): Promise<TrustHostKeyResponse> {
  return apiRequest<TrustHostKeyResponse>('/known-hosts/trust', {
    method: 'POST',
    body: { token } satisfies TrustHostKeyInput,
  });
}

export function deleteKnownHost(id: number): Promise<void> {
  return apiRequest<void>(`/known-hosts/${id}`, { method: 'DELETE' });
}

export function listKnownHosts(): Promise<KnownHostListResponse> {
  return apiRequest<KnownHostListResponse>('/known-hosts');
}

export function createHostGroup(input: HostGroupInput): Promise<HostGroup> {
  return apiRequest<HostGroup>('/host-groups', { method: 'POST', body: input });
}

export function updateHostGroup(id: number, input: HostGroupInput): Promise<HostGroup> {
  return apiRequest<HostGroup>(`/host-groups/${id}`, { method: 'PUT', body: input });
}

export function deleteHostGroup(id: number): Promise<void> {
  return apiRequest<void>(`/host-groups/${id}`, { method: 'DELETE' });
}

export function listApiKeys(): Promise<ApiKeyListResponse> {
  return apiRequest<ApiKeyListResponse>('/api-keys');
}

export function createApiKey(input: ApiKeyCreateInput): Promise<ApiKeyCreateResponse> {
  return apiRequest<ApiKeyCreateResponse>('/api-keys', { method: 'POST', body: input });
}

export function updateApiKey(
  id: number,
  input: ApiKeyCreateInput,
): Promise<{ api_key: ApiKey }> {
  return apiRequest<{ api_key: ApiKey }>(`/api-keys/${id}`, { method: 'PUT', body: input });
}

export function revokeApiKey(id: number): Promise<{ api_key: ApiKey }> {
  return apiRequest<{ api_key: ApiKey }>(`/api-keys/${id}/revoke`, { method: 'POST' });
}

export function listAuditEvents(query: AuditQuery = {}): Promise<AuditListResponse> {
  const params = new URLSearchParams();
  if (query.limit !== undefined) params.set('limit', String(query.limit));
  if (query.before !== undefined) params.set('before', String(query.before));
  if (query.action !== undefined && query.action !== '') params.set('action', query.action);
  if (query.outcome !== undefined) params.set('outcome', query.outcome);
  if (query.since !== undefined) params.set('since', query.since);
  if (query.until !== undefined) params.set('until', query.until);
  const search = params.toString();
  return apiRequest<AuditListResponse>(`/audit-logs${search ? `?${search}` : ''}`);
}

export function changePassword(input: {
  current_password: string;
  new_password: string;
}): Promise<ChangePasswordResponse> {
  return apiRequest<ChangePasswordResponse>('/auth/password', { method: 'POST', body: input });
}

export function listAuthSessions(): Promise<AuthSessionsResponse> {
  return apiRequest<AuthSessionsResponse>('/auth/sessions');
}

export function revokeAuthSession(id: string): Promise<void> {
  return apiRequest<void>(`/auth/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function setupTotp(password: string): Promise<TotpSetupResponse> {
  return apiRequest<TotpSetupResponse>('/auth/totp/setup', { method: 'POST', body: { password } });
}

export function enableTotp(input: {
  password: string;
  code: string;
}): Promise<TotpEnableResponse> {
  // A wrong code is a 401 `invalid_code`, not a lost session: interpret it in
  // the form and only drop the session for `unauthenticated`.
  return apiRequest<TotpEnableResponse>('/auth/totp/enable', {
    method: 'POST',
    body: input,
    unauthorized: 'ignore',
  });
}

export function disableTotp(input: { password: string; code: string }): Promise<void> {
  // Same as enable: `invalid_code` (401) must keep the dialog and its fields.
  return apiRequest<void>('/auth/totp/disable', {
    method: 'POST',
    body: input,
    unauthorized: 'ignore',
  });
}

// ---------------------------------------------------------------------------
// Terminal sessions (backend/API.md §5B.3). Appended here to keep the
// terminal feature self-contained; the websocket itself is opened by
// src/terminal/connection.ts because apiRequest only speaks JSON.
// ---------------------------------------------------------------------------

export function listTerminalSessions(state?: TerminalSessionState): Promise<TerminalSessionListResponse> {
  const query = state ? `?state=${encodeURIComponent(state)}` : '';
  return apiRequest<TerminalSessionListResponse>(`/terminal/sessions${query}`);
}

export function createTerminalSession(input: CreateTerminalSessionInput): Promise<TerminalSession> {
  return apiRequest<TerminalSession>('/terminal/sessions', { method: 'POST', body: input });
}

export function createQuickTerminalSession(input: QuickConnectInput): Promise<TerminalSession> {
  return apiRequest<TerminalSession>('/terminal/sessions/quick', {
    method: 'POST',
    body: input,
  });
}

export function getTerminalSession(id: string): Promise<TerminalSession> {
  return apiRequest<TerminalSession>(`/terminal/sessions/${encodeURIComponent(id)}`);
}

export function renameTerminalSession(id: string, title: string): Promise<TerminalSession> {
  return apiRequest<TerminalSession>(`/terminal/sessions/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: { title },
  });
}

export function suspendTerminalSession(id: string): Promise<TerminalSession> {
  return apiRequest<TerminalSession>(`/terminal/sessions/${encodeURIComponent(id)}/suspend`, {
    method: 'POST',
  });
}

export function resumeTerminalSession(id: string): Promise<TerminalSession> {
  return apiRequest<TerminalSession>(`/terminal/sessions/${encodeURIComponent(id)}/resume`, {
    method: 'POST',
  });
}

export function endTerminalSession(id: string): Promise<TerminalSession> {
  return apiRequest<TerminalSession>(`/terminal/sessions/${encodeURIComponent(id)}/end`, {
    method: 'POST',
  });
}

export function deleteTerminalSession(id: string): Promise<void> {
  return apiRequest<void>(`/terminal/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/* ---------------------------------------------------------------------------
 * SFTP endpoints (API.md §5C.2–5C.7). JSON operations go through apiRequest so
 * they share CSRF, 401 handling and error-envelope parsing. Streams (upload,
 * raw download, zip) live in `api/sftp.ts`.
 * ------------------------------------------------------------------------- */
function sftpBase(hostId: number): string {
  return `/sftp/hosts/${hostId}`;
}

/** `path` is optional; omitted/empty means the host's home directory. */
function sftpListPath(path?: string): string {
  if (path === undefined || path === '') return '';
  return `?path=${encodeURIComponent(path)}`;
}

export function listSftpDirectory(hostId: number, path?: string): Promise<SftpListResponse> {
  return apiRequest<SftpListResponse>(`${sftpBase(hostId)}/list${sftpListPath(path)}`);
}

export function mkdirSftp(hostId: number, path: string): Promise<SftpEntry> {
  return apiRequest<SftpEntry>(`${sftpBase(hostId)}/mkdir`, {
    method: 'POST',
    body: { path },
  });
}

export function renameSftp(hostId: number, path: string, newName: string): Promise<SftpEntry> {
  return apiRequest<SftpEntry>(`${sftpBase(hostId)}/rename`, {
    method: 'POST',
    body: { path, new_name: newName },
  });
}

export function copySftp(
  hostId: number,
  from: string,
  to: string,
  recursive: boolean,
): Promise<SftpEntry> {
  return apiRequest<SftpEntry>(`${sftpBase(hostId)}/copy`, {
    method: 'POST',
    body: { from, to, recursive },
  });
}

export function moveSftp(hostId: number, from: string, to: string): Promise<SftpEntry> {
  return apiRequest<SftpEntry>(`${sftpBase(hostId)}/move`, {
    method: 'POST',
    body: { from, to },
  });
}

export function deleteSftp(
  hostId: number,
  paths: string[],
  recursive: boolean,
): Promise<SftpDeleteResult> {
  return apiRequest<SftpDeleteResult>(`${sftpBase(hostId)}/delete`, {
    method: 'POST',
    body: { paths, recursive },
  });
}

export function chmodSftp(hostId: number, path: string, mode: string): Promise<SftpEntry> {
  return apiRequest<SftpEntry>(`${sftpBase(hostId)}/chmod`, {
    method: 'POST',
    body: { path, mode },
  });
}

export function getSftpPreview(hostId: number, path: string): Promise<SftpPreview> {
  return apiRequest<SftpPreview>(
    `${sftpBase(hostId)}/preview?path=${encodeURIComponent(path)}`,
  );
}
/* ---------------------------------------------------------------------------
 * Monitoring reads (API.md 5D.2/5D.3). GET only, session cookie, no CSRF,
 * and deliberately not audited by the backend.
 * ------------------------------------------------------------------------- */

export function getMonitoringHistory(
  hostId: number,
  range: MonitoringRange,
  options: { bucketSeconds: number; maxPoints: number; signal?: AbortSignal },
): Promise<MonitoringHistoryResponse> {
  const params = new URLSearchParams({
    range,
    bucket: String(options.bucketSeconds),
    max_points: String(options.maxPoints),
  });
  return apiRequest<MonitoringHistoryResponse>(
    `/hosts/${hostId}/monitoring/history?${params.toString()}`,
    { signal: options.signal },
  );
}

export function getMonitoringLatest(
  hostId: number,
  options: { signal?: AbortSignal } = {},
): Promise<MonitoringLatestResponse> {
  return apiRequest<MonitoringLatestResponse>(`/hosts/${hostId}/monitoring/latest`, {
    signal: options.signal,
  });
}
