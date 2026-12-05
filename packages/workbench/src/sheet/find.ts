// Find and replace in the sheet (ADR-0080): the OfficeFind the controller hands to the shared FindBar.
// The engine does the searching (SheetAPI.Find lists the cells in reading order, the replace command
// changes them as one undo step); this keeps the list, walks it and selects the cell it stands on.
import type { SheetModel } from '../app/api';
import { api } from '../app/api';
import type { FindQuery, FindResult, OfficeFind } from '../office/types';
import { mkOp } from './format';

type Op = SheetModel.Op;
type CellRef = SheetModel.CellRef;

export interface FindCtx {
  sid: string;
  /** The sheet in front: the search is on it. */
  sheet(): string;
  /** The active cell, where "next" starts from. */
  active(): { r: number; c: number };
  /** Moves the selection to a cell (and shows it). */
  goTo(r: number, c: number): void;
  /** Sends the commands as one undoable step; null when the engine refused. */
  run(ops: Op[]): Promise<SheetModel.Patch | null>;
  /** Tells the user the outcome of a replacement. */
  report(count: number, skipped: number): void;
}

export function createSheetFind(ctx: FindCtx): OfficeFind {
  let query: FindQuery | null = null;
  let found: CellRef[] = [];
  let current = -1;

  const engineQuery = (q: FindQuery, name: string): SheetModel.FindQuery => ({
    text: q.text,
    matchCase: q.matchCase,
    wholeWord: q.wholeWord,
    regex: q.regex,
    sheet: name,
  });

  /** The first match from the active cell on (the one after it), wrapping at the end. */
  const startIndex = (forward: boolean): number => {
    const a = ctx.active();
    if (found.length === 0) return -1;
    if (forward) {
      const i = found.findIndex((f) => f.row > a.r || (f.row === a.r && f.col > a.c));
      return i < 0 ? 0 : i;
    }
    for (let i = found.length - 1; i >= 0; i--) {
      const f = found[i]!;
      if (f.row < a.r || (f.row === a.r && f.col < a.c)) return i;
    }
    return found.length - 1;
  };

  const show = (i: number): void => {
    const f = found[i];
    if (!f) return;
    current = i;
    ctx.goTo(f.row, f.col);
  };

  const search = async (q: FindQuery): Promise<FindResult> => {
    const name = ctx.sheet();
    const list = (await api.sheet.find(ctx.sid, engineQuery(q, name))) ?? [];
    query = q;
    found = list;
    current = -1;
    return { count: list.length, current };
  };

  const step = (forward: boolean): void => {
    void (async () => {
      if (!query) return;
      // the list is asked for again each time: a replacement or an edit changed what matches
      await search(query);
      if (found.length === 0) return;
      const n = found.length;
      const at = current < 0 ? startIndex(forward) : (current + (forward ? 1 : n - 1)) % n;
      show(at);
    })();
  };

  return {
    search,
    next: () => step(true),
    prev: () => step(false),
    async replace(replacement: string, all: boolean): Promise<number> {
      if (!query) return 0;
      const q = query;
      const name = ctx.sheet();
      // what matches now: an edit or an earlier replacement changed it since the last search
      await search(q);
      if (found.length === 0) return 0;
      let range: SheetModel.Range | undefined;
      if (!all) {
        // the match the selection is on, else the next one
        const a = ctx.active();
        const f = found.find((x) => x.row === a.r && x.col === a.c) ?? found[startIndex(true)];
        if (!f) return 0;
        range = { r1: f.row, c1: f.col, r2: f.row, c2: f.col };
      }
      const p = await ctx.run([
        mkOp({
          op: 'replace',
          sheet: name,
          with: replacement,
          find: engineQuery(q, name),
          ...(range ? { range } : {}),
        }),
      ]);
      if (!p) return 0;
      const count = p.count ?? 0;
      const skipped = p.skipped ?? 0;
      if (all || skipped > 0) ctx.report(count, skipped);
      // after one replacement the next match is selected (the list is asked for again by next())
      if (!all && count > 0) {
        await search(q);
        if (found.length > 0) show(startIndex(true));
      }
      return count;
    },
  };
}
