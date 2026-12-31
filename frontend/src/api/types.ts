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

/* ---------------------------------------------------------------------------
 * Management pages (Servers, API keys, Audit, Settings). Field names follow
 * backend/API.md exactly; nothing here is invented by the frontend.
 * ------------------------------------------------------------------------- */

export interface HostInput {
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
  jump_host_id: number | null;
  proxy_type: 'none' | 'socks5' | 'http';
  proxy_host: string;
  proxy_port: number;
  proxy_username: string;
}

export interface HostCredentialInput {
  auth_type: 'password' | 'private_key';
  password?: string;
  private_key?: string;
  passphrase?: string;
}

export interface HostGroupInput {
  name: string;
  sort_order: number;
}

export type TestResultCode =
  | 'host_key_unverified'
  | 'host_key_mismatch'
  | 'credential_missing'
  | 'credential_unreadable'
  | 'private_key_invalid'
  | 'private_key_passphrase_required'
  | 'auth_failed'
  | 'connection_failed'
  | 'internal_error';

export interface TestResultHostKey {
  host_key: string;
  algorithm: string;
  fingerprint_sha256: string;
  public_key: string;
  trusted: boolean;
}

export interface TestResult {
  ok: boolean;
  latency_ms?: number | null;
  server_version?: string;
  code?: TestResultCode | string;
  message?: string;
  host_key?: TestResultHostKey;
  pending_token?: string;
  expected?: TestResultHostKey;
}

export interface TrustHostKeyInput {
  token: string;
}

export interface TrustHostKeyResponse {
  known_host: HostKey;
}

export type ApiKeyPermission =
  | 'hosts'
  | 'sessions'
  | 'terminal_io'
  | 'commands'
  | 'sftp'
  | 'metrics'
  | 'audit';

export type ApiKeyPermissions = Record<ApiKeyPermission, boolean>;

export interface ApiKey {
  id: number;
  name: string;
  prefix: string;
  last4: string;
  permissions: ApiKeyPermissions;
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
  revoked: boolean;
}

export interface ApiKeyListResponse {
  api_keys: ApiKey[];
}

export interface ApiKeyCreateInput {
  name: string;
  permissions: ApiKeyPermissions;
}

export interface ApiKeyCreateResponse {
  api_key: ApiKey;
  /** Full secret. Returned by the server exactly once, in this response only. */
  key: string;
}

export type AuditOutcome = 'success' | 'failure';

export interface AuditEvent {
  id: number;
  created_at: string;
  actor_user_id: number | null;
  actor_username: string;
  action: string;
  outcome: AuditOutcome;
  ip: string;
  user_agent: string;
  target_type: string;
  target_id: string;
  details: Record<string, unknown>;
  request_id: string;
}

export interface AuditListResponse {
  items: AuditEvent[];
  next_before: number | null;
}

export interface AuditQuery {
  limit?: number;
  before?: number;
  action?: string;
  outcome?: AuditOutcome;
  since?: string;
  until?: string;
}

export interface AuthSessionEntry {
  id: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  ip: string;
  user_agent: string;
  current: boolean;
}

export interface AuthSessionsResponse {
  sessions: AuthSessionEntry[];
}

export interface ChangePasswordResponse {
  sessions_revoked: number;
}

export interface TotpSetupResponse {
  secret: string;
  otpauth_url: string;
  issuer: string;
  account: string;
}

export interface TotpEnableResponse {
  recovery_codes: string[];
  recovery_codes_remaining: number;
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

/* ---------------------------------------------------------------------------
 * SFTP (Files view). Shapes follow backend/API.md §5C exactly.
 * ------------------------------------------------------------------------- */

export type SftpEntryType = 'file' | 'directory' | 'symlink' | 'other';

/** One remote directory entry (`Entry` in API.md §5C.1). */
export interface SftpEntry {
  name: string;
  path: string;
  type: SftpEntryType;
  size: number;
  /** Four-digit octal permission string such as `0644`. */
  mode: string;
  modified_at: string;
  /** Only present for symlinks when the server allows readlink. */
  link_target?: string;
}

export interface SftpListResponse {
  path: string;
  parent: string;
  home: string;
  entries: SftpEntry[];
  truncated: boolean;
}

export interface SftpUploadResult {
  path: string;
  entry: SftpEntry;
  overwritten: boolean;
}

export interface SftpDeleteResult {
  deleted: number;
}

export type SftpPreviewKind = 'text' | 'image' | 'pdf' | 'binary';

/** Manifest returned by `GET .../preview` (API.md §5C.7). */
export interface SftpPreview {
  path: string;
  name: string;
  type: SftpEntryType;
  kind: SftpPreviewKind;
  previewable: boolean;
  mime: string;
  size: number;
  modified_at: string;
  content_url?: string;
  /** Plain text for `kind=text`; never markup. HTML/SVG arrive here as text. */
  text?: string;
  truncated?: boolean;
  /** `too_large`, `binary`, `not_text` (API.md §5C.7). */
  reason?: string;
}
