import { describe, expect, it } from 'vitest';
import {
  groupNameError,
  moveTab,
  moveTabInGroup,
  otherTabIds,
  tabSections,
  type TabGroup,
} from './tabModel';
import {
  clampFontSize,
  pinchFontSize,
  pointerDistance,
  wordSelectionInLine,
} from './gestures';

const tabs = [
  { sessionId: 'a' },
  { sessionId: 'b' },
  { sessionId: 'c' },
];
const ids = (list: Array<{ sessionId: string }>) => list.map((tab) => tab.sessionId);

describe('tab order helpers (C3)', () => {
  it('moves a tab before and after another tab, keeping the others stable', () => {
    expect(ids(moveTab(tabs, 'a', 'c', 'after'))).toEqual(['b', 'c', 'a']);
    expect(ids(moveTab(tabs, 'c', 'a', 'before'))).toEqual(['c', 'a', 'b']);
    expect(ids(moveTab(tabs, 'a', 'b', 'after'))).toEqual(['b', 'a', 'c']);
    expect(ids(moveTab(tabs, 'a', 'a', 'before'))).toEqual(['a', 'b', 'c']);
    expect(ids(moveTab(tabs, 'missing', 'c', 'before'))).toEqual(['a', 'b', 'c']);
    expect(ids(moveTab(tabs, 'a', 'missing', 'before'))).toEqual(['a', 'b', 'c']);
  });

  it('moves a tab one step inside its own group only', () => {
    const grouped = { a: 'g1', b: 'g2', c: 'g1' };
    // a and c share a group; b is between them but in another group, so moving
    // c left swaps it with a (the previous member of g1), not with b.
    expect(ids(moveTabInGroup(tabs, grouped, 'c', -1))).toEqual(['c', 'b', 'a']);
    expect(ids(moveTabInGroup(tabs, grouped, 'a', 1))).toEqual(['c', 'b', 'a']);
    // No neighbour in the group: unchanged.
    expect(ids(moveTabInGroup(tabs, grouped, 'b', -1))).toEqual(['a', 'b', 'c']);
    expect(ids(moveTabInGroup(tabs, grouped, 'a', -1))).toEqual(['a', 'b', 'c']);
  });
});

describe('tab sections and groups (C3)', () => {
  const groups: TabGroup[] = [
    { id: 'g1', name: 'Ops', collapsed: false },
    { id: 'g2', name: 'Work', collapsed: false },
  ];

  const sessions = [
    { id: 'a' },
    { id: 'b' },
    { id: 'c' },
  ];

  it('keeps the bar flat when no tab is grouped and hides empty groups', () => {
    const flat = tabSections(sessions, groups, {});
    expect(flat).toHaveLength(1);
    expect(flat[0]!.group).toBeNull();
    expect(flat[0]!.tabs).toHaveLength(3);

    const withUnknown = tabSections(sessions, groups, { a: 'gone', b: 'g1' });
    expect(withUnknown.map((section) => section.group?.id ?? null)).toEqual([null, 'g1']);
    expect(withUnknown[1]!.tabs.map((tab) => tab.id)).toEqual(['b']);
  });

  it('lists ungrouped tabs first, then groups in creation order', () => {
    const sections = tabSections(sessions, groups, { c: 'g2', b: 'g1' });
    expect(sections.map((section) => section.group?.name ?? null)).toEqual([null, 'Ops', 'Work']);
    expect(sections[0]!.tabs.map((tab) => tab.id)).toEqual(['a']);
    expect(sections[1]!.tabs.map((tab) => tab.id)).toEqual(['b']);
    expect(sections[2]!.tabs.map((tab) => tab.id)).toEqual(['c']);
  });

  it('validates group names: empty, too long and duplicate', () => {
    expect(groupNameError('', [], undefined)).toBe('empty');
    expect(groupNameError('   ', [], undefined)).toBe('empty');
    expect(groupNameError('x'.repeat(41), [], undefined)).toBe('long');
    expect(groupNameError('ops', groups, undefined)).toBe('duplicate');
    expect(groupNameError('OPS', groups, undefined)).toBe('duplicate');
    // Editing the same group allows keeping its own name.
    expect(groupNameError('Ops', groups, 'g1')).toBeNull();
    expect(groupNameError('Deploy', groups, undefined)).toBeNull();
  });

  it('lists the other tabs for Close other tabs', () => {
    expect(otherTabIds(tabs, 'b')).toEqual(['a', 'c']);
    expect(otherTabIds(tabs, 'missing')).toEqual(['a', 'b', 'c']);
  });
});

describe('touch gesture helpers (C27)', () => {
  it('clamps the terminal font size to 9–20px', () => {
    expect(clampFontSize(4)).toBe(9);
    expect(clampFontSize(99)).toBe(20);
    expect(clampFontSize(13.4)).toBe(13);
    expect(clampFontSize(Number.NaN)).toBe(13);
  });

  it('derives a font size from a pinch ratio, in both directions', () => {
    expect(pinchFontSize(13, 100, 100)).toBe(13);
    expect(pinchFontSize(13, 100, 200)).toBeGreaterThan(13);
    expect(pinchFontSize(13, 100, 50)).toBeLessThan(13);
    expect(pinchFontSize(13, 100, 0)).toBe(9);
    expect(pinchFontSize(13, 0, 100)).toBe(13);
    // A double distance at 13px is about +5px, not +13px.
    expect(pinchFontSize(13, 100, 200)).toBeLessThanOrEqual(20);
  });

  it('measures pointer distance', () => {
    expect(pointerDistance({ clientX: 0, clientY: 0 }, { clientX: 3, clientY: 4 })).toBe(5);
  });

  it('selects the word around a column and falls back to one character', () => {
    expect(wordSelectionInLine('teemo@atlas:~$ ls -la /srv', 2)).toEqual({ start: 0, length: 13 });
    expect(wordSelectionInLine('ls -la', 0)).toEqual({ start: 0, length: 2 });
    // '-' is a word character here, so the whole "-la" is selected.
    expect(wordSelectionInLine('ls -la', 3)).toEqual({ start: 3, length: 3 });
    // A space is a delimiter: only that character is selected.
    expect(wordSelectionInLine('a  b', 1)).toEqual({ start: 1, length: 1 });
    expect(wordSelectionInLine('', 0)).toEqual({ start: 0, length: 0 });
    expect(wordSelectionInLine('abc', 99)).toEqual({ start: 0, length: 3 });
  });
});
