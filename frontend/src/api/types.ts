export interface User {
  id: number;
  username: string;
  totp_enabled: boolean;
  created_at: string;
  password_changed_at: string;
}

export interface SessionInfo {
  id: string;
  created_at: string;
  expires_at: string;
  last_seen_at?: string;
}

export interface AuthStatus {
  initialized: boolean;
  setup_token_required: boolean;
}

export interface AuthSession {
  user: User;
  csrf_token: string;
  session: SessionInfo;
}

export interface LoginResponse {
  mfa_required: boolean;
  user?: User;
  csrf_token?: string;
  session?: SessionInfo;
  challenge_token?: string;
  challenge_expires_at?: string;
}

export interface HostProbe {
  ok: boolean;
  latency_ms?: number;
  checked_at: string;
  error_code?: string;
}

export interface HostKey {
  id: number;
  host_key: string;
  algorithm: string;
  fingerprint_sha256: string;
  public_key: string;
  created_at: string;
  updated_at: string;
}

export interface Host {
  id: number;
  name: string;
  group_id: number | null;
  sort_order: number;
  color: string;
  icon: string;
  notes: string;
  address: string;
  port: number;
  username: string;
  term: string;
  env: Record<string, string>;
  auth_type: 'password' | 'private_key';
  credential: { password: boolean; private_key: boolean; passphrase: boolean };
  jump_host_id: number | null;
  proxy: { type: string; host: string; port: number; username: string; has_password: boolean };
  last_probe: HostProbe | null;
  host_key: HostKey | null;
  created_at: string;
  updated_at: string;
}

export interface HostGroup {
  id: number;
  name: string;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface HostListResponse {
  hosts: Host[];
}

export interface HostGroupListResponse {
  groups: HostGroup[];
}

// ---------------------------------------------------------------------------
// Terminal sessions (backend/API.md §5B.2–5B.4). Session metadata only; the
// terminal output never leaves the WebSocket.
// ---------------------------------------------------------------------------

export type TerminalSessionState = 'running' | 'suspended' | 'ended';

export interface TerminalSession {
  id: string;
  title: string;
  host_id: number | null;
  host_name: string;
  address: string;
  port: number;
  username: string;
  term: string;
  cols: number;
  rows: number;
  state: TerminalSessionState;
  end_reason?: string;
  attached: boolean;
  ws_url: string;
  created_at: string;
  updated_at: string;
  attached_at: string | null;
  ended_at: string | null;
}

export interface TerminalSessionListResponse {
  sessions: TerminalSession[];
}

export interface CreateTerminalSessionInput {
  host_id: number;
  title?: string;
  cols?: number;
  rows?: number;
}
