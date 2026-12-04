import { describe, expect, it } from 'vitest';
import type { SheetModel } from '../app/api';
import { cellKey, geometryOf, Merges } from './model';
import { paintGrid, type PaintInput, type Theme } from './paint';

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
