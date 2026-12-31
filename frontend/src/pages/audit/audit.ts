import type { MessageKey } from '../../i18n/messages';
import type { TFunction } from '../../i18n/types';

export interface AuditActionOption {
  action: string;
  labelKey: MessageKey;
}

/**
 * Known audit actions from backend/API.md §6. The filter sends the exact
 * `action` string; the table shows a readable label. Any action the server
 * returns that is not listed here keeps its raw string.
 */
export const AUDIT_ACTION_OPTIONS: AuditActionOption[] = [
  { action: 'auth.setup', labelKey: 'audit.action.auth.setup' },
  { action: 'auth.login', labelKey: 'audit.action.auth.login' },
  { action: 'auth.logout', labelKey: 'audit.action.auth.logout' },
  { action: 'auth.password.change', labelKey: 'audit.action.auth.passwordChange' },
  { action: 'auth.totp.setup', labelKey: 'audit.action.auth.totpSetup' },
  { action: 'auth.totp.enable', labelKey: 'audit.action.auth.totpEnable' },
  { action: 'auth.totp.disable', labelKey: 'audit.action.auth.totpDisable' },
  { action: 'session.revoked', labelKey: 'audit.action.sessionRevoked' },
  { action: 'host.created', labelKey: 'audit.action.hostCreated' },
  { action: 'host.updated', labelKey: 'audit.action.hostUpdated' },
  { action: 'host.deleted', labelKey: 'audit.action.hostDeleted' },
  { action: 'host.credential.updated', labelKey: 'audit.action.hostCredentialUpdated' },
  { action: 'host.credential.removed', labelKey: 'audit.action.hostCredentialRemoved' },
  {
    action: 'host.proxy_credential.updated',
    labelKey: 'audit.action.hostProxyCredentialUpdated',
  },
  {
    action: 'host.proxy_credential.removed',
    labelKey: 'audit.action.hostProxyCredentialRemoved',
  },
  { action: 'host_group.created', labelKey: 'audit.action.hostGroupCreated' },
  { action: 'host_group.updated', labelKey: 'audit.action.hostGroupUpdated' },
  { action: 'host_group.deleted', labelKey: 'audit.action.hostGroupDeleted' },
  { action: 'known_host.trusted', labelKey: 'audit.action.knownHostTrusted' },
  { action: 'known_host.removed', labelKey: 'audit.action.knownHostRemoved' },
  { action: 'terminal.session.created', labelKey: 'audit.action.terminalSessionCreated' },
  { action: 'terminal.session.renamed', labelKey: 'audit.action.terminalSessionRenamed' },
  { action: 'terminal.session.suspended', labelKey: 'audit.action.terminalSessionSuspended' },
  { action: 'terminal.session.resumed', labelKey: 'audit.action.terminalSessionResumed' },
  { action: 'terminal.session.ended', labelKey: 'audit.action.terminalSessionEnded' },
  { action: 'terminal.session.deleted', labelKey: 'audit.action.terminalSessionDeleted' },
  { action: 'sftp.mkdir', labelKey: 'audit.action.sftpMkdir' },
  { action: 'sftp.rename', labelKey: 'audit.action.sftpRename' },
  { action: 'sftp.copy', labelKey: 'audit.action.sftpCopy' },
  { action: 'sftp.move', labelKey: 'audit.action.sftpMove' },
  { action: 'sftp.delete', labelKey: 'audit.action.sftpDelete' },
  { action: 'sftp.chmod', labelKey: 'audit.action.sftpChmod' },
  { action: 'sftp.upload', labelKey: 'audit.action.sftpUpload' },
  { action: 'api_key.created', labelKey: 'audit.action.apiKeyCreated' },
  { action: 'api_key.updated', labelKey: 'audit.action.apiKeyUpdated' },
  { action: 'api_key.revoked', labelKey: 'audit.action.apiKeyRevoked' },
  { action: 'agent.terminal.attached', labelKey: 'audit.action.agentTerminalAttached' },
  { action: 'agent.terminal.detached', labelKey: 'audit.action.agentTerminalDetached' },
  { action: 'agent.command.executed', labelKey: 'audit.action.agentCommandExecuted' },
  { action: 'agent.command.failed', labelKey: 'audit.action.agentCommandFailed' },
];

const ACTION_LABELS = new Map(AUDIT_ACTION_OPTIONS.map((item) => [item.action, item.labelKey]));

export function auditActionLabel(action: string, t: TFunction): string {
  const key = ACTION_LABELS.get(action);
  return key ? t(key) : action;
}

/** Readable label for a details key; unknown keys keep the raw key. */
export function detailLabel(key: string, t: TFunction): string {
  return t(`audit.detail.key.${key}` as MessageKey) || key;
}

/** Formats a details value as plain text. React escapes it on render. */
export function formatDetailValue(value: unknown): string {
  if (value === null) return 'null';
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}
