import { describe, expect, it } from 'vitest';
import {
  alignShapes,
  boundsOf,
  canGroup,
  distributeShapes,
  flipShapes,
  groupShapes,
  outOfGroup,
  setFrame,
  ungroupShapes,
} from './arrange';
import type { Deck, Shape } from './model';

const rect = (id: number, x: number, y: number, cx: number, cy: number, extra = {}): Shape => ({
  id,
  kind: 'shape',
  geom: 'rect',
  xfrm: { x, y, cx, cy, ...extra },
});
const deck = { slideW: 1000, slideH: 600 } as Deck;
const frame = (s: Shape) => s.xfrm!;

describe('boundsOf', () => {
  it('covers the rotated frame', () => {
    const b = boundsOf({ x: 100, y: 100, cx: 200, cy: 100, rot: 90 * 60000 });
    expect(Math.round(b.cx)).toBe(100);
    expect(Math.round(b.cy)).toBe(200);
    expect(Math.round(b.x + b.cx / 2)).toBe(200);
  });
});

describe('align', () => {
  const shapes = [rect(1, 0, 0, 100, 50), rect(2, 300, 200, 200, 100), rect(3, 700, 400, 50, 50)];
  it('aligns to the selection box', () => {
    const out = alignShapes(deck, shapes, [1, 2, 3], 'left', false);
    expect(out.map((s) => frame(s).x)).toEqual([0, 0, 0]);
    const bottom = alignShapes(deck, shapes, [1, 2, 3], 'bottom', false);
    expect(bottom.map((s) => frame(s).y + frame(s).cy)).toEqual([450, 450, 450]);
  });
  it('aligns a single shape to the slide, and to the slide when asked', () => {
    expect(frame(alignShapes(deck, shapes, [2], 'center', false)[1]!).x).toBe(400);
    expect(frame(alignShapes(deck, shapes, [1, 2], 'right', true)[0]!).x).toBe(900);
  });
  it('leaves the other shapes alone', () => {
    const out = alignShapes(deck, shapes, [1, 2], 'top', false);
    expect(out[2]).toBe(shapes[2]);
  });
});

describe('distribute', () => {
  it('makes the gaps equal', () => {
    const shapes = [rect(1, 0, 0, 100, 10), rect(2, 150, 0, 100, 10), rect(3, 900, 0, 100, 10)];
    const out = distributeShapes(shapes, [1, 2, 3], 'horizontal');
    expect(out.map((s) => frame(s).x)).toEqual([0, 450, 900]);
  });
  it('needs three shapes', () => {
    const shapes = [rect(1, 0, 0, 100, 10), rect(2, 150, 0, 100, 10)];
    expect(distributeShapes(shapes, [1, 2], 'vertical')).toBe(shapes);
  });
});

describe('flip', () => {
  it('flips in place a single shape', () => {
    const [s] = flipShapes([rect(1, 10, 20, 100, 50, { rot: 30 * 60000 })], [1], 'h');
    expect(frame(s!).flipH).toBe(true);
    expect(frame(s!).x).toBe(10);
    expect(frame(s!).rot).toBe(330 * 60000);
  });
  it('mirrors the positions of several shapes and undoes itself', () => {
    const src = [rect(1, 0, 0, 100, 10), rect(2, 300, 0, 100, 10)];
    const once = flipShapes(src, [1, 2], 'h');
    expect(once.map((s) => frame(s).x)).toEqual([300, 0]);
    const twice = flipShapes(once, [1, 2], 'h');
    expect(twice.map((s) => frame(s))).toEqual(src.map((s) => frame(s)));
  });
});

describe('setFrame', () => {
  it('sets and normalises the numbers', () => {
    const s = setFrame(rect(1, 0, 0, 100, 50), { cx: 200.4, rot: -90 * 60000 });
    expect(frame(s).cx).toBe(200);
    expect(frame(s).rot).toBe(270 * 60000);
    expect(frame(setFrame(s, { rot: 0 })).rot).toBeUndefined();
  });
  it('keeps the shape when nothing changes', () => {
    const s = rect(1, 0, 0, 100, 50);
    expect(setFrame(s, { x: 0, cy: 50 })).toBe(s);
  });
});

describe('group and ungroup', () => {
  const shapes = [rect(1, 0, 0, 100, 100), rect(2, 500, 500, 100, 100), rect(3, 50, 50, 10, 10)];
  it('groups where the topmost sat, keeping the child transforms', () => {
    const r = groupShapes(shapes, [1, 3])!;
    expect(r.shapes).toHaveLength(2);
    const g = r.shapes.find((s) => s.id === r.id)!;
    expect(g.kind).toBe('group');
    expect(g.children!.map((c) => c.id)).toEqual([1, 3]);
    expect(frame(g)).toMatchObject({ x: 0, y: 0, cx: 100, cy: 100, chX: 0, chCx: 100 });
    expect(r.shapes[1]).toBe(g);
    expect(frame(g.children![1]!)).toEqual(frame(shapes[2]!));
  });
  it('refuses a single shape and placeholders', () => {
    expect(groupShapes(shapes, [1])).toBeNull();
    const ph: Shape = {
      id: 9,
      kind: 'placeholder',
      derived: { xfrm: { x: 0, y: 0, cx: 1, cy: 1 } },
    };
    expect(canGroup(ph)).toBe(false);
    expect(groupShapes([...shapes, ph], [1, 9])).toBeNull();
  });
  it('ungroups into slide space, through scale and offset', () => {
    const g: Shape = {
      id: 5,
      kind: 'group',
      xfrm: { x: 1000, y: 1000, cx: 400, cy: 200, chX: 0, chY: 0, chCx: 200, chCy: 100 },
      children: [rect(6, 100, 50, 50, 20)],
    };
    const r = ungroupShapes([g], [5])!;
    expect(r.freed).toEqual([6]);
    expect(frame(r.shapes[0]!)).toMatchObject({ x: 1200, y: 1100, cx: 100, cy: 40 });
  });
  it('turns a rotated group into rotated children', () => {
    const t = outOfGroup(
      { x: 0, y: 0, cx: 100, cy: 100 },
      { x: 0, y: 0, cx: 200, cy: 200, chX: 0, chY: 0, chCx: 200, chCy: 200, rot: 90 * 60000 },
    );
    expect(t.rot).toBe(90 * 60000);
    expect(Math.round(t.x + t.cx / 2)).toBe(150);
    expect(Math.round(t.y + t.cy / 2)).toBe(50);
  });
  it('does nothing when no group is chosen', () => {
    expect(ungroupShapes(shapes, [1])).toBeNull();
  });
});
