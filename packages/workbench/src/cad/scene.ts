// The client-side cache of what the engine drew (ADR-0078 §3): primitives by entity id, the styles
// table and the box of the last viewport query. A query sends the hashes it holds (`known`) and gets
// back only what changed plus the ids visible in the box; a patch of Apply, Undo or Redo replaces
// or forgets entities. No DOM and no IPC: Viewport (viewport.ts) drives it, tests exercise it.
import type { CadModel } from '../app/api';
import { boxContains, growBox, visibleBox, type Box, type Size, type View } from './geometry';

type Prim = CadModel.RenderPrimitive;
type Style = CadModel.Style;

/** The guard band of a query: a fraction of the window added on every side. */
export const GUARD = 0.5;
/** A cached query still serves a scale within this ratio of the one it was made at. */
const SCALE_TOLERANCE = 1.4;

interface QueryResultLike {
  primitives: Prim[];
  visible: string[];
  styles: Style[];
  extents: CadModel.Extents;
  truncated?: boolean;
}

interface PatchLike {
  upserted: Prim[];
  deleted: string[];
  styles: Style[];
  extents: CadModel.Extents;
  truncated?: boolean;
}

export class Scene {
  /** The primitives of each visible entity (a block or a hatch gives several). */
  readonly prims = new Map<string, Prim[]>();
  styles: Style[] = [];
  extents: CadModel.Extents = { valid: false, minX: 0, minY: 0, maxX: 0, maxY: 0 };
  truncated = false;
  /** Bumped on every change of the cache, so the painter knows its bitmap is out of date. */
  revision = 0;
  private covered: { box: Box; ppu: number } | null = null;
  /** Bumped by a patch: an answer to a query made before it may hold the old entity. */
  private epoch = 0;

  /** The hash of every entity held, for the `known` field of a query. */
  known(): Record<string, number> {
    const k: Record<string, number> = {};
    for (const [id, ps] of this.prims) {
      const h = ps[0]?.hash;
      if (h !== undefined) k[id] = h;
    }
    return k;
  }

  /** Number of primitives held (what a repaint costs). */
  count(): number {
    let n = 0;
    for (const ps of this.prims.values()) n += ps.length;
    return n;
  }

  /** The box to ask for: the window with its guard band. */
  queryBox(v: View, s: Size): Box {
    return growBox(visibleBox(v, s), GUARD);
  }

  /** True when the window is not covered by the last answer, or the scale moved too far from it. */
  needsQuery(v: View, s: Size): boolean {
    const c = this.covered;
    if (!c) return true;
    const r = v.ppu / c.ppu;
    if (r > SCALE_TOLERANCE || r < 1 / SCALE_TOLERANCE) return true;
    return !boxContains(c.box, visibleBox(v, s));
  }

  /** Marks the start of a query; its answer goes to apply(). */
  stamp(): number {
    return this.epoch;
  }

  /**
   * Takes the answer of a query made for `box` at `ppu`. False (and nothing changes) when a patch
   * landed since `stamp`: the caller asks again.
   */
  apply(res: QueryResultLike, box: Box, ppu: number, stamp: number): boolean {
    if (stamp !== this.epoch) return false;
    const fresh = new Map<string, Prim[]>();
    for (const p of res.primitives) {
      const list = fresh.get(p.id);
      if (list) list.push(p);
      else fresh.set(p.id, [p]);
    }
    const visible = new Set(res.visible);
    for (const id of [...this.prims.keys()]) if (!visible.has(id)) this.prims.delete(id);
    for (const [id, ps] of fresh) this.prims.set(id, ps);
    if (res.styles.length) this.styles = res.styles;
    this.extents = res.extents;
    this.truncated = !!res.truncated;
    this.covered = { box, ppu };
    this.revision++;
    return true;
  }

  /** Takes the patch of an Apply, Undo or Redo. */
  patch(p: PatchLike): void {
    this.epoch++;
    const fresh = new Map<string, Prim[]>();
    for (const q of p.upserted) {
      const list = fresh.get(q.id);
      if (list) list.push(q);
      else fresh.set(q.id, [q]);
    }
    for (const id of p.deleted) this.prims.delete(id);
    for (const [id, ps] of fresh) this.prims.set(id, ps);
    if (p.styles.length) this.styles = p.styles;
    this.extents = p.extents;
    if (p.truncated) this.truncated = true;
    this.revision++;
  }

  /** Forgets everything (a layer was hidden, the session was replaced): the next query refills it. */
  clear(): void {
    this.epoch++;
    this.prims.clear();
    this.covered = null;
    this.revision++;
  }

  /** The primitives of some entities, in the order given. */
  of(ids: Iterable<string>): Prim[] {
    const out: Prim[] = [];
    for (const id of ids) {
      const ps = this.prims.get(id);
      if (ps) out.push(...ps);
    }
    return out;
  }
}
