import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState } from '@milkdown/kit/prose/state';
import { TextSelection, type Command } from '@milkdown/kit/prose/state';
import { CellSelection } from '@milkdown/kit/prose/tables';
import { undo } from '@milkdown/kit/prose/history';
import { EditorView } from '@milkdown/kit/prose/view';
import { createState } from './editing';
import { schema } from './schema';
import {
  DEFAULT_COLUMN,
  canMerge,
  columnResize,
  canSplit,
  gridWidths,
  inHeaderRow,
  insertColumnAfter,
  mergeSelectedCells,
  COLUMN_STEP,
  normalizeWidths,
  resizeColumn,
  setColumnWidth,
  splitSelectedCell,
  tableAt,
  toggleHeaderRow,
} from './tables';

const cell = (text: string, widths: number[] | null, extra: Record<string, unknown> = {}): PMNode =>
  schema.node('table_cell', { colwidth: widths, ...extra }, [
    schema.node('paragraph', null, text ? [schema.text(text)] : []),
  ]);
const row = (...cells: PMNode[]): PMNode => schema.node('table_row', null, cells);

function table(rows: PMNode[]): PMNode {
  return schema.node('doc', null, [schema.node('table', null, rows), schema.node('paragraph')]);
}

const grid = (widths: (number | null)[]) => [
  row(...widths.map((w, i) => cell('r0c' + i, w === null ? null : [w]))),
  row(...widths.map((w, i) => cell('r1c' + i, w === null ? null : [w]))),
];

/** Cell positions of the first table, row-major. */
function cellPositions(doc: PMNode): number[] {
  const out: number[] = [];
  doc.descendants((n, pos) => {
    if (n.type === schema.nodes.table_cell) out.push(pos);
    return true;
  });
  return out;
}

function run(s: EditorState, cmd: Command): EditorState {
  let out = s;
  const ok = cmd(s, (tr) => (out = s.apply(tr)));
  expect(ok).toBe(true);
  return out;
}

const withCells = (doc: PMNode, a: number, b: number): EditorState => {
  const s = createState(doc);
  const pos = cellPositions(doc);
  return s.apply(
    s.tr.setSelection(new CellSelection(s.doc.resolve(pos[a]!), s.doc.resolve(pos[b]!))),
  );
};

describe('column widths from the keyboard', () => {
  it('widens and narrows the column of the cursor by a step, within the limits', () => {
    const doc = table(grid([2000, 3000]));
    const s = createState(doc);
    const inCell = s.apply(
      s.tr.setSelection(TextSelection.near(s.doc.resolve(cellPositions(doc)[1]! + 2))),
    );
    const wider = run(inCell, resizeColumn(COLUMN_STEP));
    expect(gridWidths(wider.doc.firstChild!)).toEqual([2000, 3000 + COLUMN_STEP]);
    const narrower = run(wider, resizeColumn(-3 * COLUMN_STEP));
    expect(gridWidths(narrower.doc.firstChild!)).toEqual([2000, 3000 - 2 * COLUMN_STEP]);
    const tiny = run(inCell, resizeColumn(-1e6));
    expect(gridWidths(tiny.doc.firstChild!)[1]).toBe(240);
    // one undo step, and nothing outside a table
    expect(gridWidths(run(wider, undo).doc.firstChild!)).toEqual([2000, 3000]);
    expect(resizeColumn(1)(createState(schema.node('doc', null, [schema.node('paragraph')])))).toBe(
      false,
    );
  });
});

describe('column widths', () => {
  it('reads the width of each column from the first cell that says so', () => {
    const t = table(grid([2000, 3000, 1500])).firstChild!;
    expect(gridWidths(t)).toEqual([2000, 3000, 1500]);
    expect(gridWidths(table(grid([null, null])).firstChild!)).toEqual([null, null]);
  });

  it('sets one column and keeps the others, on every cell, in one undo step', () => {
    const s = createState(table(grid([2000, 3000, 1500])));
    const tr = setColumnWidth(s, 0, 1, 4000)!;
    const s2 = s.apply(tr);
    const t = s2.doc.firstChild!;
    expect(gridWidths(t)).toEqual([2000, 4000, 1500]);
    t.descendants((n) => {
      if (n.type === schema.nodes.table_cell) expect(n.attrs.colwidth).toHaveLength(1);
    });
    expect(setColumnWidth(s, 0, 9, 100)).toBeNull();
    // clamped: a column cannot vanish
    expect(gridWidths(s.apply(setColumnWidth(s, 0, 0, 1)!).doc.firstChild!)[0]).toBe(240);
  });

  it('measures the columns nobody has a width for, so none is lost', () => {
    const s = createState(table(grid([null, 3000, null])));
    const s2 = s.apply(setColumnWidth(s, 0, 1, 3500, (c) => (c === 0 ? 1200 : null))!);
    const w = gridWidths(s2.doc.firstChild!);
    expect(w[0]).toBe(1200);
    expect(w[1]).toBe(3500);
    expect(w[2]).toBe(3000); // the average of the known ones (before the change) when it cannot be measured
  });

  it('leaves a table with no width at all to the engine', () => {
    const s = createState(table(grid([null, null])));
    const tr = s.tr;
    normalizeWidths(tr, 0);
    expect(tr.steps).toHaveLength(0);
  });
});

describe('merge and split', () => {
  it('merges two cells of a row into a span with both widths', () => {
    const s = withCells(table(grid([2000, 3000, 1500])), 0, 1);
    expect(canMerge(s)).toBe(true);
    const m = run(s, mergeSelectedCells);
    const first = m.doc.firstChild!.firstChild!.firstChild!;
    expect(first.attrs.colspan).toBe(2);
    expect(first.attrs.colwidth).toEqual([2000, 3000]);
    expect(gridWidths(m.doc.firstChild!)).toEqual([2000, 3000, 1500]);
  });

  it('splits it back and gives the new cell a width', () => {
    const merged = run(withCells(table(grid([2000, 3000, 1500])), 0, 1), mergeSelectedCells);
    const at = cellPositions(merged.doc)[0]!;
    const sel = merged.apply(merged.tr.setSelection(TextSelection.create(merged.doc, at + 2)));
    expect(canSplit(sel)).toBe(true);
    const split = run(sel, splitSelectedCell);
    const cells = split.doc.firstChild!.firstChild!;
    expect(cells.childCount).toBe(3);
    cells.forEach((c) => expect(c.attrs.colwidth).toHaveLength(1));
    expect(gridWidths(split.doc.firstChild!).every((w) => w !== null && w > 0)).toBe(true);
  });

  it('a column added next to cells with widths gets one too', () => {
    const doc = table(grid([2000, 3000]));
    let s = createState(doc);
    s = s.apply(s.tr.setSelection(TextSelection.create(s.doc, cellPositions(doc)[0]! + 2)));
    const s2 = run(s, insertColumnAfter);
    const w = gridWidths(s2.doc.firstChild!);
    expect(w).toHaveLength(3);
    expect(w.every((x) => x !== null && x > 0)).toBe(true);
    expect(w.slice(0, 1)).toEqual([2000]);
  });
});

describe('header row', () => {
  it('toggles the rows of the selection and undoes', () => {
    const doc = table(grid([2000, 3000]));
    let s = createState(doc);
    s = s.apply(s.tr.setSelection(TextSelection.create(s.doc, cellPositions(doc)[0]! + 2)));
    expect(inHeaderRow(s)).toBe(false);
    s = run(s, toggleHeaderRow);
    expect(s.doc.firstChild!.child(0).attrs.header).toBe(true);
    expect(s.doc.firstChild!.child(1).attrs.header).toBeNull();
    expect(inHeaderRow(s)).toBe(true);
    s = run(s, toggleHeaderRow);
    expect(s.doc.firstChild!.child(0).attrs.header).toBeNull();
    s = run(s, toggleHeaderRow);
    s = run(s, undo);
    expect(s.doc.firstChild!.child(0).attrs.header).toBeNull();
  });

  it('does nothing outside a table', () => {
    const s = createState(schema.node('doc', null, [schema.node('paragraph')]));
    expect(toggleHeaderRow(s)).toBe(false);
    expect(tableAt(s.doc, 1)).toBeNull();
    expect(DEFAULT_COLUMN).toBeGreaterThan(0);
  });
});

describe('dragging the edge of a column', () => {
  // a press that is not on an edge goes on to the editor, which asks the document where the pointer is
  document.elementFromPoint = () => null;
  function mount(zoom: number) {
    const base = createState(table(grid([2000, 3000])));
    const el = document.createElement('div');
    document.body.append(el);
    const view: EditorView = new EditorView(el, {
      state: base.reconfigure({ plugins: [...base.plugins, columnResize({ current: zoom })] }),
      dispatchTransaction: (tr) => view.updateState(view.state.apply(tr)),
    });
    return view;
  }
  // jsdom has no layout: every rectangle is at 0, so a pointer at x = 0 is on the right edge of any cell
  const widths = (view: EditorView) => gridWidths(view.state.doc.firstChild!);

  it('shows where a column can be dragged, and sets the width where the pointer is let go', () => {
    const view = mount(100);
    const td = view.dom.querySelector('td')!;
    td.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, clientX: 0 }));
    expect(view.dom.classList.contains('td-col-ready')).toBe(true);
    td.dispatchEvent(
      new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0, clientX: 0 }),
    );
    expect(document.querySelector('.td-col-guide')).not.toBeNull();
    document.dispatchEvent(new MouseEvent('mouseup', { clientX: 45 }));
    expect(document.querySelector('.td-col-guide')).toBeNull();
    // 45 pixels are 675 twips
    expect(widths(view)).toEqual([2675, 3000]);
    view.destroy();
  });

  it('divides the distance by the zoom of the page', () => {
    const view = mount(200);
    const td = view.dom.querySelector('td')!;
    td.dispatchEvent(
      new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0, clientX: 0 }),
    );
    document.dispatchEvent(new MouseEvent('mouseup', { clientX: 90 }));
    expect(widths(view)[0]).toBe(2675);
    view.destroy();
  });

  it('does nothing away from an edge or in a document that cannot be edited', () => {
    const view = mount(100);
    view.setProps({ editable: () => false });
    const td = view.dom.querySelector('td')!;
    td.dispatchEvent(
      new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0, clientX: 0 }),
    );
    expect(document.querySelector('.td-col-guide')).toBeNull();
    view.setProps({ editable: () => true });
    td.dispatchEvent(
      new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0, clientX: 500 }),
    );
    expect(document.querySelector('.td-col-guide')).toBeNull();
    expect(widths(view)).toEqual([2000, 3000]);
    view.destroy();
  });
});
