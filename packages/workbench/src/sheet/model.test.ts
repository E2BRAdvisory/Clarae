import { describe, expect, it } from 'vitest';
import {
  Axis,
  HEADER_H,
  HEADER_W,
  MAX_COL,
  MAX_ROW,
  Merges,
  colName,
  clampZoom,
  colPx,
  cssColor,
  filterButtons,
  geometryOf,
  growToMerges,
  indexAtScreen,
  jumpEdge,
  parseRange,
  parseRef,
  pxToChars,
  pxToPoints,
  rangeRef,
  readableOn,
  refOf,
  resizeEdgeAt,
  rowPx,
  selRect,
  single,
  step,
  toTSV,
  tsvOf,
  tsvSize,
  type Rect,
} from './model';
import { screenRect, partsOf, spanOf, visibleQuads } from './paint';

describe('Axis', () => {
  it('positions rows with a few exceptions without walking them', () => {
    const a = new Axis(20, [
      { i: 2, px: 40 },
      { i: 5, px: 0 },
      { i: 9, px: 20 }, // equal to the default: no exception
    ]);
    expect(a.offset(0)).toBe(0);
    expect(a.offset(2)).toBe(40);
    expect(a.offset(3)).toBe(80);
    expect(a.offset(5)).toBe(120);
    expect(a.offset(6)).toBe(120); // a hidden row takes no room
    expect(a.offset(1_000_000)).toBe(1_000_000 * 20 + 20 - 20);
    expect(a.size(2)).toBe(40);
    expect(a.size(5)).toBe(0);
    expect(a.size(7)).toBe(20);
  });

  it('finds the index under a position, hidden ones skipped', () => {
    const a = new Axis(20, [
      { i: 2, px: 40 },
      { i: 5, px: 0 },
    ]);
    expect(a.indexAt(-3, MAX_ROW)).toBe(0);
    expect(a.indexAt(39, MAX_ROW)).toBe(1);
    expect(a.indexAt(40, MAX_ROW)).toBe(2);
    expect(a.indexAt(79, MAX_ROW)).toBe(2);
    expect(a.indexAt(80, MAX_ROW)).toBe(3);
    expect(a.indexAt(120, MAX_ROW)).toBe(6);
    for (const p of [0, 17, 41, 99, 123, 5000]) {
      const i = a.indexAt(p, MAX_ROW);
      expect(a.offset(i)).toBeLessThanOrEqual(p);
      expect(a.offset(i) + a.size(i)).toBeGreaterThan(p);
    }
  });
});

describe('geometry', () => {
  it('turns characters and points into pixels', () => {
    expect(colPx(8.43)).toBe(64);
    expect(rowPx(15)).toBe(20);
    const g = geometryOf({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      cols: [
        { i: 1, size: 20, hidden: false },
        { i: 2, size: 10, hidden: true },
      ],
      rows: [{ i: 0, size: 30, hidden: false }],
      merges: [{ r1: 0, c1: 0, r2: 1, c2: 1 }],
      frozenRows: 1,
      frozenCols: 0,
    });
    expect(g.cols.size(1)).toBe(145);
    expect(g.cols.size(2)).toBe(0);
    expect(g.rows.size(0)).toBe(40);
    expect(g.merges.isTail(1, 1)).toBe(true);
    expect(g.merges.isTail(0, 0)).toBe(false);
    expect(g.frozenRows).toBe(1);
  });

  it('uses the defaults of the engine when there is no layout yet', () => {
    const g = geometryOf(null);
    expect(g.cols.size(0)).toBe(64);
    expect(g.rows.size(0)).toBe(20);
  });
});

describe('selection movement', () => {
  const none = new Merges([]);
  it('steps and stays inside the grid', () => {
    expect(step(0, 0, -1, 0, none)).toEqual({ r: 0, c: 0 });
    expect(step(3, 4, 1, 0, none)).toEqual({ r: 4, c: 4 });
    expect(step(MAX_ROW, MAX_COL, 1, 1, none)).toEqual({ r: MAX_ROW, c: MAX_COL });
  });

  it('crosses a merged range in one step and lands on its top-left', () => {
    const m = new Merges([{ r1: 2, c1: 1, r2: 4, c2: 2 }]);
    expect(step(1, 1, 1, 0, m)).toEqual({ r: 2, c: 1 });
    expect(step(2, 1, 1, 0, m)).toEqual({ r: 5, c: 1 });
    expect(step(2, 1, 0, 1, m)).toEqual({ r: 2, c: 3 });
    expect(step(5, 2, -1, 0, m)).toEqual({ r: 2, c: 1 });
  });

  it('grows a selection to the merges it touches', () => {
    const m = new Merges([
      { r1: 0, c1: 0, r2: 1, c2: 1 },
      { r1: 1, c1: 1, r2: 3, c2: 3 },
    ]);
    expect(growToMerges({ r1: 1, c1: 1, r2: 1, c2: 1 }, m)).toEqual({ r1: 0, c1: 0, r2: 3, c2: 3 });
    expect(growToMerges({ r1: 5, c1: 5, r2: 6, c2: 6 }, m)).toEqual({ r1: 5, c1: 5, r2: 6, c2: 6 });
  });

  it('orders the corners of a selection', () => {
    expect(selRect({ ar: 4, ac: 3, fr: 1, fc: 5 })).toEqual({ r1: 1, c1: 3, r2: 4, c2: 5 });
    expect(selRect(single(2, 2))).toEqual({ r1: 2, c1: 2, r2: 2, c2: 2 });
  });
});

describe('Ctrl+arrow', () => {
  const data = new Set(['0,0', '1,0', '2,0', '5,0']);
  const has = (r: number, c: number): boolean => data.has(`${r},${c}`);
  const known: Rect = { r1: 0, c1: 0, r2: 20, c2: 5 };
  const used = { rows: 6, cols: 1 };

  it('goes to the end of a run, then to the next run', () => {
    expect(jumpEdge(0, 0, 1, 0, has, known, used)).toEqual({ r: 2, c: 0 });
    expect(jumpEdge(2, 0, 1, 0, has, known, used)).toEqual({ r: 5, c: 0 });
  });

  it('goes to the edge of the used area when nothing follows, and back to the start', () => {
    expect(jumpEdge(5, 0, 1, 0, has, known, used)).toEqual({ r: 5, c: 0 });
    expect(jumpEdge(5, 0, -1, 0, has, known, used)).toEqual({ r: 2, c: 0 });
    expect(jumpEdge(0, 3, -1, 0, has, known, used)).toEqual({ r: 0, c: 3 });
    expect(jumpEdge(0, 3, 0, -1, has, known, used)).toEqual({ r: 0, c: 0 });
  });
});

describe('references', () => {
  it('names columns and cells', () => {
    expect([0, 25, 26, 701, 702, 16383].map(colName)).toEqual(['A', 'Z', 'AA', 'ZZ', 'AAA', 'XFD']);
    expect(refOf(0, 0)).toBe('A1');
    expect(refOf(9, 27)).toBe('AB10');
  });

  it('names ranges, whole columns and rows included', () => {
    expect(rangeRef({ r1: 0, c1: 0, r2: 0, c2: 0 })).toBe('A1');
    expect(rangeRef({ r1: 1, c1: 1, r2: 3, c2: 2 })).toBe('B2:C4');
    expect(rangeRef({ r1: 0, c1: 2, r2: MAX_ROW, c2: 2 })).toBe('C:C');
    expect(rangeRef({ r1: 0, c1: 1, r2: MAX_ROW, c2: 3 })).toBe('B:D');
    expect(rangeRef({ r1: 4, c1: 0, r2: 5, c2: MAX_COL })).toBe('5:6');
  });

  it('parses what is typed in the reference box', () => {
    expect(parseRef('b3')).toEqual({ r: 2, c: 1 });
    expect(parseRef(' $C$10 ')).toEqual({ r: 9, c: 2 });
    expect(parseRef('XFD1048576')).toEqual({ r: MAX_ROW, c: MAX_COL });
    expect(parseRef('XFE1')).toBeNull();
    expect(parseRef('A0')).toBeNull();
    expect(parseRef('hello')).toBeNull();
  });
});

describe('clipboard text', () => {
  it('quotes fields with tabs, line breaks and quotes', () => {
    expect(
      toTSV([
        ['a', 'b\tc'],
        ['x"y', 'z\nw'],
      ]),
    ).toBe('a\t"b\tc"\n"x""y"\t"z\nw"');
  });

  it('builds the text of a range from cells', () => {
    const text = (r: number, c: number): string => (r === c ? String(r) : '');
    expect(tsvOf({ r1: 0, c1: 0, r2: 1, c2: 2 }, text)).toBe('0\t\t\n\t1\t');
  });

  it('measures a pasted text', () => {
    expect(tsvSize('a\tb\tc\nd')).toEqual({ rows: 2, cols: 3 });
    expect(tsvSize('a\n')).toEqual({ rows: 1, cols: 1 });
    expect(tsvSize('a\r\nb\r\n')).toEqual({ rows: 2, cols: 1 });
  });
});

describe('colours of the document', () => {
  it('accepts the engine hex and nothing else', () => {
    expect(cssColor('FF0000')).toBe('#FF0000');
    expect(cssColor('#00ff00')).toBe('#00ff00');
    expect(cssColor('red')).toBeUndefined();
    expect(cssColor('')).toBeUndefined();
    expect(cssColor(undefined)).toBeUndefined();
  });
  it('picks a readable text colour', () => {
    expect(readableOn('#ffffff')).toBe('#000000');
    expect(readableOn('#101010')).toBe('#ffffff');
  });
});

describe('viewport', () => {
  const geo = geometryOf(null);
  const base = {
    width: 800,
    height: 480,
    geo,
    scrollLeft: 0,
    scrollTop: 0,
    extent: { rows: 1000, cols: 26 },
  };

  it('maps a screen position to a row and a column, frozen part aside', () => {
    expect(indexAtScreen(geo.rows, 0, 0, HEADER_H, HEADER_H + 5, MAX_ROW)).toBe(0);
    expect(indexAtScreen(geo.rows, 0, 200, HEADER_H, HEADER_H + 5, MAX_ROW)).toBe(10);
    // two frozen rows (40px) stay put while the rest scrolls
    expect(indexAtScreen(geo.rows, 2, 200, HEADER_H, HEADER_H + 30, MAX_ROW)).toBe(1);
    expect(indexAtScreen(geo.rows, 2, 200, HEADER_H, HEADER_H + 45, MAX_ROW)).toBe(12);
  });

  it('asks for the visible window only, however far down it is', () => {
    const q = visibleQuads({
      ...base,
      extent: { rows: 200_000, cols: 26 },
      scrollTop: 20 * 90_000,
    });
    expect(q).toHaveLength(1);
    expect(q[0]?.r1).toBeGreaterThanOrEqual(90_000);
    expect((q[0]?.r2 ?? 0) - (q[0]?.r1 ?? 0)).toBeLessThan(40);
  });

  it('keeps the frozen strips in the request', () => {
    const frozen = { ...base, geo: { ...geo, frozenRows: 2, frozenCols: 1 }, scrollTop: 20 * 500 };
    const q = visibleQuads(frozen);
    expect(q).toHaveLength(4);
    expect(q.some((r) => r.r1 === 0 && r.r2 === 1 && r.c1 === 0 && r.c2 === 0)).toBe(true);
    expect(q.some((r) => r.r1 === 0 && r.r2 === 1 && r.c1 === 1)).toBe(true);
    expect(q.some((r) => r.r1 >= 500 && r.c1 === 0 && r.c2 === 0)).toBe(true);
  });

  it('places the scrolling part after the headers and the frozen part', () => {
    const s = spanOf(geo.rows, 2, 100, 480, HEADER_H, 1000, 'scroll', MAX_ROW);
    expect(s.first).toBe(Math.max(2, geo.rows.indexAt(100 + 40, MAX_ROW)));
    expect(s.pos(2)).toBe(HEADER_H + 40 - 100);
    expect(s.clipFrom).toBe(HEADER_H + 40);
    const f = spanOf(geo.rows, 2, 100, 480, HEADER_H, 1000, 'fixed', MAX_ROW);
    expect(f.pos(1)).toBe(HEADER_H + 20);
  });

  it('cuts a whole-column selection to the drawn grid', () => {
    const { rows, cols } = partsOf(base);
    const b = screenRect(rows, cols, { r1: 0, c1: 1, r2: MAX_ROW, c2: 1 }, base.extent);
    expect(b?.h).toBe(1000 * 20);
    expect(b?.w).toBe(64);
  });
});

describe('zoom', () => {
  const layout = {
    defaultColWidth: 8.43,
    defaultRowHeight: 15,
    frozenRows: 0,
    frozenCols: 0,
    cols: [{ i: 1, size: 20 }],
    rows: [{ i: 2, size: 30, hidden: true }],
  };

  it('multiplies every size of the grid, the hidden ones staying nothing', () => {
    const one = geometryOf(layout);
    const half = geometryOf(layout, 0.5);
    expect(half.zoom).toBe(0.5);
    expect(half.cols.size(0)).toBe(Math.round(one.cols.size(0) / 2));
    expect(half.cols.size(1)).toBe(Math.round(colPx(20) / 2));
    expect(half.rows.size(0)).toBe(Math.round(one.rows.size(0) / 2));
    expect(half.rows.size(2)).toBe(0);
    expect(half.hiddenRows.has(2)).toBe(true);
  });

  it('keeps the zoom inside its limits', () => {
    expect(clampZoom(0.1)).toBe(0.5);
    expect(clampZoom(7)).toBe(2);
    expect(clampZoom(1.234)).toBe(1.23);
    expect(geometryOf(null, 9).zoom).toBe(2);
  });

  it('turns a size in px back into the engine unit at any zoom', () => {
    expect(pxToChars(colPx(12), 1)).toBeCloseTo(12, 0);
    expect(pxToChars(colPx(12) * 2, 2)).toBeCloseTo(12, 0);
    expect(pxToChars(1, 1)).toBe(0.5); // never nothing: that would reset the width
    expect(pxToPoints(rowPx(30), 1)).toBeCloseTo(30, 0);
    expect(pxToPoints(rowPx(30) / 2, 0.5)).toBeCloseTo(30, 0);
    expect(pxToPoints(0, 1)).toBe(1);
  });
});

describe('resizeEdgeAt', () => {
  const g = geometryOf({
    defaultColWidth: 8.43,
    defaultRowHeight: 15,
    frozenRows: 0,
    frozenCols: 0,
    cols: [{ i: 1, size: 0, hidden: true }],
    rows: [],
  });
  const none = { left: 0, top: 0 };
  const w = g.cols.size(0);

  it('finds the edge of a column header, within a few pixels', () => {
    expect(resizeEdgeAt(g, none, HEADER_W + w, 5)).toEqual({ axis: 'col', index: 0 });
    expect(resizeEdgeAt(g, none, HEADER_W + w + 3, 5)).toEqual({ axis: 'col', index: 0 });
    expect(resizeEdgeAt(g, none, HEADER_W + w + 12, 5)).toBeNull();
    expect(resizeEdgeAt(g, none, HEADER_W + 20, 5)).toBeNull();
  });

  it('finds the edge of a row header, and none inside the cells', () => {
    expect(resizeEdgeAt(g, none, 5, HEADER_H + g.rows.size(0))).toEqual({ axis: 'row', index: 0 });
    expect(resizeEdgeAt(g, none, HEADER_W + w, HEADER_H + 30)).toBeNull();
  });

  it('follows the scroll', () => {
    const scrolled = { left: 30, top: 0 };
    expect(resizeEdgeAt(g, scrolled, HEADER_W + w - 30, 5)).toEqual({ axis: 'col', index: 0 });
    expect(resizeEdgeAt(g, scrolled, HEADER_W + w, 5)).toBeNull();
  });

  it('takes a hidden column for no edge of its own, but the visible one before it', () => {
    // column B (index 1) is hidden: the edge at the end of A is also where C begins
    const e = resizeEdgeAt(g, none, HEADER_W + w, 5);
    expect(e?.index).toBe(0);
  });
});

describe('filterButtons', () => {
  it('lists the columns of the range, without the ones whose button is hidden', () => {
    const f = {
      range: { r1: 2, c1: 1, r2: 9, c2: 3 },
      columns: [
        { col: 2, hiddenButton: true },
        { col: 3, active: true },
        { col: 1, unsupported: true },
      ],
    } as never;
    expect(filterButtons(f)).toEqual({
      row: 2,
      cols: [
        { col: 1, active: false, unsupported: true },
        { col: 3, active: true, unsupported: false },
      ],
    });
    expect(filterButtons(null)).toBeNull();
  });
});

describe('parseRange', () => {
  it('reads a cell, a range, whole columns and whole rows, with or without $', () => {
    expect(parseRange('B3')).toEqual({ r1: 2, c1: 1, r2: 2, c2: 1 });
    expect(parseRange(' $A$1:$C$9 ')).toEqual({ r1: 0, c1: 0, r2: 8, c2: 2 });
    expect(parseRange('c9:a1')).toEqual({ r1: 0, c1: 0, r2: 8, c2: 2 });
    expect(parseRange('B:D')).toEqual({ r1: 0, c1: 1, r2: MAX_ROW, c2: 3 });
    expect(parseRange('2:5')).toEqual({ r1: 1, c1: 0, r2: 4, c2: MAX_COL });
  });

  it('refuses what is not one, or is out of the grid', () => {
    for (const bad of ['', 'Tax', 'A', 'A1:', 'A0', 'XFE1', '0:3', '1:9999999', 'A1:B']) {
      expect(parseRange(bad), bad).toBeNull();
    }
  });
});
