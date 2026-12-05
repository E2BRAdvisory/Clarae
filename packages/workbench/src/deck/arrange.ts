// Arranging shapes (ADR-0080): align, distribute, flip, group and ungroup, and the numeric frame. Pure
// functions on the model, in EMU; the actions (actions.ts) turn them into undoable steps. Alignment works on
// the box a shape covers once rotated (what the eye sees), not on its unrotated frame.
import {
  ROT_UNIT,
  tempShapeId,
  xfrmOf,
  type Deck,
  type Shape,
  type Transform,
  mapSlide,
} from './model';

export interface Box {
  x: number;
  y: number;
  cx: number;
  cy: number;
}

/** The box a frame covers once rotated. */
export function boundsOf(t: Transform): Box {
  const a = (((t.rot ?? 0) / ROT_UNIT) * Math.PI) / 180;
  const c = Math.abs(Math.cos(a));
  const s = Math.abs(Math.sin(a));
  const w = t.cx * c + t.cy * s;
  const h = t.cx * s + t.cy * c;
  const mx = t.x + t.cx / 2;
  const my = t.y + t.cy / 2;
  return { x: mx - w / 2, y: my - h / 2, cx: w, cy: h };
}

export function union(boxes: Box[]): Box | null {
  if (boxes.length === 0) return null;
  const x1 = Math.min(...boxes.map((b) => b.x));
  const y1 = Math.min(...boxes.map((b) => b.y));
  const x2 = Math.max(...boxes.map((b) => b.x + b.cx));
  const y2 = Math.max(...boxes.map((b) => b.y + b.cy));
  return { x: x1, y: y1, cx: x2 - x1, cy: y2 - y1 };
}

export type AlignMode = 'left' | 'center' | 'right' | 'top' | 'middle' | 'bottom';
export type DistributeAxis = 'horizontal' | 'vertical';

const shift = (s: Shape, dx: number, dy: number): Shape => {
  const t = xfrmOf(s);
  if (!t || (dx === 0 && dy === 0)) return s;
  return { ...s, xfrm: { ...t, x: Math.round(t.x + dx), y: Math.round(t.y + dy) } };
};

/**
 * Aligns the shapes with the ids to the selection's box, or to the slide's when `toSlide` is set (or only
 * one shape is chosen).
 */
export function alignShapes(
  deck: Deck,
  shapes: Shape[],
  ids: readonly number[],
  mode: AlignMode,
  toSlide: boolean,
): Shape[] {
  const chosen = shapes.filter((s) => ids.includes(s.id) && xfrmOf(s));
  const frame: Box | null =
    toSlide || chosen.length < 2
      ? { x: 0, y: 0, cx: deck.slideW, cy: deck.slideH }
      : union(chosen.map((s) => boundsOf(xfrmOf(s)!)));
  if (!frame) return shapes;
  return shapes.map((s) => {
    if (!ids.includes(s.id)) return s;
    const t = xfrmOf(s);
    if (!t) return s;
    const b = boundsOf(t);
    switch (mode) {
      case 'left':
        return shift(s, frame.x - b.x, 0);
      case 'center':
        return shift(s, frame.x + frame.cx / 2 - (b.x + b.cx / 2), 0);
      case 'right':
        return shift(s, frame.x + frame.cx - (b.x + b.cx), 0);
      case 'top':
        return shift(s, 0, frame.y - b.y);
      case 'middle':
        return shift(s, 0, frame.y + frame.cy / 2 - (b.y + b.cy / 2));
      case 'bottom':
        return shift(s, 0, frame.y + frame.cy - (b.y + b.cy));
    }
  });
}

/** Spreads three or more shapes so that the gaps between them are equal (the outer two stay). */
export function distributeShapes(
  shapes: Shape[],
  ids: readonly number[],
  axis: DistributeAxis,
): Shape[] {
  const items = shapes
    .filter((s) => ids.includes(s.id) && xfrmOf(s))
    .map((s) => ({ s, b: boundsOf(xfrmOf(s)!) }));
  if (items.length < 3) return shapes;
  const h = axis === 'horizontal';
  items.sort((p, q) => (h ? p.b.x - q.b.x : p.b.y - q.b.y));
  const start = h ? items[0]!.b.x : items[0]!.b.y;
  const last = items[items.length - 1]!.b;
  const end = h ? last.x + last.cx : last.y + last.cy;
  const total = items.reduce((n, i) => n + (h ? i.b.cx : i.b.cy), 0);
  const gap = (end - start - total) / (items.length - 1);
  const delta = new Map<number, number>();
  let at = start;
  for (const i of items) {
    delta.set(i.s.id, at - (h ? i.b.x : i.b.y));
    at += (h ? i.b.cx : i.b.cy) + gap;
  }
  return shapes.map((s) => {
    const d = delta.get(s.id);
    return d === undefined ? s : h ? shift(s, d, 0) : shift(s, 0, d);
  });
}

/** Flips the shapes about the middle of their common box (a single shape flips in place). */
export function flipShapes(shapes: Shape[], ids: readonly number[], axis: 'h' | 'v'): Shape[] {
  const chosen = shapes.filter((s) => ids.includes(s.id) && xfrmOf(s));
  const box = union(chosen.map((s) => boundsOf(xfrmOf(s)!)));
  if (!box) return shapes;
  const mx = box.x + box.cx / 2;
  const my = box.y + box.cy / 2;
  return shapes.map((s) => {
    const t = ids.includes(s.id) ? xfrmOf(s) : undefined;
    if (!t) return s;
    const cx = t.x + t.cx / 2;
    const cy = t.y + t.cy / 2;
    const next: Transform = { ...t };
    if (axis === 'h') {
      next.x = Math.round(2 * mx - cx - t.cx / 2);
      next.flipH = !t.flipH;
    } else {
      next.y = Math.round(2 * my - cy - t.cy / 2);
      next.flipV = !t.flipV;
    }
    if (t.rot) next.rot = (360 * ROT_UNIT - t.rot) % (360 * ROT_UNIT);
    if (!next.flipH) delete next.flipH;
    if (!next.flipV) delete next.flipV;
    return { ...s, xfrm: next };
  });
}

/** The frame of a shape with some of its numbers set (EMU; rotation in 60000ths of a degree). */
export function setFrame(
  s: Shape,
  patch: Partial<Pick<Transform, 'x' | 'y' | 'cx' | 'cy' | 'rot'>>,
): Shape {
  const t = xfrmOf(s);
  if (!t) return s;
  const next: Transform = { ...t };
  for (const [k, v] of Object.entries(patch) as [keyof typeof patch, number | undefined][]) {
    if (v === undefined || !Number.isFinite(v)) continue;
    if (k === 'rot') {
      const r = ((Math.round(v) % (360 * ROT_UNIT)) + 360 * ROT_UNIT) % (360 * ROT_UNIT);
      if (r === 0) delete next.rot;
      else next.rot = r;
    } else next[k] = Math.max(k === 'cx' || k === 'cy' ? 0 : -Infinity, Math.round(v));
  }
  const same =
    (Object.keys(next) as (keyof Transform)[]).every((k) => next[k] === t[k]) &&
    (Object.keys(t) as (keyof Transform)[]).every((k) => next[k] === t[k]);
  return same && s.xfrm ? s : { ...s, xfrm: next };
}

// ---- groups --------------------------------------------------------------------------------------

/** Whether a shape can go into a group: it has a frame of its own and is not a placeholder. */
export const canGroup = (s: Shape): boolean => s.kind !== 'placeholder' && !!s.xfrm;

/**
 * The shapes with ids `ids` (two or more) put in a new group that sits where the topmost of them was.
 * The children keep their transforms (slide space): the group's child space is its own frame.
 */
export function groupShapes(
  shapes: Shape[],
  ids: readonly number[],
): { shapes: Shape[]; id: number } | null {
  const chosen = shapes.filter((s) => ids.includes(s.id));
  if (chosen.length < 2 || !chosen.every(canGroup)) return null;
  const box = union(chosen.map((s) => boundsOf(s.xfrm!)));
  if (!box) return null;
  const frame = {
    x: Math.round(box.x),
    y: Math.round(box.y),
    cx: Math.round(box.cx),
    cy: Math.round(box.cy),
  };
  const group: Shape = {
    id: tempShapeId(),
    kind: 'group',
    xfrm: { ...frame, chX: frame.x, chY: frame.y, chCx: frame.cx, chCy: frame.cy },
    children: chosen,
  };
  let at = -1;
  shapes.forEach((s, i) => {
    if (ids.includes(s.id)) at = i;
  });
  const rest = shapes.filter((s) => !ids.includes(s.id));
  const before = shapes.slice(0, at + 1).filter((s) => !ids.includes(s.id)).length;
  rest.splice(before, 0, group);
  return { shapes: rest, id: group.id };
}

const norm = (rot: number): number =>
  ((rot % (360 * ROT_UNIT)) + 360 * ROT_UNIT) % (360 * ROT_UNIT);

/** A child frame of a group moved into the space the group itself is in (offset, scale, flips, rotation). */
export function outOfGroup(child: Transform, g: Transform): Transform {
  const chCx = g.chCx || g.cx || 1;
  const chCy = g.chCy || g.cy || 1;
  const chX = g.chX ?? g.x;
  const chY = g.chY ?? g.y;
  const sx = g.cx / chCx;
  const sy = g.cy / chCy;
  let dx = (child.x + child.cx / 2 - (chX + chCx / 2)) * sx;
  let dy = (child.y + child.cy / 2 - (chY + chCy / 2)) * sy;
  if (g.flipH) dx = -dx;
  if (g.flipV) dy = -dy;
  const a = (((g.rot ?? 0) / ROT_UNIT) * Math.PI) / 180;
  const rx = dx * Math.cos(a) - dy * Math.sin(a);
  const ry = dx * Math.sin(a) + dy * Math.cos(a);
  const w = child.cx * sx;
  const h = child.cy * sy;
  const mx = g.x + g.cx / 2 + rx;
  const my = g.y + g.cy / 2 + ry;
  const out: Transform = {
    x: Math.round(mx - w / 2),
    y: Math.round(my - h / 2),
    cx: Math.round(w),
    cy: Math.round(h),
  };
  const flipOdd = !!g.flipH !== !!g.flipV;
  const rot = norm((g.rot ?? 0) + (flipOdd ? -(child.rot ?? 0) : (child.rot ?? 0)));
  if (rot) out.rot = rot;
  const fh = !!child.flipH !== !!g.flipH;
  const fv = !!child.flipV !== !!g.flipV;
  if (fh) out.flipH = true;
  if (fv) out.flipV = true;
  if (child.chX !== undefined) {
    out.chX = child.chX;
    out.chY = child.chY!;
    out.chCx = child.chCx!;
    out.chCy = child.chCy!;
  }
  return out;
}

/** The groups with ids `ids` taken apart: their children take their place, in the slide's space. */
export function ungroupShapes(
  shapes: Shape[],
  ids: readonly number[],
): { shapes: Shape[]; freed: number[] } | null {
  const freed: number[] = [];
  let any = false;
  const out = shapes.flatMap((s) => {
    if (!ids.includes(s.id) || s.kind !== 'group' || !s.xfrm) return [s];
    any = true;
    const g = s.xfrm;
    return (s.children ?? []).map((c) => {
      freed.push(c.id);
      const t = xfrmOf(c);
      return t ? { ...c, xfrm: outOfGroup(t, g) } : c;
    });
  });
  return any ? { shapes: out, freed } : null;
}

/** Applies `fn` to the shapes of a slide as one list (z-order is the array order). */
export const mapShapeList = (deck: Deck, slideId: string, fn: (shapes: Shape[]) => Shape[]): Deck =>
  mapSlide(deck, slideId, (sl) => {
    const shapes = fn(sl.shapes);
    return shapes === sl.shapes ||
      (shapes.every((s, i) => s === sl.shapes[i]) && shapes.length === sl.shapes.length)
      ? sl
      : { ...sl, shapes };
  });
