import { describe, expect, it } from 'vitest';
import { PRINT_MAX_COLS, PRINT_MAX_ROWS, sheetToTable, type PrintSheet } from './printTable';

const base = (over: Partial<PrintSheet> = {}): PrintSheet => ({
  rows: 3,
  cols: 3,
  layout: { defaultColWidth: 8.43, defaultRowHeight: 15, frozenRows: 0, frozenCols: 0 },
  cells: [],
  styles: [],
  ...over,
});

const cell = (r: number, c: number, t: string, s?: number, k = 's') => ({
  r,
  c,
  t,
  k,
  ...(s ? { s } : {}),
});

describe('sheetToTable', () => {
  it('writes the text as displayed, never as markup', () => {
    const t = sheetToTable(base({ cells: [cell(0, 0, '<img src=x onerror=alert(1)>')] }));
    expect(t.querySelector('img')).toBeNull();
    expect(t.querySelector('td')?.textContent).toBe('<img src=x onerror=alert(1)>');
  });

  it('gives every visible cell a td, in rows', () => {
    const t = sheetToTable(base());
    expect(t.querySelectorAll('tr')).toHaveLength(3);
    expect(t.querySelectorAll('td')).toHaveLength(9);
    expect(t.querySelectorAll('col')).toHaveLength(3);
  });

  it('applies the font, colours, alignment and borders of the style', () => {
    const t = sheetToTable(
      base({
        cells: [cell(0, 0, 'x', 1)],
        styles: [
          {},
          {
            bold: true,
            italic: true,
            underline: true,
            strike: true,
            fontSize: 14,
            fontName: 'Arial',
            fontColor: 'FF0000',
            fill: '00FF00',
            hAlign: 'center',
            vAlign: 'top',
            wrap: true,
            borderB: 'thick',
            borderBCol: '0000FF',
            borderT: 'dashed',
          },
        ] as never,
      }),
    );
    const td = t.querySelector('td') as HTMLElement;
    expect(td.style.fontWeight).toBe('700');
    expect(td.style.fontStyle).toBe('italic');
    expect(td.style.textDecoration).toContain('underline');
    expect(td.style.textDecoration).toContain('line-through');
    expect(td.style.fontSize).toBe('14pt');
    expect(td.style.fontFamily).toContain('Arial');
    expect(td.style.color).not.toBe('');
    expect(td.style.backgroundColor).not.toBe('');
    expect(td.style.textAlign).toBe('center');
    expect(td.style.verticalAlign).toBe('top');
    expect(td.style.whiteSpace).toBe('pre-wrap');
    expect(td.style.borderBottom).toContain('3px');
    expect(td.style.borderTop).toContain('dashed');
  });

  it('aligns numbers to the right and text to the left when the style does not say', () => {
    const t = sheetToTable(base({ cells: [cell(0, 0, '1', undefined, 'n'), cell(0, 1, 'a')] }));
    const tds = t.querySelectorAll<HTMLElement>('td');
    expect(tds[0]?.style.textAlign).toBe('right');
    expect(tds[1]?.style.textAlign).toBe('left');
  });

  it('leaves out the hidden rows and columns', () => {
    const t = sheetToTable(
      base({
        layout: {
          defaultColWidth: 8.43,
          defaultRowHeight: 15,
          frozenRows: 0,
          frozenCols: 0,
          rows: [{ i: 1, size: 15, hidden: true }],
          cols: [{ i: 0, size: 8, hidden: true }],
        },
      }),
    );
    expect(t.querySelectorAll('tr')).toHaveLength(2);
    expect(t.querySelectorAll('tr')[0]?.querySelectorAll('td')).toHaveLength(2);
    expect(t.querySelectorAll('col')).toHaveLength(2);
  });

  it('writes a merge as one cell with a span, and skips the cells it covers', () => {
    const t = sheetToTable(
      base({
        layout: {
          defaultColWidth: 8.43,
          defaultRowHeight: 15,
          frozenRows: 0,
          frozenCols: 0,
          merges: [{ r1: 0, c1: 0, r2: 1, c2: 1 }],
        },
        cells: [cell(0, 0, 'big')],
      }),
    );
    const first = t.querySelector('td') as HTMLTableCellElement;
    expect(first.colSpan).toBe(2);
    expect(first.rowSpan).toBe(2);
    expect(t.querySelectorAll('td')).toHaveLength(9 - 3);
  });

  it('makes the frozen rows a header that repeats', () => {
    const t = sheetToTable(
      base({
        layout: { defaultColWidth: 8.43, defaultRowHeight: 15, frozenRows: 1, frozenCols: 0 },
      }),
    );
    expect(t.tHead?.rows).toHaveLength(1);
    expect(t.tBodies[0]?.rows).toHaveLength(2);
  });

  it('keeps the widths and heights of the file, and the colours on paper', () => {
    const t = sheetToTable(
      base({
        layout: {
          defaultColWidth: 8.43,
          defaultRowHeight: 15,
          frozenRows: 0,
          frozenCols: 0,
          cols: [{ i: 1, size: 20 }],
          rows: [{ i: 0, size: 30 }],
        },
      }),
    );
    expect(t.querySelectorAll('col')[1]?.style.width).toBe('145px');
    expect(t.querySelector('tr')?.style.height).toBe('40px');
    expect(t.style.getPropertyValue('print-color-adjust')).toBe('exact');
  });

  it('cuts a sheet that is too big', () => {
    const t = sheetToTable(base({ rows: PRINT_MAX_ROWS + 5, cols: 2 }));
    expect(t.querySelectorAll('tr')).toHaveLength(PRINT_MAX_ROWS);
    expect(
      sheetToTable(base({ rows: 1, cols: PRINT_MAX_COLS + 5 })).querySelectorAll('col'),
    ).toHaveLength(PRINT_MAX_COLS);
  });
});
