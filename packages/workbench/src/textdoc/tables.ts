// Tables of the document (ADR-0080): merged and split cells, the repeated header row, and the widths of
// the columns in twips. A cell carries `colwidth` (the widths of the grid columns it covers); the engine
// takes the first cell that covers a column and has a width for it as the width of the column, so every
// command that changes the grid writes a complete, consistent `colwidth` on every cell of the table.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import {
  Plugin,
  type Command,
  type EditorState,
  type Transaction,
} from '@milkdown/kit/prose/state';
import type { EditorView } from '@milkdown/kit/prose/view';
import {
  CellSelection,
  TableMap,
  addColumnAfter,
  addColumnBefore,
  addRowAfter,
  addRowBefore,
  cellAround,
  deleteColumn,
  deleteRow,
  mergeCells,
  selectedRect,
  splitCell,
} from '@milkdown/kit/prose/tables';
import { schema } from './schema';

/** The narrowest and widest a column can be made (twips). */
export const MIN_COLUMN = 240;
export const MAX_COLUMN = 31680;
/** The width given to a column nobody knows the width of (twips). */
export const DEFAULT_COLUMN = 2000;

/** The width of each grid column as the engine will read it: the first cell that says so. */
export function gridWidths(table: PMNode): (number | null)[] {
  const map = TableMap.get(table);
  const widths: (number | null)[] = Array.from({ length: map.width }, () => null);
  const seen = new Set<number>();
  map.map.forEach((offset, i) => {
    if (seen.has(offset)) return;
    seen.add(offset);
    const cell = table.nodeAt(offset);
    if (!cell) return;
    const col = i % map.width;
    const cw = cell.attrs.colwidth as number[] | null;
    const span = Number(cell.attrs.colspan) || 1;
    for (let k = 0; k < span; k++) {
      const w = Array.isArray(cw) ? cw[k] : undefined;
      if (typeof w === 'number' && w > 0 && widths[col + k] === null) widths[col + k] = w;
    }
  });
  return widths;
}

/** The widths with the unknown ones filled in: from `measure`, else the average of the known. */
function filled(widths: (number | null)[], measure?: (col: number) => number | null): number[] {
  const known = widths.filter((w): w is number => w !== null);
  const avg =
    known.length > 0 ? Math.round(known.reduce((a, b) => a + b, 0) / known.length) : DEFAULT_COLUMN;
  return widths.map((w, c) => w ?? measure?.(c) ?? avg);
}

const same = (a: unknown, b: number[]): boolean =>
  Array.isArray(a) && a.length === b.length && a.every((x, i) => x === b[i]);

/** Writes `widths` as the `colwidth` of every cell of the table at `tablePos` (attribute changes only). */
function writeWidths(tr: Transaction, tablePos: number, table: PMNode, widths: number[]): void {
  const map = TableMap.get(table);
  const seen = new Set<number>();
  map.map.forEach((offset, i) => {
    if (seen.has(offset)) return;
    seen.add(offset);
    const cell = table.nodeAt(offset);
    if (!cell) return;
    const col = i % map.width;
    const span = Number(cell.attrs.colspan) || 1;
    const cw = widths.slice(col, col + span).map((w) => Math.round(w));
    if (same(cell.attrs.colwidth, cw)) return;
    tr.setNodeMarkup(tablePos + 1 + offset, undefined, { ...cell.attrs, colwidth: cw });
  });
}

/** The table around a position, with where it starts. */
export function tableAt(doc: PMNode, pos: number): { pos: number; node: PMNode } | null {
  const $p = doc.resolve(pos);
  for (let d = $p.depth; d > 0; d--) {
    if ($p.node(d).type === schema.nodes.table) return { pos: $p.before(d), node: $p.node(d) };
  }
  return null;
}

/**
 * Makes the widths of a table whole after the grid changed (a column added, cells merged or split):
 * a table with no width at all is left to the engine (it keeps its own grid), otherwise every cell gets
 * the widths of the columns it covers, the new columns taking the average.
 */
export function normalizeWidths(
  tr: Transaction,
  tablePos: number,
  measure?: (col: number) => number | null,
): void {
  const table = tr.doc.nodeAt(tablePos);
  if (!table || table.type !== schema.nodes.table) return;
  const widths = gridWidths(table);
  if (widths.every((w) => w === null)) return;
  writeWidths(tr, tablePos, table, filled(widths, measure));
}

/** A command that changes the grid, with the widths made whole in the same transaction. */
const structural =
  (cmd: Command): Command =>
  (state, dispatch, view) =>
    cmd(
      state,
      dispatch &&
        ((tr) => {
          const t = tableAt(tr.doc, tr.selection.from);
          if (t) normalizeWidths(tr, t.pos);
          dispatch(tr);
        }),
      view,
    );

export const mergeSelectedCells = structural(mergeCells);
export const splitSelectedCell = structural(splitCell);
export const insertColumnAfter = structural(addColumnAfter);
export const insertColumnBefore = structural(addColumnBefore);
export const removeColumn = structural(deleteColumn);
export { addRowAfter, addRowBefore, deleteRow };

export const canMerge = (state: EditorState): boolean => mergeCells(state);
export const canSplit = (state: EditorState): boolean => splitCell(state);

/** The rows of the selection of a table, with the position of each row in the document. */
function selectedRows(state: EditorState): { pos: number; node: PMNode }[] | null {
  const t = tableAt(state.doc, state.selection.from);
  if (!t) return null;
  let rect: { top: number; bottom: number };
  try {
    rect = selectedRect(state);
  } catch {
    return null;
  }
  const rows: { pos: number; node: PMNode }[] = [];
  let pos = t.pos + 1;
  t.node.forEach((row, _o, index) => {
    if (index >= rect.top && index < rect.bottom) rows.push({ pos, node: row });
    pos += row.nodeSize;
  });
  return rows;
}

/** Whether the rows of the selection are header rows (repeated at the top of each page). */
export function inHeaderRow(state: EditorState): boolean {
  const rows = selectedRows(state);
  return !!rows && rows.length > 0 && rows.every((r) => r.node.attrs.header === true);
}

/** Makes the rows of the selection header rows, or ordinary rows when all of them are. */
export const toggleHeaderRow: Command = (state, dispatch) => {
  const rows = selectedRows(state);
  if (!rows || rows.length === 0) return false;
  if (dispatch) {
    const on = !rows.every((r) => r.node.attrs.header === true);
    const tr = state.tr;
    for (const r of rows)
      tr.setNodeMarkup(r.pos, undefined, { ...r.node.attrs, header: on ? true : null });
    dispatch(tr);
  }
  return true;
};

/** Sets the width of a grid column; the other columns keep theirs (the unknown ones measured). */
export function setColumnWidth(
  state: EditorState,
  tablePos: number,
  col: number,
  twips: number,
  measure?: (col: number) => number | null,
): Transaction | null {
  const table = state.doc.nodeAt(tablePos);
  if (!table || table.type !== schema.nodes.table) return null;
  const widths = filled(gridWidths(table), measure);
  if (col < 0 || col >= widths.length) return null;
  widths[col] = Math.round(Math.min(MAX_COLUMN, Math.max(MIN_COLUMN, twips)));
  const tr = state.tr;
  writeWidths(tr, tablePos, table, widths);
  return tr.steps.length > 0 ? tr : null;
}

/** The width in twips of each column as the page shows it (cells of one column; null when it has none). */
export function measureColumns(view: EditorView, tablePos: number): (col: number) => number | null {
  const table = view.state.doc.nodeAt(tablePos);
  if (!table) return () => null;
  const map = TableMap.get(table);
  return (col) => {
    for (let r = 0; r < map.height; r++) {
      const offset = map.map[r * map.width + col];
      if (offset === undefined) continue;
      const cell = table.nodeAt(offset);
      if (!cell || Number(cell.attrs.colspan) !== 1) continue;
      const dom = view.nodeDOM(tablePos + 1 + offset);
      if (dom instanceof HTMLElement && dom.offsetWidth > 0)
        return Math.round(dom.offsetWidth * 15);
    }
    return null;
  };
}

/** One press of "wider" or "narrower" from the keyboard: about an eighth of an inch. */
export const COLUMN_STEP = 180;

/**
 * Changes the width of the column the cursor (or the end of the selection) is in by `delta` twips: the keyboard
 * way to what dragging the border does, with the same limits. Needs the view to measure columns that have no
 * width in the file.
 */
export const resizeColumn =
  (delta: number): Command =>
  (state, dispatch, view) => {
    const $head = state.selection.$head;
    const $cell = cellAround($head) ?? cellAround(state.doc.resolve(state.selection.from));
    if (!$cell) return false;
    const tablePos = $cell.start(-1) - 1;
    const table = $cell.node(-1);
    const map = TableMap.get(table);
    const col =
      map.colCount($cell.pos - $cell.start(-1)) + (Number($cell.nodeAfter?.attrs.colspan) || 1) - 1;
    const measure = view ? measureColumns(view, tablePos) : undefined;
    const known = filled(gridWidths(table), measure)[col];
    if (known === undefined) return false;
    const tr = setColumnWidth(state, tablePos, col, known + delta, measure);
    if (!tr) return false;
    if (dispatch) dispatch(tr);
    return true;
  };

const GRAB = 4;

/**
 * Dragging the right edge of a cell changes the width of its column. The page may be zoomed (CSS zoom, a
 * percentage in `zoom.current`), so a distance on screen is divided by the zoom to be a distance on the
 * page; 15 twips make a CSS pixel.
 */
export function columnResize(zoom: { readonly current: number }): Plugin {
  return new Plugin({
    view(view) {
      let ready: HTMLElement | null = null;
      let guide: HTMLElement | null = null;
      let drag: {
        cell: HTMLElement;
        tablePos: number;
        col: number;
        startX: number;
        width: number;
      } | null = null;
      const el = view.dom;

      const edgeOf = (e: MouseEvent): HTMLElement | null => {
        const td = (e.target as Element | null)?.closest?.('td');
        if (!td || !el.contains(td) || !view.editable) return null;
        return Math.abs(e.clientX - td.getBoundingClientRect().right) <= GRAB ? td : null;
      };
      const locate = (td: HTMLElement): { tablePos: number; col: number } | null => {
        const inside = view.posAtDOM(td, 0);
        const $cell = cellAround(view.state.doc.resolve(inside));
        if (!$cell) return null;
        const tablePos = $cell.start(-1) - 1;
        const table = $cell.node(-1);
        const map = TableMap.get(table);
        const col =
          map.colCount($cell.pos - $cell.start(-1)) +
          (Number($cell.nodeAfter?.attrs.colspan) || 1) -
          1;
        return { tablePos, col };
      };
      const moveGuide = (x: number, td: HTMLElement): void => {
        if (!guide) {
          guide = document.createElement('div');
          guide.className = 'td-col-guide';
          document.body.append(guide);
        }
        const table = td.closest('table')?.getBoundingClientRect();
        guide.style.left = x + 'px';
        guide.style.top = (table?.top ?? 0) + 'px';
        guide.style.height = (table?.height ?? 0) + 'px';
      };
      const stop = (): void => {
        guide?.remove();
        guide = null;
        drag = null;
        document.removeEventListener('mousemove', onDragMove);
        document.removeEventListener('mouseup', onDragEnd);
      };
      const onDragMove = (e: MouseEvent): void => {
        if (drag) moveGuide(e.clientX, drag.cell);
      };
      const onDragEnd = (e: MouseEvent): void => {
        const d = drag;
        stop();
        if (!d) return;
        const dx = (e.clientX - d.startX) / (zoom.current / 100 || 1);
        const tr = setColumnWidth(
          view.state,
          d.tablePos,
          d.col,
          d.width + dx * 15,
          measureColumns(view, d.tablePos),
        );
        if (tr) view.dispatch(tr);
      };
      const onMove = (e: MouseEvent): void => {
        if (drag) return;
        const td = edgeOf(e);
        if (td !== ready) {
          ready = td;
          el.classList.toggle('td-col-ready', td !== null);
        }
      };
      const onDown = (e: MouseEvent): void => {
        const td = edgeOf(e);
        if (!td || e.button !== 0) return;
        const at = locate(td);
        if (!at) return;
        const measured = measureColumns(view, at.tablePos)(at.col);
        const known = gridWidths(view.state.doc.nodeAt(at.tablePos)!)[at.col];
        e.preventDefault();
        drag = {
          cell: td,
          tablePos: at.tablePos,
          col: at.col,
          startX: e.clientX,
          width: known ?? measured ?? DEFAULT_COLUMN,
        };
        moveGuide(e.clientX, td);
        document.addEventListener('mousemove', onDragMove);
        document.addEventListener('mouseup', onDragEnd);
      };
      el.addEventListener('mousemove', onMove);
      el.addEventListener('mousedown', onDown, true);
      return {
        destroy() {
          el.removeEventListener('mousemove', onMove);
          el.removeEventListener('mousedown', onDown, true);
          stop();
        },
      };
    },
  });
}

export { CellSelection };
