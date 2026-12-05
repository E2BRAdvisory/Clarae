import { describe, expect, it } from 'vitest';
import {
  clearFilterOp,
  condsOf,
  criterionFromChecks,
  criterionFromConds,
  filterOp,
  filterSortOp,
  removeDuplicatesOp,
  sortOp,
} from './data';

const list = [
  { text: 'Milan', count: 2, checked: true },
  { text: 'Rome', count: 1, checked: true },
  { text: '', count: 3, blank: true, checked: true },
];

describe('criterionFromChecks', () => {
  it('is no criterion when everything is checked', () => {
    expect(criterionFromChecks(2, list, new Set(['Milan', 'Rome']), true)).toEqual({ col: 2 });
  });

  it('lists the checked values, and the blank ones when asked', () => {
    expect(criterionFromChecks(2, list, new Set(['Rome']), false)).toEqual({
      col: 2,
      values: ['Rome'],
      blank: false,
    });
    expect(criterionFromChecks(2, list, new Set(['Milan']), true)).toEqual({
      col: 2,
      values: ['Milan'],
      blank: true,
    });
  });

  it('is only the blank ones when nothing else is checked', () => {
    expect(criterionFromChecks(0, list, new Set(), true)).toEqual({
      col: 0,
      values: [],
      blank: true,
    });
  });

  it('ignores a blank entry a column does not have', () => {
    expect(criterionFromChecks(0, list.slice(0, 2), new Set(['Rome']), true)).toEqual({
      col: 0,
      values: ['Rome'],
      blank: false,
    });
  });
});

describe('criterionFromConds and condsOf', () => {
  it('keeps the conditions that say something', () => {
    expect(
      criterionFromConds(
        1,
        [
          { op: 'greaterOrEqual', val: '5' },
          { op: 'less', val: '9' },
        ],
        true,
      ),
    ).toEqual({
      col: 1,
      conds: [
        { op: 'greaterOrEqual', val: '5' },
        { op: 'less', val: '9' },
      ],
      and: true,
    });
    expect(
      criterionFromConds(
        1,
        [
          { op: 'blank', val: 'x' },
          { op: '', val: '' },
        ],
        true,
      ),
    ).toEqual({
      col: 1,
      conds: [{ op: 'blank' }],
    });
    expect(
      criterionFromConds(
        1,
        [
          { op: 'equal', val: ' ' },
          { op: '', val: '' },
        ],
        false,
      ),
    ).toEqual({ col: 1 });
  });

  it('is joined by "or" only with two conditions', () => {
    expect(
      criterionFromConds(
        1,
        [
          { op: 'equal', val: 'a' },
          { op: 'equal', val: 'b' },
        ],
        false,
      ),
    ).toEqual({
      col: 1,
      conds: [
        { op: 'equal', val: 'a' },
        { op: 'equal', val: 'b' },
      ],
    });
  });

  it('fills the two slots of the dialog', () => {
    const s = condsOf({ col: 1, conds: [{ op: 'contains', val: 'x' }] });
    expect(s.conds[0]).toEqual({ op: 'contains', val: 'x' });
    expect(s.conds[1]).toEqual({ op: '', val: '' });
    expect(s.and).toBe(true);
    expect(condsOf(undefined).conds[0].op).toBe('');
    expect(
      condsOf({
        col: 1,
        conds: [
          { op: 'equal', val: '1' },
          { op: 'equal', val: '2' },
        ],
      }).and,
    ).toBe(false);
  });
});

describe('the commands', () => {
  const range = { r1: 0, c1: 0, r2: 9, c2: 3 };

  it('filter, with and without a range', () => {
    expect(filterOp('S', range, [{ col: 1 }])).toEqual({
      op: 'filter',
      sheet: 'S',
      range,
      criteria: [{ col: 1 }],
    });
    expect(filterOp('S', undefined, [])).toEqual({ op: 'filter', sheet: 'S' });
  });

  it('clearFilter, for columns or for good', () => {
    expect(clearFilterOp('S')).toEqual({ op: 'clearFilter', sheet: 'S' });
    expect(clearFilterOp('S', [2])).toEqual({ op: 'clearFilter', sheet: 'S', cols: [2] });
    expect(clearFilterOp('S', undefined, true)).toEqual({
      op: 'clearFilter',
      sheet: 'S',
      mode: 'remove',
    });
  });

  it('sort on rows and on columns', () => {
    expect(
      sortOp(
        'S',
        range,
        [
          { index: 0, desc: false },
          { index: 2, desc: true },
        ],
        true,
      ),
    ).toEqual({
      op: 'sort',
      sheet: 'S',
      range,
      hasHeader: true,
      keys: [
        { col: 0, desc: false },
        { col: 2, desc: true },
      ],
    });
    expect(sortOp('S', range, [{ index: 1, desc: true }], false, 'columns')).toMatchObject({
      orientation: 'columns',
      keys: [{ row: 1, col: 0, desc: true }],
    });
    expect(filterSortOp('S', { range }, 2, true)).toMatchObject({
      range,
      hasHeader: true,
      keys: [{ col: 2, desc: true }],
    });
  });

  it('removeDuplicates lists the columns only when they are fewer than the range', () => {
    expect(removeDuplicatesOp('S', range, true, [0, 1, 2, 3], 4)).not.toHaveProperty('cols');
    expect(removeDuplicatesOp('S', range, false, [1], 4)).toMatchObject({
      cols: [1],
      hasHeader: false,
    });
  });
});
