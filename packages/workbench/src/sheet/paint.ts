// Draws the visible part of a sheet on a <canvas> (ADR-0075). One call paints the whole viewport from
// the cell cache: nothing here talks to the engine, so scrolling costs no request per frame. Colours
// of the interface come from the theme tokens (read once per frame with getComputedStyle); colours of
// the document (fills, fonts, borders) are the file's own.
import type { SheetModel } from '../app/api';
import { drawCfIcon } from './cfIcons';
import { sparkShapes, type SparkPaint } from './sparkline';
import {
  HEADER_H,
  HEADER_W,
  FILTER_BTN,
  MAX_COL,
  MAX_ROW,
  cellKey,
  colName,
  cssColor,
  filterButtons,
  numFmtColor,
  readableOn,
  type Axis,
  type Geometry,
  type Rect,
} from './model';

export interface Theme {
  bg: string;
  text: string;
  muted: string;
  grid: string;
  header: string;
  accent: string;
  danger: string;
  font: string;
}

/**
 * Reads the tokens the grid uses. The keywords are the browser's own system colours, used only when a
 * token is missing (a test, a detached element), never as a design choice.
 */
export function readTheme(el: Element): Theme {
  const cs = getComputedStyle(el);
  const v = (name: string, fallback: string): string =>
    cs.getPropertyValue(name).trim() || fallback;
  return {
    bg: v('--bg', 'Canvas'),
    text: v('--text', 'CanvasText'),
    muted: v('--text-muted', 'GrayText'),
    grid: v('--border', 'GrayText'),
    header: v('--bg-secondary', 'ButtonFace'),
    accent: v('--accent', 'Highlight'),
    danger: v('--danger', 'CanvasText'),
    font: v('--font-ui', 'sans-serif'),
  };
}

export interface PaintInput {
  width: number;
  height: number;
  dpr: number;
  theme: Theme;
  geo: Geometry;
  scrollLeft: number;
  scrollTop: number;
  /** Rows and columns of the drawn grid (the used area plus room to grow). */
  extent: { rows: number; cols: number };
  cells: ReadonlyMap<number, SheetModel.RenderCell>;
  styles: readonly SheetModel.StyleDTO[];
  sel: Rect;
  active: { r: number; c: number };
  /** The fill handle is drawn at the bottom-right of the selection. */
  handle: boolean;
  /** A rectangle drawn with a dashed line (the cells copied or cut). */
  marching?: Rect | null;
  /** The rectangle the fill handle is being dragged over. */
  fillPreview?: Rect | null;
  /** The cells pointed at while a formula is typed (their reference goes into it). */
  pointing?: Rect | null;
  /** The cells circled as invalid data ("circle invalid data"). */
  circles?: readonly { r: number; c: number }[];
  /** The sparklines of the sheet, drawn in their cells (ADR-0081). */
  sparklines?: ReadonlyMap<number, SparkPaint>;
}

/** What one axis shows in one of its two parts (frozen, scrolling). */
export interface Span {
  first: number;
  last: number;
  /** Screen position of the start of an index. */
  pos: (i: number) => number;
  size: (i: number) => number;
  clipFrom: number;
  clipTo: number;
}

export function spanOf(
  axis: Axis,
  frozen: number,
  scroll: number,
  view: number,
  header: number,
  extent: number,
  part: 'fixed' | 'scroll',
  limit: number,
): Span {
  if (part === 'fixed') {
    return {
      first: 0,
      last: frozen - 1,
      pos: (i) => header + axis.offset(i),
      size: (i) => axis.size(i),
      clipFrom: header,
      clipTo: header + axis.offset(frozen),
    };
  }
  const base = axis.offset(frozen);
  return {
    first: Math.max(frozen, axis.indexAt(scroll + base, limit)),
    last: Math.min(extent - 1, axis.indexAt(scroll + view - header, limit)),
    pos: (i) => header + axis.offset(i) - scroll,
    size: (i) => axis.size(i),
    clipFrom: header + base,
    clipTo: view,
  };
}

type ViewBox = Pick<PaintInput, 'width' | 'height' | 'geo' | 'scrollLeft' | 'scrollTop' | 'extent'>;

/** The rows and columns the scrolling part shows. */
export function scrollSpans(p: ViewBox): { rows: Span; cols: Span } {
  const { geo } = p;
  return {
    rows: spanOf(
      geo.rows,
      geo.frozenRows,
      p.scrollTop,
      p.height,
      HEADER_H,
      p.extent.rows,
      'scroll',
      MAX_ROW,
    ),
    cols: spanOf(
      geo.cols,
      geo.frozenCols,
      p.scrollLeft,
      p.width,
      HEADER_W,
      p.extent.cols,
      'scroll',
      MAX_COL,
    ),
  };
}

/**
 * What must be in the cache for the viewport: the scrolling part and the frozen strips that go with
 * it (the frozen rows over the visible columns, the frozen columns beside the visible rows, the
 * corner). Up to four rectangles, so scrolling far down never asks for the rows in between.
 */
export function visibleQuads(p: ViewBox): Rect[] {
  const { rows, cols } = scrollSpans(p);
  const { frozenRows: fr, frozenCols: fc } = p.geo;
  const out: Rect[] = [];
  if (rows.first <= rows.last && cols.first <= cols.last)
    out.push({ r1: rows.first, r2: rows.last, c1: cols.first, c2: cols.last });
  if (fr > 0 && cols.first <= cols.last)
    out.push({ r1: 0, r2: fr - 1, c1: cols.first, c2: cols.last });
  if (fc > 0 && rows.first <= rows.last)
    out.push({ r1: rows.first, r2: rows.last, c1: 0, c2: fc - 1 });
  if (fr > 0 && fc > 0) out.push({ r1: 0, r2: fr - 1, c1: 0, c2: fc - 1 });
  return out;
}

/** The frozen and the scrolling part of each axis. */
export function partsOf(p: ViewBox): { rows: Span[]; cols: Span[] } {
  const { geo } = p;
  return {
    rows: (['fixed', 'scroll'] as const).map((part) =>
      spanOf(
        geo.rows,
        geo.frozenRows,
        p.scrollTop,
        p.height,
        HEADER_H,
        p.extent.rows,
        part,
        MAX_ROW,
      ),
    ),
    cols: (['fixed', 'scroll'] as const).map((part) =>
      spanOf(
        geo.cols,
        geo.frozenCols,
        p.scrollLeft,
        p.width,
        HEADER_W,
        p.extent.cols,
        part,
        MAX_COL,
      ),
    ),
  };
}

/**
 * The screen rectangle of a range, measured in the part that holds its top-left cell (the part is
 * clipped by the caller). A whole row or column is cut to the drawn grid.
 */
export function screenRect(
  rowParts: Span[],
  colParts: Span[],
  range: Rect,
  extent: { rows: number; cols: number },
): { x: number; y: number; w: number; h: number } | null {
  const pick = (parts: Span[], i: number): Span | undefined =>
    parts.find((s) => s.first <= s.last && i >= s.first && i <= s.last) ?? parts[1];
  const rs = pick(rowParts, range.r1);
  const cs = pick(colParts, range.c1);
  if (!rs || !cs) return null;
  const r2 = Math.min(range.r2, Math.max(extent.rows - 1, range.r1));
  const c2 = Math.min(range.c2, Math.max(extent.cols - 1, range.c1));
  const x = cs.pos(range.c1);
  const y = rs.pos(range.r1);
  return { x, y, w: cs.pos(c2) + cs.size(c2) - x, h: rs.pos(r2) + rs.size(r2) - y };
}

/**
 * The screen box of the drop-down button of a filter column: at the right edge of the cell of the
 * header row, inside it. Null when the cell is not on screen or too narrow to hold it.
 */
export function filterButtonBox(
  rowParts: Span[],
  colParts: Span[],
  row: number,
  col: number,
): { x: number; y: number; w: number; h: number } | null {
  const rs = rowParts.find((s) => s.first <= s.last && row >= s.first && row <= s.last);
  const cs = colParts.find((s) => s.first <= s.last && col >= s.first && col <= s.last);
  if (!rs || !cs) return null;
  const h = rs.size(row);
  const w = cs.size(col);
  if (h === 0 || w < FILTER_BTN + 2) return null;
  const side = Math.min(FILTER_BTN, h - 2);
  return { x: cs.pos(col) + w - side - 1, y: rs.pos(row) + h - side - 1, w: side, h: side };
}

const BORDER_W: Record<string, number> = {
  hair: 1,
  thin: 1,
  dotted: 1,
  dashed: 1,
  medium: 2,
  mediumDashed: 2,
  thick: 3,
  double: 3,
};
const DASH: Record<string, number[]> = {
  dotted: [1, 2],
  dashed: [4, 2],
  hair: [1, 1],
  mediumDashed: [4, 2],
};

class Painter {
  private font = '';
  private widths = new Map<string, number>();
  /** Columns that hold a bar growing to the left: their bars start at the middle of the cell. */
  private negativeBars = new Set<number>();
  constructor(
    private readonly ctx: CanvasRenderingContext2D,
    private readonly p: PaintInput,
  ) {}

  private setFont(f: string): void {
    if (f !== this.font) {
      this.ctx.font = f;
      this.font = f;
    }
  }

  private measure(font: string, text: string): number {
    const key = font + '|' + text;
    let w = this.widths.get(key);
    if (w === undefined) {
      this.setFont(font);
      w = this.ctx.measureText(text).width;
      if (this.widths.size > 4000) this.widths.clear();
      this.widths.set(key, w);
    }
    return w;
  }

  private styleOf(cell: SheetModel.RenderCell | undefined): SheetModel.StyleDTO | undefined {
    return cell?.s ? this.p.styles[cell.s] : undefined;
  }

  run(): void {
    const { ctx, p } = this;
    ctx.save();
    ctx.scale(p.dpr, p.dpr);
    ctx.fillStyle = p.theme.bg;
    ctx.fillRect(0, 0, p.width, p.height);
    this.negativeBars.clear();
    for (const cell of p.cells.values())
      if (cell.cf?.dataBar?.negative) this.negativeBars.add(cell.c);
    const { rows: rowParts, cols: colParts } = partsOf(p);
    for (const rs of rowParts) for (const cs of colParts) this.region(rs, cs);
    this.filter(rowParts, colParts);
    this.overlay(rowParts, colParts);
    this.headers(rowParts, colParts);
    ctx.restore();
  }

  private region(rs: Span, cs: Span): void {
    if (rs.first > rs.last || cs.first > cs.last) return;
    const { ctx, p } = this;
    const w = { r1: rs.first, r2: rs.last, c1: cs.first, c2: cs.last };
    ctx.save();
    ctx.beginPath();
    ctx.rect(cs.clipFrom, rs.clipFrom, cs.clipTo - cs.clipFrom, rs.clipTo - rs.clipFrom);
    ctx.clip();
    // Grid lines.
    ctx.strokeStyle = p.theme.grid;
    ctx.lineWidth = 1;
    ctx.beginPath();
    const x0 = cs.pos(cs.first);
    const x1 = cs.pos(cs.last) + cs.size(cs.last);
    const y0 = rs.pos(rs.first);
    const y1 = rs.pos(rs.last) + rs.size(rs.last);
    for (let c = cs.first; c <= cs.last; c++) {
      const x = Math.round(cs.pos(c) + cs.size(c)) - 0.5;
      ctx.moveTo(x, y0);
      ctx.lineTo(x, y1);
    }
    for (let r = rs.first; r <= rs.last; r++) {
      const y = Math.round(rs.pos(r) + rs.size(r)) - 0.5;
      ctx.moveTo(x0, y);
      ctx.lineTo(x1, y);
    }
    ctx.stroke();
    const merges = p.geo.merges.within(w);
    // Every cell of a merge is drawn by the merge, from its top-left cell.
    const inMerge = new Set<number>();
    for (const m of merges) {
      for (let r = Math.max(m.r1, w.r1); r <= Math.min(m.r2, w.r2); r++)
        for (let c = Math.max(m.c1, w.c1); c <= Math.min(m.c2, w.c2); c++)
          inMerge.add(cellKey(r, c));
    }
    // Fills first, then borders, then text, so a neighbour's fill never hides a border or a label.
    const each = (
      fn: (
        r: number,
        c: number,
        x: number,
        y: number,
        wd: number,
        ht: number,
        cell: SheetModel.RenderCell,
      ) => void,
    ): void => {
      for (let r = rs.first; r <= rs.last; r++) {
        const ht = rs.size(r);
        if (ht === 0) continue;
        for (let c = cs.first; c <= cs.last; c++) {
          const cell = p.cells.get(cellKey(r, c));
          if (!cell || inMerge.has(cellKey(r, c))) continue;
          fn(r, c, cs.pos(c), rs.pos(r), cs.size(c), ht, cell);
        }
      }
      for (const m of merges) {
        const cell = p.cells.get(cellKey(m.r1, m.c1)) ?? { r: m.r1, c: m.c1, t: '' };
        const x = cs.pos(m.c1);
        const y = rs.pos(m.r1);
        const wd = cs.pos(m.c2) + cs.size(m.c2) - x;
        const ht = rs.pos(m.r2) + rs.size(m.r2) - y;
        fn(m.r1, m.c1, x, y, wd, ht, cell);
      }
    };
    each((_r, _c, x, y, wd, ht, cell) => {
      // conditional formatting paints over the fill of the cell's own format
      const fill = cssColor(cell.cf?.fill) ?? cssColor(this.styleOf(cell)?.fill);
      if (fill) {
        ctx.fillStyle = fill;
        ctx.fillRect(x, y, wd, ht);
      }
      if (cell.cf?.dataBar) this.dataBar(cell.cf.dataBar, cell.c, x, y, wd, ht);
    });
    each((_r, _c, x, y, wd, ht, cell) => this.borders(this.styleOf(cell), x, y, wd, ht));
    // Left-aligned text spills over the empty cells to its right, as in every spreadsheet.
    each((r, c, x, y, wd, ht, cell) => {
      const spill = (needed: number): number => {
        let extra = 0;
        for (let cc = c + 1; cc <= cs.last && wd + extra < needed; cc++) {
          const n = p.cells.get(cellKey(r, cc));
          if ((n && n.t) || inMerge.has(cellKey(r, cc))) break;
          extra += cs.size(cc);
        }
        return extra;
      };
      this.text(cell, this.styleOf(cell), x, y, wd, ht, spill);
      if (cell.cf?.icon) this.icon(cell.cf.icon, x, y, ht);
      if (cell.note) this.noteMark(x, y, wd);
    });
    this.sparklines(rs, cs, inMerge);
    ctx.restore();
  }

  /** The sparklines of the cells in view, over the text of their cell. */
  private sparklines(rs: Span, cs: Span, inMerge: ReadonlySet<number>): void {
    const list = this.p.sparklines;
    if (!list || list.size === 0) return;
    const { ctx } = this;
    for (let r = rs.first; r <= rs.last; r++) {
      const ht = rs.size(r);
      if (ht === 0) continue;
      for (let c = cs.first; c <= cs.last; c++) {
        const sp = list.get(cellKey(r, c));
        if (!sp || inMerge.has(cellKey(r, c))) continue;
        const wd = cs.size(c);
        if (wd === 0) continue;
        const x = cs.pos(c);
        const y = rs.pos(r);
        ctx.save();
        ctx.beginPath();
        ctx.rect(x, y, wd, ht);
        ctx.clip();
        for (const s of sparkShapes(sp.group, sp.item, x, y, wd, ht, sp.shared)) {
          if (s.t === 'line') {
            ctx.strokeStyle = s.color;
            ctx.lineWidth = s.width;
            ctx.lineJoin = 'round';
            ctx.beginPath();
            s.pts.forEach(([px, py], i) => (i === 0 ? ctx.moveTo(px, py) : ctx.lineTo(px, py)));
            ctx.stroke();
          } else if (s.t === 'rect') {
            ctx.fillStyle = s.color;
            ctx.fillRect(s.x, s.y, s.w, s.h);
          } else if (s.t === 'dot') {
            ctx.fillStyle = s.color;
            ctx.beginPath();
            ctx.arc(s.x, s.y, s.r, 0, Math.PI * 2);
            ctx.fill();
          } else {
            ctx.strokeStyle = s.color;
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.moveTo(x + 2, s.y);
            ctx.lineTo(x + wd - 2, s.y);
            ctx.stroke();
          }
        }
        ctx.restore();
      }
    }
  }

  /** The bar of a data bar rule: from the left, or from the middle when the column has negative bars. */
  private dataBar(
    bar: SheetModel.DataBarCF,
    col: number,
    x: number,
    y: number,
    w: number,
    h: number,
  ): void {
    const color = cssColor(bar.color);
    if (!color || bar.pct <= 0) return;
    const { ctx } = this;
    const pad = 2;
    const share = Math.min(100, bar.pct) / 100;
    ctx.save();
    ctx.globalAlpha = 0.65;
    ctx.fillStyle = color;
    if (this.negativeBars.has(col)) {
      const axis = x + w / 2;
      const len = share * (w / 2 - pad);
      ctx.fillRect(bar.negative ? axis - len : axis, y + pad, len, h - 2 * pad);
    } else ctx.fillRect(x + pad, y + pad, share * (w - 2 * pad), h - 2 * pad);
    ctx.restore();
  }

  /** The icon of an icon set rule, at the left of the cell. */
  private icon(icon: SheetModel.IconCF, x: number, y: number, h: number): void {
    const size = Math.min(h - 4, Math.round(16 * this.p.geo.zoom));
    if (size < 4) return;
    drawCfIcon(this.ctx, icon.set, icon.index, x + 3, y + (h - size) / 2, size);
  }

  /** The red corner of a cell that has a note or a threaded comment. */
  private noteMark(x: number, y: number, w: number): void {
    const { ctx, p } = this;
    ctx.fillStyle = p.theme.danger;
    ctx.beginPath();
    ctx.moveTo(x + w - 7, y + 1);
    ctx.lineTo(x + w - 1, y + 1);
    ctx.lineTo(x + w - 1, y + 7);
    ctx.closePath();
    ctx.fill();
  }

  private borders(
    st: SheetModel.StyleDTO | undefined,
    x: number,
    y: number,
    w: number,
    h: number,
  ): void {
    if (!st) return;
    const { ctx, p } = this;
    const line = (
      style: string | undefined,
      col: string | undefined,
      x1: number,
      y1: number,
      x2: number,
      y2: number,
    ): void => {
      if (!style || style === 'none') return;
      ctx.save();
      ctx.strokeStyle = cssColor(col) ?? p.theme.text;
      ctx.lineWidth = BORDER_W[style] ?? 1;
      ctx.setLineDash(DASH[style] ?? []);
      ctx.beginPath();
      ctx.moveTo(x1, y1);
      ctx.lineTo(x2, y2);
      ctx.stroke();
      ctx.restore();
    };
    line(st.borderT, st.borderTCol, x, y + 0.5, x + w, y + 0.5);
    line(st.borderB, st.borderBCol, x, y + h - 0.5, x + w, y + h - 0.5);
    line(st.borderL, st.borderLCol, x + 0.5, y, x + 0.5, y + h);
    line(st.borderR, st.borderRCol, x + w - 0.5, y, x + w - 0.5, y + h);
  }

  private text(
    cell: SheetModel.RenderCell,
    st: SheetModel.StyleDTO | undefined,
    x: number,
    y: number,
    w: number,
    h: number,
    spill: (needed: number) => number,
  ): void {
    const { ctx, p } = this;
    if (cell.f && cell.w) {
      ctx.fillStyle = p.theme.danger;
      ctx.beginPath();
      ctx.moveTo(x + w - 6, y + 1);
      ctx.lineTo(x + w - 1, y + 1);
      ctx.lineTo(x + w - 1, y + 6);
      ctx.fill();
    }
    if (!cell.t) return;
    const zoom = p.geo.zoom;
    const px = Math.max(4, Math.round(((st?.fontSize || 11) * 96 * zoom) / 72));
    const family = st?.fontName
      ? `"${st.fontName.replace(/"/g, '')}", ${p.theme.font}`
      : p.theme.font;
    const cf = cell.cf;
    const italic = st?.italic || cf?.italic;
    const bold = st?.bold || cf?.bold;
    const font = `${italic ? 'italic ' : ''}${bold ? 'bold ' : ''}${px}px ${family}`;
    this.setFont(font);
    const fill = cssColor(cf?.fill) ?? cssColor(st?.fill);
    ctx.fillStyle =
      numFmtColor(cell.col) ??
      cssColor(cf?.fontColor) ??
      cssColor(st?.fontColor) ??
      (cell.k === 'e' ? p.theme.danger : fill ? readableOn(fill) : p.theme.text);
    const kindAlign =
      cell.k === 'n' ? 'right' : cell.k === 'b' || cell.k === 'e' ? 'center' : 'left';
    const h0 = st?.hAlign;
    const align = h0 === 'left' || h0 === 'right' || h0 === 'center' ? h0 : kindAlign;
    // an icon sits at the left of the cell: the text starts after it
    const iconRoom = cf?.icon ? Math.min(h - 4, Math.round(16 * zoom)) + 3 : 0;
    const pad =
      4 + (align === 'left' ? (st?.indent ?? 0) * 8 * zoom : 0) + (align === 'left' ? iconRoom : 0);
    const lineH = Math.round(px * 1.25);
    const textW = this.measure(font, cell.t);
    const clipW = !st?.wrap && align === 'left' && textW + pad > w ? w + spill(textW + pad) : w;
    ctx.save();
    ctx.beginPath();
    ctx.rect(x, y, clipW, h);
    ctx.clip();
    ctx.textBaseline = 'alphabetic';
    const lines = st?.wrap ? this.wrap(font, cell.t, w - 2 * pad) : [cell.t];
    const block = lines.length * lineH;
    const va = st?.vAlign;
    const top = va === 'top' ? y + 2 : va === 'center' ? y + (h - block) / 2 : y + h - block - 2;
    lines.forEach((ln, i) => {
      const lw = this.measure(font, ln);
      const lx =
        align === 'right' ? x + w - pad - lw : align === 'center' ? x + (w - lw) / 2 : x + pad;
      const baseline = top + i * lineH + px;
      ctx.fillText(ln, lx, baseline);
      if (st?.underline || cf?.underline) ctx.fillRect(lx, baseline + 2, lw, 1);
      if (st?.strike || cf?.strike) ctx.fillRect(lx, baseline - px / 3, lw, 1);
    });
    ctx.restore();
  }

  private wrap(font: string, text: string, width: number): string[] {
    const out: string[] = [];
    for (const para of text.split('\n')) {
      let cur = '';
      for (const word of para.split(' ')) {
        const next = cur ? `${cur} ${word}` : word;
        if (cur && this.measure(font, next) > width) {
          out.push(cur);
          cur = word;
        } else cur = next;
      }
      out.push(cur);
    }
    return out;
  }

  /** The drop-down buttons of the auto filter, over the header row of its range. */
  private filter(rowParts: Span[], colParts: Span[]): void {
    const { ctx, p } = this;
    const fb = filterButtons(p.geo.filter);
    if (!fb) return;
    ctx.save();
    ctx.beginPath();
    ctx.rect(HEADER_W, HEADER_H, p.width - HEADER_W, p.height - HEADER_H);
    ctx.clip();
    for (const b of fb.cols) {
      const box = filterButtonBox(rowParts, colParts, fb.row, b.col);
      if (!box) continue;
      const { x, y, w: side } = box;
      ctx.fillStyle = p.theme.bg;
      ctx.fillRect(x, y, side, side);
      ctx.strokeStyle = b.active ? p.theme.accent : p.theme.grid;
      ctx.lineWidth = b.active ? 2 : 1;
      ctx.strokeRect(x + 0.5, y + 0.5, side - 1, side - 1);
      // a triangle pointing down, or a funnel when the column filters something
      ctx.fillStyle = b.active ? p.theme.accent : p.theme.muted;
      ctx.beginPath();
      if (b.active) {
        ctx.moveTo(x + 3, y + 4);
        ctx.lineTo(x + side - 3, y + 4);
        ctx.lineTo(x + side / 2 + 1, y + side / 2 + 1);
        ctx.lineTo(x + side / 2 + 1, y + side - 3);
        ctx.lineTo(x + side / 2 - 1, y + side - 4);
        ctx.lineTo(x + side / 2 - 1, y + side / 2 + 1);
      } else {
        ctx.moveTo(x + 4, y + side / 2 - 2);
        ctx.lineTo(x + side - 4, y + side / 2 - 2);
        ctx.lineTo(x + side / 2, y + side / 2 + 3);
      }
      ctx.closePath();
      ctx.fill();
    }
    ctx.restore();
  }

  private rectOnScreen(a: Rect, rowParts: Span[], colParts: Span[]) {
    return screenRect(rowParts, colParts, a, this.p.extent);
  }

  private overlay(rowParts: Span[], colParts: Span[]): void {
    const { ctx, p } = this;
    const body = () => {
      ctx.beginPath();
      ctx.rect(HEADER_W, HEADER_H, p.width - HEADER_W, p.height - HEADER_H);
      ctx.clip();
    };
    ctx.save();
    body();
    const a = p.sel;
    const box = this.rectOnScreen(a, rowParts, colParts);
    if (box) {
      // The shade leaves the active cell clear (an even-odd hole), as the cell being typed into.
      const m = p.geo.merges.at(p.active.r, p.active.c);
      const act = this.rectOnScreen(
        m ?? { r1: p.active.r, c1: p.active.c, r2: p.active.r, c2: p.active.c },
        rowParts,
        colParts,
      );
      ctx.save();
      ctx.beginPath();
      ctx.rect(box.x, box.y, box.w, box.h);
      if (act && box.w * box.h > act.w * act.h) ctx.rect(act.x, act.y, act.w, act.h);
      ctx.clip('evenodd');
      ctx.globalAlpha = 0.12;
      ctx.fillStyle = p.theme.accent;
      ctx.fillRect(box.x, box.y, box.w, box.h);
      ctx.restore();
      ctx.strokeStyle = p.theme.accent;
      ctx.lineWidth = 2;
      ctx.strokeRect(box.x + 1, box.y + 1, box.w - 2, box.h - 2);
      if (p.handle) {
        ctx.fillStyle = p.theme.accent;
        ctx.fillRect(box.x + box.w - 4, box.y + box.h - 4, 7, 7);
      }
    }
    for (const cell of p.circles ?? []) {
      const b = this.rectOnScreen(
        { r1: cell.r, c1: cell.c, r2: cell.r, c2: cell.c },
        rowParts,
        colParts,
      );
      if (!b) continue;
      ctx.strokeStyle = p.theme.danger;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.ellipse(b.x + b.w / 2, b.y + b.h / 2, b.w / 2 - 1, b.h / 2 - 1, 0, 0, Math.PI * 2);
      ctx.stroke();
    }
    if (p.pointing) {
      const b = this.rectOnScreen(p.pointing, rowParts, colParts);
      if (b) {
        ctx.strokeStyle = p.theme.accent;
        ctx.lineWidth = 2;
        ctx.setLineDash([5, 3]);
        ctx.strokeRect(b.x + 1, b.y + 1, b.w - 2, b.h - 2);
        ctx.setLineDash([]);
      }
    }
    for (const rect of [p.marching, p.fillPreview]) {
      if (!rect) continue;
      const b = this.rectOnScreen(rect, rowParts, colParts);
      if (!b) continue;
      ctx.strokeStyle = p.theme.accent;
      ctx.lineWidth = 1;
      ctx.setLineDash([4, 3]);
      ctx.strokeRect(b.x + 0.5, b.y + 0.5, b.w - 1, b.h - 1);
      ctx.setLineDash([]);
    }
    ctx.restore();
  }

  private headers(rowParts: Span[], colParts: Span[]): void {
    const { ctx, p } = this;
    const sel = p.sel;
    ctx.font = `12px ${p.theme.font}`;
    this.font = '';
    ctx.textBaseline = 'middle';
    ctx.textAlign = 'center';
    const paintAxis = (vertical: boolean): void => {
      const parts = vertical ? rowParts : colParts;
      // The scrolling part first, the frozen part over it.
      for (const s of [parts[1], parts[0]]) {
        if (!s || s.first > s.last) continue;
        ctx.save();
        ctx.beginPath();
        if (vertical) ctx.rect(0, s.clipFrom, HEADER_W, s.clipTo - s.clipFrom);
        else ctx.rect(s.clipFrom, 0, s.clipTo - s.clipFrom, HEADER_H);
        ctx.clip();
        for (let i = s.first; i <= s.last; i++) {
          const size = s.size(i);
          if (size === 0) continue;
          const pos = s.pos(i);
          const on = vertical ? i >= sel.r1 && i <= sel.r2 : i >= sel.c1 && i <= sel.c2;
          ctx.fillStyle = on ? p.theme.accent : p.theme.header;
          ctx.globalAlpha = on ? 0.25 : 1;
          if (vertical) ctx.fillRect(0, pos, HEADER_W, size);
          else ctx.fillRect(pos, 0, size, HEADER_H);
          ctx.globalAlpha = 1;
          ctx.strokeStyle = p.theme.grid;
          ctx.beginPath();
          if (vertical) {
            ctx.moveTo(0, Math.round(pos + size) - 0.5);
            ctx.lineTo(HEADER_W, Math.round(pos + size) - 0.5);
          } else {
            ctx.moveTo(Math.round(pos + size) - 0.5, 0);
            ctx.lineTo(Math.round(pos + size) - 0.5, HEADER_H);
          }
          ctx.stroke();
          ctx.fillStyle = p.theme.muted;
          if (vertical) ctx.fillText(String(i + 1), HEADER_W / 2, pos + size / 2);
          else ctx.fillText(colName(i), pos + size / 2, HEADER_H / 2);
          // A double line marks where lines are hidden, at the edge that touches them.
          const hid = vertical ? p.geo.hiddenRows : p.geo.hiddenCols;
          if (hid.size > 0) {
            ctx.fillStyle = p.theme.accent;
            if (hid.has(i - 1)) {
              if (vertical) ctx.fillRect(0, pos, HEADER_W, 3);
              else ctx.fillRect(pos, 0, 3, HEADER_H);
            }
            if (hid.has(i + 1)) {
              if (vertical) ctx.fillRect(0, pos + size - 3, HEADER_W, 3);
              else ctx.fillRect(pos + size - 3, 0, 3, HEADER_H);
            }
          }
        }
        ctx.restore();
      }
    };
    paintAxis(true);
    paintAxis(false);
    ctx.fillStyle = p.theme.header;
    ctx.fillRect(0, 0, HEADER_W, HEADER_H);
    ctx.strokeStyle = p.theme.grid;
    ctx.strokeRect(-0.5, -0.5, HEADER_W, HEADER_H);
    ctx.textAlign = 'start';
    ctx.textBaseline = 'alphabetic';
  }
}

/** Paints the viewport. Safe with a context that cannot draw (the call is then a no-op). */
export function paintGrid(ctx: CanvasRenderingContext2D | null, p: PaintInput): void {
  if (!ctx) return;
  new Painter(ctx, p).run();
}
