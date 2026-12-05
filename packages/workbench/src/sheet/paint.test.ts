import { describe, expect, it } from 'vitest';
import type { SheetModel } from '../app/api';
import type { SparklineGroup } from '../app/sheetModel';
import { cellKey, geometryOf, Merges } from './model';
import { filterButtonBox, paintGrid, partsOf, type PaintInput, type Theme } from './paint';

const theme: Theme = {
  bg: 'THEME-BG',
  text: 'THEME-TEXT',
  muted: 'THEME-MUTED',
  grid: 'THEME-GRID',
  header: 'THEME-HEADER',
  accent: 'THEME-ACCENT',
  danger: 'THEME-DANGER',
  font: 'sans-serif',
};

interface Log {
  texts: { text: string; style: string; x: number }[];
  fills: { style: unknown; rect: number[] }[];
  clips: number;
}

function recorder(): { ctx: CanvasRenderingContext2D; log: Log } {
  const log: Log = { texts: [], fills: [], clips: 0 };
  const state: Record<string, unknown> = {};
  const ctx = new Proxy(state, {
    get(t, p: string) {
      if (p === 'measureText') return (s: string) => ({ width: s.length * 7 });
      if (p === 'fillText')
        return (text: string, x: number) => log.texts.push({ text, style: String(t.fillStyle), x });
      if (p === 'fillRect')
        return (...rect: number[]) => log.fills.push({ style: t.fillStyle, rect });
      if (p === 'clip') return () => log.clips++;
      if (p in t) return t[p];
      return () => undefined;
    },
    set(t, p: string, v) {
      t[p] = v;
      return true;
    },
  }) as unknown as CanvasRenderingContext2D;
  return { ctx, log };
}

const cell = (r: number, c: number, t: string, extra: Partial<SheetModel.RenderCell> = {}) => ({
  r,
  c,
  t,
  ...extra,
});

function input(cells: SheetModel.RenderCell[], over: Partial<PaintInput> = {}): PaintInput {
  return {
    width: 640,
    height: 300,
    dpr: 1,
    theme,
    geo: geometryOf(null),
    scrollLeft: 0,
    scrollTop: 0,
    extent: { rows: 100, cols: 26 },
    cells: new Map(cells.map((c) => [cellKey(c.r, c.c), c])),
    styles: [{}],
    sel: { r1: 0, c1: 0, r2: 0, c2: 0 },
    active: { r: 0, c: 0 },
    handle: false,
    ...over,
  };
}

describe('paintGrid', () => {
  it('does nothing without a context', () => {
    expect(() => paintGrid(null, input([]))).not.toThrow();
  });

  it('draws the text of the cells and the headers with the theme colours', () => {
    const { ctx, log } = recorder();
    paintGrid(ctx, input([cell(0, 0, 'Hello', { k: 's' }), cell(1, 1, '3.5', { k: 'n' })]));
    const hello = log.texts.find((t) => t.text === 'Hello');
    expect(hello?.style).toBe('THEME-TEXT');
    expect(log.texts.some((t) => t.text === 'A')).toBe(true);
    expect(log.texts.some((t) => t.text === '2')).toBe(true);
    // numbers sit at the right of their cell, text at the left
    const num = log.texts.find((t) => t.text === '3.5');
    expect((num?.x ?? 0) > 52 + 64 + 30).toBe(true);
    expect((hello?.x ?? 0) < 52 + 10).toBe(true);
  });

  it('uses the fill and the font colour of the document, and a readable colour on a dark fill', () => {
    const { ctx, log } = recorder();
    paintGrid(
      ctx,
      input([cell(0, 0, 'on dark', { s: 1 }), cell(0, 1, 'red', { s: 2 })], {
        styles: [{}, { fill: '101010' }, { fill: 'FFFFFF', fontColor: 'FF0000' }],
      }),
    );
    expect(log.fills.some((f) => f.style === '#101010')).toBe(true);
    expect(log.texts.find((t) => t.text === 'on dark')?.style).toBe('#ffffff');
    expect(log.texts.find((t) => t.text === 'red')?.style).toBe('#FF0000');
  });

  it('applies the colour a number format asks for', () => {
    const { ctx, log } = recorder();
    paintGrid(ctx, input([cell(0, 0, '-1.00', { k: 'n', col: 'red' })]));
    expect(log.texts.find((t) => t.text === '-1.00')?.style).toBe('red');
  });

  it('colours errors with the danger token and draws a merge once, from its top-left cell', () => {
    const { ctx, log } = recorder();
    const geo = { ...geometryOf(null), merges: new Merges([{ r1: 0, c1: 0, r2: 1, c2: 1 }]) };
    paintGrid(
      ctx,
      input(
        [
          cell(0, 0, 'merged', { k: 's' }),
          cell(1, 1, 'hidden tail'),
          cell(3, 0, '#DIV/0!', { k: 'e' }),
        ],
        { geo },
      ),
    );
    expect(log.texts.filter((t) => t.text === 'merged')).toHaveLength(1);
    expect(log.texts.some((t) => t.text === 'hidden tail')).toBe(false);
    expect(log.texts.find((t) => t.text === '#DIV/0!')?.style).toBe('THEME-DANGER');
  });

  it('draws only what is in view: far scrolled rows and hidden cells are not touched', () => {
    const { ctx, log } = recorder();
    const cells = [cell(0, 0, 'top'), cell(5000, 0, 'far')];
    paintGrid(ctx, input(cells, { scrollTop: 20 * 5000, extent: { rows: 6000, cols: 26 } }));
    expect(log.texts.some((t) => t.text === 'far')).toBe(true);
    expect(log.texts.some((t) => t.text === 'top')).toBe(false);
    expect(log.texts.some((t) => t.text === '5001')).toBe(true);
  });

  it('keeps frozen rows in place while the rest scrolls', () => {
    const { ctx, log } = recorder();
    const geo = { ...geometryOf(null), frozenRows: 1 };
    paintGrid(
      ctx,
      input([cell(0, 0, 'header'), cell(50, 0, 'body'), cell(2, 0, 'gone')], {
        geo,
        scrollTop: 20 * 49,
      }),
    );
    expect(log.texts.some((t) => t.text === 'header')).toBe(true);
    expect(log.texts.some((t) => t.text === 'body')).toBe(true);
    expect(log.texts.some((t) => t.text === 'gone')).toBe(false);
  });
});

describe('zoom, hidden lines and the filter in the painting', () => {
  it('draws the text at the size of the zoom', () => {
    const fonts: string[] = [];
    const { ctx } = recorder();
    const proxy = new Proxy(ctx as unknown as Record<string, unknown>, {
      set(t, p: string, v) {
        if (p === 'font') fonts.push(String(v));
        t[p] = v;
        return true;
      },
      get: (t, p: string) => t[p],
    }) as unknown as CanvasRenderingContext2D;
    paintGrid(proxy, input([cell(0, 0, 'Z', { k: 's' })]));
    const at100 = fonts.find((f) => /^\d+px/.test(f) && f.includes('15px'));
    expect(at100).toBeDefined();
    fonts.length = 0;
    paintGrid(proxy, input([cell(0, 0, 'Z', { k: 's' })], { geo: geometryOf(null, 2) }));
    expect(fonts.some((f) => f.startsWith('29px'))).toBe(true);
  });

  it('marks the headers that sit beside hidden lines', () => {
    const { ctx, log } = recorder();
    const geo = geometryOf({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
      cols: [{ i: 1, size: 8, hidden: true }],
      rows: [],
    });
    paintGrid(ctx, input([], { geo }));
    // the accent bar of the marker: 3 px wide at the edge of the header of column A or C
    const bars = log.fills.filter(
      (f) => f.style === 'THEME-ACCENT' && f.rect[2] === 3 && f.rect[3] === 24,
    );
    expect(bars.length).toBeGreaterThanOrEqual(2);
    // the header of the hidden column itself is not drawn
    expect(log.texts.some((t) => t.text === 'B')).toBe(false);
    expect(log.texts.some((t) => t.text === 'A')).toBe(true);
    expect(log.texts.some((t) => t.text === 'C')).toBe(true);
  });

  it('puts the button of a filter column at the edge of its header cell, inside it', () => {
    const geo = geometryOf({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
      filter: { range: { r1: 0, c1: 0, r2: 5, c2: 1 }, columns: [{ col: 1, hiddenButton: true }] },
    });
    const vb = {
      width: 640,
      height: 300,
      geo,
      scrollLeft: 0,
      scrollTop: 0,
      extent: { rows: 100, cols: 26 },
    };
    const parts = partsOf(vb);
    const box = filterButtonBox(parts.rows, parts.cols, 0, 0);
    // the cell A1 is 64 x 20 px at (52, 24): the 16 px button is in its bottom-right corner
    expect(box).toEqual({ x: 52 + 64 - 17, y: 24 + 20 - 17, w: 16, h: 16 });
    expect(filterButtonBox(parts.rows, parts.cols, 3, 0)).not.toBeNull();
    // out of the screen, or in a cell too narrow
    expect(filterButtonBox(parts.rows, parts.cols, 0, 200)).toBeNull();
    const narrow = geometryOf({
      defaultColWidth: 1,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
    });
    const np = partsOf({ ...vb, geo: narrow });
    expect(filterButtonBox(np.rows, np.cols, 0, 0)).toBeNull();
    // the painting draws the button of the column that has one, and not the hidden one
    const { ctx, log } = recorder();
    paintGrid(ctx, input([], { geo }));
    const buttons = log.fills.filter(
      (f) => f.style === 'THEME-BG' && f.rect[2] === 16 && f.rect[3] === 16,
    );
    expect(buttons).toHaveLength(1);
  });
});

/** A recorder of every call, with the fill and stroke colour in force when it was made. */
function tape(): {
  ctx: CanvasRenderingContext2D;
  calls: { name: string; args: unknown[]; fill: string; stroke: string }[];
} {
  const calls: { name: string; args: unknown[]; fill: string; stroke: string }[] = [];
  const state: Record<string, unknown> = {};
  const ctx = new Proxy(state, {
    get(t, p: string) {
      if (p === 'measureText') return (s: string) => ({ width: s.length * 7 });
      if (p in t) return t[p];
      return (...args: unknown[]) =>
        void calls.push({
          name: p,
          args,
          fill: String(t.fillStyle),
          stroke: String(t.strokeStyle),
        });
    },
    set(t, p: string, v) {
      t[p] = v;
      return true;
    },
  }) as unknown as CanvasRenderingContext2D;
  return { ctx, calls };
}

describe('conditional formatting in the painting', () => {
  it('paints the rule fill over the fill of the format, and the rule font colour and weight', () => {
    const { ctx, calls } = tape();
    paintGrid(
      ctx,
      input(
        [
          cell(0, 0, 'hot', {
            s: 1,
            k: 's',
            cf: { fill: '#ffc7ce', fontColor: '#9c0006', bold: true },
          }),
        ],
        {
          styles: [{}, { fill: '101010' }],
        },
      ),
    );
    const fills = calls.filter((c) => c.name === 'fillRect').map((c) => c.fill);
    expect(fills).toContain('#ffc7ce');
    expect(fills).not.toContain('#101010');
    const text = calls.find((c) => c.name === 'fillText' && c.args[0] === 'hot');
    expect(text?.fill).toBe('#9c0006');
  });

  it('underlines and strikes through what the rule asks', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([cell(0, 0, 'xx', { k: 's', cf: { underline: true, strike: true } })]));
    // the text, then a 1px rule under it and one across it
    const lines = calls.filter((c) => c.name === 'fillRect' && c.args[3] === 1);
    expect(lines.length).toBeGreaterThanOrEqual(2);
  });

  it('draws a data bar as long as its share of the cell, from the left', () => {
    const { ctx, calls } = tape();
    paintGrid(
      ctx,
      input([cell(0, 0, '5', { k: 'n', cf: { dataBar: { pct: 50, color: '638EC6' } } })]),
    );
    const bar = calls.find((c) => c.name === 'fillRect' && c.fill === '#638EC6');
    expect(bar).toBeDefined();
    const [x, , w] = bar?.args as number[];
    // the default cell is 64 px wide, with a margin of 2 on each side: half of the 60 left
    expect(x).toBe(HEADER_W_PX + 2);
    expect(w).toBe(30);
  });

  it('starts the bars of a column with negative values at the middle of the cell, to the left for a negative one', () => {
    const { ctx, calls } = tape();
    paintGrid(
      ctx,
      input([
        cell(0, 0, '-4', {
          k: 'n',
          cf: { dataBar: { pct: 100, color: 'FF0000', negative: true } },
        }),
        cell(1, 0, '4', { k: 'n', cf: { dataBar: { pct: 100, color: '00FF00' } } }),
      ]),
    );
    const neg = calls.find((c) => c.name === 'fillRect' && c.fill === '#FF0000');
    const pos = calls.find((c) => c.name === 'fillRect' && c.fill === '#00FF00');
    const mid = HEADER_W_PX + 32;
    const [nx, , nw] = neg?.args as number[];
    const [px] = pos?.args as number[];
    expect((nx ?? 0) + (nw ?? 0)).toBe(mid);
    expect(px).toBe(mid);
  });

  it('draws the icon of an icon set at the left, and moves the text after it', () => {
    const { ctx, calls } = tape();
    paintGrid(
      ctx,
      input([cell(0, 0, 'ok', { k: 's', cf: { icon: { set: '3TrafficLights1', index: 2 } } })]),
    );
    expect(calls.some((c) => c.name === 'arc')).toBe(true);
    const plain = tape();
    paintGrid(plain.ctx, input([cell(0, 0, 'ok', { k: 's' })]));
    const x = (t: typeof calls): number =>
      (t.find((c) => c.name === 'fillText' && c.args[0] === 'ok')?.args[1] as number) ?? 0;
    expect(x(calls)).toBeGreaterThan(x(plain.calls));
  });

  it('paints the colour of a rule on a cell that holds nothing', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([cell(0, 0, '', { cf: { fill: '#c6efce' } })]));
    expect(calls.filter((c) => c.name === 'fillRect').map((c) => c.fill)).toContain('#c6efce');
  });
});

describe('notes and circles in the painting', () => {
  it('marks a cell that has a note with a red corner, empty or not', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([cell(0, 0, '', { note: true })]));
    const corner = calls.filter((c) => c.name === 'fill' && c.fill === 'THEME-DANGER');
    expect(corner.length).toBe(1);
    const none = tape();
    paintGrid(none.ctx, input([cell(0, 0, 'x')]));
    expect(none.calls.filter((c) => c.name === 'fill' && c.fill === 'THEME-DANGER')).toHaveLength(
      0,
    );
  });

  it('circles the cells asked, with the danger colour', () => {
    const { ctx, calls } = tape();
    paintGrid(
      ctx,
      input([cell(0, 0, '9')], {
        circles: [
          { r: 0, c: 0 },
          { r: 2, c: 1 },
        ],
      }),
    );
    const rings = calls.filter((c) => c.name === 'ellipse');
    expect(rings).toHaveLength(2);
    expect(rings.every((c) => c.stroke === 'THEME-DANGER')).toBe(true);
    paintGrid(tape().ctx, input([]));
  });
});

const HEADER_W_PX = 52;

describe('sparklines in the painting', () => {
  const group = (over: Partial<SparklineGroup> = {}): SparklineGroup => ({
    type: 'line',
    displayEmptyCellsAs: 'gap',
    lineWeight: 0.75,
    minAxis: 'individual',
    maxAxis: 'individual',
    colorSeries: { rgb: '#123456' },
    sparklines: [],
    ...over,
  });
  const sp = (g: SparklineGroup, r: number, c: number, points: (number | null)[]) =>
    new Map([
      [
        cellKey(r, c),
        { r, c, group: g, item: { f: 'S!A1:C1', row: r, col: c, points }, shared: null },
      ],
    ]);

  it('draws the sparkline in its cell, in the color of its group, over a cell that holds nothing', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([], { sparklines: sp(group(), 0, 3, [1, 3, 2]) }));
    const line = calls.filter((c) => c.name === 'stroke' && c.stroke === '#123456');
    expect(line.length).toBeGreaterThan(0);
    const move = calls.find((c) => c.name === 'moveTo' && c.stroke === '#123456');
    // it starts inside the column D of the grid
    expect(move?.args[0] as number).toBeGreaterThan(HEADER_W_PX + 3 * 64);
    expect(move?.args[0] as number).toBeLessThan(HEADER_W_PX + 4 * 64);
  });

  it('draws the bars of a column sparkline as filled rectangles', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([], { sparklines: sp(group({ type: 'column' }), 1, 0, [1, 2, 3]) }));
    expect(calls.filter((c) => c.name === 'fillRect' && c.fill === '#123456')).toHaveLength(3);
  });

  it('draws nothing for a sparkline out of view', () => {
    const { ctx, calls } = tape();
    paintGrid(ctx, input([], { sparklines: sp(group(), 500, 0, [1, 2]) }));
    expect(calls.some((c) => c.stroke === '#123456' && c.name === 'stroke')).toBe(false);
  });
});
