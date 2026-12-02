// The kanban view of a base (ADR-0072): pure functions from a run's result to the board (lanes and
// cards), and the rules of a card (priority, aging ring, due-date rail, position). The engine runs
// in Go; the view only arranges what it returns and writes properties back.
import { cellText, splitLink } from '../model';
import type { BaseCell, BaseResult, KanbanOptions } from '../types';

export type Priority = 'high' | 'medium' | 'low';
const PRIORITIES: readonly Priority[] = ['high', 'medium', 'low'];

/** A priority as written in a note ("High", "medium"…), or null. */
export function parsePriority(v: unknown): Priority | null {
  const s = typeof v === 'string' ? v.trim().toLowerCase() : '';
  return (PRIORITIES as readonly string[]).includes(s) ? (s as Priority) : null;
}

/** The chevron cycles high → medium → low → none → high. */
export function nextPriority(p: Priority | null): Priority | null {
  if (p === null) return 'high';
  return p === 'low' ? null : PRIORITIES[PRIORITIES.indexOf(p) + 1]!;
}

export interface MetaChip {
  key: string;
  label: string;
  value: string;
}

export interface Card {
  path: string;
  hash: string;
  /** The first H1 of the note (file.heading), else its name. */
  title: string;
  priority: Priority | null;
  /** YYYY-MM-DD or an ISO date-time, as stored. */
  due: string | null;
  statusChanged: string | null;
  /** The file's modification time: what the aging ring counts from without statusChanged. */
  mtime: string | null;
  order: number | null;
  /** The progress of the task, 0–100 (0 when the note has none). */
  progress: number;
  meta: MetaChip[];
}

export interface Lane {
  /** The value of the group property; null for the notes without one. */
  key: string | null;
  cards: Card[];
  /** A column of finished work (options.doneColumns). */
  done: boolean;
  /** Cards of a done column hidden because they finished more than doneCutoffDays ago. */
  hidden: number;
}

const MS_DAY = 86_400_000;

/** A date as a local day: "2026-03-20" is that day here, a date-time its local day. */
export function dayOf(value: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  const d = m ? new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])) : new Date(value);
  if (Number.isNaN(d.getTime())) return null;
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

/** Whole days from the day of `from` to the day of `to` (negative when `to` is earlier). */
export function daysBetween(from: Date, to: Date): number {
  const a = new Date(from.getFullYear(), from.getMonth(), from.getDate());
  const b = new Date(to.getFullYear(), to.getMonth(), to.getDate());
  return Math.round((b.getTime() - a.getTime()) / MS_DAY);
}

/** Today as a date property stores it. */
export function isoDay(d: Date): string {
  const p = (n: number): string => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Days since the last change of column; from the file's last change when the note has no date. */
export function ageOf(card: Card, now: Date): { days: number; estimated: boolean } | null {
  const own = card.statusChanged ? dayOf(card.statusChanged) : null;
  const from = own ?? (card.mtime ? dayOf(card.mtime) : null);
  if (!from) return null;
  return { days: Math.max(0, daysBetween(from, now)), estimated: !own };
}

/** The ring: the share of the 14-day scale and the step of the cold-to-red colour scale (0–4). */
export const AGING_SCALE_DAYS = 14;
export function aging(days: number): { fraction: number; level: 0 | 1 | 2 | 3 | 4 } {
  const level = days < 2 ? 0 : days < 4 ? 1 : days < 7 ? 2 : days < AGING_SCALE_DAYS ? 3 : 4;
  return { fraction: Math.min(1, days / AGING_SCALE_DAYS), level };
}

/** A progress as stored (a number, or text that reads as one), limited to 0–100; 0 when it is none. */
export function clampProgress(v: unknown): number {
  const n = typeof v === 'number' ? v : typeof v === 'string' && v.trim() !== '' ? Number(v) : NaN;
  return Number.isFinite(n) ? Math.min(100, Math.max(0, n)) : 0;
}

export type Risk = 'ok' | 'warn' | 'late' | 'done';

/**
 * The estimate of a task: the days to the due date (negative when past; null without one), the days
 * the rest of the work needs at the speed so far (progress per day since the card entered its status;
 * null while there is no progress to measure), and the risk. A task is late when it is overdue or its
 * projected end falls after the due date, at risk inside the warning window, done at 100%.
 */
export function estimateOf(
  card: Card,
  now: Date,
  warnDays = 7,
): { daysToDue: number | null; projectedDays: number | null; risk: Risk } {
  const dueDay = card.due ? dayOf(card.due) : null;
  const daysToDue = dueDay ? daysBetween(now, dueDay) : null;
  if (card.progress >= 100) return { daysToDue, projectedDays: 0, risk: 'done' };
  const age = ageOf(card, now);
  // At least one day has gone by: a card that entered its status today has not a speed of infinity.
  const speed = age && card.progress > 0 ? card.progress / Math.max(1, age.days) : 0;
  const projectedDays = speed > 0 ? (100 - card.progress) / speed : null;
  let risk: Risk = 'ok';
  if (daysToDue !== null) {
    if (daysToDue < 0 || (projectedDays !== null && projectedDays > daysToDue)) risk = 'late';
    else if (daysToDue <= warnDays) risk = 'warn';
  }
  return { daysToDue, projectedDays, risk };
}

export type DueState = 'far' | 'soon' | 'imminent' | 'overdue';

/**
 * The rail of a due date: how many days are left, the state that colours it and where the marker
 * stands (0 = the start of the warning window or earlier, 1 = the due day or later).
 */
export function dueInfo(
  due: string,
  now: Date,
  warnDays: number,
): { daysLeft: number; state: DueState; position: number } | null {
  const day = dayOf(due);
  if (!day) return null;
  const daysLeft = daysBetween(now, day);
  const state: DueState =
    daysLeft < 0 ? 'overdue' : daysLeft <= 1 ? 'imminent' : daysLeft <= warnDays ? 'soon' : 'far';
  const window = Math.max(1, warnDays);
  const position = daysLeft < 0 ? 1 : Math.min(1, Math.max(0, 1 - daysLeft / window));
  return { daysLeft, state, position };
}

const text = (c: BaseCell | undefined): string | null => {
  if (!c || c.k === 'null' || c.k === 'error' || c.v === undefined || c.v === null) return null;
  const s = cellText(c);
  return s === '' ? null : s;
};

/** The property a kanban groups by when it does not say, and the one its columns are statuses of. */
export const STATUS_PROPERTY = 'status';

/** True when the board groups by the status property: only then its configured columns apply. */
export function groupsByStatus(groupBy: string | null | undefined): boolean {
  return (groupBy ?? STATUS_PROPERTY).replace(/^note\./, '') === STATUS_PROPERTY;
}

/** True when moving a card to another lane can write the group property (a note property). */
export function writableGroup(groupBy: string | null | undefined): boolean {
  return !/^(file|formula|this)\./.test(groupBy ?? STATUS_PROPERTY);
}

/**
 * The board of a kanban run: the lanes in their order, the cards in theirs. The configured columns
 * (and the done columns) are values of the status: grouped by another property, the lanes are only
 * the values the notes have.
 */
export function buildBoard(res: BaseResult, now: Date, sorted = false): Lane[] {
  const opts = res.kanban;
  if (!opts) return [];
  const byStatus = groupsByStatus(res.groupBy);
  const columns = byStatus ? opts.columns : [];
  const doneColumns = byStatus ? opts.doneColumns : [];
  const col = new Map(res.columns.map((c, i) => [c.id, i]));
  const at = (cells: BaseCell[], id: string): BaseCell | undefined => {
    const i = col.get(id);
    return i === undefined ? undefined : cells[i];
  };
  const lanes = new Map<string | null, Lane>();
  const lane = (key: string | null): Lane => {
    let l = lanes.get(key);
    if (!l) {
      l = { key, cards: [], done: key !== null && doneColumns.includes(key), hidden: 0 };
      lanes.set(key, l);
    }
    return l;
  };
  for (const key of columns) lane(key);
  for (const row of res.rows) {
    const status = res.groupBy ? text(at(row.cells, res.groupBy)) : null;
    const name = at(row.cells, 'file.name');
    const heading = text(at(row.cells, 'file.heading'));
    const order = Number(at(row.cells, opts.order)?.v);
    const card: Card = {
      path: row.path,
      hash: row.hash,
      title: heading ?? (name?.k === 'link' ? splitLink(name.v).display : (text(name) ?? row.path)),
      priority: parsePriority(at(row.cells, opts.priority)?.v),
      due: text(at(row.cells, opts.due)),
      statusChanged: text(at(row.cells, opts.statusChanged)),
      mtime: text(at(row.cells, 'file.mtime')),
      order: Number.isFinite(order) && at(row.cells, opts.order)?.k === 'number' ? order : null,
      progress: clampProgress(at(row.cells, opts.progress)?.v),
      meta: opts.meta.flatMap((key) => {
        const value = text(at(row.cells, key));
        const c = res.columns[col.get(key) ?? -1];
        return value === null ? [] : [{ key, label: c?.name ?? key, value }];
      }),
    };
    const l = lane(status);
    if (l.done && opts.doneCutoffDays > 0) {
      const age = ageOf(card, now);
      if (age && age.days > opts.doneCutoffDays) {
        l.hidden++;
        continue;
      }
    }
    l.cards.push(card);
  }
  // With sort rules the engine's order stands; otherwise the positions of the cards rule.
  if (!sorted) for (const l of lanes.values()) l.cards.sort(byPosition);
  // The listed columns first, then the other values as the engine grouped them, "no value" last.
  const listed = columns.map((k) => lanes.get(k)!);
  const others = [...lanes.values()].filter((l) => l.key !== null && !columns.includes(l.key));
  const none = lanes.get(null);
  return [...listed, ...others, ...(none ? [none] : [])];
}

/** Cards with a position first, by it; the others after them, by title. */
export function byPosition(a: Card, b: Card): number {
  if (a.order !== null && b.order !== null && a.order !== b.order) return a.order - b.order;
  if (a.order !== null && b.order === null) return -1;
  if (a.order === null && b.order !== null) return 1;
  return a.title.localeCompare(b.title, undefined, { numeric: true, sensitivity: 'base' });
}

/**
 * The position a card gets when dropped before `index` in a lane (the card itself left out).
 * Between two positioned cards: halfway; after the last positioned one (or among the cards without a
 * position, which always come after the positioned ones): just after the last positioned card.
 */
export function positionAt(cards: readonly Card[], index: number): number {
  const before = cards[index - 1];
  const after = cards[index];
  const positioned = cards.filter((c) => c.order !== null).map((c) => c.order!);
  const last = positioned.length ? Math.max(...positioned) : 0;
  if (before && before.order === null) return last + 1;
  const lo = before?.order ?? null;
  const hi = after?.order ?? null;
  if (lo === null && hi === null) return last + 1;
  if (lo === null) return hi! - 1;
  if (hi === null) return lo + 1;
  return (lo + hi) / 2;
}

/** The properties to write when a card moves: to another lane (status and date) and/or a position. */
export function moveProps(
  opts: KanbanOptions,
  groupBy: string,
  to: string | null,
  changedLane: boolean,
  position: number | null,
  now: Date,
): Record<string, unknown> {
  const props: Record<string, unknown> = {};
  const key = (p: string): string => p.replace(/^note\./, '');
  if (changedLane) {
    props[key(groupBy)] = to;
    if (opts.statusChanged) props[key(opts.statusChanged)] = isoDay(now);
  }
  if (position !== null && opts.order) props[key(opts.order)] = position;
  return props;
}
