import { describe, expect, it, vi } from 'vitest';
import {
  canvasMeasure,
  cssFont,
  fitColumnChars,
  fitRowPoints,
  wrapCount,
  type Measure,
} from './autofit';

/** 7 px per character at any size, to keep the numbers readable. */
const measure: Measure = (_f, t) => t.length * 7;

describe('fitColumnChars', () => {
  it('fits the widest text, with the padding', () => {
    // 10 chars = 70 px + 8 padding = 78 px = (78 - 5) / 7 = 10.43 characters, rounded up to 0.1
    expect(fitColumnChars([{ text: 'abcdefghij' }, { text: 'abc' }], measure, 'sans')).toBe(10.5);
  });

  it('measures every line of a text with line breaks', () => {
    expect(fitColumnChars([{ text: 'ab\nabcdefghij' }], measure, 'sans')).toBe(10.5);
  });

  it('ignores empty and wrapped cells, and resets a column with nothing to fit', () => {
    expect(fitColumnChars([], measure, 'sans')).toBe(0);
    expect(fitColumnChars([{ text: '' }], measure, 'sans')).toBe(0);
    expect(
      fitColumnChars([{ text: 'a very long text', style: { wrap: true } }], measure, 'sans'),
    ).toBe(0);
  });

  it('makes room for the button of a filter', () => {
    const plain = fitColumnChars([{ text: 'abc' }], measure, 'sans');
    expect(fitColumnChars([{ text: 'abc' }], measure, 'sans', true)).toBeGreaterThan(plain);
  });

  it('is limited to the width the file format allows', () => {
    expect(fitColumnChars([{ text: 'x'.repeat(5000) }], measure, 'sans')).toBe(255);
  });
});

describe('wrapCount and fitRowPoints', () => {
  it('counts the lines of a wrapped text', () => {
    expect(wrapCount(measure, 'f', 'aaa bbb ccc', 1000)).toBe(1);
    expect(wrapCount(measure, 'f', 'aaa bbb ccc', 30)).toBe(3);
    expect(wrapCount(measure, 'f', 'a\nb', 1000)).toBe(2);
  });

  it('gives a height only when the row needs more than the default', () => {
    const plain = { text: 'x', width: 100 };
    expect(fitRowPoints([plain], measure, 'sans', 15)).toBe(0);
    const big = { text: 'x', width: 100, style: { fontSize: 24 } as never };
    expect(fitRowPoints([big], measure, 'sans', 15)).toBeGreaterThan(15);
    const wrapped = {
      text: 'one two three four five six',
      width: 60,
      style: { wrap: true } as never,
    };
    expect(fitRowPoints([wrapped], measure, 'sans', 15)).toBeGreaterThan(40);
    expect(fitRowPoints([], measure, 'sans', 15)).toBe(0);
  });
});

describe('cssFont and canvasMeasure', () => {
  it('writes the font of a style in px', () => {
    expect(cssFont(undefined, 'sans')).toBe('15px sans');
    expect(cssFont({ bold: true, italic: true, fontSize: 12, fontName: 'Arial' }, 'sans')).toBe(
      'italic bold 16px "Arial", sans',
    );
  });

  it('estimates the width when there is no canvas', () => {
    const spy = vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
    expect(canvasMeasure()('10px sans', 'abcd')).toBeGreaterThan(0);
    spy.mockRestore();
  });
});
