// Defined names of the workbook (ADR-0080, second wave): the helpers behind the name manager, "define name
// from selection" and the reference box. The engine owns the names (SheetAPI.Names, Patch.names); this
// builds its commands (defineName, renameName, deleteName) and reads its list. Nothing here touches React.
import type { SheetModel } from '../app/api';
import { MAX_COL, MAX_ROW, colName, refOf, type Rect } from './model';

type Op = SheetModel.Op;
export type NameInfo = SheetModel.NameInfo;

const mkOp = (o: Partial<Op> & { op: string }): Op => o;

/** A sheet name as a formula writes it: in quotes when it holds more than letters, digits and "_". */
export function quoteSheet(name: string): string {
  const plain = /^[\p{L}_][\p{L}\p{N}_.]*$/u.test(name) && !/^[A-Za-z]{1,3}\d+$/.test(name);
  return plain ? name : "'" + name.replace(/'/g, "''") + "'";
}

/** The absolute reference of a range on a sheet, as a name refers to it: "=Sheet1!$A$1:$B$2". */
export function absRef(sheet: string, a: Rect): string {
  const wholeCols = a.r1 === 0 && a.r2 === MAX_ROW;
  const wholeRows = a.c1 === 0 && a.c2 === MAX_COL;
  let body: string;
  if (wholeCols) body = '$' + colName(a.c1) + ':$' + colName(a.c2);
  else if (wholeRows) body = '$' + (a.r1 + 1) + ':$' + (a.r2 + 1);
  else {
    const cell = (r: number, c: number): string => '$' + colName(c) + '$' + (r + 1);
    body = cell(a.r1, a.c1);
    if (a.r1 !== a.r2 || a.c1 !== a.c2) body += ':' + cell(a.r2, a.c2);
  }
  return '=' + quoteSheet(sheet) + '!' + body;
}

/** Why a name cannot be used before it is sent to the engine (which has the last word); '' when it can. */
export function nameProblem(name: string): '' | 'empty' | 'chars' | 'cell' {
  const n = name.trim();
  if (n === '') return 'empty';
  if (!/^[\p{L}_\\][\p{L}\p{N}_.\\]*$/u.test(n)) return 'chars';
  // A1 and R1C1 look like cells
  if (/^[A-Za-z]{1,3}\d+$/.test(n) || /^[Rr]\d*[Cc]?\d*$/.test(n)) return 'cell';
  return '';
}

/** A name suggested by the text of a header cell: spaces become "_", anything else illegal goes. */
export function suggestName(text: string): string {
  let n = text
    .trim()
    .replace(/\s+/g, '_')
    .replace(/[^\p{L}\p{N}_.]/gu, '');
  if (n !== '' && /^\d/.test(n)) n = '_' + n;
  return nameProblem(n) === '' ? n : '';
}

const sameName = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();

/** The names the manager lists, the ones of the active sheet first. */
export function sortNames(list: readonly NameInfo[], active: string): NameInfo[] {
  const rank = (n: NameInfo): number => (n.scope === active ? 0 : n.scope ? 2 : 1);
  return [...list].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

/** The names that contain the text in their name, definition, comment or scope. */
export function filterNames(list: readonly NameInfo[], query: string): NameInfo[] {
  const q = query.trim().toLowerCase();
  if (q === '') return [...list];
  return list.filter((n) =>
    [n.name, n.formula, n.comment ?? '', n.scope ?? ''].some((s) => s.toLowerCase().includes(q)),
  );
}

/** What the reference box offers by name: the names a user can type (not hidden, not the application's). */
export function offeredNames(list: readonly NameInfo[], active: string): NameInfo[] {
  return list.filter((n) => !n.hidden && !n.builtin && (!n.scope || n.scope === active));
}

/** The name in scope on a sheet: the sheet's own wins over the workbook's. */
function inScope(list: readonly NameInfo[], active: string, name: string): NameInfo | undefined {
  const same = list.filter((n) => sameName(n.name, name) && !n.builtin);
  return same.find((n) => n.scope === active) ?? same.find((n) => !n.scope);
}

/** Where a name typed in the reference box leads: its range (and sheet), or why it leads nowhere. */
export function resolveName(
  list: readonly NameInfo[],
  active: string,
  text: string,
): { sheet: string; rect: Rect } | 'unknown' | 'not-range' {
  const n = inScope(list, active, text.trim());
  if (!n) return 'unknown';
  if (n.kind !== 'range' || !n.range) return 'not-range';
  return {
    sheet: n.refSheet || active,
    rect: { r1: n.range.r1, c1: n.range.c1, r2: n.range.r2, c2: n.range.c2 },
  };
}

/** The name that stands for exactly this range of the active sheet, to show in the reference box. */
export function nameForRect(list: readonly NameInfo[], active: string, a: Rect): string | null {
  for (const n of offeredNames(list, active)) {
    const r = n.range;
    if (n.kind !== 'range' || !r) continue;
    if ((n.refSheet || active) !== active) continue;
    if (r.r1 === a.r1 && r.c1 === a.c1 && r.r2 === a.r2 && r.c2 === a.c2) return n.name;
  }
  return null;
}

export interface NameDraft {
  name: string;
  /** The sheet the name belongs to; '' for the workbook. */
  scope: string;
  /** What it refers to, with or without the leading "=". */
  formula: string;
  comment: string;
}

const withEquals = (f: string): string => {
  const t = f.trim();
  return t.startsWith('=') ? t : '=' + t;
};

/** Creates a name; with `force` it replaces one that exists. */
export const defineNameOp = (d: NameDraft, force = false): Op =>
  mkOp({
    op: 'defineName',
    name: d.name.trim(),
    sheet: d.scope,
    value: withEquals(d.formula),
    ...(d.comment.trim() !== '' ? { comment: d.comment.trim() } : {}),
    ...(force ? { force: true } : {}),
  });

export const deleteNameOp = (n: Pick<NameInfo, 'name' | 'scope'>): Op =>
  mkOp({ op: 'deleteName', name: n.name, sheet: n.scope ?? '' });

/** The commands of an edit: a rename rewrites the formulas that use the name, then the definition is replaced. */
export function editNameOps(old: NameInfo, d: NameDraft): Op[] {
  const ops: Op[] = [];
  let name = old.name;
  if (d.name.trim() !== old.name) {
    ops.push(
      mkOp({ op: 'renameName', name: old.name, sheet: old.scope ?? '', newName: d.name.trim() }),
    );
    name = d.name.trim();
  }
  ops.push(defineNameOp({ ...d, name, scope: old.scope ?? '' }, true));
  return ops;
}

/** The cell a name shows in the status line: its range as text, when it has one. */
export const nameTarget = (n: NameInfo): string =>
  n.kind === 'range' && n.range
    ? (n.refSheet ? n.refSheet + '!' : '') +
      refOf(n.range.r1, n.range.c1) +
      (n.range.r1 === n.range.r2 && n.range.c1 === n.range.c2
        ? ''
        : ':' + refOf(n.range.r2, n.range.c2))
    : n.formula;
