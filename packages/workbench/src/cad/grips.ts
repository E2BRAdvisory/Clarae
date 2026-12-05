// Grips (ADR-0078, M44): the handles of the selected objects. CadAPI.Grips lists them (index, kind, point);
// a click on one makes it hot, a drag shows where it goes and the release sends one setGeometry op.
// This file is the pure part: finding the grip under the pointer and the rubber band of a drag.
import type { CadModel } from '../app/api';
import { distance, translation, type Pt } from './geometry';
import type { Shape } from './tools';

export type GripSet = Omit<CadModel.GripSet, 'convertValues'>;
export type Grip = CadModel.Grip;

/** More selected objects than this show no grips (as the CAD programs do). */
export const GRIP_LIMIT = 100;
/** Half the side of a grip, in pixels, and the pick aperture around it. */
export const GRIP_PX = 7;

export interface HotGrip {
  id: string;
  type: string;
  index: number;
  kind: string;
  x: number;
  y: number;
}

/** The editable grip nearest to a point within `aperture` (drawing units), or null. */
export function gripAt(sets: GripSet[], p: Pt, aperture: number): HotGrip | null {
  let best: HotGrip | null = null;
  let bestD = aperture;
  for (const s of sets) {
    if (!s.editable) continue;
    for (const g of s.grips) {
      const d = distance(p, g);
      if (d <= bestD) {
        bestD = d;
        best = { id: s.id, type: s.type, index: g.index, kind: g.kind, x: g.x, y: g.y };
      }
    }
  }
  return best;
}

/**
 * The rubber band of dragging a grip to `to`. The grips that move the whole object (a center, an
 * insertion, a node, the middle of a line) show the object moved; a circle's quadrant its new radius; the
 * ends of a line and the vertices of a polyline the segments that follow the grip. The engine decides the
 * result: this is only a guide, and the grip itself is always marked.
 */
export function gripPreview(set: GripSet | undefined, grip: HotGrip, to: Pt): Shape[] {
  const mark: Shape = { kind: 'mark', p: to };
  if (!set) return [mark];
  const from: Pt = grip;
  const others = set.grips.filter((g) => g.index !== grip.index);
  const moveWhole =
    grip.kind === 'center' ||
    grip.kind === 'insertion' ||
    grip.kind === 'node' ||
    (grip.kind === 'midpoint' && set.type === 'LINE');
  if (moveWhole && !(set.type === 'CIRCLE' && grip.kind !== 'center'))
    return [
      { kind: 'ghost', ids: [set.id], m: translation(to.x - from.x, to.y - from.y) },
      { kind: 'line', a: from, b: to },
    ];
  if ((set.type === 'CIRCLE' || set.type === 'ARC') && grip.kind === 'quadrant') {
    const c = others.find((g) => g.kind === 'center');
    if (c && set.type === 'CIRCLE') return [{ kind: 'circle', c, r: distance(c, to) }, mark];
  }
  if (set.type === 'LINE') {
    const other = others.find((g) => g.kind === 'endpoint');
    if (other) return [{ kind: 'line', a: other, b: to }];
  }
  if (set.type === 'LWPOLYLINE' || set.type === 'POLYLINE') {
    const verts = set.grips.filter((g) => g.kind === 'vertex' || g.kind === 'endpoint');
    if (grip.kind === 'vertex' || grip.kind === 'endpoint')
      return [
        { kind: 'poly', pts: verts.map((g) => (g.index === grip.index ? to : { x: g.x, y: g.y })) },
      ];
  }
  const near = others.sort((a, b) => distance(a, from) - distance(b, from))[0];
  return [...(near ? [{ kind: 'line' as const, a: near, b: to }] : []), mark];
}
