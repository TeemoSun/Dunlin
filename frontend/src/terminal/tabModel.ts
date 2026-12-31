/**
 * Pure state helpers for the terminal tab bar (C3): client-side ordering and
 * grouping. Nothing here is persisted or sent to the server — the API has no
 * ordering or grouping fields, so the order resets on reload.
 */

export interface TabGroup {
  id: string;
  name: string;
  collapsed: boolean;
}

export const TAB_GROUP_NAME_MAX = 40;

/** Validate a group name; returns null when acceptable. */
export function groupNameError(name: string, existing: TabGroup[], editingId?: string): 'empty' | 'long' | 'duplicate' | null {
  const trimmed = name.trim();
  if (trimmed.length < 1) return 'empty';
  if (trimmed.length > TAB_GROUP_NAME_MAX) return 'long';
  const lower = trimmed.toLowerCase();
  if (existing.some((group) => group.id !== editingId && group.name.toLowerCase() === lower)) {
    return 'duplicate';
  }
  return null;
}

/**
 * Move a tab before/after another tab in the flat order. The target's group is
 * applied separately by the caller (dropping on a tab in another group also
 * moves the tab into that group).
 */
export function moveTab<T extends { sessionId: string }>(
  tabs: T[],
  sourceId: string,
  targetId: string,
  position: 'before' | 'after',
): T[] {
  if (sourceId === targetId) return tabs;
  const source = tabs.find((tab) => tab.sessionId === sourceId);
  if (!source) return tabs;
  const without = tabs.filter((tab) => tab.sessionId !== sourceId);
  const targetIndex = without.findIndex((tab) => tab.sessionId === targetId);
  if (targetIndex < 0) return tabs;
  const insertAt = position === 'before' ? targetIndex : targetIndex + 1;
  const next = [...without];
  next.splice(insertAt, 0, source);
  return next;
}

/**
 * Move one tab one step within its own group (used by the keyboard alternative
 * Alt+Shift+Left/Right). Tabs in other groups are not crossed.
 */
export function moveTabInGroup<T extends { sessionId: string }>(
  tabs: T[],
  groupOf: Record<string, string>,
  sessionId: string,
  direction: -1 | 1,
): T[] {
  const groupId = groupOf[sessionId] ?? '';
  const members = tabs.filter((tab) => (groupOf[tab.sessionId] ?? '') === groupId);
  const index = members.findIndex((tab) => tab.sessionId === sessionId);
  if (index < 0) return tabs;
  const neighbor = members[index + direction];
  if (!neighbor) return tabs;
  const next = [...tabs];
  const a = next.findIndex((tab) => tab.sessionId === sessionId);
  const b = next.findIndex((tab) => tab.sessionId === neighbor.sessionId);
  if (a < 0 || b < 0) return tabs;
  [next[a], next[b]] = [next[b], next[a]];
  return next;
}

export interface TabSection<T> {
  group: TabGroup | null;
  tabs: T[];
}

/**
 * Display order: ungrouped tabs first, then each group (in creation order)
 * with at least one tab. A group with no members renders no header, so the
 * tab bar stays as clean as before when no tabs are grouped.
 */
export function tabSections<T extends { id: string }>(
  tabs: T[],
  groups: TabGroup[],
  groupOf: Record<string, string>,
): TabSection<T>[] {
  const known = new Set(groups.map((group) => group.id));
  const ungrouped: T[] = [];
  const byGroup = new Map<string, T[]>();
  for (const tab of tabs) {
    const groupId = groupOf[tab.id];
    if (groupId && known.has(groupId)) {
      const list = byGroup.get(groupId);
      if (list) list.push(tab);
      else byGroup.set(groupId, [tab]);
    } else {
      ungrouped.push(tab);
    }
  }
  const sections: TabSection<T>[] = [];
  if (ungrouped.length > 0) sections.push({ group: null, tabs: ungrouped });
  for (const group of groups) {
    const members = byGroup.get(group.id);
    if (members && members.length > 0) sections.push({ group, tabs: members });
  }
  return sections;
}

/** Tabs that would be affected by "Close other tabs" for the given tab. */
export function otherTabIds(tabs: Array<{ sessionId: string }>, keepId: string): string[] {
  return tabs.filter((tab) => tab.sessionId !== keepId).map((tab) => tab.sessionId);
}
