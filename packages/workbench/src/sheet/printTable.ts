// The sheet as a table for the print layer, with what the grid shows: the text as displayed, the fonts,
// colours, fills, borders, alignment, the widths and heights, the merged cells and the frozen rows as a
// header that repeats on every page (ADR-0080, export/print.ts). The table is built with DOM calls and
// its styles are set through the CSSOM, so no markup is parsed and the CSP is not touched.
import type { SheetModel } from '../app/api';
import {
  Merges,
  cellKey,
  colPx,
  cssColor,
  numFmtColor,
  readableOn,
  rectOf,
  rowPx,
  type LayoutData,
} from './model';

type Cell = SheetModel.RenderCell;
type Style = SheetModel.StyleDTO;

/** The rows and columns that are printed at most: a sheet beyond them is cut, not frozen in a page. */
export const PRINT_MAX_ROWS = 10_000;
export const PRINT_MAX_COLS = 200;

export interface PrintSheet {
  /** Rows and columns of the used area (how far the data goes). */
  rows: number;
  cols: number;
  layout: LayoutData;
  cells: readonly Cell[];
  styles: readonly Style[];
}

const BORDER_CSS: Record<string, string> = {
  hair: '1px dotted',
  thin: '1px solid',
  dotted: '1px dotted',
  dashed: '1px dashed',
  medium: '2px solid',
  mediumDashed: '2px dashed',
  thick: '3px solid',
  double: '3px double',
};

const FONT_FALLBACK = 'sans-serif';

function line(style: string | undefined, color: string | undefined): string {
  const css = style ? BORDER_CSS[style] : undefined;
  return css ? `${css} ${cssColor(color) ?? '#000000'}` : 'none';
}

function format(td: HTMLElement, cell: Cell | undefined, st: Style | undefined): void {
  const s = td.style;
  s.border = '0';
  s.padding = '1px 3px';
  s.boxSizing = 'border-box';
  s.overflow = 'hidden';
  s.color = '#000000';
  s.fontSize = `${st?.fontSize || 11}pt`;
  if (st?.fontName) s.fontFamily = `"${st.fontName.replace(/"/g, '')}", ${FONT_FALLBACK}`;
  if (st?.bold) s.fontWeight = '700';
  if (st?.italic) s.fontStyle = 'italic';
  const decoration = [st?.underline ? 'underline' : '', st?.strike ? 'line-through' : '']
    .filter(Boolean)
    .join(' ');
  if (decoration) s.textDecoration = decoration;
  const fill = cssColor(st?.fill);
  if (fill) s.backgroundColor = fill;
  const color =
    numFmtColor(cell?.col) ?? cssColor(st?.fontColor) ?? (fill ? readableOn(fill) : undefined);
  if (color) s.color = color;
  const kindAlign =
    cell?.k === 'n' ? 'right' : cell?.k === 'b' || cell?.k === 'e' ? 'center' : 'left';
  const h = st?.hAlign;
  s.textAlign = h === 'left' || h === 'right' || h === 'center' ? h : kindAlign;
  if (st?.indent && s.textAlign === 'left') s.paddingLeft = `${3 + st.indent * 8}px`;
  s.verticalAlign = st?.vAlign === 'top' ? 'top' : st?.vAlign === 'center' ? 'middle' : 'bottom';
  s.whiteSpace = st?.wrap ? 'pre-wrap' : 'nowrap';
  if (st?.wrap) s.overflowWrap = 'anywhere';
  if (st?.borderT) s.borderTop = line(st.borderT, st.borderTCol);
  if (st?.borderB) s.borderBottom = line(st.borderB, st.borderBCol);
  if (st?.borderL) s.borderLeft = line(st.borderL, st.borderLCol);
  if (st?.borderR) s.borderRight = line(st.borderR, st.borderRCol);
}

/** The visible lines (not hidden) of an axis, 0..count-1. */
function visible(count: number, hidden: ReadonlySet<number>): number[] {
  const out: number[] = [];
  for (let i = 0; i < count; i++) if (!hidden.has(i)) out.push(i);
  return out;
}

export function sheetToTable(input: PrintSheet, doc: Document = document): HTMLTableElement {
  const { layout } = input;
  const rowsN = Math.min(Math.max(input.rows, 1), PRINT_MAX_ROWS);
  const colsN = Math.min(Math.max(input.cols, 1), PRINT_MAX_COLS);
  const hiddenRows = new Set((layout.rows ?? []).filter((x) => x.hidden).map((x) => x.i));
  const hiddenCols = new Set((layout.cols ?? []).filter((x) => x.hidden).map((x) => x.i));
  const rows = visible(rowsN, hiddenRows);
  const cols = visible(colsN, hiddenCols);
  const widths = new Map((layout.cols ?? []).map((x) => [x.i, colPx(x.size)]));
  const heights = new Map((layout.rows ?? []).map((x) => [x.i, rowPx(x.size)]));
  const defW = colPx(layout.defaultColWidth || 8.43);
  const defH = rowPx(layout.defaultRowHeight || 15);
  const merges = new Merges((layout.merges ?? []).map(rectOf));
  const byKey = new Map(input.cells.map((c) => [cellKey(c.r, c.c), c] as const));

  const table = doc.createElement('table');
  table.className = 'sheet-print';
  const ts = table.style;
  ts.borderCollapse = 'collapse';
  ts.tableLayout = 'fixed';
  ts.margin = '0';
  ts.maxWidth = 'none';
  ts.width = `${cols.reduce((n, c) => n + (widths.get(c) ?? defW), 0)}px`;
  // the backgrounds and the colours of the file are part of the page
  ts.setProperty('print-color-adjust', 'exact');
  ts.setProperty('-webkit-print-color-adjust', 'exact');
  const group = doc.createElement('colgroup');
  for (const c of cols) {
    const col = doc.createElement('col');
    col.style.width = `${widths.get(c) ?? defW}px`;
    group.append(col);
  }
  table.append(group);

  const frozen = Math.min(layout.frozenRows ?? 0, rowsN);
  const head = doc.createElement('thead');
  const body = doc.createElement('tbody');
  for (const r of rows) {
    const tr = doc.createElement('tr');
    tr.style.height = `${heights.get(r) ?? defH}px`;
    for (const c of cols) {
      if (merges.isTail(r, c)) continue;
      const cell = byKey.get(cellKey(r, c));
      const td = doc.createElement('td');
      const m = merges.at(r, c);
      if (m) {
        const colspan = cols.filter((x) => x >= m.c1 && x <= m.c2).length;
        const rowspan = rows.filter((x) => x >= m.r1 && x <= m.r2).length;
        if (colspan > 1) td.colSpan = colspan;
        if (rowspan > 1) td.rowSpan = rowspan;
      }
      td.textContent = cell?.t ?? '';
      format(td, cell, cell?.s ? input.styles[cell.s] : undefined);
      tr.append(td);
    }
    // the frozen rows are the header: it repeats on every printed page
    (r < frozen ? head : body).append(tr);
  }
  if (head.childElementCount > 0) table.append(head);
  table.append(body);
  return table;
}
