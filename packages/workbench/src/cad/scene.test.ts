import { describe, expect, it } from 'vitest';
import type { CadModel } from '../app/api';
import { Scene, GUARD } from './scene';

type Prim = CadModel.RenderPrimitive;
const prim = (id: string, hash: number, kind = 'line'): Prim => ({
  id,
  hash,
  kind,
  pts: [0, 0, 1, 1],
  style: 0,
});
const ext = { valid: true, minX: 0, minY: 0, maxX: 10, maxY: 10 };
const size = { w: 100, h: 100 };
const box = { minX: -100, minY: -100, maxX: 100, maxY: 100 };

const result = (prims: Prim[], visible: string[]) => ({
  primitives: prims,
  visible,
  styles: [{ color: 1, aci: 1, weight: 0 }],
  extents: ext,
});

describe('Scene', () => {
  it('keeps what a query returned, grouped by entity, and tells the hashes it holds', () => {
    const s = new Scene();
    expect(
      s.apply(result([prim('a', 1), prim('a', 1), prim('b', 2)], ['a', 'b']), box, 1, s.stamp()),
    ).toBe(true);
    expect(s.count()).toBe(3);
    expect(s.known()).toEqual({ a: 1, b: 2 });
    expect(s.styles).toHaveLength(1);
  });

  it('forgets the entities that are not visible in the box any more', () => {
    const s = new Scene();
    s.apply(result([prim('a', 1), prim('b', 2)], ['a', 'b']), box, 1, s.stamp());
    // the second answer carries nothing new (the client holds the hash of a) and sees only a
    s.apply(result([], ['a']), box, 1, s.stamp());
    expect([...s.prims.keys()]).toEqual(['a']);
  });

  it('replaces an entity whose hash changed', () => {
    const s = new Scene();
    s.apply(result([prim('a', 1)], ['a']), box, 1, s.stamp());
    s.apply(result([prim('a', 9, 'lod_point')], ['a']), box, 1, s.stamp());
    expect(s.prims.get('a')?.[0]?.kind).toBe('lod_point');
    expect(s.known()).toEqual({ a: 9 });
  });

  it('applies a patch: upsert, delete, extents', () => {
    const s = new Scene();
    s.apply(result([prim('a', 1), prim('b', 2)], ['a', 'b']), box, 1, s.stamp());
    s.patch({
      upserted: [prim('c', 3)],
      deleted: ['a'],
      styles: [],
      extents: { ...ext, maxX: 50 },
    });
    expect([...s.prims.keys()].sort()).toEqual(['b', 'c']);
    expect(s.extents.maxX).toBe(50);
    expect(s.styles).toHaveLength(1); // an empty table in a patch does not wipe the styles
  });

  it('drops the answer of a query that a patch overtook', () => {
    const s = new Scene();
    const stamp = s.stamp();
    s.patch({ upserted: [], deleted: [], styles: [], extents: ext });
    expect(s.apply(result([prim('old', 1)], ['old']), box, 1, stamp)).toBe(false);
    expect(s.prims.size).toBe(0);
  });

  it('needs a query when the window leaves the guard band or the scale moves far', () => {
    const s = new Scene();
    const v = { cx: 0, cy: 0, ppu: 1 };
    expect(s.needsQuery(v, size)).toBe(true);
    const q = s.queryBox(v, size);
    expect(q.maxX).toBe(50 + 100 * GUARD);
    s.apply(result([], []), q, v.ppu, s.stamp());
    expect(s.needsQuery(v, size)).toBe(false);
    expect(s.needsQuery({ cx: 30, cy: 0, ppu: 1 }, size)).toBe(false); // still inside the guard band
    expect(s.needsQuery({ cx: 200, cy: 0, ppu: 1 }, size)).toBe(true);
    expect(s.needsQuery({ cx: 0, cy: 0, ppu: 2 }, size)).toBe(true); // finer detail wanted
    expect(s.needsQuery({ cx: 0, cy: 0, ppu: 1.2 }, size)).toBe(false);
  });

  it('clear forgets everything and asks again', () => {
    const s = new Scene();
    s.apply(result([prim('a', 1)], ['a']), box, 1, s.stamp());
    s.clear();
    expect(s.count()).toBe(0);
    expect(s.needsQuery({ cx: 0, cy: 0, ppu: 1 }, size)).toBe(true);
  });
});
