import { apiRequest } from './client';
import type {
  AuthSession,
  AuthStatus,
  HostGroupListResponse,
  HostListResponse,
  LoginResponse,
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
