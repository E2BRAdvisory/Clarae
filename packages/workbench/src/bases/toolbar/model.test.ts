import { describe, expect, it } from 'vitest';
import type { BaseInfo, BaseViewInfo } from '../types';
import {
  addShown,
  addSortRule,
  customName,
  isFixed,
  isPropertyName,
  kanbanFixed,
  shownProperties,
  toggleShown,
  filePropKey,
  filterItems,
  isLayout,
  propertyOptions,
  removeSortRule,
  setSortDirection,
  setSortProperty,
  usedProperties,
  viewAfterRemoval,
} from './model';

const info = {
  views: [],
  formulas: [{ name: 'age', expr: '1', error: '' }],
} as unknown as BaseInfo;

describe('toolbar model', () => {
  it('filters a list as one types, the matches that start with it first', () => {
    const items = [
      { id: 'file.folder', label: 'Folder' },
      { id: 'status', label: 'status' },
      { id: 'file.size', label: 'Size' },
      { id: 'tasks', label: 'Tasks' },
    ];
    expect(filterItems(items, '').map((i) => i.id)).toEqual(items.map((i) => i.id));
    expect(filterItems(items, 'S').map((i) => i.id)).toEqual(['status', 'file.size', 'tasks']);
    expect(filterItems(items, ' fol ').map((i) => i.id)).toEqual(['file.folder']);
    expect(filterItems(items, 'zzz')).toEqual([]);
  });

  it('lists the file properties, the formulas and the keys, and what the view already uses', () => {
    const opts = propertyOptions(info, ['status', 'contacts'], ['status', 'priority'], (id) => id);
    const ids = opts.map((o) => o.id);
    expect(ids).toContain('file.backlinks');
    expect(ids).toContain('file.embeds');
    expect(ids).toContain('formula.age');
    expect(ids).toContain('contacts');
    expect(ids.filter((i) => i === 'status')).toHaveLength(1); // not repeated
    expect(ids).toContain('priority'); // used by the view, not a key of the vault
    expect(filePropKey('file.mtime')).toBe('mtime');
    expect(filePropKey('status')).toBeNull();
  });

  it('reads the properties a view names', () => {
    const v = {
      sort: [{ property: 'a', direction: 'ASC' }],
      groupBy: { property: 'b', direction: 'ASC' },
    } as BaseViewInfo;
    expect(usedProperties(v)).toEqual(['a', 'b']);
    expect(usedProperties({ ...v, groupBy: null })).toEqual(['a']);
    expect(isLayout('kanban')).toBe(true);
    expect(isLayout('calendar')).toBe(false);
  });

  it('edits the sort rules without repeating a property', () => {
    const rules = [{ property: 'a', direction: 'ASC' as const }];
    const two = addSortRule(rules, 'file.name');
    expect(two).toEqual([...rules, { property: 'file.name', direction: 'ASC' }]);
    expect(addSortRule(two, 'note.a')).toEqual(two);
    expect(setSortProperty(two, 0, 'file.name')).toEqual([
      { property: 'file.name', direction: 'ASC' },
    ]);
    expect(setSortProperty(two, 1, 'z')).toEqual([rules[0], { property: 'z', direction: 'ASC' }]);
    expect(setSortDirection(two, 1, 'DESC')[1]?.direction).toBe('DESC');
    expect(removeSortRule(two, 0)).toEqual([two[1]]);
    expect(two).toHaveLength(2); // not mutated
  });

  it('picks the view to show after one is removed', () => {
    expect(viewAfterRemoval(1, 1, 3)).toBe(1); // the next one takes its place
    expect(viewAfterRemoval(2, 2, 3)).toBe(1); // the last one: the new last
    expect(viewAfterRemoval(2, 0, 3)).toBe(1); // an earlier one: the same view, one place up
    expect(viewAfterRemoval(0, 1, 2)).toBe(0);
  });
});

describe('the properties a view shows', () => {
  const kanbanOpts = {
    columns: [],
    priority: 'priority',
    due: 'due',
    statusChanged: 'status_changed',
    order: 'order',
    progress: 'progress',
    meta: ['effort'],
    dueWarnDays: 7,
    doneColumns: [],
    doneCutoffDays: 3,
  };
  const kanban = {
    name: 'K',
    type: 'kanban',
    order: [],
    sort: [],
    groupBy: { property: 'status', direction: 'ASC' },
    kanban: kanbanOpts,
  } as unknown as BaseViewInfo;
  const table = {
    name: 'T',
    type: 'table',
    order: ['file.name', 'a'],
    sort: [],
  } as unknown as BaseViewInfo;

  it('are the order of a table, or the fixed ones of a kanban and its meta', () => {
    expect(shownProperties(table)).toEqual(['file.name', 'a']);
    expect(shownProperties({ ...table, order: [] })).toEqual(['file.name']);
    expect(kanbanFixed(kanban)).toEqual([
      'file.name',
      'file.heading',
      'status',
      'priority',
      'due',
      'status_changed',
      'order',
      'progress',
    ]);
    expect(shownProperties(kanban)).toEqual([...kanbanFixed(kanban), 'effort']);
  });

  it('are shown or hidden with one patch: order for a table, kanban.meta for a kanban', () => {
    expect(toggleShown(table, 'b')).toEqual({ order: ['file.name', 'a', 'b'] });
    expect(toggleShown(table, 'a')).toEqual({ order: ['file.name'] });
    expect(toggleShown(kanban, 'effort')).toEqual({ kanban: { ...kanbanOpts, meta: [] } });
    expect(toggleShown(kanban, 'size')).toEqual({
      kanban: { ...kanbanOpts, meta: ['effort', 'size'] },
    });
    // note.x and x are the same property.
    expect(toggleShown(kanban, 'note.effort')).toEqual({ kanban: { ...kanbanOpts, meta: [] } });
  });

  it('cannot hide what a card is made of', () => {
    expect(isFixed(kanban, 'priority')).toBe(true);
    expect(isFixed(kanban, 'note.priority')).toBe(true);
    expect(isFixed(table, 'file.name')).toBe(false);
    expect(toggleShown(kanban, 'file.heading')).toBeNull();
    expect(toggleShown(kanban, 'status')).toBeNull();
  });

  it('are added once', () => {
    expect(addShown(table, 'b')).toEqual({ order: ['file.name', 'a', 'b'] });
    expect(addShown(table, 'a')).toBeNull();
    expect(addShown(kanban, 'effort')).toBeNull();
    expect(addShown(kanban, 'risk')).toEqual({
      kanban: { ...kanbanOpts, meta: ['effort', 'risk'] },
    });
  });

  it('accept new names that the engine reads as one property', () => {
    expect(isPropertyName('risk')).toBe(true);
    expect(isPropertyName('due-date')).toBe(true);
    expect(isPropertyName('è_ok2')).toBe(true);
    expect(isPropertyName('two words')).toBe(false);
    expect(isPropertyName('1st')).toBe(false);
    expect(isPropertyName('a:b')).toBe(false);
    expect(isPropertyName('')).toBe(false);
  });

  it('know the name the user gave a property', () => {
    const cols = [
      { id: 'status', name: 'Stage' },
      { id: 'due', name: 'due' },
      { id: 'file.mtime', name: 'Modified' },
    ] as never;
    expect(customName(cols, 'status', ['status'])).toBe('Stage');
    expect(customName(cols, 'due', ['due'])).toBe('');
    expect(customName(cols, 'file.mtime', ['file.mtime', 'Modified'])).toBe('');
    expect(customName(undefined, 'x', [])).toBe('');
  });
});
