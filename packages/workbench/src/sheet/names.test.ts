import { describe, expect, it } from 'vitest';
import type { SheetModel } from '../app/api';
import {
  absRef,
  defineNameOp,
  deleteNameOp,
  editNameOps,
  filterNames,
  nameForRect,
  nameProblem,
  offeredNames,
  quoteSheet,
  resolveName,
  sortNames,
  suggestName,
} from './names';
import { MAX_COL, MAX_ROW } from './model';

const name = (n: Partial<SheetModel.NameInfo> & { name: string }): SheetModel.NameInfo => ({
  formula: '',
  kind: 'formula',
  ...n,
});
const tax = name({
  name: 'Tax',
  formula: 'Sheet1!$B$1',
  kind: 'range',
  refSheet: 'Sheet1',
  range: { r1: 0, c1: 1, r2: 0, c2: 1 },
});
const sales = name({
  name: 'Sales',
  scope: 'Data',
  formula: 'Data!$A$2:$C$9',
  kind: 'range',
  refSheet: 'Data',
  range: { r1: 1, c1: 0, r2: 8, c2: 2 },
});

describe('references', () => {
  it('quotes a sheet name only when it needs it', () => {
    expect(quoteSheet('Sheet1')).toBe('Sheet1');
    expect(quoteSheet('My data')).toBe("'My data'");
    expect(quoteSheet("Jo's")).toBe("'Jo''s'");
    // a sheet named like a cell must be quoted
    expect(quoteSheet('A1')).toBe("'A1'");
  });

  it('writes an absolute reference for a cell, a range and whole lines', () => {
    expect(absRef('Sheet1', { r1: 0, c1: 0, r2: 0, c2: 0 })).toBe('=Sheet1!$A$1');
    expect(absRef('My data', { r1: 1, c1: 1, r2: 8, c2: 2 })).toBe("='My data'!$B$2:$C$9");
    expect(absRef('S', { r1: 0, c1: 1, r2: MAX_ROW, c2: 2 })).toBe('=S!$B:$C');
    expect(absRef('S', { r1: 2, c1: 0, r2: 4, c2: MAX_COL })).toBe('=S!$3:$5');
  });
});

describe('the syntax of a name', () => {
  it('names what is wrong before the engine does', () => {
    expect(nameProblem('')).toBe('empty');
    expect(nameProblem('  ')).toBe('empty');
    expect(nameProblem('has space')).toBe('chars');
    expect(nameProblem('1abc')).toBe('chars');
    expect(nameProblem('A1')).toBe('cell');
    expect(nameProblem('R1C1')).toBe('cell');
    expect(nameProblem('Tax_2024')).toBe('');
    expect(nameProblem('_private')).toBe('');
    expect(nameProblem('Imposta.IVA')).toBe('');
  });

  it('suggests a name from a header', () => {
    expect(suggestName('Net sales')).toBe('Net_sales');
    expect(suggestName('2024 total')).toBe('_2024_total');
    expect(suggestName('Total (€)')).toBe('Total_');
    expect(suggestName('  ')).toBe('');
    expect(suggestName('A1')).toBe('');
  });
});

describe('the list of names', () => {
  const hidden = name({ name: 'Secret', formula: '1', hidden: true });
  const builtin = name({ name: '_xlnm._FilterDatabase', formula: 'Sheet1!$A$1', builtin: true });
  const all = [sales, tax, hidden, builtin];

  it('puts the names of the active sheet first, then the workbook, then the other sheets', () => {
    const other = name({ name: 'Aaa', scope: 'Other', formula: '1' });
    expect(sortNames([other, tax, sales], 'Data').map((n) => n.name)).toEqual([
      'Sales',
      'Tax',
      'Aaa',
    ]);
  });

  it('filters on the name, the definition, the comment and the scope', () => {
    expect(filterNames(all, '').length).toBe(4);
    expect(filterNames(all, 'tax').map((n) => n.name)).toEqual(['Tax']);
    expect(filterNames(all, '$c$9').map((n) => n.name)).toEqual(['Sales']);
    expect(
      filterNames([name({ name: 'X', formula: '1', comment: 'VAT rate' })], 'vat'),
    ).toHaveLength(1);
    expect(filterNames(all, 'data').map((n) => n.name)).toContain('Sales');
  });

  it('offers to the reference box only what a user can type', () => {
    expect(offeredNames(all, 'Sheet1').map((n) => n.name)).toEqual(['Tax']);
    expect(offeredNames(all, 'Data').map((n) => n.name)).toEqual(['Sales', 'Tax']);
  });
});

describe('going to a name and showing one', () => {
  it('resolves a name of the workbook or of the sheet, without caring for the case', () => {
    expect(resolveName([tax, sales], 'Sheet1', 'tax')).toEqual({
      sheet: 'Sheet1',
      rect: { r1: 0, c1: 1, r2: 0, c2: 1 },
    });
    expect(resolveName([tax, sales], 'Data', 'Sales')).toEqual({
      sheet: 'Data',
      rect: { r1: 1, c1: 0, r2: 8, c2: 2 },
    });
    // a name of another sheet is not in scope here
    expect(resolveName([tax, sales], 'Sheet1', 'Sales')).toBe('unknown');
    expect(resolveName([tax], 'Sheet1', 'Nope')).toBe('unknown');
  });

  it('prefers the name of the sheet to a name of the workbook with the same text', () => {
    const local = name({ ...tax, scope: 'Data', range: { r1: 5, c1: 5, r2: 5, c2: 5 } });
    const got = resolveName([tax, local], 'Data', 'Tax');
    expect(got).toMatchObject({ rect: { r1: 5, c1: 5 } });
  });

  it('says a constant or a formula name leads to no cell', () => {
    expect(
      resolveName([name({ name: 'Rate', formula: '0.2', kind: 'constant' })], 'S', 'Rate'),
    ).toBe('not-range');
    expect(
      resolveName([name({ name: 'Dbl', formula: 'LAMBDA(x,x*2)', kind: 'lambda' })], 'S', 'Dbl'),
    ).toBe('not-range');
  });

  it('shows the name of a range exactly selected', () => {
    expect(nameForRect([tax, sales], 'Sheet1', { r1: 0, c1: 1, r2: 0, c2: 1 })).toBe('Tax');
    expect(nameForRect([tax, sales], 'Sheet1', { r1: 0, c1: 0, r2: 0, c2: 1 })).toBeNull();
    expect(nameForRect([tax, sales], 'Data', { r1: 1, c1: 0, r2: 8, c2: 2 })).toBe('Sales');
    // on another sheet the same cells have no name
    expect(nameForRect([sales], 'Sheet1', { r1: 1, c1: 0, r2: 8, c2: 2 })).toBeNull();
  });
});

describe('the commands of a name', () => {
  it('defines with the leading "=" and the comment, replacing only when asked', () => {
    const d = { name: ' Tax ', scope: '', formula: 'Sheet1!$B$1', comment: ' VAT ' };
    expect(defineNameOp(d)).toEqual({
      op: 'defineName',
      name: 'Tax',
      sheet: '',
      value: '=Sheet1!$B$1',
      comment: 'VAT',
    });
    expect(defineNameOp({ ...d, comment: '' }, true)).toEqual({
      op: 'defineName',
      name: 'Tax',
      sheet: '',
      value: '=Sheet1!$B$1',
      force: true,
    });
    // a LAMBDA is a formula like any other
    expect(defineNameOp({ ...d, name: 'Dbl', formula: '=LAMBDA(x,x*2)' }).value).toBe(
      '=LAMBDA(x,x*2)',
    );
  });

  it('deletes by name and scope', () => {
    expect(deleteNameOp(sales)).toEqual({ op: 'deleteName', name: 'Sales', sheet: 'Data' });
    expect(deleteNameOp(tax)).toEqual({ op: 'deleteName', name: 'Tax', sheet: '' });
  });

  it('renames first (so the formulas follow), then replaces the definition, in the same scope', () => {
    const ops = editNameOps(sales, {
      name: 'Revenue',
      scope: 'ignored',
      formula: 'Data!$A$2:$D$9',
      comment: '',
    });
    expect(ops).toEqual([
      { op: 'renameName', name: 'Sales', sheet: 'Data', newName: 'Revenue' },
      { op: 'defineName', name: 'Revenue', sheet: 'Data', value: '=Data!$A$2:$D$9', force: true },
    ]);
    // no rename when the name is the same
    expect(
      editNameOps(tax, { name: 'Tax', scope: '', formula: '0.22', comment: 'x' }).map((o) => o.op),
    ).toEqual(['defineName']);
  });
});
