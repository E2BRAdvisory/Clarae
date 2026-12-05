// Pure helpers of the parametric constraints of the technical drawing editor (ADR-0085): the twelve types,
// how the entities a tool picked become the references of the addConstraint op, where the sign of a
// constraint is drawn, what the sign says and which solve drag a grip stands for. No DOM and no IPC.
import type { CadModel } from '../app/api';
import type { Pt } from './geometry';

export type EntityInfo = CadModel.EntityInfo;
export type ConstraintInfo = CadModel.ConstraintInfo;
export type ConstraintRef = CadModel.ConstraintRef;

export const CONSTRAINT_TYPES = [
  'coincident',
  'concentric',
  'horizontal',
  'vertical',
  'parallel',
  'perpendicular',
  'tangent',
  'equal',
  'fix',
  'distance',
  'radius',
  'angle',
] as const;
export type ConstraintType = (typeof CONSTRAINT_TYPES)[number];

/** The dimensional constraints: they carry a value (or show the measure, as a reference). */
export const DIMENSIONAL: ReadonlySet<string> = new Set(['distance', 'radius', 'angle']);

export const isConstraintType = (s: string): s is ConstraintType =>
  (CONSTRAINT_TYPES as readonly string[]).includes(s);

/** What a tool picked: the object clicked (when the view found one) and the point of the click. */
export interface Pick {
  id?: string;
  p: Pt;
}

/** The references of an op, or why they cannot be made (office.cad.error.<key>). */
export type Resolved = { refs: ConstraintRef[]; error?: undefined } | { error: string };

const dist = (a: Pt, b: Pt): number => Math.hypot(a.x - b.x, a.y - b.y);
const mid = (a: Pt, b: Pt): Pt => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
const at = (pts: readonly number[], i: number): Pt => ({
  x: pts[2 * i] ?? 0,
  y: pts[2 * i + 1] ?? 0,
});

const isLine = (i: EntityInfo): boolean => i.type === 'LINE';
const isPoly = (i: EntityInfo): boolean => i.type === 'LWPOLYLINE';
const isCurve = (i: EntityInfo): boolean => i.type === 'CIRCLE' || i.type === 'ARC';
const isPointEnt = (i: EntityInfo): boolean => i.type === 'POINT';

/** Whether the solver can take the entity at all. */
export const constrainable = (i: EntityInfo): boolean =>
  isLine(i) || isPoly(i) || isCurve(i) || isPointEnt(i);

interface Candidate {
  ref: ConstraintRef;
  pt: Pt;
}

/** The points of an entity a constraint can name: line ends, centres, vertices, a POINT. */
function pointsOf(i: EntityInfo): Candidate[] {
  const q = i.pts ?? [];
  if (isLine(i) && q.length >= 4)
    return [
      { ref: { id: i.id, part: 'start' }, pt: at(q, 0) },
      { ref: { id: i.id, part: 'end' }, pt: at(q, 1) },
    ];
  if (isCurve(i) && q.length >= 2) return [{ ref: { id: i.id, part: 'center' }, pt: at(q, 0) }];
  if (isPointEnt(i) && q.length >= 2) return [{ ref: { id: i.id }, pt: at(q, 0) }];
  if (isPoly(i))
    return Array.from({ length: Math.floor(q.length / 2) }, (_, k) => ({
      ref: { id: i.id, part: 'vertex', index: k },
      pt: at(q, k),
    }));
  return [];
}

function nearestPoint(i: EntityInfo, p: Pt): Candidate | null {
  let best: Candidate | null = null;
  let bd = Infinity;
  for (const c of pointsOf(i)) {
    const d = dist(c.pt, p);
    if (d < bd) {
      bd = d;
      best = c;
    }
  }
  return best;
}

function segDistance(a: Pt, b: Pt, p: Pt): number {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const l2 = dx * dx + dy * dy;
  const t = l2 === 0 ? 0 : Math.max(0, Math.min(1, ((p.x - a.x) * dx + (p.y - a.y) * dy) / l2));
  return dist({ x: a.x + t * dx, y: a.y + t * dy }, p);
}

/** A line, or the segment of a polyline nearest to the click (the closing segment is not nameable). */
function lineRef(i: EntityInfo, p: Pt): ConstraintRef | null {
  if (isLine(i)) return { id: i.id };
  if (!isPoly(i)) return null;
  const q = i.pts ?? [];
  const n = Math.floor(q.length / 2);
  let best = -1;
  let bd = Infinity;
  for (let k = 0; k + 1 < n; k++) {
    const d = segDistance(at(q, k), at(q, k + 1), p);
    if (d < bd) {
      bd = d;
      best = k;
    }
  }
  return best < 0 ? null : { id: i.id, part: 'segment', index: best };
}

const curveRef = (i: EntityInfo): ConstraintRef | null => (isCurve(i) ? { id: i.id } : null);

const same = (a: ConstraintRef, b: ConstraintRef): boolean =>
  a.id === b.id && (a.part ?? '') === (b.part ?? '') && (a.index ?? 0) === (b.index ?? 0);

/**
 * The references of the picks of a constraint tool. `infos` holds what the engine described for the ids
 * picked; `tol` is the aperture (drawing units) that tells a click on an end from a click on the line.
 */
export function resolveRefs(
  type: ConstraintType,
  picks: readonly Pick[],
  infos: ReadonlyMap<string, EntityInfo>,
  tol: number,
): Resolved {
  const items: { info: EntityInfo; p: Pt }[] = [];
  for (const pk of picks) {
    const info = pk.id ? infos.get(pk.id) : undefined;
    if (!info) return { error: 'noObject' };
    if (!constrainable(info)) return { error: 'constraintKind' };
    items.push({ info, p: pk.p });
  }
  const finish = (refs: ConstraintRef[]): Resolved =>
    refs.length === 2 && same(refs[0] as ConstraintRef, refs[1] as ConstraintRef)
      ? { error: 'sameObject' }
      : { refs };
  const points = (): Resolved => {
    const refs: ConstraintRef[] = [];
    for (const it of items) {
      const c = nearestPoint(it.info, it.p);
      if (!c) return { error: 'constraintKind' };
      refs.push(c.ref);
    }
    return finish(refs);
  };
  const each = (f: (i: EntityInfo, p: Pt) => ConstraintRef | null): Resolved => {
    const refs: ConstraintRef[] = [];
    for (const it of items) {
      const r = f(it.info, it.p);
      if (!r) return { error: 'constraintKind' };
      refs.push(r);
    }
    return finish(refs);
  };
  switch (type) {
    case 'coincident':
      return points();
    case 'concentric':
    case 'radius':
      return each((i) => curveRef(i));
    case 'horizontal':
    case 'vertical':
    case 'parallel':
    case 'perpendicular':
    case 'angle':
      return each((i, p) => lineRef(i, p));
    case 'tangent': {
      if (items.every((it) => !isCurve(it.info))) return { error: 'constraintKind' };
      return each((i, p) => curveRef(i) ?? lineRef(i, p));
    }
    case 'equal': {
      const curves = items.filter((it) => isCurve(it.info)).length;
      if (curves !== 0 && curves !== items.length) return { error: 'constraintKind' };
      return each((i, p) => curveRef(i) ?? lineRef(i, p));
    }
    case 'fix': {
      const only = items[0];
      if (!only) return { error: 'noObject' };
      const c = nearestPoint(only.info, only.p);
      if (c && (dist(c.pt, only.p) <= tol || isPointEnt(only.info))) return { refs: [c.ref] };
      return { refs: [{ id: only.info.id }] };
    }
    case 'distance':
      // two points, or one line or segment (its length)
      return items.length === 1 ? each((i, p) => lineRef(i, p)) : points();
  }
}

/** The point of an entity a reference names, in drawing units, or null (the entity is not described). */
export function refPoint(ref: ConstraintRef, info: EntityInfo | undefined): Pt | null {
  if (!info) return null;
  const q = info.pts ?? [];
  const part = ref.part ?? '';
  if (isLine(info) && q.length >= 4) {
    if (part === 'start') return at(q, 0);
    if (part === 'end') return at(q, 1);
    return mid(at(q, 0), at(q, 1));
  }
  if (isCurve(info) && q.length >= 3) {
    const c = at(q, 0);
    if (part === 'center') return c;
    const r = q[2] ?? 0;
    // a point of the circle: the middle of an arc, 45 degrees for a circle
    let a = Math.PI / 4;
    if (info.type === 'ARC' && q.length >= 5) {
      const a0 = q[3] ?? 0;
      const a1 = q[4] ?? 0;
      a = ((a0 + (a1 < a0 ? a1 + 360 : a1)) / 2) * (Math.PI / 180);
    }
    return { x: c.x + r * Math.cos(a), y: c.y + r * Math.sin(a) };
  }
  if (isPointEnt(info) && q.length >= 2) return at(q, 0);
  if (isPoly(info)) {
    const n = Math.floor(q.length / 2);
    const k = ref.index ?? 0;
    if (part === 'vertex' && k >= 0 && k < n) return at(q, k);
    if (part === 'segment' && k >= 0 && k + 1 < n) return mid(at(q, k), at(q, k + 1));
    return n > 0 ? at(q, 0) : null;
  }
  return null;
}

/** The glyph or the number a constraint is shown with near the geometry. */
export function markText(c: ConstraintInfo): string {
  const num = (n: number | undefined): string => String(parseFloat((n ?? 0).toFixed(4)));
  const wrap = (s: string): string => (c.reference ? '(' + s + ')' : s);
  switch (c.type) {
    case 'coincident':
      return '●';
    case 'concentric':
      return '◎';
    case 'horizontal':
      return 'H';
    case 'vertical':
      return 'V';
    case 'parallel':
      return '//';
    case 'perpendicular':
      return '⊥';
    case 'tangent':
      return 'T';
    case 'equal':
      return '=';
    case 'fix':
      return 'F';
    case 'distance':
      return wrap('↔ ' + num(c.value));
    case 'radius':
      return wrap('R ' + num(c.value));
    case 'angle':
      return wrap('∠ ' + num(c.value) + '°');
    default:
      return '?';
  }
}

/** How a sign is painted: a problem in the danger colour, a constraint that does not drive in the muted one. */
export type MarkTone = 'normal' | 'danger' | 'muted';

export interface ConstraintMark {
  id: string;
  x: number;
  y: number;
  text: string;
  tone: MarkTone;
}

/** The signs to paint: one per constraint whose entities are described, at the middle of its references. */
export function constraintMarks(
  list: readonly ConstraintInfo[],
  infos: ReadonlyMap<string, EntityInfo>,
): ConstraintMark[] {
  const out: ConstraintMark[] = [];
  for (const c of list) {
    const pts = c.refs.map((r) => refPoint(r, infos.get(r.id))).filter((p): p is Pt => p !== null);
    if (!pts.length) continue;
    const x = pts.reduce((s, p) => s + p.x, 0) / pts.length;
    const y = pts.reduce((s, p) => s + p.y, 0) / pts.length;
    const tone: MarkTone =
      c.state === 'conflict' || c.state === 'orphan' || c.state === 'over-limit'
        ? 'danger'
        : c.state === 'ok'
          ? 'normal'
          : 'muted';
    out.push({ id: c.id, x, y, text: markText(c), tone });
  }
  return out;
}

/** The ids the list of constraints refers to (what to describe to place the signs). */
export function referencedIds(list: readonly ConstraintInfo[], max = 400): string[] {
  const ids = new Set<string>();
  for (const c of list) for (const r of c.refs) if (ids.size < max) ids.add(r.id);
  return [...ids];
}

/** The ids of the entities a constraint ties. */
export const entitiesOf = (c: ConstraintInfo): string[] => [...new Set(c.refs.map((r) => r.id))];

/** The constrained entities: a drag of one of their grips goes through the solver. */
export function constrainedIds(list: readonly ConstraintInfo[]): Set<string> {
  const s = new Set<string>();
  for (const c of list) if (c.state !== 'orphan') for (const r of c.refs) s.add(r.id);
  return s;
}

export interface DragSpec {
  id: string;
  part?: string;
  index?: number;
}

/**
 * The point of an entity a grip moves, as the solver names it; null when the grip moves the whole entity or
 * changes its size (the middle of a line, the quadrant of a circle: the setGeometry op takes those).
 */
export function dragSpec(grip: {
  id: string;
  type: string;
  index: number;
  kind: string;
}): DragSpec | null {
  switch (grip.type) {
    case 'LINE':
      return grip.kind === 'endpoint' && grip.index <= 1
        ? { id: grip.id, part: grip.index === 0 ? 'start' : 'end' }
        : null;
    case 'CIRCLE':
    case 'ARC':
      return grip.kind === 'center' ? { id: grip.id, part: 'center' } : null;
    case 'LWPOLYLINE':
      return grip.kind === 'vertex' ? { id: grip.id, part: 'vertex', index: grip.index } : null;
    case 'POINT':
      return { id: grip.id };
    default:
      return null;
  }
}

/** A name for the entities of a constraint, for the list: "A.start, B". */
export function refsLabel(c: ConstraintInfo): string {
  return c.refs
    .map(
      (r) =>
        r.id + (r.part ? '.' + r.part + (r.index !== undefined ? '[' + r.index + ']' : '') : ''),
    )
    .join(', ');
}

/** How many groups are in each status (under, full, over, conflict, unsolved). */
export function statusCounts(
  components: readonly CadModel.ConstraintComponent[],
): Record<string, number> {
  const n: Record<string, number> = {};
  for (const c of components) n[c.status] = (n[c.status] ?? 0) + 1;
  return n;
}

/** The degrees of freedom left in the whole drawing. */
export const totalDof = (components: readonly CadModel.ConstraintComponent[]): number =>
  components.reduce((s, c) => s + (c.dof > 0 ? c.dof : 0), 0);
