import { describe, expect, it } from 'vitest';
import type { BaseResult, KanbanOptions } from '../types';
import {
  aging,
  ageOf,
  buildBoard,
  dueInfo,
  moveProps,
  nextPriority,
  parsePriority,
  positionAt,
  type Card,
} from './model';

const now = new Date(2026, 2, 15, 10, 30);

const opts: KanbanOptions = {
  columns: ['Todo', 'Doing', 'Done'],
  priority: 'priority',
  due: 'due',
  statusChanged: 'status_changed',
  order: 'order',
  meta: ['effort'],
  dueWarnDays: 7,
  doneColumns: ['Done'],
  doneCutoffDays: 3,
};

const ids = [
  'file.name',
  'status',
  'priority',
  'due',
  'status_changed',
  'order',
  'effort',
  'file.mtime',
];

function result(rows: Record<string, unknown>[]): BaseResult {
  return {
    view: 'Board',
    type: 'kanban',
    groupBy: 'status',
    kanban: opts,
    columns: ids.map((id) => ({
      id,
      key: id,
      name: id === 'effort' ? 'Effort' : id,
      kind: 'text',
      editable: true,
      formula: false,
    })),
    rows: rows.map((r) => ({
      path: String(r['path']),
      hash: 'h',
      cells: ids.map((id) =>
        id === 'file.name'
          ? { k: 'link', v: `[[${String(r['path'])}|${String(r['path']).replace('.md', '')}]]` }
          : r[id] === undefined
            ? { k: 'null' }
            : { k: typeof r[id] === 'number' ? 'number' : 'text', v: r[id] },
      ),
    })),
    groups: [],
    total: rows.length,
    summaries: [],
    notices: [],
  };
}

describe('priority', () => {
  it('reads high, medium and low in any case, and cycles through them and none', () => {
    expect(parsePriority('High')).toBe('high');
    expect(parsePriority('urgent')).toBeNull();
    expect(nextPriority('high')).toBe('medium');
    expect(nextPriority('medium')).toBe('low');
    expect(nextPriority('low')).toBeNull();
    expect(nextPriority(null)).toBe('high');
  });
});

describe('buildBoard', () => {
  it('lists the configured columns first, other values after, the cards without a value last', () => {
    const lanes = buildBoard(
      result([
        { path: 'b.md', status: 'Todo', order: 2, priority: 'low', effort: 3 },
        { path: 'a.md', status: 'Todo', order: 1 },
        { path: 'z.md', status: 'Todo' },
        { path: 'x.md', status: 'Waiting' },
        { path: 'n.md' },
      ]),
      now,
    );
    expect(lanes.map((l) => l.key)).toEqual(['Todo', 'Doing', 'Done', 'Waiting', null]);
    expect(lanes[0]!.cards.map((c) => c.title)).toEqual(['a', 'b', 'z']);
    expect(lanes[0]!.cards[1]).toMatchObject({
      priority: 'low',
      order: 2,
      meta: [{ key: 'effort', label: 'Effort', value: '3' }],
    });
  });

  it('hides the cards of a done column finished more than doneCutoffDays ago', () => {
    const lanes = buildBoard(
      result([
        { path: 'old.md', status: 'Done', status_changed: '2026-03-01' },
        { path: 'new.md', status: 'Done', status_changed: '2026-03-14' },
      ]),
      now,
    );
    const done = lanes.find((l) => l.key === 'Done')!;
    expect(done.cards.map((c) => c.title)).toEqual(['new']);
    expect(done.hidden).toBe(1);
  });
});

describe('aging ring and due rail', () => {
  const card = (c: Partial<Card>): Card => ({
    path: 'a.md',
    hash: '',
    title: 'a',
    priority: null,
    due: null,
    statusChanged: null,
    mtime: null,
    order: null,
    meta: [],
    ...c,
  });

  it('counts days since the change of column, else since the file changed', () => {
    expect(ageOf(card({ statusChanged: '2026-03-10' }), now)).toEqual({
      days: 5,
      estimated: false,
    });
    expect(ageOf(card({ mtime: '2026-03-14T08:00:00Z' }), now)?.estimated).toBe(true);
    expect(ageOf(card({}), now)).toBeNull();
  });

  it('goes from cold to red over two weeks', () => {
    expect(aging(0)).toEqual({ fraction: 0, level: 0 });
    expect(aging(3).level).toBe(1);
    expect(aging(5).level).toBe(2);
    expect(aging(10).level).toBe(3);
    expect(aging(30)).toEqual({ fraction: 1, level: 4 });
  });

  it('warns as the due date nears and turns red once past', () => {
    expect(dueInfo('2026-04-30', now, 7)).toMatchObject({ state: 'far', position: 0 });
    expect(dueInfo('2026-03-20', now, 7)).toMatchObject({ daysLeft: 5, state: 'soon' });
    expect(dueInfo('2026-03-16', now, 7)?.state).toBe('imminent');
    expect(dueInfo('2026-03-15', now, 7)).toMatchObject({ daysLeft: 0, position: 1 });
    expect(dueInfo('2026-03-10', now, 7)).toMatchObject({ state: 'overdue', position: 1 });
    expect(dueInfo('not a date', now, 7)).toBeNull();
  });
});

describe('moving cards', () => {
  const c = (order: number | null, title = 'x'): Card => ({
    path: title,
    hash: '',
    title,
    priority: null,
    due: null,
    statusChanged: null,
    mtime: null,
    order,
    meta: [],
  });

  it('puts a dropped card between its neighbours', () => {
    const lane = [c(1), c(2), c(4), c(null), c(null)];
    expect(positionAt(lane, 0)).toBe(0);
    expect(positionAt(lane, 1)).toBe(1.5);
    expect(positionAt(lane, 3)).toBe(5);
    expect(positionAt(lane, 5)).toBe(5);
    expect(positionAt([], 0)).toBe(1);
  });

  it('writes the status and the date of the change, and the position when one is given', () => {
    expect(moveProps(opts, 'status', 'Doing', true, null, now)).toEqual({
      status: 'Doing',
      status_changed: '2026-03-15',
    });
    expect(moveProps(opts, 'note.status', null, true, 3, now)).toEqual({
      status: null,
      status_changed: '2026-03-15',
      order: 3,
    });
    expect(moveProps(opts, 'status', 'Todo', false, 2.5, now)).toEqual({ order: 2.5 });
  });
});
