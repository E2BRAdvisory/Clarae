import { describe, expect, it } from 'vitest';
import {
  canMerge,
  deleteColumn,
  deleteRow,
  expandRange,
  insertColumn,
  insertRow,
  mergeRange,
  newTable,
  setBorders,
  setCellFill,
  splitCell,
} from './tableOps';

const t3 = () => newTable(3, 3, 3000, 900);
const cell = (t: ReturnType<typeof t3>, r: number, c: number) => t.rows[r]!.cells[c]!;

describe('fill and borders', () => {
  it('fills the cells of a range only', () => {
    const t = setCellFill(
      t3(),
      { r1: 1, c1: 1, r2: 0, c2: 0 },
      { type: 'solid', color: { hex: '#FF0000' } },
    );
    expect(cell(t, 0, 0).fill?.type).toBe('solid');
    expect(cell(t, 1, 1).fill?.type).toBe('solid');
    expect(cell(t, 2, 2).fill).toBeUndefined();
    expect(cell(t, 0, 2).fill).toBeUndefined();
  });
  it('draws the outside of a block and the inside of it', () => {
    const line = { width: 12700, color: { hex: '#000000' } };
    const out = setBorders(t3(), { r1: 0, c1: 0, r2: 1, c2: 1 }, 'outside', line);
    expect(cell(out, 0, 0).borders).toEqual({ t: line, l: line });
    expect(cell(out, 1, 1).borders).toEqual({ b: line, r: line });
    const inside = setBorders(t3(), { r1: 0, c1: 0, r2: 1, c2: 1 }, 'inside', line);
    expect(cell(inside, 0, 0).borders).toEqual({ b: line, r: line });
    expect(cell(inside, 2, 2).borders).toBeUndefined();
  });
  it('switches borders off with an explicit none', () => {
    const none = setBorders(t3(), { r1: 0, c1: 0, r2: 0, c2: 0 }, 'none', null);
    expect(cell(none, 0, 0).borders).toEqual({
      l: { none: true },
      r: { none: true },
      t: { none: true },
      b: { none: true },
    });
  });
  it('draws one side', () => {
    const line = { width: 1 };
    const t = setBorders(t3(), { r1: 0, c1: 0, r2: 2, c2: 2 }, 'bottom', line);
    expect(cell(t, 2, 1).borders).toEqual({ b: line });
    expect(cell(t, 1, 1).borders).toBeUndefined();
  });
});

describe('merge and split', () => {
  it('writes the spans on the first cell and the flags on the covered ones', () => {
    const t = mergeRange(t3(), { r1: 0, c1: 0, r2: 1, c2: 1 });
    expect(cell(t, 0, 0)).toMatchObject({ gridSpan: 2, rowSpan: 2 });
    expect(cell(t, 0, 1).hMerge).toBe(true);
    expect(cell(t, 1, 0).vMerge).toBe(true);
    expect(cell(t, 1, 1)).toMatchObject({ hMerge: true, vMerge: true });
    expect(cell(t, 0, 2).hMerge).toBeUndefined();
  });
  it('moves the text of the covered cells after the first one, and empties them', () => {
    const base = t3();
    base.rows[0]!.cells[0]!.text = { paragraphs: [{ runs: [{ text: 'a' }] }] };
    base.rows[0]!.cells[1]!.text = { paragraphs: [{ runs: [{ text: 'x' }] }, { runs: [] }] };
    base.rows[1]!.cells[0]!.text = { paragraphs: [{ runs: [{ text: 'y' }] }] };
    const t = mergeRange(base, { r1: 0, c1: 0, r2: 1, c2: 1 });
    expect(cell(t, 0, 0).text.paragraphs.map((p) => p.runs[0]!.text)).toEqual(['a', 'x', 'y']);
    expect(cell(t, 0, 1).text.paragraphs).toEqual([{ runs: [] }]);
    // an empty first cell does not keep an empty paragraph in front
    const e = mergeRange(t3(), { r1: 0, c1: 0, r2: 0, c2: 1 });
    expect(cell(e, 0, 0).text.paragraphs).toEqual([{ runs: [] }]);
  });
  it('grows the range until it cuts no merged cell', () => {
    const t = mergeRange(t3(), { r1: 0, c1: 0, r2: 1, c2: 1 });
    expect(expandRange(t, { r1: 1, c1: 1, r2: 2, c2: 2 })).toEqual({ r1: 0, c1: 0, r2: 2, c2: 2 });
  });
  it('splits a merged cell from any cell it covers', () => {
    const merged = mergeRange(t3(), { r1: 0, c1: 0, r2: 1, c2: 1 });
    const t = splitCell(merged, 1, 1);
    for (const [r, c] of [
      [0, 0],
      [0, 1],
      [1, 0],
      [1, 1],
    ] as const) {
      expect(cell(t, r, c).gridSpan).toBeUndefined();
      expect(cell(t, r, c).hMerge).toBeUndefined();
      expect(cell(t, r, c).vMerge).toBeUndefined();
    }
  });
  it('does nothing to a single cell', () => {
    const t = t3();
    expect(mergeRange(t, { r1: 1, c1: 1, r2: 1, c2: 1 })).toBe(t);
    expect(splitCell(t, 1, 1)).toBe(t);
    expect(canMerge(t, { r1: 1, c1: 1, r2: 1, c2: 1 })).toBe(false);
    expect(canMerge(t, { r1: 0, c1: 0, r2: 0, c2: 1 })).toBe(true);
  });
});

describe('rows and columns', () => {
  it('inserts and deletes keeping the grid whole', () => {
    let t = insertRow(t3(), 0);
    expect(t.rows).toHaveLength(4);
    t = insertColumn(t, -1);
    expect(t.cols).toHaveLength(4);
    expect(t.rows.every((r) => r.cells.length === 4)).toBe(true);
    t = deleteColumn(t, 0);
    t = deleteRow(t, 3);
    expect(t.cols).toHaveLength(3);
    expect(t.rows).toHaveLength(3);
  });
  it('splits the merged cells a deleted row touches, and keeps one row and one column', () => {
    const merged = mergeRange(t3(), { r1: 0, c1: 0, r2: 1, c2: 0 });
    const t = deleteRow(merged, 1);
    expect(cell(t, 0, 0).rowSpan).toBeUndefined();
    expect(t.rows).toHaveLength(2);
    const one = newTable(1, 1, 10, 10);
    expect(deleteRow(one, 0)).toBe(one);
    expect(deleteColumn(one, 0)).toBe(one);
  });
});
