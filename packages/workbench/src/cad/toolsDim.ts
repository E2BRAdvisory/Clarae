// The dimensions as pure state machines (ADR-0078, M45): DIMLINEAR, DIMALIGNED, DIMANGULAR, DIMRADIUS,
// DIMDIAMETER and DIMORDINATE. The ops are the "add dimension" of apps/desktop/internal/office/cad/doc.go (the
// engine builds the dimension block from the current dimension style); a tool only gathers the definition
// points, shows where the dimension line will be and takes a replacement text (the Text option, "<>" stands for
// the measurement). Same shape as the other tool modules.
import type { Pt } from './geometry';
import { angleDeg, distance } from './geometry';
import { done, norm360, stay } from './toolKit';
import type { Expect, OpSpec, Prompt, PromptOption, Result, Shape, ToolImpl } from './tools';

const flat = (...pts: Pt[]): number[] => pts.flatMap((p) => [p.x, p.y]);
const TEXT: PromptOption = { key: 'text', short: 'T' };
const textOf = (text: string): { text?: string } => (text ? { text } : {});

export type DimLinearState = {
  tool: 'dimlinear' | 'dimaligned';
  step: 'p1' | 'p2' | 'place' | 'rotation' | 'text';
  p1: Pt | null;
  p2: Pt | null;
  text: string;
  /** The direction of the dimension line of a linear one: by where the cursor is, or asked for. */
  orient: 'auto' | 'horizontal' | 'vertical' | 'rotated';
  rotation: number;
};

export type DimAngularState = {
  tool: 'dimangular';
  step: 'first' | 'second' | 'arc' | 'vertex' | 'v1' | 'v2' | 'varc' | 'text';
  /** The two lines picked. */
  ids: string[];
  /** The points of the three-point form: the vertex, then the ends of the two sides. */
  pts: Pt[];
  text: string;
};

export type DimRadialState = {
  tool: 'dimradius' | 'dimdiameter';
  step: 'object' | 'place' | 'text';
  id: string;
  text: string;
};

export type DimOrdinateState = {
  tool: 'dimordinate';
  step: 'feature' | 'end' | 'text';
  feature: Pt | null;
  /** The datum asked for (X datum, Y datum); empty: the direction of the leader decides. */
  axis: '' | 'x' | 'y';
  text: string;
};

export type DimState = DimLinearState | DimAngularState | DimRadialState | DimOrdinateState;

/** The origin the ordinate dimensions measure from (the origin of the drawing). */
export const ORDINATE_ORIGIN: Pt = { x: 0, y: 0 };

/**
 * The direction of a linear dimension chosen by where the cursor is: a horizontal dimension when the cursor is
 * more above or below the measured segment than beside it, a vertical one otherwise (what the CAD programs do).
 */
export function autoAngle(p1: Pt, p2: Pt, c: Pt): number {
  const dy = Math.abs(c.y - (p1.y + p2.y) / 2);
  const dx = Math.abs(c.x - (p1.x + p2.x) / 2);
  return dy >= dx ? 0 : 90;
}

/** The feet of the extension lines on the dimension line that goes through `c` in the direction `deg`. */
export function dimLineFeet(p1: Pt, p2: Pt, c: Pt, deg: number): [Pt, Pt] {
  const th = (deg * Math.PI) / 180;
  const n = { x: -Math.sin(th), y: Math.cos(th) };
  const foot = (p: Pt): Pt => {
    const k = (c.x - p.x) * n.x + (c.y - p.y) * n.y;
    return { x: p.x + n.x * k, y: p.y + n.y * k };
  };
  return [foot(p1), foot(p2)];
}

/** The angle of the dimension line of a linear or aligned dimension for the cursor at `c`. */
function lineAngle(s: DimLinearState, c: Pt): number {
  if (!s.p1 || !s.p2) return 0;
  if (s.tool === 'dimaligned') return angleDeg(s.p1, s.p2);
  if (s.orient === 'horizontal') return 0;
  if (s.orient === 'vertical') return 90;
  if (s.orient === 'rotated') return s.rotation;
  return autoAngle(s.p1, s.p2, c);
}

const linearImpl: ToolImpl<DimLinearState> = {
  begin: (tool) => ({
    state: {
      tool: tool === 'dimaligned' ? 'dimaligned' : 'dimlinear',
      step: 'p1',
      p1: null,
      p2: null,
      text: '',
      orient: 'auto',
      rotation: 0,
    },
  }),
  expects: (s): Expect => {
    if (s.step === 'text') return { text: true };
    if (s.step === 'rotation') return { point: true, number: true };
    return { point: true };
  },
  prompt(s): Prompt {
    if (s.step === 'place') {
      const options: PromptOption[] = [TEXT];
      if (s.tool === 'dimlinear')
        options.push(
          { key: 'horizontal', short: 'H' },
          { key: 'vertical', short: 'V' },
          { key: 'rotated', short: 'R' },
        );
      return { key: 'dim_place', options };
    }
    return { key: 'dim_' + s.step };
  },
  anchor: (s) => (s.step === 'p1' ? null : s.step === 'p2' ? s.p1 : (s.p2 ?? s.p1)),
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    switch (s.step) {
      case 'p1':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        return { state: { ...s, step: 'p2', p1: input.p } };
      case 'p2':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        if (s.p1 && distance(s.p1, input.p) === 0) return stay(s, 'zeroLength');
        return { state: { ...s, step: 'place', p2: input.p } };
      case 'rotation': {
        if (input.kind === 'enter') return { state: { ...s, step: 'place' } };
        const a =
          input.kind === 'number'
            ? input.n
            : input.kind === 'point' && s.p1
              ? angleDeg(s.p1, input.p)
              : NaN;
        if (!Number.isFinite(a)) return stay(s, 'angle');
        return { state: { ...s, step: 'place', orient: 'rotated', rotation: norm360(a) } };
      }
      case 'text':
        // Enter alone shows the measurement again
        if (input.kind === 'enter') return { state: { ...s, step: 'place', text: '' } };
        if (input.kind !== 'text') return stay(s, 'text');
        return { state: { ...s, step: 'place', text: input.text.trim() } };
      case 'place': {
        if (input.kind === 'enter') return done();
        if (input.kind === 'option') {
          if (input.key === 'text') return { state: { ...s, step: 'text' } };
          if (s.tool === 'dimlinear' && input.key === 'rotated')
            return { state: { ...s, step: 'rotation' } };
          if (s.tool === 'dimlinear' && (input.key === 'horizontal' || input.key === 'vertical'))
            return { state: { ...s, orient: input.key } };
          return stay(s, 'point');
        }
        if (input.kind !== 'point' || !s.p1 || !s.p2) return stay(s, 'point');
        const op: OpSpec = {
          op: 'add',
          type: 'dimension',
          kind: s.tool === 'dimaligned' ? 'aligned' : 'linear',
          pts: flat(s.p1, s.p2, input.p),
          // an aligned dimension has no angle of its own: the engine takes the direction of the segment
          ...(s.tool === 'dimlinear' ? { angle: lineAngle(s, input.p) } : {}),
          ...textOf(s.text),
        };
        return done({ ops: [op] });
      }
    }
  },
  preview(s, cursor): Shape[] {
    if (!s.p1) return [];
    if (s.step === 'p2') return [{ kind: 'line', a: s.p1, b: cursor }];
    if (s.step !== 'place' || !s.p2)
      return s.step === 'rotation' ? [{ kind: 'line', a: s.p1, b: cursor }] : [];
    const [q1, q2] = dimLineFeet(s.p1, s.p2, cursor, lineAngle(s, cursor));
    return [
      { kind: 'line', a: s.p1, b: q1 },
      { kind: 'line', a: s.p2, b: q2 },
      { kind: 'line', a: q1, b: q2 },
    ];
  },
};

// ---- DIMANGULAR ----

/** Whether the counter-clockwise sweep from a0 to a1 (degrees) holds the angle `a`. */
export function sweepHolds(a0: number, a1: number, a: number): boolean {
  const span = norm360(a1 - a0);
  return norm360(a - a0) <= span;
}

const angularImpl: ToolImpl<DimAngularState> = {
  begin: () => ({
    state: { tool: 'dimangular', step: 'first', ids: [], pts: [], text: '' },
  }),
  expects: (s): Expect => {
    if (s.step === 'first' || s.step === 'second') return { object: true };
    if (s.step === 'text') return { text: true };
    return { point: true };
  },
  prompt(s): Prompt {
    if (s.step === 'first')
      return { key: 'dimangular_first', options: [{ key: 'vertex', short: 'V' }] };
    if (s.step === 'arc' || s.step === 'varc') return { key: 'dimangular_arc', options: [TEXT] };
    return { key: 'dimangular_' + s.step };
  },
  anchor: (s) =>
    s.step === 'v1' || s.step === 'v2' || s.step === 'varc' ? (s.pts[0] ?? null) : null,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    const back = s.pts.length ? 'varc' : 'arc';
    switch (s.step) {
      case 'first':
        if (input.kind === 'enter') return done();
        if (input.kind === 'option' && input.key === 'vertex')
          return { state: { ...s, step: 'vertex' } };
        if (input.kind !== 'object') return stay(s, 'object');
        return { state: { ...s, step: 'second', ids: [input.id] } };
      case 'second':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'object') return stay(s, 'object');
        if (input.id === s.ids[0]) return stay(s, 'sameObject');
        return { state: { ...s, step: 'arc', ids: [...s.ids, input.id] } };
      case 'vertex':
      case 'v1':
      case 'v2': {
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        const pts = [...s.pts, input.p];
        const step = s.step === 'vertex' ? 'v1' : s.step === 'v1' ? 'v2' : 'varc';
        return { state: { ...s, step, pts } };
      }
      case 'text':
        if (input.kind === 'enter') return { state: { ...s, step: back, text: '' } };
        if (input.kind !== 'text') return stay(s, 'text');
        return { state: { ...s, step: back, text: input.text.trim() } };
      case 'arc':
      case 'varc': {
        if (input.kind === 'enter') return done();
        if (input.kind === 'option' && input.key === 'text')
          return { state: { ...s, step: 'text' } };
        if (input.kind !== 'point') return stay(s, 'point');
        const [v, a, b] = s.pts;
        const op: OpSpec =
          s.step === 'varc' && v && a && b
            ? { op: 'add', type: 'dimension', kind: 'angular3p', pts: flat(v, a, b, input.p) }
            : {
                op: 'add',
                type: 'dimension',
                kind: 'angular',
                ids: [...s.ids],
                pts: flat(input.p),
              };
        return done({ ops: [{ ...op, ...textOf(s.text) }] });
      }
    }
  },
  preview(s, cursor): Shape[] {
    const [v, a, b] = s.pts;
    if (s.step === 'v1' && v) return [{ kind: 'line', a: v, b: cursor }];
    if (s.step === 'v2' && v && a)
      return [
        { kind: 'line', a: v, b: a },
        { kind: 'line', a: v, b: cursor },
      ];
    if (s.step === 'varc' && v && a && b) {
      const a0 = angleDeg(v, a);
      const a1 = angleDeg(v, b);
      const r = distance(v, cursor);
      const inside = sweepHolds(a0, a1, angleDeg(v, cursor));
      return [
        { kind: 'line', a: v, b: a },
        { kind: 'line', a: v, b },
        ...(r > 0
          ? [
              inside
                ? { kind: 'arc' as const, c: v, r, a0, a1 }
                : { kind: 'arc' as const, c: v, r, a0: a1, a1: a0 },
            ]
          : []),
      ];
    }
    return s.step === 'arc' ? [{ kind: 'mark', p: cursor }] : [];
  },
};

// ---- DIMRADIUS and DIMDIAMETER ----

const radialImpl: ToolImpl<DimRadialState> = {
  begin: (tool) => ({
    state: {
      tool: tool === 'dimdiameter' ? 'dimdiameter' : 'dimradius',
      step: 'object',
      id: '',
      text: '',
    },
  }),
  expects: (s): Expect =>
    s.step === 'object' ? { object: true } : s.step === 'text' ? { text: true } : { point: true },
  prompt: (s): Prompt =>
    s.step === 'place'
      ? { key: 'dimradial_place', options: [TEXT] }
      : { key: s.step === 'text' ? 'dim_text' : 'dimradial_object' },
  anchor: () => null,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    switch (s.step) {
      case 'object':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'object') return stay(s, 'object');
        return { state: { ...s, step: 'place', id: input.id } };
      case 'text':
        if (input.kind === 'enter') return { state: { ...s, step: 'place', text: '' } };
        if (input.kind !== 'text') return stay(s, 'text');
        return { state: { ...s, step: 'place', text: input.text.trim() } };
      case 'place':
        if (input.kind === 'enter') return done();
        if (input.kind === 'option' && input.key === 'text')
          return { state: { ...s, step: 'text' } };
        if (input.kind !== 'point') return stay(s, 'point');
        // the point tells the direction from the centre where the dimension line goes
        return done({
          ops: [
            {
              op: 'add',
              type: 'dimension',
              kind: s.tool === 'dimdiameter' ? 'diameter' : 'radius',
              ids: [s.id],
              pts: flat(input.p),
              ...textOf(s.text),
            },
          ],
        });
    }
  },
  preview: (s, cursor): Shape[] => (s.step === 'place' ? [{ kind: 'mark', p: cursor }] : []),
};

// ---- DIMORDINATE ----

/** The datum the leader of an ordinate dimension asks for: a leader that goes sideways measures Y. */
export function ordinateAxis(feature: Pt, end: Pt): 'x' | 'y' {
  return Math.abs(end.x - feature.x) < Math.abs(end.y - feature.y) ? 'x' : 'y';
}

const ordinateImpl: ToolImpl<DimOrdinateState> = {
  begin: () => ({
    state: { tool: 'dimordinate', step: 'feature', feature: null, axis: '', text: '' },
  }),
  expects: (s): Expect => (s.step === 'text' ? { text: true } : { point: true }),
  prompt(s): Prompt {
    if (s.step === 'feature') return { key: 'dimordinate_feature' };
    if (s.step === 'text') return { key: 'dim_text' };
    return {
      key: 'dimordinate_end',
      options: [{ key: 'xdatum', short: 'X' }, { key: 'ydatum', short: 'Y' }, TEXT],
    };
  },
  anchor: (s) => s.feature,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    switch (s.step) {
      case 'feature':
        if (input.kind === 'enter') return done();
        if (input.kind !== 'point') return stay(s, 'point');
        return { state: { ...s, step: 'end', feature: input.p } };
      case 'text':
        if (input.kind === 'enter') return { state: { ...s, step: 'end', text: '' } };
        if (input.kind !== 'text') return stay(s, 'text');
        return { state: { ...s, step: 'end', text: input.text.trim() } };
      case 'end': {
        if (input.kind === 'enter') return done();
        if (input.kind === 'option') {
          if (input.key === 'text') return { state: { ...s, step: 'text' } };
          if (input.key === 'xdatum') return { state: { ...s, axis: 'x' } };
          if (input.key === 'ydatum') return { state: { ...s, axis: 'y' } };
          return stay(s, 'point');
        }
        if (input.kind !== 'point' || !s.feature) return stay(s, 'point');
        if (distance(s.feature, input.p) === 0) return stay(s, 'zeroLength');
        return done({
          ops: [
            {
              op: 'add',
              type: 'dimension',
              kind: 'ordinate',
              axis: s.axis || ordinateAxis(s.feature, input.p),
              pts: flat(ORDINATE_ORIGIN, s.feature, input.p),
              ...textOf(s.text),
            },
          ],
        });
      }
    }
  },
  preview: (s, cursor): Shape[] =>
    s.step === 'end' && s.feature ? [{ kind: 'line', a: s.feature, b: cursor }] : [],
};

export const DIM_IMPLS = {
  dimlinear: linearImpl,
  dimaligned: linearImpl,
  dimangular: angularImpl,
  dimradius: radialImpl,
  dimdiameter: radialImpl,
  dimordinate: ordinateImpl,
} as const;
