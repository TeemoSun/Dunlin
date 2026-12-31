import type { Host, HostGroup } from '../api/types';
import type { TFunction } from '../i18n/types';

export type HostStatus = 'online' | 'offline' | 'unknown';

export function hostStatus(host: Host): HostStatus {
  if (!host.last_probe) return 'unknown';
  return host.last_probe.ok ? 'online' : 'offline';
}

export function hostStatusText(host: Host, t: TFunction): string {
  const status = hostStatus(host);
  if (status === 'online') return t('rail.status.online');
  if (status === 'offline') return t('rail.status.offline');
  return t('rail.status.unknown');
}

export function hostLatencyText(host: Host, t: TFunction): string {
  const probe = host.last_probe;
  if (!probe) return '—';
  if (probe.ok && typeof probe.latency_ms === 'number') {
    return t('rail.latency', { ms: probe.latency_ms });
  }
  return t('rail.status.offline');
}

export function hostAuthText(host: Host, t: TFunction): string {
  return host.auth_type === 'private_key' ? t('host.auth.key') : t('host.auth.password');
}

export function hostUserAtAddress(host: Host): string {
  const suffix = host.port !== 22 ? `:${host.port}` : '';
  return `${host.username}@${host.address}${suffix}`;
}

export interface HostGroupSection {
  key: string;
  name: string | null;
  hosts: Host[];
}

export function sortHosts(hosts: Host[]): Host[] {
  return [...hosts].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
}

export function sortGroups(groups: HostGroup[]): HostGroup[] {
  return [...groups].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id);
}

/**
 * Builds the rail's group sections. Sections with no hosts are omitted; when
 * the deployment defines no groups at all the hosts are shown ungrouped
 * without a redundant header.
 */
export function groupHosts(hosts: Host[], groups: HostGroup[]): HostGroupSection[] {
  const orderedHosts = sortHosts(hosts);
  const orderedGroups = sortGroups(groups);

  if (orderedGroups.length === 0) {
    return orderedHosts.length > 0 ? [{ key: 'all', name: null, hosts: orderedHosts }] : [];
  }

  const knownGroupIds = new Set(orderedGroups.map((group) => group.id));
  const sections: HostGroupSection[] = [];

  for (const group of orderedGroups) {
    const grouped = orderedHosts.filter((host) => host.group_id === group.id);
    if (grouped.length > 0) {
      sections.push({ key: `group-${group.id}`, name: group.name, hosts: grouped });
    }
  }

  const ungrouped = orderedHosts.filter(
    (host) => host.group_id === null || !knownGroupIds.has(host.group_id),
  );
  if (ungrouped.length > 0) {
    sections.push({ key: 'ungrouped', name: null, hosts: ungrouped });
  }

  return sections;
}
