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
