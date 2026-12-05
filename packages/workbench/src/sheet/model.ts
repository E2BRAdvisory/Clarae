// Pure model of the spreadsheet grid (ADR-0075): geometry of rows and columns, selection, keyboard
// movement, references and the clipboard text. No React and no canvas: the view and the painter use it,
// and it is tested on its own.
import type { SheetModel } from '../app/api';

/** Last row and column of the grid (1,048,576 x 16,384, like the engine's own limits). */
export const MAX_ROW = 1_048_575;
export const MAX_COL = 16_383;

/** Cells are cached under one number: row * (MAX_COL + 1) + col. */
export const cellKey = (r: number, c: number): number => r * (MAX_COL + 1) + c;

/** The corner of the headers, in CSS pixels. */
export const HEADER_W = 52;
export const HEADER_H = 24;

/** A column width is in characters of the default font, a row height in points. */
export const colPx = (chars: number): number => Math.round(chars * 7 + 5);
export const rowPx = (points: number): number => Math.round((points * 96) / 72);

export interface Rect {
  r1: number;
  c1: number;
  r2: number;
  c2: number;
}

export const rectOf = (r: SheetModel.Range): Rect => ({ r1: r.r1, c1: r.c1, r2: r.r2, c2: r.c2 });

export const contains = (a: Rect, r: number, c: number): boolean =>
  r >= a.r1 && r <= a.r2 && c >= a.c1 && c <= a.c2;

export const intersects = (a: Rect, b: Rect): boolean =>
  a.r1 <= b.r2 && b.r1 <= a.r2 && a.c1 <= b.c2 && b.c1 <= a.c2;

export const covers = (outer: Rect, inner: Rect): boolean =>
  inner.r1 >= outer.r1 && inner.r2 <= outer.r2 && inner.c1 >= outer.c1 && inner.c2 <= outer.c2;

const clamp = (v: number, lo: number, hi: number): number => Math.max(lo, Math.min(hi, v));

/**
 * The sizes of one axis. Almost every row or column has the default size, so only the exceptions are
 * kept, with the running sum of their difference: offset() and indexAt() cost a binary search, not a
 * walk over a million rows.
 */
export class Axis {
  private readonly idx: number[];
  private readonly px: number[];
  private readonly acc: number[]; // acc[k] = sum of (px[j] - def) for j < k

  constructor(
    private readonly def: number,
    overrides: { i: number; px: number }[] = [],
  ) {
    const list = overrides.filter((o) => o.px !== def).sort((a, b) => a.i - b.i);
    this.idx = list.map((o) => o.i);
    this.px = list.map((o) => o.px);
    this.acc = [0];
    for (const o of list) this.acc.push((this.acc[this.acc.length - 1] ?? 0) + o.px - def);
  }

  /** Number of overrides with an index below i. */
  private below(i: number): number {
    let lo = 0;
    let hi = this.idx.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if ((this.idx[mid] ?? 0) < i) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  }

  size(i: number): number {
    const k = this.below(i);
    return this.idx[k] === i ? (this.px[k] ?? this.def) : this.def;
  }

  /** Start position of index i. */
  offset(i: number): number {
    return i * this.def + (this.acc[this.below(i)] ?? 0);
  }

  /** Index of the row or column that holds a position (0 before the start). */
  indexAt(pos: number, limit: number): number {
    if (pos <= 0) return 0;
    let lo = 0;
    let hi = limit;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (this.offset(mid) <= pos) lo = mid;
      else hi = mid - 1;
    }
    return lo;
  }
}

/** The merged ranges of a sheet. */
export class Merges {
  private readonly byOrigin = new Map<number, Rect>();
  constructor(readonly list: Rect[]) {
    for (const m of list) this.byOrigin.set(cellKey(m.r1, m.c1), m);
  }
  /** The merged range that holds a cell, if any. */
  at(r: number, c: number): Rect | undefined {
    const own = this.byOrigin.get(cellKey(r, c));
    if (own) return own;
    for (const m of this.list) if (contains(m, r, c)) return m;
    return undefined;
  }
  /** Cells inside a merge other than its top-left: they are drawn by the merge. */
  isTail(r: number, c: number): boolean {
    const m = this.at(r, c);
    return m !== undefined && (m.r1 !== r || m.c1 !== c);
  }
  within(w: Rect): Rect[] {
    return this.list.filter((m) => intersects(m, w));
  }
}

/** Geometry of one sheet: what Layout gives, ready for positions. */
export interface Geometry {
  rows: Axis;
  cols: Axis;
  merges: Merges;
  frozenRows: number;
  frozenCols: number;
  /** Hidden rows and columns (their size is 0): the headers mark where they are. */
  hiddenRows: ReadonlySet<number>;
  hiddenCols: ReadonlySet<number>;
  /** The auto filter of the sheet (the first row of its range holds the buttons). */
  filter: SheetModel.FilterInfo | null;
  /** 1 is 100%: every size of the grid (not the headers) is multiplied by it. */
  zoom: number;
}

export const ZOOM_MIN = 0.5;
export const ZOOM_MAX = 2;
export const ZOOM_STEP = 0.1;

/** A zoom factor kept inside its limits and on a whole percent. */
export const clampZoom = (z: number): number =>
  Math.round(Math.max(ZOOM_MIN, Math.min(ZOOM_MAX, z)) * 100) / 100;

/** The data of Layout without the generated class's helper, so a plain object is accepted. */
export type LayoutData = Omit<SheetModel.Layout, 'convertValues'>;

export function geometryOf(l: LayoutData | null, zoom = 1): Geometry {
  const z = clampZoom(zoom);
  const defCol = Math.round(colPx(l?.defaultColWidth || 8.43) * z);
  const defRow = Math.round(rowPx(l?.defaultRowHeight || 15) * z);
  const cols = (l?.cols ?? []).map((s) => ({
    i: s.i,
    px: s.hidden ? 0 : Math.round(colPx(s.size) * z),
  }));
  const rows = (l?.rows ?? []).map((s) => ({
    i: s.i,
    px: s.hidden ? 0 : Math.round(rowPx(s.size) * z),
  }));
  return {
    cols: new Axis(defCol, cols),
    rows: new Axis(defRow, rows),
    merges: new Merges((l?.merges ?? []).map(rectOf)),
    frozenRows: l?.frozenRows ?? 0,
    frozenCols: l?.frozenCols ?? 0,
    hiddenRows: new Set((l?.rows ?? []).filter((s) => s.hidden).map((s) => s.i)),
    hiddenCols: new Set((l?.cols ?? []).filter((s) => s.hidden).map((s) => s.i)),
    filter: l?.filter ?? null,
    zoom: z,
  };
}

/** A pixel size of the grid back to the engine's unit: characters for a column, points for a row. */
export const pxToChars = (px: number, zoom: number): number =>
  Math.max(0.5, Math.round(((px / zoom - 5) / 7) * 100) / 100);
export const pxToPoints = (px: number, zoom: number): number =>
  Math.max(1, Math.round(((px / zoom) * 72 * 100) / 96) / 100);

/** The nearest line before `i` that is not hidden (-1 when there is none). */
function visibleBefore(axis: Axis, i: number): number {
  let j = i - 1;
  while (j >= 0 && axis.size(j) === 0) j--;
  return j;
}

/** How near (px) the pointer must be to the edge of a header to grab it. */
export const RESIZE_GRAB = 4;

/**
 * The header edge under a pointer position (in the viewport, the corner included): the column or the
 * row that ends there, so that dragging it resizes that line. Hidden lines have no edge of their own.
 */
export function resizeEdgeAt(
  g: Geometry,
  scroll: { left: number; top: number },
  x: number,
  y: number,
): { axis: 'col' | 'row'; index: number } | null {
  const near = (edge: number, pos: number): boolean => Math.abs(pos - edge) <= RESIZE_GRAB;
  if (y < HEADER_H && x > HEADER_W - RESIZE_GRAB) {
    const sx = x - HEADER_W;
    const fixed = sx < g.cols.offset(g.frozenCols) + RESIZE_GRAB;
    const rel = fixed ? sx : sx + scroll.left;
    const i = g.cols.indexAt(rel, MAX_COL);
    // the edge that is closest: the end of column i, or of the visible one before it
    for (const c of [i, visibleBefore(g.cols, i)]) {
      if (c < 0 || g.cols.size(c) === 0) continue;
      const end = g.cols.offset(c) + g.cols.size(c);
      if (near(end, rel)) return { axis: 'col', index: c };
    }
  }
  if (x < HEADER_W && y > HEADER_H - RESIZE_GRAB) {
    const sy = y - HEADER_H;
    const fixed = sy < g.rows.offset(g.frozenRows) + RESIZE_GRAB;
    const rel = fixed ? sy : sy + scroll.top;
    const i = g.rows.indexAt(rel, MAX_ROW);
    for (const r of [i, visibleBefore(g.rows, i)]) {
      if (r < 0 || g.rows.size(r) === 0) continue;
      const end = g.rows.offset(r) + g.rows.size(r);
      if (near(end, rel)) return { axis: 'row', index: r };
    }
  }
  return null;
}

/** The side of a filter button, in px (it sits at the right edge of a cell of the header row). */
export const FILTER_BTN = 16;

/** The columns of the auto filter that have a button, and which of them filter something. */
export function filterButtons(
  f: SheetModel.FilterInfo | null | undefined,
): { row: number; cols: { col: number; active: boolean; unsupported: boolean }[] } | null {
  if (!f) return null;
  const hidden = new Set<number>();
  const crit = new Map<number, SheetModel.FilterCriterion>();
  for (const c of f.columns ?? []) {
    crit.set(c.col, c);
    if (c.hiddenButton) hidden.add(c.col);
  }
  const cols: { col: number; active: boolean; unsupported: boolean }[] = [];
  for (let c = f.range.c1; c <= f.range.c2; c++) {
    if (hidden.has(c)) continue;
    cols.push({ col: c, active: !!crit.get(c)?.active, unsupported: !!crit.get(c)?.unsupported });
  }
  return { row: f.range.r1, cols };
}

/** The selection: where it started (the active cell) and where it reaches now. */
export interface Sel {
  ar: number;
  ac: number;
  fr: number;
  fc: number;
}

export const single = (r: number, c: number): Sel => ({ ar: r, ac: c, fr: r, fc: c });

export const selRect = (s: Sel): Rect => ({
  r1: Math.min(s.ar, s.fr),
  c1: Math.min(s.ac, s.fc),
  r2: Math.max(s.ar, s.fr),
  c2: Math.max(s.ac, s.fc),
});

export const isSingle = (s: Sel): boolean => s.ar === s.fr && s.ac === s.fc;

/** A selection grown to whole merged ranges it touches, so that an operation never cuts a merge. */
export function growToMerges(r: Rect, merges: Merges): Rect {
  const out = { ...r };
  for (let changed = true; changed;) {
    changed = false;
    for (const m of merges.list) {
      if (!intersects(m, out)) continue;
      const next = {
        r1: Math.min(out.r1, m.r1),
        c1: Math.min(out.c1, m.c1),
        r2: Math.max(out.r2, m.r2),
        c2: Math.max(out.c2, m.c2),
      };
      if (next.r1 !== out.r1 || next.c1 !== out.c1 || next.r2 !== out.r2 || next.c2 !== out.c2) {
        Object.assign(out, next);
        changed = true;
      }
    }
  }
  return out;
}

/** Arrow-key step from a cell; a merged range is crossed in one step, and landing in one selects its top-left. */
export function step(
  r: number,
  c: number,
  dr: number,
  dc: number,
  merges: Merges,
): { r: number; c: number } {
  const from = merges.at(r, c);
  const sr = from ? (dr > 0 ? from.r2 : dr < 0 ? from.r1 : r) : r;
  const sc = from ? (dc > 0 ? from.c2 : dc < 0 ? from.c1 : c) : c;
  const nr = clamp(sr + dr, 0, MAX_ROW);
  const nc = clamp(sc + dc, 0, MAX_COL);
  const to = merges.at(nr, nc);
  return to ? { r: to.r1, c: to.c1 } : { r: nr, c: nc };
}

/**
 * Where Ctrl+arrow goes: to the end of the run of cells that hold something, or to the next one after
 * a gap. Only the cells the view holds are known, so a search that leaves them ends at the edge of the
 * used area (or of the sheet when the move goes back), which is what the user wants in practice.
 */
export function jumpEdge(
  r: number,
  c: number,
  dr: number,
  dc: number,
  has: (r: number, c: number) => boolean,
  known: Rect,
  used: { rows: number; cols: number },
): { r: number; c: number } {
  const limitR = dr > 0 ? Math.max(used.rows - 1, r) : 0;
  const limitC = dc > 0 ? Math.max(used.cols - 1, c) : 0;
  const inKnown = (rr: number, cc: number): boolean => contains(known, rr, cc);
  let cr = r;
  let cc = c;
  const next = (): boolean => {
    const nr = cr + dr;
    const nc = cc + dc;
    if (nr < 0 || nc < 0 || nr > MAX_ROW || nc > MAX_COL) return false;
    if (dr > 0 ? nr > limitR : dr < 0 ? nr < limitR : false) return false;
    if (dc > 0 ? nc > limitC : dc < 0 ? nc < limitC : false) return false;
    cr = nr;
    cc = nc;
    return true;
  };
  const startFull = has(r, c);
  const peek = (): boolean => {
    const nr = cr + dr;
    const nc = cc + dc;
    return inKnown(nr, nc) && has(nr, nc);
  };
  if (startFull && peek()) {
    while (peek() && next());
    return { r: cr, c: cc };
  }
  while (next()) {
    if (!inKnown(cr, cc)) return { r: dr !== 0 ? limitR : cr, c: dc !== 0 ? limitC : cc };
    if (has(cr, cc)) return { r: cr, c: cc };
  }
  return { r: cr, c: cc };
}

/** "A", "B", … "Z", "AA" … for a 0-based column. */
export function colName(c: number): string {
  let n = c + 1;
  let s = '';
  while (n > 0) {
    const m = (n - 1) % 26;
    s = String.fromCharCode(65 + m) + s;
    n = Math.floor((n - 1) / 26);
  }
  return s;
}

export const refOf = (r: number, c: number): string => `${colName(c)}${r + 1}`;

export function rangeRef(a: Rect): string {
  const whole = a.r1 === 0 && a.r2 === MAX_ROW;
  const wholeRows = a.c1 === 0 && a.c2 === MAX_COL;
  if (whole)
    return a.c1 === a.c2
      ? `${colName(a.c1)}:${colName(a.c1)}`
      : `${colName(a.c1)}:${colName(a.c2)}`;
  if (wholeRows) return `${a.r1 + 1}:${a.r2 + 1}`;
  const first = refOf(a.r1, a.c1);
  return a.r1 === a.r2 && a.c1 === a.c2 ? first : `${first}:${refOf(a.r2, a.c2)}`;
}

/** Parses "B3" (a cell reference typed in the reference box); null when it is not one. */
export function parseRef(text: string): { r: number; c: number } | null {
  const m = /^\s*\$?([A-Za-z]{1,3})\$?(\d{1,7})\s*$/.exec(text);
  if (!m) return null;
  let c = 0;
  for (const ch of (m[1] ?? '').toUpperCase()) c = c * 26 + (ch.charCodeAt(0) - 64);
  const r = Number(m[2]);
  if (c < 1 || c - 1 > MAX_COL || r < 1 || r - 1 > MAX_ROW) return null;
  return { r: r - 1, c: c - 1 };
}

/** Reads a column letter group ("AB") as a 0-based index; null when out of the grid. */
const colIndex = (letters: string): number | null => {
  let c = 0;
  for (const ch of letters.toUpperCase()) c = c * 26 + (ch.charCodeAt(0) - 64);
  return c >= 1 && c - 1 <= MAX_COL ? c - 1 : null;
};

/**
 * Parses what a reference box or a rule's "applies to" field holds: "B3", "$A$1:$C$9", "A:C" (whole
 * columns) or "2:5" (whole rows). Null when it is none of these.
 */
export function parseRange(text: string): Rect | null {
  const t = text.trim().replace(/\$/g, '');
  const one = parseRef(t);
  if (one) return { r1: one.r, c1: one.c, r2: one.r, c2: one.c };
  const cols = /^([A-Za-z]{1,3}):([A-Za-z]{1,3})$/.exec(t);
  if (cols) {
    const a = colIndex(cols[1] ?? '');
    const b = colIndex(cols[2] ?? '');
    return a === null || b === null
      ? null
      : { r1: 0, c1: Math.min(a, b), r2: MAX_ROW, c2: Math.max(a, b) };
  }
  const rows = /^(\d{1,7}):(\d{1,7})$/.exec(t);
  if (rows) {
    const a = Number(rows[1]) - 1;
    const b = Number(rows[2]) - 1;
    return a < 0 || b < 0 || a > MAX_ROW || b > MAX_ROW
      ? null
      : { r1: Math.min(a, b), c1: 0, r2: Math.max(a, b), c2: MAX_COL };
  }
  const box = /^([A-Za-z]{1,3}\d{1,7}):([A-Za-z]{1,3}\d{1,7})$/.exec(t);
  if (box) {
    const a = parseRef(box[1] ?? '');
    const b = parseRef(box[2] ?? '');
    return a && b
      ? {
          r1: Math.min(a.r, b.r),
          c1: Math.min(a.c, b.c),
          r2: Math.max(a.r, b.r),
          c2: Math.max(a.c, b.c),
        }
      : null;
  }
  return null;
}

/** Tab-separated text for the clipboard; a field with a tab, a line break or a quote is quoted. */
export function toTSV(rows: string[][]): string {
  const field = (v: string): string => (/[\t\n\r"]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v);
  return rows.map((r) => r.map(field).join('\t')).join('\n');
}

/** Builds the TSV of a range from cells (a missing cell is empty). */
export function tsvOf(r: Rect, text: (r: number, c: number) => string): string {
  const rows: string[][] = [];
  for (let i = r.r1; i <= r.r2; i++) {
    const row: string[] = [];
    for (let j = r.c1; j <= r.c2; j++) row.push(text(i, j));
    rows.push(row);
  }
  return toTSV(rows);
}

/** Size (rows, columns) of a TSV text, for the selection after a paste. */
export function tsvSize(tsv: string): { rows: number; cols: number } {
  const lines = tsv.replace(/\r\n/g, '\n').replace(/\n$/, '').split('\n');
  let cols = 1;
  for (const l of lines) cols = Math.max(cols, l.split('\t').length);
  return { rows: lines.length, cols };
}

/** "RRGGBB" from the engine becomes a CSS colour; anything else is not drawn. */
export function cssColor(v: string | undefined): string | undefined {
  if (!v) return undefined;
  if (/^[0-9a-fA-F]{6}$/.test(v)) return `#${v}`;
  if (/^#[0-9a-fA-F]{6}$/.test(v)) return v;
  return undefined;
}

/** Black or white text for a background (the colour of a document is not a theme token). */
export function readableOn(hex: string): string {
  const n = parseInt(hex.slice(1), 16);
  const lum = (0.299 * ((n >> 16) & 255) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
  return lum > 0.6 ? '#000000' : '#ffffff';
}

/**
 * The row or column under a position of the viewport (the headers excluded): the frozen part does not
 * scroll, the rest does.
 */
export function indexAtScreen(
  axis: Axis,
  frozen: number,
  scroll: number,
  header: number,
  pos: number,
  limit: number,
): number {
  const rel = pos - header;
  return axis.indexAt(rel < axis.offset(frozen) ? rel : rel + scroll, limit);
}

const NUMFMT_COLORS = new Set([
  'black',
  'blue',
  'cyan',
  'green',
  'magenta',
  'red',
  'white',
  'yellow',
]);

/** The colour a number format asks for ("[Red]" arrives as "red"); the engine only sends these names. */
export const numFmtColor = (v: string | undefined): string | undefined =>
  v && NUMFMT_COLORS.has(v) ? v : cssColor(v);
