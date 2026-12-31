import { apiRequest } from './client';
import type {
  AuthSession,
  AuthStatus,
  HostGroupListResponse,
  HostListResponse,
  LoginResponse,
  CreateTerminalSessionInput,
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
