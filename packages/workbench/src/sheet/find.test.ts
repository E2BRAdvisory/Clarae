import { beforeEach, describe, expect, it, vi, type Mock, type MockInstance } from 'vitest';
import { api } from '../app/api';
import { createSheetFind, type FindCtx } from './find';

const q = { text: 'rome', matchCase: false, wholeWord: false, regex: false };
const ref = (row: number, col: number) => ({ sheet: 'S', row, col, text: 'rome' });

function make(over: Partial<FindCtx> = {}) {
  const at = { r: 0, c: 0 };
  const goTo = vi.fn((r: number, c: number) => {
    at.r = r;
    at.c = c;
  });
  const run: Mock<FindCtx['run']> = vi
    .fn<FindCtx['run']>()
    .mockResolvedValue({ count: 1, skipped: 0 } as never);
  const report = vi.fn();
  const ctx: FindCtx = {
    sid: 's1',
    sheet: () => 'S',
    active: () => ({ r: at.r, c: at.c }),
    goTo,
    run,
    report,
    ...over,
  };
  return { find: createSheetFind(ctx), goTo, run, report, at };
}

let finder: MockInstance<typeof api.sheet.find>;
beforeEach(() => {
  finder = vi
    .spyOn(api.sheet, 'find')
    .mockResolvedValue([ref(1, 1), ref(1, 3), ref(5, 0)] as never);
});

describe('createSheetFind', () => {
  it('asks the engine for the sheet in front and counts, without moving the selection', async () => {
    const { find, goTo } = make();
    expect(await find.search(q)).toEqual({ count: 3, current: -1 });
    expect(finder).toHaveBeenCalledWith('s1', {
      text: 'rome',
      matchCase: false,
      wholeWord: false,
      regex: false,
      sheet: 'S',
    });
    expect(goTo).not.toHaveBeenCalled();
  });

  it('walks the matches in reading order from the active cell, and wraps', async () => {
    const { find, goTo, at } = make();
    await find.search(q);
    const step = async (f: () => void) => {
      f();
      await vi.waitFor(() => expect(goTo).toHaveBeenCalled());
      goTo.mockClear();
    };
    await step(() => find.next());
    expect([at.r, at.c]).toEqual([1, 1]);
    await step(() => find.next());
    expect([at.r, at.c]).toEqual([1, 3]);
    await step(() => find.next());
    expect([at.r, at.c]).toEqual([5, 0]);
    await step(() => find.next());
    expect([at.r, at.c]).toEqual([1, 1]);
    await step(() => find.prev());
    expect([at.r, at.c]).toEqual([5, 0]);
  });

  it('does nothing to walk an empty list', async () => {
    finder.mockResolvedValue([] as never);
    const { find, goTo } = make();
    expect(await find.search(q)).toEqual({ count: 0, current: -1 });
    find.next();
    await new Promise((r) => setTimeout(r, 0));
    expect(goTo).not.toHaveBeenCalled();
  });

  it('lets a failed search reach the caller (an invalid regular expression)', async () => {
    finder.mockRejectedValue(new Error('invalid-document: the regular expression is not valid'));
    await expect(make().find.search({ ...q, regex: true })).rejects.toThrow('not valid');
  });

  it('replaces everything with one command, and reports the outcome', async () => {
    const { find, run, report } = make();
    run.mockResolvedValue({ count: 3, skipped: 1 } as never);
    await find.search(q);
    expect(await find.replace('Roma', true)).toBe(3);
    expect(run).toHaveBeenCalledWith([
      {
        op: 'replace',
        sheet: 'S',
        with: 'Roma',
        find: { text: 'rome', matchCase: false, wholeWord: false, regex: false, sheet: 'S' },
      },
    ]);
    expect(report).toHaveBeenCalledWith(3, 1);
  });

  it('replaces the match under the selection, else the next, and stays quiet when all went well', async () => {
    const { find, run, report, at } = make();
    await find.search(q);
    at.r = 1;
    at.c = 3;
    await find.replace('Roma', false);
    expect(run.mock.calls[0]?.[0]?.[0]).toMatchObject({
      range: { r1: 1, c1: 3, r2: 1, c2: 3 },
    });
    expect(report).not.toHaveBeenCalled();
    // not on a match: the next one after the cell
    at.r = 2;
    at.c = 0;
    await find.replace('Roma', false);
    expect(run.mock.calls[1]?.[0]?.[0]).toMatchObject({ range: { r1: 5, c1: 0, r2: 5, c2: 0 } });
  });

  it('says so when a single replacement left cells alone', async () => {
    const { find, run, report } = make();
    run.mockResolvedValue({ count: 0, skipped: 1 } as never);
    await find.search(q);
    await find.replace('x', false);
    expect(report).toHaveBeenCalledWith(0, 1);
  });

  it('replaces nothing when the engine refused or nothing is searched', async () => {
    const { find, run } = make();
    expect(await find.replace('x', true)).toBe(0);
    await find.search(q);
    run.mockResolvedValue(null);
    expect(await find.replace('x', true)).toBe(0);
    finder.mockResolvedValue([] as never);
    expect(await find.replace('x', true)).toBe(0);
  });
});
