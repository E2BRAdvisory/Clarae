import { describe, expect, it } from 'vitest';
import { callAt, helpFor, namePrefixAt, paramsOf } from './signature';

describe('callAt', () => {
  it('finds the call and the argument', () => {
    expect(callAt('=SUM(', 5, ',')).toEqual({ name: 'SUM', arg: 0 });
    expect(callAt('=sum(1,', 7, ',')).toEqual({ name: 'SUM', arg: 1 });
    expect(callAt('=IF(A1>1,SUM(2,3),', 18, ',')).toEqual({ name: 'IF', arg: 2 });
  });

  it('takes the innermost call and leaves it when it is closed', () => {
    expect(callAt('=IF(A1>1,SUM(2,', 15, ',')).toEqual({ name: 'SUM', arg: 1 });
    expect(callAt('=IF(SUM(1,2),', 13, ',')).toEqual({ name: 'IF', arg: 1 });
    expect(callAt('=SUM(1,2)', 9, ',')).toBeNull();
  });

  it('uses the list separator of the language', () => {
    expect(callAt('=SOMMA(1;2;', 11, ';')).toEqual({ name: 'SOMMA', arg: 2 });
    // a decimal comma is not a separator in Italian
    expect(callAt('=ROUND(1,5;', 11, ';')).toEqual({ name: 'ROUND', arg: 1 });
  });

  it('skips strings, grouping parentheses and array constants', () => {
    expect(callAt('=IF(A1="a,b",', 13, ',')).toEqual({ name: 'IF', arg: 1 });
    expect(callAt('=IF("x(",', 9, ',')).toEqual({ name: 'IF', arg: 1 });
    expect(callAt('=1+(2,', 6, ',')).toBeNull();
    expect(callAt('=SUM({1,2,3},', 13, ',')).toEqual({ name: 'SUM', arg: 1 });
    expect(callAt('=IF("a""b",', 11, ',')).toEqual({ name: 'IF', arg: 1 });
  });

  it('is silent outside a formula, and inside a string', () => {
    expect(callAt('SUM(', 4, ',')).toBeNull();
    expect(callAt('=IF("ab', 6, ',')).toBeNull();
  });

  it('follows the caret, not the end of the text', () => {
    expect(callAt('=SUM(1,2)', 6, ',')).toEqual({ name: 'SUM', arg: 0 });
  });
});

describe('helpFor', () => {
  const sumifs = {
    name: 'SUMIFS',
    category: 'math',
    signature: 'SUMIFS(sum_range, criteria_range1, criteria1, [criteria_range2, criteria2], ...)',
    minArgs: 3,
    maxArgs: -1,
  };

  it('splits the signature', () => {
    expect(paramsOf(sumifs.signature)).toEqual({
      params: ['sum_range', 'criteria_range1', 'criteria1', '[criteria_range2, criteria2]'],
      variadic: true,
    });
    expect(paramsOf('PI()')).toEqual({ params: [], variadic: false });
  });

  it('marks the active argument, and the last one repeats', () => {
    expect(helpFor(sumifs, 1).parts.map((p) => p.active)).toEqual([false, true, false, false]);
    expect(helpFor(sumifs, 9).parts.map((p) => p.active)).toEqual([false, false, false, true]);
    expect(helpFor(sumifs, 3).parts[3]).toMatchObject({
      text: 'criteria_range2, criteria2',
      optional: true,
    });
  });

  it('marks nothing past the end of a fixed list, or for a function without arguments', () => {
    const round = {
      name: 'ROUND',
      category: 'math',
      signature: 'ROUND(number, num_digits)',
      minArgs: 2,
      maxArgs: 2,
    };
    expect(helpFor(round, 5).parts.some((p) => p.active)).toBe(false);
    expect(helpFor({ ...round, signature: 'PI()' }, 0).parts).toEqual([]);
  });
});

describe('namePrefixAt', () => {
  it('reads the name being typed', () => {
    expect(namePrefixAt('=su', 3)).toBe('SU');
    expect(namePrefixAt('=1+vlo', 6)).toBe('VLO');
    expect(namePrefixAt('=SUM(A', 6)).toBe('A');
    expect(namePrefixAt('=SUM(1', 6)).toBe('');
    expect(namePrefixAt('x', 1)).toBe('');
  });
});
