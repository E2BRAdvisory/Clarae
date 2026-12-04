import { describe, expect, it } from 'vitest';
import { csvToTable, parseCsv } from './csv';

describe('parseCsv', () => {
  it('splits rows and fields, CRLF included', () => {
    expect(parseCsv('a,b\r\n1,2\n3,4\n')).toEqual([
      ['a', 'b'],
      ['1', '2'],
      ['3', '4'],
    ]);
  });
  it('reads quoted fields with commas, quotes and line breaks', () => {
    expect(parseCsv('"a,b","say ""hi""","x\ny"\n')).toEqual([['a,b', 'say "hi"', 'x\ny']]);
  });
  it('keeps empty fields and a last row without line break', () => {
    expect(parseCsv(',,\n"",1')).toEqual([
      ['', '', ''],
      ['', '1'],
    ]);
  });
  it('is empty for no text', () => {
    expect(parseCsv('')).toEqual([]);
  });
});

describe('csvToTable', () => {
  it('makes a header row and pads short rows', () => {
    const t = csvToTable('a,b\n1\n');
    expect(t.querySelectorAll('thead th')).toHaveLength(2);
    const cells = [...t.querySelectorAll('tbody td')].map((c) => c.textContent);
    expect(cells).toEqual(['1', '']);
  });
  it('never parses a cell as markup', () => {
    const t = csvToTable('"<img src=x onerror=alert(1)>"\n');
    expect(t.querySelector('img')).toBeNull();
    expect(t.textContent).toContain('<img');
  });
});
