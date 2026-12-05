// The drawing tools of the second wave as pure state machines (ADR-0078, M44): ELLIPSE, POINT, SPLINE,
// POLYGON, MTEXT, XLINE, RAY and the circles and arcs that the engine constructs (CIRCLE 2P, 3P and
// TTR, ARC 3P). Same shape as the tools of tools.ts; the ops are those of cad.Op, a construction is a
// CadAPI.Construct request that the view runs and adds the nearest solution of.
import type { Pt } from './geometry';
import { distance } from './geometry';
import { done, FAR, positive, stay } from './toolKit';
import type { Expect, Memory, Prompt, Result, Shape, ToolImpl, ConstructRequest } from './tools';

const DEFAULT_MTEXT_HEIGHT = 2.5;
const MIN_SIDES = 3;
const MAX_SIDES = 1024;
const TAU = Math.PI * 2;

export type EllipseState = {
  tool: 'ellipse';
  mode: 'center' | 'axis';
  step: 'first' | 'second' | 'other';
  p0: Pt | null;
  /** The center, once known. */
  c: Pt | null;
  /** The vector from the center to the end of the major axis, once known. */
  m: Pt | null;
};
export type PointState = { tool: 'point' };
export type SplineState = { tool: 'spline'; fit: boolean; pts: Pt[] };
export type PolygonState = {
  tool: 'polygon';
  step: 'sides' | 'center' | 'mode' | 'radius' | 'edge1' | 'edge2';
  sides: number;
  c: Pt | null;
  circumscribed: boolean;
  e1: Pt | null;
};
export type MTextState = {
  tool: 'mtext';
  step: 'c1' | 'c2' | 'content';
  c1: Pt | null;
  c2: Pt | null;
};
export type LineLikeState = { tool: 'xline' | 'ray'; from: Pt | null };
/** CIRCLE 2P/3P/TTR and ARC 3P: the engine does the geometry (CadAPI.Construct). */
export type ConstructState = {
  tool: 'construct';
  kind: ConstructRequest['kind'];
  pts: Pt[];
  ids: string[];
  picks: Pt[];
  radius: number;
  step: 'point' | 'object' | 'radius';
};

export type DrawState =
  | EllipseState
  | PointState
  | SplineState
  | PolygonState
  | MTextState
  | LineLikeState
  | ConstructState;

const flat = (pts: Pt[]): number[] => pts.flatMap((p) => [p.x, p.y]);
const same = (a: Pt, b: Pt): boolean => a.x === b.x && a.y === b.y;

// ---- ELLIPSE ----

/** The ops of an ellipse from its center, the vector to the end of the major axis and the other half-axis. */
export function ellipseOp(c: Pt, m: Pt, r2: number): Result | null {
  const r1 = Math.hypot(m.x, m.y);
  if (!positive(r1) || !positive(r2)) return null;
  // the major axis is the longer one: the other way round turns the axis a quarter
  const swap = r2 > r1;
  const mx = swap ? (-m.y * r2) / r1 : m.x;
  const my = swap ? (m.x * r2) / r1 : m.y;
  const ratio = swap ? r1 / r2 : r2 / r1;
  return done({ ops: [{ op: 'add', type: 'ellipse', pts: [c.x, c.y, mx, my, ratio] }] });
}

/** The outline of an ellipse, for the rubber band. */
function ellipsePoly(c: Pt, m: Pt, r2: number): Shape {
  const r1 = Math.hypot(m.x, m.y);
  const th = Math.atan2(m.y, m.x);
  const pts: Pt[] = [];
  const n = 72;
  for (let i = 0; i < n; i++) {
    const t = (i / n) * TAU;
    const x = r1 * Math.cos(t);
    const y = r2 * Math.sin(t);
    pts.push({
      x: c.x + x * Math.cos(th) - y * Math.sin(th),
      y: c.y + x * Math.sin(th) + y * Math.cos(th),
    });
  }
  return { kind: 'poly', pts, closed: true };
}

const ellipseImpl: ToolImpl<EllipseState> = {
  begin: () => ({
    state: { tool: 'ellipse', mode: 'center', step: 'first', p0: null, c: null, m: null },
  }),
  expects: (s): Expect => (s.step === 'other' ? { point: true, number: true } : { point: true }),
  prompt: (s): Prompt => {
    if (s.step === 'first')
      return {
        key: s.mode === 'center' ? 'ellipse_center' : 'ellipse_axisStart',
        options:
          s.mode === 'center' ? [{ key: 'axis', short: 'A' }] : [{ key: 'center', short: 'C' }],
      };
    if (s.step === 'second')
      return { key: s.mode === 'center' ? 'ellipse_axisEnd' : 'ellipse_axisEnd2' };
    return { key: 'ellipse_ratio' };
  },
  anchor: (s) => (s.step === 'other' ? s.c : s.step === 'second' ? s.p0 : null),
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (s.step === 'first' && input.kind === 'option') {
      if (input.key === 'axis') return { state: { ...s, mode: 'axis' } };
      if (input.key === 'center') return { state: { ...s, mode: 'center' } };
    }
    if (s.step === 'other') {
      const r2 =
        input.kind === 'number'
          ? input.n
          : input.kind === 'point' && s.c
            ? distance(s.c, input.p)
            : NaN;
      if (!s.c || !s.m || !positive(r2)) return stay(s, 'radius');
      return ellipseOp(s.c, s.m, r2) ?? stay(s, 'radius');
    }
    if (input.kind !== 'point') return stay(s, 'point');
    if (s.step === 'first')
      return {
        state: { ...s, step: 'second', p0: input.p, c: s.mode === 'center' ? input.p : null },
      };
    if (!s.p0 || same(s.p0, input.p)) return stay(s, 'zeroLength');
    if (s.mode === 'center')
      return {
        state: { ...s, step: 'other', m: { x: input.p.x - s.p0.x, y: input.p.y - s.p0.y } },
      };
    const c = { x: (s.p0.x + input.p.x) / 2, y: (s.p0.y + input.p.y) / 2 };
    return {
      state: {
        ...s,
        step: 'other',
        c,
        m: { x: (input.p.x - s.p0.x) / 2, y: (input.p.y - s.p0.y) / 2 },
      },
    };
  },
  preview(s, cursor): Shape[] {
    if (s.step === 'second' && s.p0) return [{ kind: 'line', a: s.p0, b: cursor }];
    if (s.step === 'other' && s.c && s.m) {
      const r2 = distance(s.c, cursor);
      return [
        { kind: 'line', a: s.c, b: cursor },
        ...(positive(r2) ? [ellipsePoly(s.c, s.m, r2)] : []),
      ];
    }
    return [];
  },
};

// ---- POINT ----

const pointImpl: ToolImpl<PointState> = {
  begin: () => ({ state: { tool: 'point' } }),
  expects: () => ({ point: true }),
  prompt: () => ({ key: 'point' }),
  anchor: () => null,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    // POINT goes on until Enter
    return { state: s, ops: [{ op: 'add', type: 'point', pts: [input.p.x, input.p.y] }] };
  },
  preview: () => [],
};

// ---- SPLINE ----

const splineImpl: ToolImpl<SplineState> = {
  begin: () => ({ state: { tool: 'spline', fit: false, pts: [] } }),
  expects: () => ({ point: true }),
  prompt: (s): Prompt => ({
    key: s.pts.length ? 'spline_next' : 'spline_first',
    params: { method: s.fit ? 1 : 0 },
    options: [
      { key: s.fit ? 'control' : 'fit', short: s.fit ? 'C' : 'F' },
      ...(s.pts.length > 2 ? [{ key: 'close', short: 'L' }] : []),
    ],
  }),
  anchor: (s) => s.pts[s.pts.length - 1] ?? null,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    if (input.kind === 'option') {
      if (input.key === 'fit') return { state: { ...s, fit: true } };
      if (input.key === 'control') return { state: { ...s, fit: false } };
    }
    if (input.kind === 'point') {
      const prev = s.pts[s.pts.length - 1];
      if (prev && same(prev, input.p)) return stay(s, 'zeroLength');
      return { state: { ...s, pts: [...s.pts, input.p] } };
    }
    const close = input.kind === 'option' && input.key === 'close';
    if (input.kind !== 'enter' && !close) return stay(s, 'point');
    const min = s.fit ? 2 : 3;
    if (s.pts.length < min) return close || s.pts.length ? stay(s, 'splineTooShort') : done();
    return done({
      ops: [
        {
          op: 'add',
          type: 'spline',
          pts: flat(s.pts),
          degree: Math.min(3, s.pts.length - 1),
          ...(s.fit ? { fit: true } : {}),
          ...(close ? { closed: true } : {}),
        },
      ],
    });
  },
  preview: (s, cursor) => (s.pts.length ? [{ kind: 'poly', pts: [...s.pts, cursor] }] : []),
};

// ---- POLYGON ----

/** The vertices of a regular polygon from its center and a vertex, or the middle of a side. */
export function polygonPoints(c: Pt, p: Pt, sides: number, circumscribed: boolean): Pt[] {
  const d = distance(c, p);
  if (!positive(d) || sides < MIN_SIDES) return [];
  const th = Math.atan2(p.y - c.y, p.x - c.x);
  const R = circumscribed ? d / Math.cos(Math.PI / sides) : d;
  const start = circumscribed ? th + Math.PI / sides : th;
  const out: Pt[] = [];
  for (let k = 0; k < sides; k++) {
    const a = start + (k * TAU) / sides;
    out.push({ x: c.x + R * Math.cos(a), y: c.y + R * Math.sin(a) });
  }
  return out;
}

const polygonImpl: ToolImpl<PolygonState> = {
  begin: (_tool, _sel, mem: Memory) => ({
    state: {
      tool: 'polygon',
      step: 'sides',
      sides: mem.sides,
      c: null,
      circumscribed: false,
      e1: null,
    },
  }),
  expects: (s): Expect => {
    if (s.step === 'sides') return { number: true };
    if (s.step === 'mode') return {};
    if (s.step === 'radius') return { point: true, number: true };
    return { point: true };
  },
  prompt: (s): Prompt => {
    const params = { sides: s.sides };
    switch (s.step) {
      case 'center':
        return { key: 'polygon_center', params, options: [{ key: 'edge', short: 'E' }] };
      case 'mode':
        return {
          key: 'polygon_mode',
          params,
          options: [
            { key: 'inscribed', short: 'I' },
            { key: 'circumscribed', short: 'C' },
          ],
        };
      default:
        return { key: 'polygon_' + s.step, params };
    }
  },
  anchor: (s) => (s.step === 'radius' ? s.c : s.step === 'edge2' ? s.e1 : null),
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    switch (s.step) {
      case 'sides': {
        if (input.kind === 'enter') return { state: { ...s, step: 'center' } };
        if (
          input.kind !== 'number' ||
          !Number.isInteger(input.n) ||
          input.n < MIN_SIDES ||
          input.n > MAX_SIDES
        )
          return stay(s, 'sides');
        return { state: { ...s, step: 'center', sides: input.n }, remember: { sides: input.n } };
      }
      case 'center':
        if (input.kind === 'option' && input.key === 'edge')
          return { state: { ...s, step: 'edge1' } };
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        return { state: { ...s, step: 'mode', c: input.p } };
      case 'mode':
        if (input.kind === 'enter')
          return { state: { ...s, step: 'radius', circumscribed: false } };
        if (input.kind !== 'option') return stay(s, 'polygonMode');
        return { state: { ...s, step: 'radius', circumscribed: input.key === 'circumscribed' } };
      case 'radius': {
        if (!s.c || input.kind === 'enter') return done();
        const p =
          input.kind === 'point'
            ? input.p
            : input.kind === 'number' && positive(input.n)
              ? { x: s.c.x + input.n, y: s.c.y }
              : null;
        if (!p || same(p, s.c)) return stay(s, 'radius');
        return done({
          ops: [
            {
              op: 'add',
              type: 'polygon',
              sides: s.sides,
              pts: [s.c.x, s.c.y, p.x, p.y],
              ...(s.circumscribed ? { circumscribed: true } : {}),
            },
          ],
        });
      }
      case 'edge1':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        return { state: { ...s, step: 'edge2', e1: input.p } };
      case 'edge2': {
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point' || !s.e1) return stay(s, 'point');
        if (same(s.e1, input.p)) return stay(s, 'zeroLength');
        return done({
          ops: [
            {
              op: 'add',
              type: 'polygon',
              sides: s.sides,
              edge: true,
              pts: [s.e1.x, s.e1.y, input.p.x, input.p.y],
            },
          ],
        });
      }
    }
  },
  preview(s, cursor): Shape[] {
    if (s.step === 'radius' && s.c)
      return [
        { kind: 'line', a: s.c, b: cursor },
        { kind: 'poly', pts: polygonPoints(s.c, cursor, s.sides, s.circumscribed), closed: true },
      ];
    if (s.step === 'edge2' && s.e1) {
      // one side, counter-clockwise: the polygon lies to the left of the side
      const e = cursor;
      const len = distance(s.e1, e);
      if (!positive(len)) return [];
      const mid = { x: (s.e1.x + e.x) / 2, y: (s.e1.y + e.y) / 2 };
      const ap = len / (2 * Math.tan(Math.PI / s.sides));
      const nx = -(e.y - s.e1.y) / len;
      const ny = (e.x - s.e1.x) / len;
      const c = { x: mid.x + nx * ap, y: mid.y + ny * ap };
      return [
        { kind: 'line', a: s.e1, b: e },
        { kind: 'poly', pts: polygonPoints(c, mid, s.sides, true), closed: true },
      ];
    }
    return [];
  },
};

// ---- MTEXT ----

/** "\P" is the paragraph break of MTEXT: it ends a line. */
const mtextContent = (text: string): string => text.replace(/\\P/g, '\n');

const mtextImpl: ToolImpl<MTextState> = {
  begin: () => ({ state: { tool: 'mtext', step: 'c1', c1: null, c2: null } }),
  expects: (s): Expect => (s.step === 'content' ? { text: true } : { point: true }),
  prompt: (s): Prompt => ({ key: 'mtext_' + s.step }),
  anchor: (s) => (s.step === 'c2' ? s.c1 : null),
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'content') {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'text' || !s.c1 || !s.c2) return stay(s, 'text');
      const text = mtextContent(input.text).trim();
      if (!text) return done();
      return done({
        ops: [
          {
            op: 'add',
            type: 'mtext',
            // the top left corner of the box, whichever corner was clicked first
            pts: [Math.min(s.c1.x, s.c2.x), Math.max(s.c1.y, s.c2.y)],
            text,
            height: DEFAULT_MTEXT_HEIGHT,
            width: Math.abs(s.c2.x - s.c1.x),
            attach: 1,
          },
        ],
      });
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    if (s.step === 'c1') return { state: { ...s, step: 'c2', c1: input.p } };
    if (!s.c1 || input.p.x === s.c1.x || input.p.y === s.c1.y) return stay(s, 'flatRect');
    return { state: { ...s, step: 'content', c2: input.p } };
  },
  preview(s, cursor): Shape[] {
    const a = s.c1;
    if (!a) return [];
    const b = s.step === 'content' ? s.c2 : cursor;
    if (!b) return [];
    return [{ kind: 'poly', pts: [a, { x: b.x, y: a.y }, b, { x: a.x, y: b.y }], closed: true }];
  },
};

// ---- XLINE and RAY ----

const lineLikeImpl: ToolImpl<LineLikeState> = {
  begin: (tool) => ({ state: { tool: tool === 'ray' ? 'ray' : 'xline', from: null } }),
  expects: () => ({ point: true }),
  prompt: (s): Prompt => ({ key: s.tool + (s.from ? '_through' : '_from') }),
  anchor: (s) => s.from,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    if (!s.from) return { state: { ...s, from: input.p } };
    if (same(s.from, input.p)) return stay(s, 'zeroLength');
    // more lines through the same point, until Enter
    return {
      state: s,
      ops: [{ op: 'add', type: s.tool, pts: [s.from.x, s.from.y, input.p.x, input.p.y] }],
    };
  },
  preview(s, cursor): Shape[] {
    const a = s.from;
    if (!a || same(a, cursor)) return [];
    const d = distance(a, cursor);
    const u = { x: (cursor.x - a.x) / d, y: (cursor.y - a.y) / d };
    const far = { x: a.x + u.x * FAR, y: a.y + u.y * FAR };
    return [
      s.tool === 'ray'
        ? { kind: 'line', a, b: far }
        : { kind: 'line', a: { x: a.x - u.x * FAR, y: a.y - u.y * FAR }, b: far },
    ];
  },
};

// ---- CIRCLE 2P / 3P / TTR and ARC 3P (CadAPI.Construct) ----

const NEEDS: Record<ConstructRequest['kind'], number> = {
  'circle-2p': 2,
  'circle-3p': 3,
  'circle-ttr': 2,
  'arc-3p': 3,
};

/** The state a construction starts in (from the CIRCLE and ARC tools' options). */
export function constructState(kind: ConstructRequest['kind']): ConstructState {
  return {
    tool: 'construct',
    kind,
    pts: [],
    ids: [],
    picks: [],
    radius: 0,
    step: kind === 'circle-ttr' ? 'object' : 'point',
  };
}

/** The request for what has been given so far, with the cursor as the point being chosen. */
export function constructRequest(s: ConstructState, cursor: Pt | null): ConstructRequest | null {
  if (s.kind === 'circle-ttr') {
    if (s.step !== 'radius' || !cursor || s.picks.length < 2) return null;
    const r = distance(s.picks[0] as Pt, cursor);
    return positive(r) ? { kind: s.kind, ids: s.ids, radius: r, picks: flat(s.picks) } : null;
  }
  if (!cursor || s.pts.length !== NEEDS[s.kind] - 1) return null;
  const pts = [...s.pts, cursor];
  if (pts.some((p, i) => pts.slice(0, i).some((q) => same(p, q)))) return null;
  return { kind: s.kind, pts: flat(pts) };
}

const constructImpl: ToolImpl<ConstructState> = {
  begin: () => ({ state: constructState('circle-3p') }),
  expects: (s): Expect => {
    if (s.step === 'object') return { object: true };
    if (s.step === 'radius') return { point: true, number: true };
    return { point: true };
  },
  prompt: (s): Prompt => {
    if (s.kind === 'circle-ttr')
      return s.step === 'radius'
        ? { key: 'construct_radius' }
        : { key: 'construct_ttr', params: { n: s.ids.length + 1 } };
    return { key: s.kind.replace('-', '_') + '_' + (s.pts.length + 1) };
  },
  anchor: (s) => s.pts[s.pts.length - 1] ?? null,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (s.kind === 'circle-ttr') {
      if (s.step === 'object') {
        if (input.kind !== 'object' || !input.p) return stay(s, 'object');
        const ids = [...s.ids, input.id];
        const picks = [...s.picks, input.p];
        return ids.length < 2
          ? { state: { ...s, ids, picks } }
          : { state: { ...s, ids, picks, step: 'radius' } };
      }
      const r =
        input.kind === 'number'
          ? input.n
          : input.kind === 'point' && s.picks[0]
            ? distance(s.picks[0], input.p)
            : NaN;
      if (!positive(r)) return stay(s, 'radius');
      return done({
        construct: { kind: 'circle-ttr', ids: s.ids, radius: r, picks: flat(s.picks) },
      });
    }
    if (input.kind !== 'point') return stay(s, 'point');
    if (s.pts.some((p) => same(p, input.p))) return stay(s, 'zeroLength');
    const pts = [...s.pts, input.p];
    if (pts.length < NEEDS[s.kind]) return { state: { ...s, pts } };
    return done({ construct: { kind: s.kind, pts: flat(pts) } });
  },
  preview(s, cursor): Shape[] {
    const last = s.pts[s.pts.length - 1];
    if (s.kind === 'circle-2p' && last)
      return [
        { kind: 'line', a: last, b: cursor },
        {
          kind: 'circle',
          c: { x: (last.x + cursor.x) / 2, y: (last.y + cursor.y) / 2 },
          r: distance(last, cursor) / 2,
        },
      ];
    // the solutions of the engine are drawn by the view; until then, the polygon of the points
    if (s.pts.length) return [{ kind: 'poly', pts: [...s.pts, cursor] }];
    if (s.kind === 'circle-ttr' && s.step === 'radius' && s.picks[0])
      return [{ kind: 'line', a: s.picks[0], b: cursor }];
    return [];
  },
};

export const DRAW_IMPLS = {
  ellipse: ellipseImpl,
  point: pointImpl,
  spline: splineImpl,
  polygon: polygonImpl,
  mtext: mtextImpl,
  xline: lineLikeImpl,
  ray: lineLikeImpl,
  construct: constructImpl,
} as const;
