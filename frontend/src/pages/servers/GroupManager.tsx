import { useEffect, useState, type FormEvent } from 'react';
import {
  createHostGroup,
  deleteHostGroup,
  updateHostGroup,
} from '../../api/endpoints';
import type { HostGroup } from '../../api/types';
import { Button } from '../../components/Button';
import { Dialog, DialogNotice } from '../../components/Dialog';
import { InputField } from '../../components/Field';
import { Icon } from '../../components/Icon';
import { Spinner } from '../../components/Spinner';
import { errorCopy, type ErrorCopy } from '../../i18n/errors';
import { useI18n } from '../../i18n/I18nProvider';
import { sortGroups } from '../../hosts/presentation';

interface GroupManagerProps {
  groups: HostGroup[];
  /** Number of hosts assigned to each group; used to explain what a delete does. */
  hostCounts: Record<number, number>;
  onClose: () => void;
  onChanged: () => void;
  /** Apply the new group list immediately so selects update before the reload. */
  onGroups: (groups: HostGroup[]) => void;
}

/**
 * Small management dialog for host groups: create, rename and delete. A delete
 * leaves its hosts ungrouped (the API never deletes hosts); the dialog says so
 * before the action.
 */
export function GroupManager({
  groups,
  hostCounts,
  onClose,
  onChanged,
  onGroups,
}: GroupManagerProps) {
  const { t, lang } = useI18n();
  const [newName, setNewName] = useState('');
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState('');
  const [failure, setFailure] = useState<ErrorCopy | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<HostGroup | null>(null);
  const [fieldError, setFieldError] = useState<string | null>(null);

  useEffect(() => {
    setFailure(null);
  }, [groups]);

  // If the group being renamed disappears (e.g. a concurrent reload), drop
  // the rename row so the list does not keep a stale editor open.
  useEffect(() => {
    if (editingId !== null && !groups.some((group) => group.id === editingId)) {
      setEditingId(null);
      setEditName('');
    }
  }, [groups, editingId]);

  function validateName(value: string): string | null {
    const trimmed = value.trim();
    if (trimmed.length < 1 || trimmed.length > 64) return t('servers.groups.nameError');
    return null;
  }

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setFailure(null);
    const error = validateName(newName);
    setFieldError(error);
    if (error) return;
    setBusy('create');
    try {
      const nextSortOrder = groups.reduce((max, group) => Math.max(max, group.sort_order), -1) + 1;
      const created = await createHostGroup({ name: newName.trim(), sort_order: nextSortOrder });
      onGroups(sortGroups([...groups, created]));
      setNewName('');
      onChanged();
    } catch (caught) {
      setFailure(errorCopy(caught, t, lang));
    } finally {
      setBusy(null);
    }
  }

  async function handleRename(event: FormEvent<HTMLFormElement>, group: HostGroup) {
    event.preventDefault();
    if (busy) return;
    setFailure(null);
    const error = validateName(editName);
    if (error) {
      setFieldError(error);
      return;
    }
    setFieldError(null);
    setBusy(`rename-${group.id}`);
    try {
      const updated = await updateHostGroup(group.id, {
        name: editName.trim(),
        sort_order: group.sort_order,
      });
      onGroups(sortGroups(groups.map((item) => (item.id === group.id ? updated : item))));
      setEditingId(null);
      setEditName('');
      onChanged();
    } catch (caught) {
      setFailure(errorCopy(caught, t, lang));
    } finally {
      setBusy(null);
    }
  }

  async function handleDelete(group: HostGroup) {
    if (busy) return;
    setFailure(null);
    setBusy(`delete-${group.id}`);
    try {
      await deleteHostGroup(group.id);
      onGroups(groups.filter((item) => item.id !== group.id));
      setConfirmDelete(null);
      if (editingId === group.id) {
        setEditingId(null);
        setEditName('');
      }
      onChanged();
    } catch (caught) {
      setFailure(errorCopy(caught, t, lang));
      setConfirmDelete(null);
    } finally {
      setBusy(null);
    }
  }

  const ordered = sortGroups(groups);
  const deleteCount = confirmDelete ? hostCounts[confirmDelete.id] ?? 0 : 0;

  return (
    <>
      <Dialog
        title={t('servers.groups.title')}
        description={t('servers.groups.description')}
        onClose={onClose}
        size="wide"
        actions={<Button onClick={onClose}>{t('common.close')}</Button>}
      >
        {failure ? (
          <div className="notice is-danger" role="alert">
            <Icon name={failure.icon} />
            <div className="notice-copy">
              <p className="notice-title">{failure.title}</p>
              <p className="notice-text">{failure.text}</p>
            </div>
          </div>
        ) : null}

        <form className="group-create" onSubmit={handleCreate} noValidate>
          <InputField
            label={t('servers.groups.newName')}
            value={newName}
            error={fieldError ?? undefined}
            placeholder={t('servers.groups.namePlaceholder')}
            onChange={(event) => setNewName(event.target.value)}
            maxLength={64}
          />
          <Button type="submit" icon={busy === 'create' ? undefined : 'plus'} disabled={busy !== null}>
            {busy === 'create' ? (
              <>
                <Spinner size={14} />
                {t('servers.groups.creating')}
              </>
            ) : (
              t('servers.groups.create')
            )}
          </Button>
        </form>

        {ordered.length === 0 ? (
          <p className="field-hint group-empty">{t('servers.groups.empty')}</p>
        ) : (
          <ul className="group-list">
            {ordered.map((group) => {
              const count = hostCounts[group.id] ?? 0;
              const editing = editingId === group.id;
              return (
                <li key={group.id} className="group-row">
                  {editing ? (
                    <form
                      className="group-rename"
                      onSubmit={(event) => handleRename(event, group)}
                      noValidate
                    >
                      <InputField
                        label={t('servers.groups.renameLabel', { name: group.name })}
                        value={editName}
                        onChange={(event) => setEditName(event.target.value)}
                        maxLength={64}
                        autoFocus
                      />
                      <div className="group-row-actions">
                        <Button type="submit" variant="primary" disabled={busy !== null}>
                          {t('servers.groups.save')}
                        </Button>
                        <Button
                          onClick={() => {
                            setEditingId(null);
                            setEditName('');
                            setFieldError(null);
                          }}
                          disabled={busy !== null}
                        >
                          {t('common.cancel')}
                        </Button>
                      </div>
                    </form>
                  ) : (
                    <>
                      <div className="group-copy">
                        <span className="group-name">{group.name}</span>
                        <span className="group-meta">
                          {t('servers.groups.hostCount', { count })}
                        </span>
                      </div>
                      <div className="group-row-actions">
                        <Button
                          onClick={() => {
                            setEditingId(group.id);
                            setEditName(group.name);
                            setFieldError(null);
                          }}
                          disabled={busy !== null}
                        >
                          {t('servers.groups.rename')}
                        </Button>
                        <Button
                          variant="danger"
                          onClick={() => setConfirmDelete(group)}
                          disabled={busy !== null}
                        >
                          {t('servers.groups.delete')}
                        </Button>
                      </div>
                    </>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Dialog>

      {confirmDelete ? (
        <Dialog
          title={t('servers.groups.deleteTitle', { name: confirmDelete.name })}
          description={t('servers.groups.deleteText', { count: deleteCount })}
          onClose={() => setConfirmDelete(null)}
          tone="danger"
          actions={
            <>
              <Button onClick={() => setConfirmDelete(null)} disabled={busy !== null}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="danger"
                icon="trash"
                onClick={() => handleDelete(confirmDelete)}
                disabled={busy !== null}
              >
                {busy === `delete-${confirmDelete.id}`
                  ? t('servers.groups.deleting')
                  : t('servers.groups.deleteConfirm')}
              </Button>
            </>
          }
        >
          {deleteCount > 0 ? (
            <DialogNotice icon="info">{t('servers.groups.deleteNotice')}</DialogNotice>
          ) : null}
        </Dialog>
      ) : null}
    </>
  );
}
