// The cells of a sheet the view holds (ADR-0075): a window of the sheet around the viewport, the table
// of resolved styles and the requests that fill them. The engine owns the data; this is only what is
// needed to draw, so memory stays bounded however big the sheet is.
import { InFlight } from '../office/useEngineSession';
import { api } from '../app/api';
import type { SheetModel } from '../app/api';
import { MAX_COL, cellKey, covers, type Rect } from './model';

type Cell = SheetModel.RenderCell;

/** A cell the engine reports empty is not kept. */
const isBlank = (c: Cell): boolean => !c.t && !c.s && !c.f && !c.cf && !c.note && !c.dropdown;

export class CellCache {
  readonly cells = new Map<number, Cell>();
  styles: SheetModel.StyleDTO[] = [];
  /** Rectangles whose cells are all in the cache (an empty cell is simply absent). */
  loaded: Rect[] = [];
  private chain: Promise<unknown> = Promise.resolve();
  /** Bumped by every change from outside the cache, so a slower answer is dropped. */
  epoch = 0;
  /** "Show formulas": the cells that have a formula carry its text instead of their value. */
  private formulas = false;

  constructor(
    private readonly sid: string,
    private sheet: string,
  ) {}

  /** Follows the active sheet (or its rename); the cells are cleared by the caller. */
  rename(sheet: string): void {
    this.sheet = sheet;
  }

  /** True when every rectangle is inside one that was loaded. */
  has(needed: Rect[]): boolean {
    return needed.every((n) => this.loaded.some((l) => covers(l, n)));
  }

  /** The window Apply, Undo and Redo report changes for: the main rectangle. */
  window(): SheetModel.Window | null {
    const w = this.loaded[0];
    return w
      ? {
          sheet: this.sheet,
          r1: w.r1,
          c1: w.c1,
          r2: w.r2,
          c2: w.c2,
          ...(this.formulas ? { formulas: true } : {}),
        }
      : null;
  }

  /** Shows the formulas (or the values again); the cells are fetched anew. */
  showFormulas(on: boolean): void {
    if (on === this.formulas) return;
    this.formulas = on;
    this.clear();
  }

  get formulasShown(): boolean {
    return this.formulas;
  }

  invalidate(): void {
    this.epoch++;
  }

  clear(): void {
    this.cells.clear();
    this.loaded = [];
    this.epoch++;
  }

  /** Fetches the rectangles (replacing the cache); false when something changed meanwhile. */
  async load(rects: Rect[]): Promise<boolean> {
    const epoch = this.epoch;
    // Go answers an empty range with null (a nil slice), not []: an empty sheet is a normal answer.
    const answers = await Promise.all(
      rects.map(
        async (r) =>
          (await (this.formulas
            ? api.sheet.queryFormulas(this.sid, this.sheet, r.r1, r.c1, r.r2, r.c2, true)
            : api.sheet.query(this.sid, this.sheet, r.r1, r.c1, r.r2, r.c2))) ?? [],
      ),
    );
    await this.syncStyles(answers.flat());
    if (epoch !== this.epoch) return false;
    this.cells.clear();
    for (const list of answers) for (const c of list) this.cells.set(cellKey(c.r, c.c), c);
    this.loaded = rects;
    return true;
  }

  /** Fetches the styles the cells use that the table does not hold yet (it only grows). */
  async syncStyles(cells: readonly Cell[]): Promise<void> {
    let max = -1;
    for (const c of cells) if ((c.s ?? 0) > max) max = c.s ?? 0;
    if (max < this.styles.length) return;
    const more = (await api.sheet.styles(this.sid, this.styles.length)) ?? [];
    if (more.length > 0) this.styles = [...this.styles, ...more];
  }

  /** Applies the changes of an Apply, Undo or Redo: cells of the window, or a full redraw. */
  patch(p: SheetModel.Patch): Promise<void> {
    // One at a time, in the order they were answered: a patch that waits for styles must not be
    // overtaken by a newer one and then write its older cells over it.
    const run = this.chain.then(() => this.applyPatch(p));
    this.chain = run.catch(() => undefined);
    return run;
  }

  private async applyPatch(p: SheetModel.Patch): Promise<void> {
    const window = this.loaded[0];
    if (p.reload && window) {
      for (const k of [...this.cells.keys()]) {
        const r = Math.floor(k / (MAX_COL + 1));
        const c = k % (MAX_COL + 1);
        if (r >= window.r1 && r <= window.r2 && c >= window.c1 && c <= window.c2)
          this.cells.delete(k);
      }
    }
    const cells = p.cells ?? [];
    await this.syncStyles(cells);
    for (const c of cells) {
      if (isBlank(c)) this.cells.delete(cellKey(c.r, c.c));
      else this.cells.set(cellKey(c.r, c.c), c);
    }
    // The strips beside the main window were not part of the answer: they are fetched again.
    this.loaded = this.loaded.slice(0, 1);
    this.epoch++;
  }

  text(r: number, c: number): string {
    return this.cells.get(cellKey(r, c))?.t ?? '';
  }
}

// What a session still has to finish when its tab closes (commands sent, a cell being typed).
const inflight = new Map<string, InFlight>();
const drafts = new Map<string, () => Promise<void>>();

/** Registers a command in flight for a session; resolves with it. */
export function trackOp<T>(sid: string, p: Promise<T>): Promise<T> {
  let set = inflight.get(sid);
  if (!set) inflight.set(sid, (set = new InFlight()));
  return set.track(p);
}

/** Whether a command of the session is still waiting for its answer. */
export function hasOpsInFlight(sid: string): boolean {
  return (inflight.get(sid)?.size ?? 0) > 0;
}

/** Resolves when the commands in flight of the session have been answered. */
export async function opsSettled(sid: string): Promise<void> {
  await inflight.get(sid)?.idle();
}

/** The view registers how to commit the cell being typed when its tab closes. */
export function registerDraft(sid: string, commit: () => Promise<void>): void {
  drafts.set(sid, commit);
}

/** Commits the draft (if asked) and waits for the commands in flight, then forgets the session. True when there was something to wait for. */
export async function settleSession(sid: string, commitDraft: boolean): Promise<boolean> {
  const draft = drafts.get(sid);
  drafts.delete(sid);
  let worked = false;
  if (commitDraft && draft) {
    await draft();
    worked = true;
  }
  if (await inflight.get(sid)?.idle()) worked = true;
  inflight.delete(sid);
  return worked;
}
