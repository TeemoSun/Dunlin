import { useEffect, useMemo, useRef, useState } from 'react';
import { ApiError } from '../api/client';
import { deleteHost, testHost } from '../api/endpoints';
import type { Host, TestResult } from '../api/types';
import { AppShell } from '../components/AppShell';
import { Button } from '../components/Button';
import { Dialog, DialogNotice } from '../components/Dialog';
import { Icon } from '../components/Icon';
import { IconButton } from '../components/IconButton';
import { StatusDot } from '../components/StatusDot';
import { ViewToolbar } from '../components/ViewToolbar';
import { useHosts } from '../hosts/HostsProvider';
import {
  hostAuthText,
  hostLatencyText,
  hostStatus,
  sortGroups,
} from '../hosts/presentation';
import { errorCopy, type ErrorCopy } from '../i18n/errors';
import { hostColor, hostIconName } from '../hosts/appearance';
import { useI18n } from '../i18n/I18nProvider';
import { ViewState } from './ViewState';
import { GroupManager } from './servers/GroupManager';
import { HostKeyDialog } from './servers/HostKeyDialog';
import { ServerForm } from './servers/ServerForm';
import { sortServers } from './servers/servers';
import { Skeleton } from '../components/Skeleton';

type Selection = number | 'new' | null;

export function ServersPage() {
  const { t, lang } = useI18n();
  const { hosts, groups, status, reload, setHosts, setGroups } = useHosts();
  const [selection, setSelection] = useState<Selection>(null);
  const [groupsOpen, setGroupsOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Host | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [rowFailure, setRowFailure] = useState<ErrorCopy | null>(null);
  const [testingHost, setTestingHost] = useState<number | null>(null);
  // A row-level connection test that hit an untrusted or changed host key.
  // The dialog mirrors the one in the edit form (the form's Test action).
  const [rowKey, setRowKey] = useState<{ host: Host; result: TestResult } | null>(null);
  const formRef = useRef<HTMLDivElement>(null);

  const orderedHosts = useMemo(() => sortServers(hosts, groups), [hosts, groups]);
  const orderedGroups = useMemo(() => sortGroups(groups), [groups]);
  const hostNames = useMemo(() => new Map(hosts.map((host) => [host.id, host.name])), [hosts]);

  // The selected host falls back to the first server when the selected one is
  // gone (deleted, or the list refreshed); "new" keeps a blank form open.
  const selectedHost: Host | null =
    selection === 'new'
      ? null
      : (orderedHosts.find((host) => host.id === selection) ?? orderedHosts[0] ?? null);
  const selectedKey =
    selection === 'new' || selectedHost === null ? 'new' : String(selectedHost.id);

  // A list refresh that removes the selected host should not leave a dangling
  // selection; dropping it lets the first-host fallback take over.
  useEffect(() => {
    if (typeof selection === 'number' && !hosts.some((host) => host.id === selection)) {
      setSelection(null);
    }
  }, [hosts, selection]);

  const hostCounts = useMemo(() => {
    const counts: Record<number, number> = {};
    for (const host of hosts) {
      if (host.group_id !== null) {
        counts[host.group_id] = (counts[host.group_id] ?? 0) + 1;
      }
    }
    return counts;
  }, [hosts]);

  function selectHost(host: Host) {
    setRowFailure(null);
    setSelection(host.id);
    // On the stacked mobile layout the form sits below the list; bring it
    // into view after the selection renders.
    window.setTimeout(() => {
      formRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' });
    }, 0);
  }

  function applyHost(updated: Host) {
    const rest = hosts.filter((host) => host.id !== updated.id);
    setHosts(sortServers([...rest, updated], groups));
  }

  async function handleRowDelete() {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    setRowFailure(null);
    try {
      await deleteHost(deleteTarget.id);
      const next = hosts.filter((host) => host.id !== deleteTarget.id);
      setHosts(next);
      if (selection === deleteTarget.id) {
        setSelection(null);
      }
      setDeleteTarget(null);
    } catch (error) {
      setRowFailure(errorCopy(error, t, lang));
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  }

  async function handleRowTest(host: Host) {
    if (testingHost !== null) return;
    setRowFailure(null);
    setTestingHost(host.id);
    try {
      const result = await testHost(host.id);
      const probe = result.ok
        ? {
            ok: true,
            latency_ms: result.latency_ms ?? undefined,
            checked_at: new Date().toISOString(),
          }
        : {
            ok: false,
            error_code: result.code,
            checked_at: new Date().toISOString(),
          };
      const updated = { ...host, last_probe: probe };
      applyHost(updated);
      if (!result.ok) {
        setSelection(host.id);
        if (result.code === 'host_key_unverified' || result.code === 'host_key_mismatch') {
          setRowKey({ host: updated, result });
        } else {
          setRowFailure(
            errorCopy(new ApiError(result.code ?? 'connection_failed', result.message ?? '', 200), t, lang),
          );
        }
      }
    } catch (error) {
      setRowFailure(errorCopy(error, t, lang));
    } finally {
      setTestingHost(null);
    }
  }

  function addServer() {
    setRowFailure(null);
    setSelection('new');
    window.setTimeout(() => {
      formRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' });
    }, 0);
  }

  return (
    <AppShell
      activeControl="servers"
      title={t('pages.servers.title')}
      subtitle={t('pages.servers.subtitle')}
      back={{ to: '/', label: t('topbar.backToHosts') }}
    >
      <ViewToolbar
        title={t('servers.list.title')}
        meta={t('servers.list.meta', {
          hosts: hosts.length,
          groups: orderedGroups.length,
        })}
        actions={
          <Button variant="primary" icon="plus" onClick={addServer}>
            {t('servers.add')}
          </Button>
        }
      />

      {rowFailure ? (
        <div className="notice is-danger" role="alert">
          <Icon name={rowFailure.icon} />
          <div className="notice-copy">
            <p className="notice-title">{rowFailure.title}</p>
            <p className="notice-text">{rowFailure.text}</p>
          </div>
        </div>
      ) : null}

      {status === 'error' && hosts.length === 0 ? (
        <ViewState
          icon="server"
          tone="danger"
          title={t('rail.loadError')}
          actions={
            <Button variant="primary" onClick={reload}>
              {t('common.retry')}
            </Button>
          }
        />
      ) : status === 'loading' && hosts.length === 0 ? (
        <Skeleton label={t('servers.loading')} rows={6} columns={5} />
      ) : hosts.length === 0 && selection !== 'new' ? (
        <ViewState
          icon="server"
          title={t('servers.empty.title')}
          text={t('servers.empty.text')}
          actions={
            <Button variant="primary" icon="plus" onClick={addServer}>
              {t('servers.add')}
            </Button>
          }
          note={t('servers.empty.note')}
        />
      ) : (
        <div className="servers-layout">
          <div className="data-panel server-list-panel">
            <div className="table-scroll">
              <table className="data-table servers-table">
                <caption className="visually-hidden">{t('servers.list.caption')}</caption>
                <thead>
                  <tr>
                    <th scope="col">{t('servers.columns.host')}</th>
                    <th scope="col">{t('servers.columns.group')}</th>
                    <th scope="col">{t('servers.columns.connection')}</th>
                    <th scope="col">{t('servers.columns.auth')}</th>
                    <th scope="col">{t('servers.columns.latency')}</th>
                    <th scope="col" className="actions-col">
                      <span className="visually-hidden">{t('servers.columns.actions')}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {orderedHosts.map((host) => {
                    const hostStatusValue = hostStatus(host);
                    const jumpName =
                      host.jump_host_id !== null
                        ? hostNames.get(host.jump_host_id)
                        : undefined;
                    const active = selectedHost?.id === host.id && selection !== 'new';
                    return (
                      <tr
                        key={host.id}
                        className={active ? 'is-selected' : undefined}
                        onClick={() => selectHost(host)}
                      >
                        <td>
                          <span className="cell-name">
                            <StatusDot tone={hostStatusValue} />
                            {hostIconName(host) ? (
                              <Icon
                                name={hostIconName(host)!}
                                className="host-cell-icon"
                                data-color={hostColor(host)?.value ?? ''}
                              />
                            ) : null}
                            <span>{host.name}</span>
                            {hostColor(host) ? (
                              <span
                                className="host-color-swatch"
                                data-color={hostColor(host)!.value}
                                aria-hidden="true"
                              />
                            ) : null}
                          </span>
                          <div className="cell-mono server-address">
                            {host.username}@{host.address}
                            {host.port !== 22 ? `:${host.port}` : ''}
                          </div>
                        </td>
                        <td>
                          {host.group_id !== null
                            ? orderedGroups.find((group) => group.id === host.group_id)?.name ?? '—'
                            : '—'}
                        </td>
                        <td>
                          {host.jump_host_id !== null
                            ? t('servers.connection.via', {
                                host: jumpName ?? `#${host.jump_host_id}`,
                              })
                            : host.proxy.type !== 'none'
                              ? t('servers.connection.proxy', { type: host.proxy.type.toUpperCase() })
                              : t('servers.connection.direct')}
                        </td>
                        <td>{hostAuthText(host, t)}</td>
                        <td className="cell-mono">
                          {host.last_probe ? hostLatencyText(host, t) : t('rail.status.unknown')}
                        </td>
                        <td className="actions-col" onClick={(event) => event.stopPropagation()}>
                          <IconButton
                            icon="play"
                            label={t('servers.row.test', { host: host.name })}
                            onClick={() => handleRowTest(host)}
                            disabled={testingHost !== null || status !== 'ready'}
                          />
                          <IconButton
                            icon="edit"
                            label={t('servers.row.edit', { host: host.name })}
                            onClick={() => selectHost(host)}
                          />
                          <IconButton
                            icon="trash"
                            label={t('servers.row.delete', { host: host.name })}
                            onClick={() => {
                              setRowFailure(null);
                              setDeleteTarget(host);
                            }}
                          />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>

          <div className="server-form-slot" ref={formRef}>
            <ServerForm
              key={selectedKey}
              host={selectedHost}
              hosts={hosts}
              groups={orderedGroups}
              onCancel={() => setSelection(null)}
              onSaved={(saved) => {
                applyHost(saved);
                setSelection(saved.id);
              }}
              onDeleted={(id) => {
                setHosts(hosts.filter((host) => host.id !== id));
                setSelection(null);
              }}
              onChanged={applyHost}
              onManageGroups={() => setGroupsOpen(true)}
              onReloadHosts={() => {
                // Reload through the provider so the rail, list and host key
                // record stay in sync; the page keeps its selection.
                reload();
                return Promise.resolve();
              }}
            />
          </div>
        </div>
      )}

      {rowKey ? (
        <HostKeyDialog
          key={`${rowKey.result.code}:${rowKey.result.host_key?.fingerprint_sha256 ?? ''}:${rowKey.host.id}`}
          result={rowKey.result}
          hostName={rowKey.host.name}
          pinnedId={rowKey.host.host_key?.id ?? null}
          onClose={() => setRowKey(null)}
          onTrusted={() => {
            const host = rowKey.host;
            setRowKey(null);
            reload();
            // Re-run the test after the trust so the row shows the new probe.
            window.setTimeout(() => {
              void handleRowTest(host);
            }, 0);
          }}
          onForgotten={() => {
            // The dialog already deleted the pinned record (DELETE
            // /known-hosts/{id}) and keeps itself open with the "pinned key
            // removed" guidance; here only the list needs refreshing.
            reload();
          }}
        />
      ) : null}

      {groupsOpen ? (
        <GroupManager
          groups={orderedGroups}
          hostCounts={hostCounts}
          onClose={() => setGroupsOpen(false)}
          onChanged={() => {
            // Group changes can change ordering and names on hosts; ask the
            // provider for a fresh, consistent pair of lists.
            reload();
          }}
          onGroups={(next) => setGroups(next)}
        />
      ) : null}

      {deleteTarget ? (
        <Dialog
          title={t('servers.delete.title', { host: deleteTarget.name })}
          description={t('servers.delete.text')}
          onClose={() => setDeleteTarget(null)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setDeleteTarget(null)} disabled={deleting}>
                {t('common.cancel')}
              </Button>
              <Button variant="danger" icon="trash" onClick={handleRowDelete} disabled={deleting}>
                {deleting ? t('servers.delete.deleting') : t('servers.delete.confirm')}
              </Button>
            </>
          }
        >
          <DialogNotice icon="info">{t('servers.delete.knownHosts')}</DialogNotice>
        </Dialog>
      ) : null}
    </AppShell>
  );
}
