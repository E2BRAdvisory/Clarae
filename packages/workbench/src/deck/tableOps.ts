// Operations on the table of a table shape (ADR-0080): fill and borders of a range of cells, merge and
// split, and rows and columns. Pure functions on the model; a "range" is the block of cells between two
// corners, both included. A merge is written with spans: gridSpan/rowSpan on the first cell, hMerge/vMerge on
// the cells it covers (with an empty text).
import type { CellBorders, Fill, Line, Table, TableCell, TextBody } from './model';

export interface CellRange {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

/** The range with its corners in order. */
export const normalizeRange = (a: CellRange): CellRange => ({
  r1: Math.min(a.r1, a.r2),
  r2: Math.max(a.r1, a.r2),
  c1: Math.min(a.c1, a.c2),
  c2: Math.max(a.c1, a.c2),
});

/** The range made whole: grown until no merged cell is cut by its edge. */
export function expandRange(t: Table, range: CellRange): CellRange {
  let r = normalizeRange(range);
  for (let again = true; again;) {
    again = false;
    t.rows.forEach((row, ri) =>
      row.cells.forEach((c, ci) => {
        const rs = c.rowSpan ?? 1;
        const cs = c.gridSpan ?? 1;
        if (rs === 1 && cs === 1) return;
        const inR = ri <= r.r2 && ri + rs - 1 >= r.r1 && ci <= r.c2 && ci + cs - 1 >= r.c1;
        if (!inR) return;
        const n = {
          r1: Math.min(r.r1, ri),
          r2: Math.max(r.r2, ri + rs - 1),
          c1: Math.min(r.c1, ci),
          c2: Math.max(r.c2, ci + cs - 1),
        };
        if (n.r1 !== r.r1 || n.r2 !== r.r2 || n.c1 !== r.c1 || n.c2 !== r.c2) {
          r = n;
          again = true;
        }
      }),
    );
  }
  return r;
}

function mapCells(
  t: Table,
  range: CellRange,
  fn: (c: TableCell, r: number, k: number) => TableCell,
): Table {
  const g = normalizeRange(range);
  return {
    ...t,
    rows: t.rows.map((row, ri) =>
      ri < g.r1 || ri > g.r2
        ? row
        : {
            ...row,
            cells: row.cells.map((c, ci) => (ci < g.c1 || ci > g.c2 ? c : fn(c, ri, ci))),
          },
    ),
  };
}

export const setCellFill = (t: Table, range: CellRange, fill: Fill): Table =>
  mapCells(t, range, (c) => ({ ...c, fill }));

export type BorderMode =
  'all' | 'outside' | 'inside' | 'none' | 'top' | 'bottom' | 'left' | 'right';

const NONE: Line = { none: true };

/** Borders over a range: `line` is what is drawn (null switches the chosen sides off). */
export function setBorders(t: Table, range: CellRange, mode: BorderMode, line: Line | null): Table {
  const g = normalizeRange(range);
  const draw = line ?? NONE;
  const sides = (r: number, k: number): (keyof CellBorders)[] => {
    const out: (keyof CellBorders)[] = [];
    const top = r === g.r1;
    const bottom = r === g.r2;
    const left = k === g.c1;
    const right = k === g.c2;
    switch (mode) {
      case 'all':
      case 'none':
        return ['l', 'r', 't', 'b'];
      case 'outside':
        if (top) out.push('t');
        if (bottom) out.push('b');
        if (left) out.push('l');
        if (right) out.push('r');
        return out;
      case 'inside':
        if (!top) out.push('t');
        if (!bottom) out.push('b');
        if (!left) out.push('l');
        if (!right) out.push('r');
        return out;
      case 'top':
        return top ? ['t'] : [];
      case 'bottom':
        return bottom ? ['b'] : [];
      case 'left':
        return left ? ['l'] : [];
      case 'right':
        return right ? ['r'] : [];
    }
  };
  const next = mapCells(t, g, (c, r, k) => {
    const s = sides(r, k);
    if (s.length === 0) return c;
    const borders: CellBorders = { ...(c.borders ?? {}) };
    for (const side of s) borders[side] = mode === 'none' ? NONE : draw;
    return { ...c, borders };
  });
  // the neighbour of an edge draws the same line (the sides of two cells that touch are one line)
  if (mode === 'all' || mode === 'none') return next;
  return next;
}

/** Whether the range is a single cell or a block of cells that can be merged. */
export const canMerge = (t: Table, range: CellRange): boolean => {
  const g = expandRange(t, range);
  return g.r2 > g.r1 || g.c2 > g.c1;
};

export function mergeRange(t: Table, range: CellRange): Table {
  const g = expandRange(t, range);
  if (g.r2 === g.r1 && g.c2 === g.c1) return t;
  // what the covered cells say goes after the text of the first one (as PowerPoint does), in reading order
  const extra: TableCell['text']['paragraphs'] = [];
  for (let ri = g.r1; ri <= g.r2; ri++)
    for (let ci = g.c1; ci <= g.c2; ci++) {
      if (ri === g.r1 && ci === g.c1) continue;
      const c = t.rows[ri]?.cells[ci];
      if (c && !c.hMerge && !c.vMerge)
        extra.push(
          ...c.text.paragraphs.filter((p) =>
            p.runs.some((r) => r.break || r.field || (r.text ?? '') !== ''),
          ),
        );
    }
  return {
    ...t,
    rows: t.rows.map((row, ri) =>
      ri < g.r1 || ri > g.r2
        ? row
        : {
            ...row,
            cells: row.cells.map((c, ci) => {
              if (ci < g.c1 || ci > g.c2) return c;
              if (ri === g.r1 && ci === g.c1) {
                const first: TableCell = { ...c };
                delete first.hMerge;
                delete first.vMerge;
                if (g.c2 > g.c1) first.gridSpan = g.c2 - g.c1 + 1;
                else delete first.gridSpan;
                if (g.r2 > g.r1) first.rowSpan = g.r2 - g.r1 + 1;
                else delete first.rowSpan;
                if (extra.length > 0) {
                  const own = c.text.paragraphs.filter((p) => p.runs.length > 0);
                  first.text = { ...c.text, paragraphs: [...own, ...extra] };
                }
                return first;
              }
              const covered: TableCell = { ...c, text: { ...c.text, paragraphs: [{ runs: [] }] } };
              delete covered.gridSpan;
              delete covered.rowSpan;
              if (ci > g.c1) covered.hMerge = true;
              else delete covered.hMerge;
              if (ri > g.r1) covered.vMerge = true;
              else delete covered.vMerge;
              return covered;
            }),
          },
    ),
  };
}

/** The merged cell at (r, c) (or the one it is covered by) split back into single cells. */
export function splitCell(t: Table, r: number, c: number): Table {
  let ar = r;
  let ac = c;
  // the anchor: the cell with the span that covers (r, c)
  outer: for (let ri = 0; ri <= r; ri++)
    for (let ci = 0; ci <= c; ci++) {
      const cell = t.rows[ri]?.cells[ci];
      if (!cell) continue;
      const rs = cell.rowSpan ?? 1;
      const cs = cell.gridSpan ?? 1;
      if ((rs > 1 || cs > 1) && ri + rs - 1 >= r && ci + cs - 1 >= c) {
        ar = ri;
        ac = ci;
        break outer;
      }
    }
  const anchor = t.rows[ar]?.cells[ac];
  if (!anchor || ((anchor.rowSpan ?? 1) === 1 && (anchor.gridSpan ?? 1) === 1)) return t;
  const r2 = ar + (anchor.rowSpan ?? 1) - 1;
  const c2 = ac + (anchor.gridSpan ?? 1) - 1;
  return mapCells(t, { r1: ar, c1: ac, r2, c2 }, (cell) => {
    const out = { ...cell };
    delete out.gridSpan;
    delete out.rowSpan;
    delete out.hMerge;
    delete out.vMerge;
    return out;
  });
}

const blank = (): TableCell => ({ text: { paragraphs: [{ runs: [] }] } });

/** A row after row `at` (or before the first when at is -1), as tall as its neighbour. */
export function insertRow(t: Table, at: number): Table {
  const ref = t.rows[Math.min(Math.max(at, 0), t.rows.length - 1)];
  if (!ref) return t;
  const row = { h: ref.h, cells: ref.cells.map(blank) };
  const rows = t.rows.slice();
  rows.splice(at + 1, 0, row);
  return { ...t, rows };
}

/** A column after column `at` (or before the first when at is -1). */
export function insertColumn(t: Table, at: number): Table {
  const ref = Math.min(Math.max(at, 0), t.cols.length - 1);
  const cols = t.cols.slice();
  cols.splice(at + 1, 0, t.cols[ref] ?? 914400);
  const rows = t.rows.map((row) => {
    const cells = row.cells.slice();
    cells.splice(at + 1, 0, blank());
    return { ...row, cells };
  });
  return { ...t, cols, rows };
}

/** Takes the spans a row or a column touches off (so deleting it cannot leave a cell covering nothing). */
function unmerge(t: Table, pick: (ri: number, ci: number) => boolean): Table {
  let out = t;
  t.rows.forEach((row, ri) =>
    row.cells.forEach((cell, ci) => {
      if ((cell.rowSpan ?? 1) > 1 || (cell.gridSpan ?? 1) > 1) {
        const r2 = ri + (cell.rowSpan ?? 1) - 1;
        const c2 = ci + (cell.gridSpan ?? 1) - 1;
        let hit = false;
        for (let a = ri; a <= r2; a++) for (let b = ci; b <= c2; b++) if (pick(a, b)) hit = true;
        if (hit) out = splitCell(out, ri, ci);
      }
    }),
  );
  return out;
}

/** Deletes a row (a table keeps one at least). */
export function deleteRow(t: Table, r: number): Table {
  if (t.rows.length <= 1 || r < 0 || r >= t.rows.length) return t;
  const flat = unmerge(t, (ri) => ri === r);
  return { ...flat, rows: flat.rows.filter((_, i) => i !== r) };
}

export function deleteColumn(t: Table, c: number): Table {
  if (t.cols.length <= 1 || c < 0 || c >= t.cols.length) return t;
  const flat = unmerge(t, (_, ci) => ci === c);
  return {
    ...flat,
    cols: flat.cols.filter((_, i) => i !== c),
    rows: flat.rows.map((row) => ({ ...row, cells: row.cells.filter((_, i) => i !== c) })),
  };
}

/** A new table of `rows` x `cols` cells filling `width` x `height`. */
export function newTable(rows: number, cols: number, width: number, height: number): Table {
  const rh = Math.round(height / rows);
  const cw = Math.round(width / cols);
  return {
    cols: Array.from({ length: cols }, () => cw),
    rows: Array.from({ length: rows }, () => ({
      h: rh,
      cells: Array.from({ length: cols }, blank),
    })),
  };
}

/** The table with the text of one cell replaced (the same table when it is already that text). */
export function setCellText(t: Table, r: number, c: number, text: TextBody): Table {
  const cell = t.rows[r]?.cells[c];
  if (!cell || cell.text === text) return t;
  return {
    ...t,
    rows: t.rows.map((row, ri) =>
      ri !== r ? row : { ...row, cells: row.cells.map((x, ci) => (ci === c ? { ...x, text } : x)) },
    ),
  };
}

/**
 * The cell after (or before) a cell in reading order, skipping the ones a merge covers; null at the end of the
 * table (the way Tab and Shift+Tab move through the cells being typed in).
 */
export function nextCell(
  t: Table,
  r: number,
  c: number,
  dir: 1 | -1,
): { r: number; c: number } | null {
  const cols = t.cols.length;
  const rows = t.rows.length;
  for (let i = r * cols + c + dir; i >= 0 && i < rows * cols; i += dir) {
    const rr = Math.floor(i / cols);
    const cc = i % cols;
    const cell = t.rows[rr]?.cells[cc];
    if (cell && !cell.hMerge && !cell.vMerge) return { r: rr, c: cc };
  }
  return null;
}

/** The first cell a table can be typed in (the one at the corner of a range, else the first not covered). */
export function firstEditable(t: Table, r = 0, c = 0): { r: number; c: number } | null {
  const cell = t.rows[r]?.cells[c];
  if (cell && !cell.hMerge && !cell.vMerge) return { r, c };
  return nextCell(t, r, c, 1);
}
