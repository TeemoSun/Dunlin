import type { Host, HostCredentialInput, HostGroup, HostInput } from '../../api/types';
import type { TFunction } from '../../i18n/types';

export interface EnvRow {
  id: number;
  key: string;
  value: string;
}

export interface ServerFormState {
  name: string;
  groupId: string;
  address: string;
  port: string;
  username: string;
  authType: 'password' | 'private_key';
  term: string;
  color: string;
  icon: string;
  notes: string;
  sortOrder: string;
  env: EnvRow[];
  jumpHostId: string;
  proxyType: 'none' | 'socks5' | 'http';
  proxyHost: string;
  proxyPort: string;
  proxyUsername: string;
  password: string;
  privateKey: string;
  passphrase: string;
  proxyPassword: string;
  replaceCredential: boolean;
  replaceProxyPassword: boolean;
}

let envRowSeq = 0;

export function nextEnvRowId(): number {
  envRowSeq += 1;
  return envRowSeq;
}

export const DEFAULT_TERM = 'xterm-256color';

export function formStateFromHost(host: Host | null): ServerFormState {
  if (!host) {
    return {
      name: '',
      groupId: '',
      address: '',
      port: '22',
      username: '',
      authType: 'password',
      term: DEFAULT_TERM,
      color: '',
      icon: '',
      notes: '',
      sortOrder: '0',
      env: [],
      jumpHostId: '',
      proxyType: 'none',
      proxyHost: '',
      proxyPort: '',
      proxyUsername: '',
      password: '',
      privateKey: '',
      passphrase: '',
      proxyPassword: '',
      replaceCredential: false,
      replaceProxyPassword: false,
    };
  }
  return {
    name: host.name,
    groupId: host.group_id === null ? '' : String(host.group_id),
    address: host.address,
    port: String(host.port),
    username: host.username,
    authType: host.auth_type,
    term: host.term,
    color: host.color,
    icon: host.icon,
    notes: host.notes,
    sortOrder: String(host.sort_order),
    env: Object.entries(host.env).map(([key, value]) => ({ id: nextEnvRowId(), key, value })),
    jumpHostId: host.jump_host_id === null ? '' : String(host.jump_host_id),
    proxyType:
      host.proxy.type === 'socks5' || host.proxy.type === 'http' ? host.proxy.type : 'none',
    proxyHost: host.proxy.host,
    proxyPort: host.proxy.port > 0 ? String(host.proxy.port) : '',
    proxyUsername: host.proxy.username,
    password: '',
    privateKey: '',
    passphrase: '',
    proxyPassword: '',
    replaceCredential: false,
    replaceProxyPassword: false,
  };
}

/** An integer string, as accepted for port / sort_order fields. */
export function parseInteger(value: string): number | null {
  if (!/^-?\d+$/.test(value.trim())) return null;
  const parsed = Number(value.trim());
  return Number.isSafeInteger(parsed) ? parsed : null;
}

export function hasMatchingCredential(host: Host): boolean {
  return host.auth_type === 'password' ? host.credential.password : host.credential.private_key;
}

/**
 * Whether the SSH credential inputs are visible for the given host and
 * authentication type. A stored credential is only replaced when the user asks
 * for it; an absent credential always offers the entry fields.
 */
export function showsSshCredentialEntry(
  host: Host | null,
  authType: 'password' | 'private_key',
  replace: boolean,
): boolean {
  if (!host) return true;
  if (replace) return true;
  if (host.auth_type !== authType) return true;
  return !hasMatchingCredential(host);
}

export function showsProxyCredentialEntry(
  host: Host | null,
  proxyType: 'none' | 'socks5' | 'http',
  replace: boolean,
): boolean {
  if (proxyType === 'none') return false;
  if (!host) return true;
  if (replace) return true;
  return !host.proxy.has_password;
}

/** Depth of a host in the jump-host chain (0 = connects directly). */
export function jumpChainDepth(hosts: Host[], hostId: number): number {
  const byId = new Map(hosts.map((host) => [host.id, host]));
  const seen = new Set<number>();
  let depth = 0;
  let current = byId.get(hostId);
  while (current && current.jump_host_id !== null) {
    if (seen.has(current.id)) break;
    seen.add(current.id);
    depth += 1;
    current = byId.get(current.jump_host_id);
  }
  return depth;
}

function jumpChainIncludes(hosts: Host[], hostId: number, targetId: number): boolean {
  const byId = new Map(hosts.map((host) => [host.id, host]));
  const seen = new Set<number>();
  let current = byId.get(hostId);
  while (current && current.jump_host_id !== null) {
    if (current.jump_host_id === targetId) return true;
    if (seen.has(current.id)) break;
    seen.add(current.id);
    current = byId.get(current.jump_host_id);
  }
  return false;
}

export const MAX_JUMP_HOPS = 5;

/**
 * Jump-host candidates for a host form: saved hosts other than the host being
 * edited, with no loop through it and a chain no deeper than 5 hops. The
 * backend enforces the same rules; this keeps impossible choices out of the
 * select in the first place.
 */
export function jumpHostCandidates(hosts: Host[], selfId: number | null): Host[] {
  return hosts
    .filter((host) => host.id !== selfId)
    .filter((host) => (selfId === null ? true : !jumpChainIncludes(hosts, host.id, selfId)))
    .filter((host) => jumpChainDepth(hosts, host.id) + 1 <= MAX_JUMP_HOPS);
}

/**
 * Servers list order: group order first (ungrouped last), then the host's own
 * sort_order and id, matching how the rail groups the same data.
 */
export function sortServers(hosts: Host[], groups: HostGroup[]): Host[] {
  const orderedGroups = [...groups].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
  const rank = new Map(orderedGroups.map((group, index) => [group.id, index]));
  const ungroupedRank = orderedGroups.length;
  return [...hosts].sort((a, b) => {
    const rankA = a.group_id !== null && rank.has(a.group_id) ? rank.get(a.group_id)! : ungroupedRank;
    const rankB = b.group_id !== null && rank.has(b.group_id) ? rank.get(b.group_id)! : ungroupedRank;
    return rankA - rankB || a.sort_order - b.sort_order || a.id - b.id;
  });
}

export interface BuiltHost {
  input: HostInput;
  fieldErrors: Record<string, string>;
  credential?: HostCredentialInput;
  proxyPassword?: string;
}

const ENV_KEY_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/;

/**
 * Validates the form and builds the exact HostInput the API expects. Client
 * validation only covers the obvious cases; the backend stays authoritative and
 * its `validation_error` is shown next to the form.
 */
export function buildHostInput(
  state: ServerFormState,
  host: Host | null,
  t: TFunction,
): BuiltHost {
  const fieldErrors: Record<string, string> = {};

  const name = state.name.trim();
  if (name.length < 1) fieldErrors.name = t('servers.validation.name');
  else if (name.length > 100) fieldErrors.name = t('servers.validation.name');

  const address = state.address.trim();
  if (address.length < 1 || /\s/.test(address) || address.includes('/')) {
    fieldErrors.address = t('servers.validation.address');
  }

  const port = parseInteger(state.port);
  if (port === null || port < 1 || port > 65535) {
    fieldErrors.port = t('servers.validation.port');
  }

  const username = state.username.trim();
  if (username.length < 1 || /\s/.test(username)) {
    fieldErrors.username = t('servers.validation.username');
  }

  const term = state.term.trim() === '' ? DEFAULT_TERM : state.term.trim();
  if (/\s/.test(term)) fieldErrors.term = t('servers.validation.term');

  const sortOrder = parseInteger(state.sortOrder === '' ? '0' : state.sortOrder);
  if (sortOrder === null) fieldErrors.sortOrder = t('servers.validation.sortOrder');

  if (state.notes.length > 4096) fieldErrors.notes = t('servers.validation.notes');

  const env: Record<string, string> = {};
  const seenKeys = new Set<string>();
  for (const row of state.env) {
    const key = row.key.trim();
    const value = row.value;
    if (key === '' && value === '') continue;
    if (!ENV_KEY_PATTERN.test(key) || key.length > 64) {
      fieldErrors[`env-${row.id}`] = t('servers.validation.envName');
      continue;
    }
    if (value.length > 1024) {
      fieldErrors[`env-${row.id}`] = t('servers.validation.envValue');
      continue;
    }
    if (seenKeys.has(key)) {
      fieldErrors[`env-${row.id}`] = t('servers.validation.envDuplicate', { name: key });
      continue;
    }
    seenKeys.add(key);
    env[key] = value;
  }

  const proxyType = state.proxyType;
  if (proxyType !== 'none') {
    const proxyHost = state.proxyHost.trim();
    if (proxyHost === '' || /\s/.test(proxyHost)) {
      fieldErrors.proxyHost = t('servers.validation.proxyHost');
    }
    const proxyPort = parseInteger(state.proxyPort);
    if (proxyPort === null || proxyPort < 1 || proxyPort > 65535) {
      fieldErrors.proxyPort = t('servers.validation.proxyPort');
    }
  }

  // Credential drafts are only written when the entry fields are actually in
  // use for the selected auth type. A hidden draft is never submitted.
  let credential: HostCredentialInput | undefined;
  if (showsSshCredentialEntry(host, state.authType, state.replaceCredential)) {
    if (state.authType === 'password') {
      if (state.password.length > 0) {
        credential = { auth_type: 'password', password: state.password };
      } else if (host && state.replaceCredential) {
        fieldErrors.credential = t('servers.validation.credentialPassword');
      }
    } else if (state.privateKey.length > 0) {
      credential = {
        auth_type: 'private_key',
        private_key: state.privateKey,
        ...(state.passphrase.length > 0 ? { passphrase: state.passphrase } : {}),
      };
    } else if (state.passphrase.length > 0) {
      fieldErrors.credential = t('servers.validation.credentialKey');
    } else if (host && state.replaceCredential) {
      fieldErrors.credential = t('servers.validation.credentialKey');
    }
  }

  let proxyPassword: string | undefined;
  if (showsProxyCredentialEntry(host, proxyType, state.replaceProxyPassword)) {
    if (state.proxyPassword.length > 0) {
      proxyPassword = state.proxyPassword;
    } else if (host && state.replaceProxyPassword) {
      fieldErrors.proxyPassword = t('servers.validation.proxyPassword');
    }
  }

  const jumpHostId = state.jumpHostId === '' ? null : parseInteger(state.jumpHostId);

  const input: HostInput = {
    name,
    group_id: state.groupId === '' ? null : Number(state.groupId),
    sort_order: sortOrder ?? 0,
    color: state.color.trim(),
    icon: state.icon.trim(),
    notes: state.notes,
    address,
    port: port ?? 22,
    username,
    term,
    env,
    auth_type: state.authType,
    jump_host_id: jumpHostId,
    proxy_type: proxyType,
    proxy_host: proxyType === 'none' ? '' : state.proxyHost.trim(),
    proxy_port: proxyType === 'none' ? 0 : parseInteger(state.proxyPort) ?? 0,
    proxy_username: proxyType === 'none' ? '' : state.proxyUsername.trim(),
  };

  return { input, fieldErrors, credential, proxyPassword };
}
