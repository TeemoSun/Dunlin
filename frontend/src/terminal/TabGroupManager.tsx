import { Button } from '../components/Button';
import { Dialog } from '../components/Dialog';
import { IconButton } from '../components/IconButton';
import { useI18n } from '../i18n/I18nProvider';
import type { TabGroup } from './tabModel';

/**
 * Lightweight manager for client-side tab groups: create, rename, delete. A
 * group is only a view over the flat tab list — deleting it moves its tabs
 * back to "No group" and never touches the sessions.
 */
export function TabGroupManager({
  groups,
  counts,
  onClose,
  onCreate,
  onRename,
  onDelete,
}: {
  groups: TabGroup[];
  counts: Record<string, number>;
  onClose: () => void;
  onCreate(): void;
  onRename(group: TabGroup): void;
  onDelete(group: TabGroup): void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      title={t('terminal.tab.group.manageTitle')}
      description={t('terminal.tab.group.manageText')}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose}>{t('common.close')}</Button>
          <Button variant="primary" icon="plus" onClick={onCreate}>
            {t('terminal.tab.group.new')}
          </Button>
        </>
      }
    >
      {groups.length === 0 ? (
        <p className="term-dialog-text">{t('terminal.tab.group.empty')}</p>
      ) : (
        <ul className="term-group-list">
          {groups.map((group) => (
            <li key={group.id} className="term-group-row">
              <span className="term-group-name">{group.name}</span>
              <span className="term-group-count">
                {t('terminal.tab.group.members', { count: counts[group.id] ?? 0 })}
              </span>
              <IconButton
                icon="edit"
                label={t('terminal.tab.group.rename')}
                onClick={() => onRename(group)}
              />
              <IconButton
                icon="trash"
                label={t('terminal.tab.group.delete')}
                onClick={() => onDelete(group)}
              />
            </li>
          ))}
        </ul>
      )}
    </Dialog>
  );
}
