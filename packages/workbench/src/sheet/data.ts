// The commands of the data tools (ADR-0080): the auto filter, the sort on several keys and the removal
// of duplicates. Pure builders of the engine's commands (Op), so the dialogs, the drop-down of a filter
// button and the hotkeys all say the same thing to the engine.
import type { SheetModel } from '../app/api';
import { mkOp } from './format';
import type { Rect } from './model';

type Op = SheetModel.Op;
export type Criterion = SheetModel.FilterCriterion;
export type FilterValue = SheetModel.FilterValue;

/** The operators of a filter condition, in the order the dialog lists them. */
export const COND_OPS = [
  'equal',
  'notEqual',
  'greater',
  'greaterOrEqual',
  'less',
  'lessOrEqual',
  'contains',
  'notContains',
  'beginsWith',
  'endsWith',
  'blank',
  'notBlank',
] as const;
export type CondOp = (typeof COND_OPS)[number];

/** The operators that stand alone (they take no value). */
export const COND_WITHOUT_VALUE: ReadonlySet<string> = new Set(['blank', 'notBlank']);

export interface Cond {
  op: CondOp | '';
  val: string;
}

/** The criterion of a column from the entries of its list: all checked means no criterion at all. */
export function criterionFromChecks(
  col: number,
  list: readonly FilterValue[],
  checked: ReadonlySet<string>,
  blankChecked: boolean,
): Criterion {
  const key = (v: FilterValue): string => v.text;
  const nonBlank = list.filter((v) => !v.blank);
  const hasBlank = list.some((v) => v.blank);
  const all = nonBlank.every((v) => checked.has(key(v))) && (!hasBlank || blankChecked);
  if (all) return { col };
  return {
    col,
    values: nonBlank.filter((v) => checked.has(key(v))).map(key),
    blank: hasBlank && blankChecked,
  };
}

/** The criterion of a column from one or two conditions joined by and/or; an empty one is dropped. */
export function criterionFromConds(col: number, conds: readonly Cond[], and: boolean): Criterion {
  const kept = conds
    .filter((c) => c.op !== '' && (COND_WITHOUT_VALUE.has(c.op) || c.val.trim() !== ''))
    .map((c) => ({ op: c.op, ...(COND_WITHOUT_VALUE.has(c.op) ? {} : { val: c.val }) }));
  if (kept.length === 0) return { col };
  return { col, conds: kept, ...(kept.length > 1 && and ? { and: true } : {}) };
}

/** The conditions a criterion holds, for the dialog (two slots, empty ones filled in). */
export function condsOf(c: Criterion | undefined): { conds: [Cond, Cond]; and: boolean } {
  const list = (c?.conds ?? []).slice(0, 2).map((x) => ({ op: x.op as CondOp, val: x.val ?? '' }));
  while (list.length < 2) list.push({ op: '' as CondOp, val: '' });
  return {
    conds: [list[0] as Cond, list[1] as Cond],
    and: !!c?.and || list.filter((x) => x.op).length < 2,
  };
}

/** Turns on the filter of a range, or changes the criteria of some columns (the others keep theirs). */
export function filterOp(sheet: string, range: Rect | undefined, criteria: Criterion[]): Op {
  return mkOp({
    op: 'filter',
    sheet,
    ...(range ? { range } : {}),
    ...(criteria.length > 0 ? { criteria } : {}),
  });
}

/** Clears the criteria (of some columns, or all) and shows the rows again; 'remove' takes the filter off. */
export function clearFilterOp(sheet: string, cols?: number[], remove = false): Op {
  return mkOp({
    op: 'clearFilter',
    sheet,
    ...(remove ? { mode: 'remove' } : {}),
    ...(cols && cols.length > 0 ? { cols } : {}),
  });
}

export interface SortKeySpec {
  /** Column index (rows sort) or row index (columns sort), absolute. */
  index: number;
  desc: boolean;
}

export function sortOp(
  sheet: string,
  range: Rect,
  keys: readonly SortKeySpec[],
  hasHeader: boolean,
  orientation: 'rows' | 'columns' = 'rows',
): Op {
  return mkOp({
    op: 'sort',
    sheet,
    range,
    hasHeader,
    ...(orientation === 'columns' ? { orientation } : {}),
    keys: keys.map((k) =>
      orientation === 'columns'
        ? { row: k.index, col: 0, desc: k.desc }
        : { col: k.index, desc: k.desc },
    ),
  });
}

/** A sort of a filter's range by one column (the A-Z and Z-A entries of its drop-down). */
export const filterSortOp = (
  sheet: string,
  f: SheetModel.FilterInfo,
  col: number,
  desc: boolean,
): Op => sortOp(sheet, f.range, [{ index: col, desc }], true);

export function removeDuplicatesOp(
  sheet: string,
  range: Rect,
  hasHeader: boolean,
  cols: readonly number[],
  allCols: number,
): Op {
  return mkOp({
    op: 'removeDuplicates',
    sheet,
    range,
    hasHeader,
    // every column of the range is the default: not listed
    ...(cols.length > 0 && cols.length < allCols ? { cols: [...cols] } : {}),
  });
}

/** The column letters of a range's first and last columns, for the labels of the dialogs. */
export const columnsOf = (r: Rect): number[] =>
  Array.from({ length: r.c2 - r.c1 + 1 }, (_, i) => r.c1 + i);
