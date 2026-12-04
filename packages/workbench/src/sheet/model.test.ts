import { describe, expect, it } from 'vitest';
import {
  Axis,
  HEADER_H,
  MAX_COL,
  MAX_ROW,
  Merges,
  colName,
  colPx,
  cssColor,
  geometryOf,
  growToMerges,
  indexAtScreen,
  jumpEdge,
  parseRef,
  rangeRef,
  readableOn,
  refOf,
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
