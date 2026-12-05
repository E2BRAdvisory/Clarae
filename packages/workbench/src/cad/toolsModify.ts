// The editing tools of the second wave as pure state machines (ADR-0078, M44): TRIM, EXTEND, FILLET,
// CHAMFER, MIRROR, STRETCH, BREAK, JOIN and EXPLODE. The ops they build are those of cad.Op (see the
// "second wave" in apps/desktop/internal/office/cad/doc.go); the engine does the geometry, so a tool only
// gathers what the op needs and shows the rubber band. Same shape as the tools of tools.ts.
import type { Affine, Pt } from './geometry';
import { angleDeg } from './geometry';
import { done, nonNegative, stay } from './toolKit';
import type { Ctx, Expect, Memory, Prompt, Result, Shape, ToolImpl } from './tools';

export type TrimState = {
  tool: 'trim' | 'extend';
  step: 'edges' | 'pick';
  edges: string[];
  /** Edges taken as their whole line or circle (the Edge option). */
  extendEdges: boolean;
};

export type FilletState = {
  tool: 'fillet' | 'chamfer';
  step: 'first' | 'second' | 'radius' | 'd1' | 'd2';
  radius: number;
  d1: number;
  d2: number;
  noTrim: boolean;
  first: string;
  p1: Pt | null;
};

export type MirrorState = {
  tool: 'mirror';
  step: 'select' | 'axis1' | 'axis2' | 'delete';
  ids: string[];
  a: Pt | null;
  b: Pt | null;
};

export type StretchState = {
  tool: 'stretch';
  step: 'c1' | 'c2' | 'ids' | 'base' | 'dest';
  c1: Pt | null;
  c2: Pt | null;
  ids: string[];
  base: Pt | null;
};

export type BreakState = {
  tool: 'break';
  step: 'object' | 'second' | 'first';
  id: string;
  p1: Pt | null;
};

export type SelectOnlyState = { tool: 'join' | 'explode' };

export type ModifyState =
  TrimState | FilletState | MirrorState | StretchState | BreakState | SelectOnlyState;

const box = (a: Pt, b: Pt): Shape => ({
  kind: 'poly',
  pts: [a, { x: b.x, y: a.y }, b, { x: a.x, y: b.y }],
  closed: true,
});

/** The reflection across the line through a with the direction of b - a, as an affine map. */
export function reflection(a: Pt, b: Pt): Affine {
  const th = (angleDeg(a, b) * Math.PI) / 180;
  const c2 = Math.cos(2 * th);
  const s2 = Math.sin(2 * th);
  return {
    a: c2,
    b: s2,
    c: s2,
    d: -c2,
    e: a.x - (c2 * a.x + s2 * a.y),
    f: a.y - (s2 * a.x - c2 * a.y),
  };
}

// ---- TRIM and EXTEND ----

const trimImpl: ToolImpl<TrimState> = {
  begin: (tool) => ({
    state: {
      tool: tool === 'extend' ? 'extend' : 'trim',
      step: 'edges',
      edges: [],
      extendEdges: false,
    },
  }),
  expects: (s): Expect => (s.step === 'edges' ? { objects: true } : { object: true }),
  prompt: (s): Prompt =>
    s.step === 'edges'
      ? { key: s.tool + '_edges' }
      : {
          key: s.tool + '_pick',
          options: [{ key: 'edge', short: 'E' }],
          params: { edge: s.extendEdges ? 1 : 0 },
        },
  anchor: () => null,
  feed(s, input, ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'edges') {
      if (input.kind !== 'enter') return stay(s, 'select');
      // no edges selected: every other object is one
      return { state: { ...s, step: 'pick', edges: [...ctx.selection] }, clearSelection: true };
    }
    if (input.kind === 'enter') return done();
    if (input.kind === 'option' && input.key === 'edge')
      return { state: { ...s, extendEdges: !s.extendEdges } };
    if (input.kind !== 'object' || !input.p) return stay(s, 'object');
    return {
      // on to the next object, until Enter
      state: s,
      ops: [
        {
          op: s.tool,
          ids: [input.id],
          ...(s.edges.length ? { edges: s.edges } : {}),
          ...(s.extendEdges ? { extendEdges: true } : {}),
          picks: [input.p.x, input.p.y],
        },
      ],
    };
  },
  preview: () => [],
};

// ---- FILLET and CHAMFER ----

const filletImpl: ToolImpl<FilletState> = {
  begin: (tool, _sel, mem: Memory) => ({
    state: {
      tool: tool === 'chamfer' ? 'chamfer' : 'fillet',
      step: 'first',
      radius: mem.radius,
      d1: mem.chamfer1,
      d2: mem.chamfer2,
      noTrim: false,
      first: '',
      p1: null,
    },
  }),
  expects: (s): Expect => {
    if (s.step === 'radius' || s.step === 'd1' || s.step === 'd2') return { number: true };
    return { object: true };
  },
  prompt: (s): Prompt => {
    const params = { radius: s.radius, d1: s.d1, d2: s.d2, trim: s.noTrim ? 0 : 1 };
    if (s.step === 'first')
      return {
        key: s.tool + '_first',
        params,
        options: [
          s.tool === 'fillet' ? { key: 'radius', short: 'R' } : { key: 'distance', short: 'D' },
          { key: 'trim', short: 'T' },
        ],
      };
    return { key: s.tool + '_' + s.step, params };
  },
  anchor: () => null,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    if (input.kind === 'enter') return done();
    switch (s.step) {
      case 'first':
        if (input.kind === 'option') {
          if (input.key === 'trim') return { state: { ...s, noTrim: !s.noTrim } };
          if (input.key === 'radius') return { state: { ...s, step: 'radius' } };
          if (input.key === 'distance') return { state: { ...s, step: 'd1' } };
        }
        if (input.kind !== 'object' || !input.p) return stay(s, 'object');
        return { state: { ...s, step: 'second', first: input.id, p1: input.p } };
      case 'radius':
        if (input.kind !== 'number' || !nonNegative(input.n)) return stay(s, 'distanceZero');
        return { state: { ...s, step: 'first', radius: input.n }, remember: { radius: input.n } };
      case 'd1':
        if (input.kind !== 'number' || !nonNegative(input.n)) return stay(s, 'distanceZero');
        return { state: { ...s, step: 'd2', d1: input.n } };
      case 'd2':
        if (input.kind !== 'number' || !nonNegative(input.n)) return stay(s, 'distanceZero');
        return {
          state: { ...s, step: 'first', d2: input.n },
          remember: { chamfer1: s.d1, chamfer2: input.n },
        };
      case 'second': {
        if (input.kind !== 'object' || !input.p || !s.p1) return stay(s, 'object');
        if (input.id === s.first) return stay(s, 'sameObject');
        const picks = [s.p1.x, s.p1.y, input.p.x, input.p.y];
        return done({
          ops: [
            s.tool === 'fillet'
              ? {
                  op: 'fillet',
                  ids: [s.first, input.id],
                  radius: s.radius,
                  picks,
                  ...(s.noTrim ? { noTrim: true } : {}),
                }
              : {
                  op: 'chamfer',
                  ids: [s.first, input.id],
                  distance: s.d1,
                  distance2: s.d2,
                  picks,
                  ...(s.noTrim ? { noTrim: true } : {}),
                },
          ],
        });
      }
    }
  },
  preview: () => [],
};

// ---- MIRROR ----

const mirrorImpl: ToolImpl<MirrorState> = {
  begin: (_tool, sel) => ({
    state: {
      tool: 'mirror',
      step: sel.length ? 'axis1' : 'select',
      ids: [...sel],
      a: null,
      b: null,
    },
  }),
  expects: (s): Expect => (s.step === 'select' ? { objects: true } : { point: true }),
  prompt: (s): Prompt =>
    s.step === 'delete'
      ? {
          key: 'mirror_delete',
          options: [
            { key: 'yes', short: 'Y' },
            { key: 'no', short: 'N' },
          ],
        }
      : { key: 'mirror_' + s.step },
  anchor: (s) => (s.step === 'axis2' ? s.a : null),
  feed(s, input, ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'select') {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return { state: { ...s, step: 'axis1', ids: [...ctx.selection] } };
    }
    if (s.step === 'delete') {
      const yes = input.kind === 'option' && input.key === 'yes';
      if (input.kind !== 'enter' && input.kind !== 'option') return stay(s, 'yesNo');
      if (!s.a || !s.b) return done();
      return done({
        ops: [
          {
            op: 'mirror',
            ids: s.ids,
            pts: [s.a.x, s.a.y, s.b.x, s.b.y],
            ...(yes ? { deleteSource: true } : {}),
          },
        ],
      });
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    if (s.step === 'axis1') return { state: { ...s, step: 'axis2', a: input.p } };
    if (!s.a || (input.p.x === s.a.x && input.p.y === s.a.y)) return stay(s, 'zeroLength');
    return { state: { ...s, step: 'delete', b: input.p } };
  },
  preview(s, cursor): Shape[] {
    const a = s.a;
    if (!a) return [];
    const b = s.step === 'delete' ? s.b : cursor;
    if (!b || (a.x === b.x && a.y === b.y)) return [];
    return [
      { kind: 'line', a, b },
      { kind: 'ghost', ids: s.ids, m: reflection(a, b) },
    ];
  },
};

// ---- STRETCH ----

const stretchImpl: ToolImpl<StretchState> = {
  begin: () => ({
    state: { tool: 'stretch', step: 'c1', c1: null, c2: null, ids: [], base: null },
  }),
  expects: (s): Expect => (s.step === 'ids' ? {} : { point: true }),
  prompt: (s): Prompt => ({ key: 'stretch_' + s.step }),
  anchor: (s) => (s.step === 'c2' ? s.c1 : s.step === 'dest' ? s.base : null),
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'ids') {
      if (input.kind !== 'ids') return stay(s, 'wait');
      // what the crossing window caught: nothing is an error, the window can be drawn again
      if (!input.ids.length)
        return { state: { ...s, step: 'c1', c1: null, c2: null }, error: 'nothingFound' };
      return { state: { ...s, step: 'base', ids: input.ids } };
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    switch (s.step) {
      case 'c1':
        return { state: { ...s, step: 'c2', c1: input.p } };
      case 'c2': {
        if (!s.c1) return done();
        if (input.p.x === s.c1.x || input.p.y === s.c1.y) return stay(s, 'flatRect');
        return { state: { ...s, step: 'ids', c2: input.p }, crossing: { a: s.c1, b: input.p } };
      }
      case 'base':
        return { state: { ...s, step: 'dest', base: input.p } };
      case 'dest': {
        if (!s.c1 || !s.c2 || !s.base) return done();
        return done({
          ops: [
            {
              op: 'stretch',
              ids: s.ids,
              pts: [
                Math.min(s.c1.x, s.c2.x),
                Math.min(s.c1.y, s.c2.y),
                Math.max(s.c1.x, s.c2.x),
                Math.max(s.c1.y, s.c2.y),
              ],
              dx: input.p.x - s.base.x,
              dy: input.p.y - s.base.y,
            },
          ],
        });
      }
      default:
        return stay(s, 'point');
    }
  },
  preview(s, cursor): Shape[] {
    if (s.step === 'c2' && s.c1) return [box(s.c1, cursor)];
    if (s.step === 'dest' && s.base) return [{ kind: 'line', a: s.base, b: cursor }];
    return [];
  },
};

// ---- BREAK ----

const breakImpl: ToolImpl<BreakState> = {
  begin: () => ({ state: { tool: 'break', step: 'object', id: '', p1: null } }),
  expects: (s): Expect => (s.step === 'object' ? { object: true } : { point: true }),
  prompt: (s): Prompt =>
    s.step === 'second'
      ? {
          key: 'break_second',
          options: [
            { key: 'first', short: 'F' },
            { key: 'atPoint', short: '@' },
          ],
        }
      : { key: 'break_' + s.step },
  anchor: (s) => (s.step === 'second' ? s.p1 : null),
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (s.step === 'object') {
      if (input.kind !== 'object' || !input.p) return stay(s, 'object');
      return { state: { ...s, step: 'second', id: input.id, p1: input.p } };
    }
    if (input.kind === 'option' && input.key === 'first') return { state: { ...s, step: 'first' } };
    if (s.step === 'first') {
      if (input.kind !== 'point') return stay(s, 'point');
      return { state: { ...s, step: 'second', p1: input.p } };
    }
    if (!s.p1) return done();
    if (input.kind === 'option' && input.key === 'atPoint')
      return done({ ops: [{ op: 'break', ids: [s.id], pts: [s.p1.x, s.p1.y] }] });
    if (input.kind !== 'point') return stay(s, 'point');
    return done({
      ops: [{ op: 'break', ids: [s.id], pts: [s.p1.x, s.p1.y, input.p.x, input.p.y] }],
    });
  },
  preview(s, cursor): Shape[] {
    if (!s.p1) return [];
    return s.step === 'second'
      ? [
          { kind: 'mark', p: s.p1 },
          { kind: 'line', a: s.p1, b: cursor },
        ]
      : [];
  },
};

// ---- JOIN and EXPLODE: select, then Enter (a selection made first goes straight on) ----

const selectOnly = (tool: 'join' | 'explode'): ToolImpl<SelectOnlyState> => ({
  begin(_tool, sel) {
    if (tool === 'explode' && sel.length) return done({ ops: [{ op: 'explode', ids: [...sel] }] });
    if (tool === 'join' && sel.length >= 2) return done({ ops: [{ op: 'join', ids: [...sel] }] });
    return { state: { tool } };
  },
  expects: (): Expect => ({ objects: true }),
  prompt: (): Prompt => ({ key: 'select' }),
  anchor: () => null,
  feed(s, input, ctx: Ctx): Result {
    if (input.kind === 'cancel') return done();
    if (input.kind !== 'enter') return stay(s, 'select');
    if (!ctx.selection.length) return stay(s, 'nothingSelected');
    if (tool === 'join' && ctx.selection.length < 2) return stay(s, 'joinTwo');
    return done({ ops: [{ op: tool, ids: [...ctx.selection] }] });
  },
  preview: () => [],
});

export const MODIFY_IMPLS = {
  trim: trimImpl,
  extend: trimImpl,
  fillet: filletImpl,
  chamfer: filletImpl,
  mirror: mirrorImpl,
  stretch: stretchImpl,
  break: breakImpl,
  join: selectOnly('join'),
  explode: selectOnly('explode'),
} as const;
