import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '../app/api';
import type { SheetModel } from '../app/api';
import { CellCache } from './cache';

afterEach(() => vi.restoreAllMocks());

const patch = (cells: SheetModel.RenderCell[]): SheetModel.Patch =>
  ({ cells, sheets: [], canUndo: true, canRedo: false }) as unknown as SheetModel.Patch;

describe('CellCache.load', () => {
  it('takes the null Go answers for an empty range (a blank sheet) as no cells', async () => {
    vi.spyOn(api.sheet, 'query').mockResolvedValue(null as unknown as SheetModel.RenderCell[]);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue(null as unknown as SheetModel.StyleDTO[]);
    const cache = new CellCache('s', 'Sheet1');
    const rect = { r1: 0, c1: 0, r2: 10, c2: 10 };
    await expect(cache.load([rect])).resolves.toBe(true);
    expect(cache.cells.size).toBe(0);
    expect(cache.has([rect])).toBe(true);
  });
});

describe('CellCache.patch', () => {
  it('applies overlapping patches in the order they were answered', async () => {
    // The first patch needs styles (a slow answer), the second does not: it must not be overtaken.
    let release: () => void = () => undefined;
    vi.spyOn(api.sheet, 'styles').mockImplementation(
      () => new Promise((r) => (release = () => r([{}, {}, {}]))),
    );
    const cache = new CellCache('s', 'Sheet1');
    const first = cache.patch(patch([{ r: 0, c: 0, t: 'old', s: 2 }]));
    const second = cache.patch(patch([{ r: 0, c: 0, t: 'new' }]));
    await Promise.resolve();
    release();
    await Promise.all([first, second]);
    expect(cache.text(0, 0)).toBe('new');
  });

  it('drops a cell the engine reports empty', async () => {
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([{}]);
    const cache = new CellCache('s', 'Sheet1');
    await cache.patch(patch([{ r: 1, c: 1, t: 'x' }]));
    await cache.patch(patch([{ r: 1, c: 1, t: '' }]));
    expect(cache.cells.size).toBe(0);
  });
});

describe('CellCache with conditional formatting, notes and formulas', () => {
  it('keeps a cell that holds nothing but a colour, an icon, a note or a list arrow', async () => {
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([{}]);
    const cache = new CellCache('s', 'Sheet1');
    await cache.patch(
      patch([
        { r: 0, c: 0, t: '', cf: { fill: '#c6efce' } },
        { r: 1, c: 0, t: '', note: true },
        { r: 3, c: 0, t: '', dropdown: true },
        { r: 2, c: 0, t: '' },
      ]),
    );
    expect(cache.cells.size).toBe(3);
    expect(cache.cells.get(3 * 16384)?.dropdown).toBe(true);
    expect(cache.cells.get(0)?.cf?.fill).toBe('#c6efce');
    expect(cache.cells.get(16384)?.note).toBe(true);
  });

  it('asks for the formulas when they are shown, in the window of the patches too, and for the values again', async () => {
    const values = vi
      .spyOn(api.sheet, 'query')
      .mockResolvedValue([{ r: 0, c: 0, t: '3', k: 'n', f: true }]);
    const formulas = vi
      .spyOn(api.sheet, 'queryFormulas')
      .mockResolvedValue([{ r: 0, c: 0, t: '=1+2', k: 's', f: true }]);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([]);
    const cache = new CellCache('s', 'Sheet1');
    const rect = { r1: 0, c1: 0, r2: 9, c2: 9 };
    await cache.load([rect]);
    expect(cache.text(0, 0)).toBe('3');
    expect(cache.window()).not.toHaveProperty('formulas');

    cache.showFormulas(true);
    expect(cache.formulasShown).toBe(true);
    // the cells are gone until they are asked for again
    expect(cache.cells.size).toBe(0);
    await cache.load([rect]);
    expect(formulas).toHaveBeenCalledWith('s', 'Sheet1', 0, 0, 9, 9, true);
    expect(cache.text(0, 0)).toBe('=1+2');
    expect(cache.window()).toMatchObject({ formulas: true });

    cache.showFormulas(false);
    await cache.load([rect]);
    expect(cache.text(0, 0)).toBe('3');
    expect(values).toHaveBeenCalledTimes(2);
  });

  it('does not clear the cells when the view is set to what it already is', async () => {
    vi.spyOn(api.sheet, 'query').mockResolvedValue([{ r: 0, c: 0, t: 'x' }]);
    vi.spyOn(api.sheet, 'styles').mockResolvedValue([]);
    const cache = new CellCache('s', 'Sheet1');
    await cache.load([{ r1: 0, c1: 0, r2: 1, c2: 1 }]);
    cache.showFormulas(false);
    expect(cache.cells.size).toBe(1);
  });
});
