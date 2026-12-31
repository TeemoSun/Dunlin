import { useEffect, useRef } from 'react';
import { Icon } from '../components/Icon';
import { IconButton } from '../components/IconButton';
import { useI18n } from '../i18n/I18nProvider';
import { cx } from '../lib/cx';
import type { TerminalSession } from '../api/types';
import type { ConnectionStatus } from './connection';
import { tabSections, type TabGroup } from './tabModel';

export interface TabDropTarget {
  id: string;
  position: 'before' | 'after';
}

export interface TabBarProps {
  sessions: TerminalSession[];
  activeId: string | null;
  statuses: Record<string, ConnectionStatus | null>;
  remoteTitles: Record<string, string>;
  unread: Record<string, boolean>;
  groups: TabGroup[];
  groupOf: Record<string, string>;
  dragId: string | null;
  dropTarget: TabDropTarget | null;
  dropGroup: string | null;
  renamingId: string | null;
  renameDraft: string;
  renameError: string | null;
  onSelect(sessionId: string): void;
  onClose(sessionId: string): void;
  onRenameStart(sessionId: string): void;
  onRenameChange(value: string): void;
  onRenameCommit(): void;
  onRenameCancel(): void;
  onMenu(sessionId: string, anchor: { x: number; y: number }): void;
  onGroupMenu(groupId: string, anchor: { x: number; y: number }): void;
  onToggleGroup(groupId: string): void;
  onGroupDropTarget(groupId: string | null): void;
  onMoveGroup(sessionId: string, groupId: string): void;
  onDragStart(sessionId: string): void;
  onDragOverTab(sessionId: string, position: 'before' | 'after'): void;
  onDragEnd(): void;
  onDropTab(sessionId: string): void;
}

function TabRename({
  value,
  error,
  onChange,
  onCommit,
  onCancel,
}: {
  value: string;
  error: string | null;
  onChange(value: string): void;
  onCommit(): void;
  onCancel(): void;
}) {
  const { t } = useI18n();
  const inputRef = useRef<HTMLInputElement>(null);
  // The menu's focus restore runs in the same commit; take focus afterwards.
  useEffect(() => {
    inputRef.current?.focus();
  }, []);
  return (
    <form
      className="term-tab-rename"
      onSubmit={(event) => {
        event.preventDefault();
        onCommit();
      }}
    >
      <input
        ref={inputRef}
        className="input term-tab-rename-input"
        value={value}
        maxLength={100}
        aria-label={t('terminal.tab.renameInput')}
        aria-invalid={error ? true : undefined}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            onCancel();
          }
        }}
        onClick={(event) => event.stopPropagation()}
      />
      <span className="term-tab-rename-actions">
        <IconButton
          icon="check"
          label={t('terminal.tab.renameSave')}
          onClick={onCommit}
        />
        <IconButton
          icon="x"
          label={t('terminal.tab.renameCancel')}
          onClick={onCancel}
        />
      </span>
      {error ? (
        <span className="term-tab-rename-error" role="alert">
          {error}
        </span>
      ) : null}
    </form>
  );
}

/**
 * C3 tab bar: tabs in client-side order, optional group headers (only when a
 * group has tabs), drag reordering with an accent drop line, double-click/F2
 * rename and the per-tab context menu button. Group headers and order are
 * client state; nothing here is sent to the server.
 */
export function TabBar(props: TabBarProps) {
  const { t } = useI18n();
  const {
    sessions,
    activeId,
    statuses,
    remoteTitles,
    unread,
    groups,
    groupOf,
    dragId,
    dropTarget,
    dropGroup,
    renamingId,
    renameDraft,
    renameError,
    onSelect,
    onClose,
    onRenameStart,
    onRenameChange,
    onRenameCommit,
    onRenameCancel,
    onMenu,
    onGroupMenu,
    onToggleGroup,
    onGroupDropTarget,
    onMoveGroup,
    onDragStart,
    onDragOverTab,
    onDragEnd,
    onDropTab,
  } = props;

  const sections = tabSections(sessions, groups, groupOf);

  return (
    <>
      {sections.map((section) => {
        const group = section.group;
        const visible = group ? !group.collapsed : true;
        return (
          <div
            key={group ? `group-${group.id}` : 'ungrouped'}
            className="term-tab-section"
            role="presentation"
          >
            {group ? (
              <div
                className={cx('term-tab-group', dropGroup === group.id && 'is-drop-target')}
                onDragOver={(event) => {
                  if (!dragId || !event.dataTransfer) return;
                  event.preventDefault();
                  event.dataTransfer.dropEffect = 'move';
                  onGroupDropTarget(group.id);
                }}
                onDragLeave={(event) => {
                  const related = event.relatedTarget;
                  if (related instanceof Node && event.currentTarget.contains(related)) return;
                  onGroupDropTarget(null);
                }}
                onDrop={(event) => {
                  event.preventDefault();
                  if (dragId) onMoveGroup(dragId, group.id);
                  onDragEnd();
                }}
              >
                <button
                  type="button"
                  className="term-tab-group-toggle"
                  aria-expanded={!group.collapsed}
                  aria-label={
                    group.collapsed
                      ? t('terminal.tab.group.expand', { name: group.name })
                      : t('terminal.tab.group.collapse', { name: group.name })
                  }
                  onClick={() => onToggleGroup(group.id)}
                >
                  <Icon name="chevron-down" className={cx(group.collapsed && 'is-collapsed')} />
                  <span>{group.name}</span>
                  <span className="term-tab-group-count">{section.tabs.length}</span>
                </button>
                <button
                  type="button"
                  className="term-tab-group-menu"
                  aria-label={t('terminal.tab.menuLabel', { title: group.name })}
                  aria-haspopup="menu"
                  onClick={(event) => {
                    const rect = event.currentTarget.getBoundingClientRect();
                    onGroupMenu(group.id, { x: rect.left, y: rect.bottom + 4 });
                  }}
                >
                  <Icon name="more-horizontal" />
                </button>
              </div>
            ) : null}
            {visible
              ? section.tabs.map((session) => {
                  const status = statuses[session.id] ?? null;
                  const isActive = session.id === activeId;
                  const title = remoteTitles[session.id] || session.title;
                  const connecting =
                    status?.kind === 'connecting' || status?.kind === 'reconnecting';
                  const suspended =
                    session.state === 'suspended' || status?.kind === 'suspended';
                  const ended = session.state === 'ended' || status?.kind === 'ended';
                  const renaming = renamingId === session.id;
                  return (
                    <div
                      key={session.id}
                      className={cx(
                        'term-tab',
                        isActive && 'is-active',
                        ended && 'is-ended',
                        dragId === session.id && 'is-dragging',
                        dropTarget?.id === session.id &&
                          (dropTarget.position === 'before' ? 'is-drop-before' : 'is-drop-after'),
                      )}
                      role="presentation"
                      data-session-id={session.id}
                      draggable={!renaming}
                      onDragStart={(event) => {
                        event.dataTransfer?.setData('text/plain', session.id);
                        if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
                        onDragStart(session.id);
                      }}
                      onDragOver={(event) => {
                        if (!event.dataTransfer) return;
                        event.preventDefault();
                        event.dataTransfer.dropEffect = 'move';
                        const rect = event.currentTarget.getBoundingClientRect();
                        onDragOverTab(
                          session.id,
                          event.clientX < rect.left + rect.width / 2 ? 'before' : 'after',
                        );
                      }}
                      onDrop={(event) => {
                        event.preventDefault();
                        onDropTab(session.id);
                      }}
                      onDragEnd={onDragEnd}
                    >
                      {renaming ? (
                        <TabRename
                          value={renameDraft}
                          error={renameError}
                          onChange={onRenameChange}
                          onCommit={onRenameCommit}
                          onCancel={onRenameCancel}
                        />
                      ) : (
                        <>
                          <button
                            type="button"
                            role="tab"
                            id={`term-tab-${session.id}`}
                            aria-controls={`term-panel-${session.id}`}
                            aria-selected={isActive}
                            className="term-tab-button"
                            tabIndex={isActive ? 0 : -1}
                            title={
                              connecting
                                ? t('terminal.tab.connecting')
                                : t(
                                    `terminal.state.${ended ? 'ended' : suspended ? 'suspended' : 'running'}`,
                                  )
                            }
                            onClick={() => onSelect(session.id)}
                            onDoubleClick={() => onRenameStart(session.id)}
                            onKeyDown={(event) => {
                              if (event.key === 'F2') {
                                event.preventDefault();
                                onRenameStart(session.id);
                              } else if (
                                event.key === 'ContextMenu' ||
                                (event.shiftKey && event.key === 'F10')
                              ) {
                                event.preventDefault();
                                const rect = event.currentTarget.getBoundingClientRect();
                                onMenu(session.id, { x: rect.left, y: rect.bottom + 4 });
                              }
                            }}
                            onContextMenu={(event) => {
                              event.preventDefault();
                              onMenu(session.id, { x: event.clientX, y: event.clientY });
                            }}
                          >
                            <span className="term-tab-mark" aria-hidden="true">
                              {suspended ? (
                                <span className="term-tab-suspended" />
                              ) : (
                                <span className={cx('status-dot', !ended && 'is-online')} />
                              )}
                            </span>
                            <span className="term-tab-title">{title}</span>
                            {unread[session.id] ? (
                              <span
                                className="term-tab-unread"
                                aria-label={t('terminal.tab.unread')}
                              />
                            ) : null}
                          </button>
                          <button
                            type="button"
                            className="term-tab-actions"
                            aria-label={t('terminal.tab.menuLabel', { title })}
                            title={t('terminal.tab.menuLabel', { title })}
                            aria-haspopup="menu"
                            onClick={(event) => {
                              const rect = event.currentTarget.getBoundingClientRect();
                              onMenu(session.id, { x: rect.left, y: rect.bottom + 4 });
                            }}
                          >
                            <Icon name="more-horizontal" />
                          </button>
                          <button
                            type="button"
                            className="term-tab-close"
                            aria-label={t('terminal.tab.close', { title })}
                            title={t('terminal.tab.close', { title })}
                            onClick={() => onClose(session.id)}
                          >
                            <Icon name="x" />
                          </button>
                        </>
                      )}
                    </div>
                  );
                })
              : null}
          </div>
        );
      })}
    </>
  );
}
