import { describe, expect, it } from 'vitest';
import {
  BORDER_PRESETS,
  borderOps,
  formatState,
  inputColor,
  NUM_FMT_IDS,
  presetCode,
  presetOf,
  setStyleOp,
  stepDecimals,
  decimalsOf,
  withDecimals,
} from './format';
import { MAX_ROW } from './model';

describe('number format presets', () => {
  it('give a code for every preset, and the code is recognised as its own preset', () => {
    for (const lang of ['it', 'en'] as const)
      for (const id of NUM_FMT_IDS)
        expect(presetOf(presetCode(id, lang)), `${id}/${lang}`).toBe(id);
  });

  it('follow the language for the currency and the short date', () => {
    expect(presetCode('currency', 'it')).toContain('€');
    expect(presetCode('currency', 'en')).toContain('$');
    expect(presetCode('date', 'it')).toBe('dd/mm/yyyy');
    expect(presetCode('date', 'en')).toBe('m/d/yyyy');
  });

  it('recognise common codes, and call the rest custom', () => {
    expect(presetOf(undefined)).toBe('general');
    expect(presetOf('0')).toBe('number');
    expect(presetOf('#,##0.00')).toBe('number');
    expect(presetOf('0.0%')).toBe('percent');
    expect(presetOf('yyyy-mm-dd')).toBe('date');
    expect(presetOf('dd/mm/yyyy hh:mm')).toBe('date');
    expect(presetOf('h:mm AM/PM')).toBe('time');
    expect(presetOf('mm:ss')).toBe('time');
    expect(presetOf('[Red]0.00;"neg" 0')).toBe('custom');
  });
});

describe('stepDecimals', () => {
  it('adds and removes a decimal', () => {
    expect(stepDecimals('0', 1)).toBe('0.0');
    expect(stepDecimals('0.00', 1)).toBe('0.000');
    expect(stepDecimals('0.00', -1)).toBe('0.0');
    expect(stepDecimals('0.0', -1)).toBe('0');
    expect(stepDecimals('0', -1)).toBe('0');
    expect(stepDecimals('#,##0.00', 1)).toBe('#,##0.000');
    expect(stepDecimals('0.00%', -1)).toBe('0.0%');
    expect(stepDecimals('0%', 1)).toBe('0.0%');
    expect(stepDecimals('0.00E+00', 1)).toBe('0.000E+00');
  });

  it('starts from General, and leaves what has no digits alone', () => {
    expect(stepDecimals('General', 1)).toBe('0.0');
    expect(stepDecimals('General', -1)).toBe('General');
    expect(stepDecimals(undefined, 1)).toBe('0.0');
    expect(stepDecimals('@', 1)).toBe('@');
    expect(stepDecimals('yyyy', 1)).toBe('yyyy');
  });

  it('changes the first section only and skips quoted text', () => {
    expect(stepDecimals('0.00;[Red]-0.00', 1)).toBe('0.000;[Red]-0.00');
    expect(stepDecimals('"x0" 0.0', 1)).toBe('"x0" 0.00');
    expect(stepDecimals('[Red]0.0', -1)).toBe('[Red]0');
  });
});

describe('decimalsOf and withDecimals', () => {
  it('count and set the decimals', () => {
    expect(decimalsOf('0')).toBe(0);
    expect(decimalsOf('#,##0.000')).toBe(3);
    expect(decimalsOf('0.00%')).toBe(2);
    expect(decimalsOf('General')).toBe(0);
    expect(withDecimals('0.00', 4)).toBe('0.0000');
    expect(withDecimals('0.00', 0)).toBe('0');
    expect(withDecimals('0', 2)).toBe('0.00');
    expect(withDecimals('0.00%', 1)).toBe('0.0%');
    expect(withDecimals('@', 2)).toBe('@');
  });
});

describe('formatState', () => {
  it('reads a style, and a missing one is the default', () => {
    const d = formatState(undefined);
    expect(d).toMatchObject({ bold: false, fontSize: 11, hAlign: 'general', preset: 'general' });
    const s = formatState(
      {
        bold: true,
        fontColor: '#ff0000',
        hAlign: 'center',
        vAlign: 'top',
        numFmt: '0.00%',
        borderB: 'thin',
      },
      true,
    );
    expect(s).toMatchObject({
      bold: true,
      fontColor: 'FF0000',
      hAlign: 'center',
      vAlign: 'top',
      preset: 'percent',
      merged: true,
    });
    expect(s.borders.b).toBe('thin');
  });

  it('gives a colour input a value', () => {
    expect(inputColor('FF8800')).toBe('#ff8800');
    expect(inputColor('')).toBe('#000000');
  });
});

describe('borderOps', () => {
  const r = { r1: 2, c1: 1, r2: 4, c2: 3 };
  const edges = (ops: ReturnType<typeof borderOps>) =>
    ops.map((o) => [o.range, (o.style as { Border: { Edges: string[] } }).Border.Edges]);

  it('draws all the edges with one command', () => {
    const ops = borderOps('S', r, 'all', 'thin', 'FF0000');
    expect(ops).toHaveLength(1);
    expect(ops[0]).toMatchObject({ op: 'setStyle', sheet: 'S', range: r });
    expect(ops[0]?.style).toEqual({ Border: { Edges: ['all'], Style: 'thin', Color: '#FF0000' } });
  });

  it('draws the outside as four edges of the boundary cells', () => {
    expect(edges(borderOps('S', r, 'outside', 'thin', ''))).toEqual([
      [{ r1: 2, c1: 1, r2: 2, c2: 3 }, ['top']],
      [{ r1: 4, c1: 1, r2: 4, c2: 3 }, ['bottom']],
      [{ r1: 2, c1: 1, r2: 4, c2: 1 }, ['left']],
      [{ r1: 2, c1: 3, r2: 4, c2: 3 }, ['right']],
    ]);
  });

  it('draws the inside between the cells, and nothing for one cell', () => {
    expect(edges(borderOps('S', r, 'inside', 'thin', ''))).toEqual([
      [{ r1: 2, c1: 1, r2: 3, c2: 3 }, ['bottom']],
      [{ r1: 2, c1: 1, r2: 4, c2: 2 }, ['right']],
    ]);
    expect(borderOps('S', { r1: 0, c1: 0, r2: 0, c2: 0 }, 'inside', 'thin', '')).toEqual([]);
  });

  it('clears with none, and a single side with its own edge', () => {
    expect(borderOps('S', r, 'none', 'thin', '')[0]?.style).toEqual({
      Border: { Edges: ['none'], Style: '', Color: '' },
    });
    expect(edges(borderOps('S', r, 'bottom', 'thick', ''))).toEqual([
      [{ r1: 4, c1: 1, r2: 4, c2: 3 }, ['bottom']],
    ]);
  });

  it('knows every preset', () => {
    for (const p of BORDER_PRESETS) expect(() => borderOps('S', r, p, 'thin', '')).not.toThrow();
  });
});

describe('setStyleOp', () => {
  it('wraps a patch in a command', () => {
    expect(setStyleOp('S', { r1: 0, c1: 0, r2: MAX_ROW, c2: 0 }, { Bold: true })).toMatchObject({
      op: 'setStyle',
      style: { Bold: true },
    });
  });
});
