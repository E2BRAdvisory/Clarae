// The measuring tools as pure state machines (ADR-0078, M44): DIST, AREA, LIST and ID. They only gather
// points or objects; the numbers come from CadAPI.Measure, which the view asks and prints on the command
// line (Result.measure).
import type { Pt } from './geometry';
import { done, stay } from './toolKit';
import type { Ctx, Expect, Prompt, Result, Shape, ToolImpl } from './tools';

export type DistState = { tool: 'dist'; a: Pt | null };
export type IdState = { tool: 'id' };
export type AreaState = { tool: 'area'; step: 'points' | 'objects'; pts: Pt[] };
export type ListState = { tool: 'list' };
export type MeasureState = DistState | IdState | AreaState | ListState;

const flat = (pts: Pt[]): number[] => pts.flatMap((p) => [p.x, p.y]);

const distImpl: ToolImpl<DistState> = {
  begin: () => ({ state: { tool: 'dist', a: null } }),
  expects: () => ({ point: true }),
  prompt: (s): Prompt => ({ key: s.a ? 'dist_second' : 'dist_first' }),
  anchor: (s) => s.a,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    if (!s.a) return { state: { tool: 'dist', a: input.p } };
    return done({ measure: { kind: 'dist', pts: flat([s.a, input.p]) } });
  },
  preview: (s, cursor): Shape[] => (s.a ? [{ kind: 'line', a: s.a, b: cursor }] : []),
};

const idImpl: ToolImpl<IdState> = {
  begin: () => ({ state: { tool: 'id' } }),
  expects: () => ({ point: true }),
  prompt: () => ({ key: 'id' }),
  anchor: () => null,
  feed(s, input): Result {
    if (input.kind === 'cancel' || input.kind === 'enter') return done();
    if (input.kind !== 'point') return stay(s, 'point');
    // ID goes on until Enter: each point is answered on the line
    return { state: s, measure: { kind: 'id', pts: [input.p.x, input.p.y] } };
  },
  preview: () => [],
};

const areaImpl: ToolImpl<AreaState> = {
  begin: () => ({ state: { tool: 'area', step: 'points', pts: [] } }),
  expects: (s): Expect => (s.step === 'points' ? { point: true } : { objects: true }),
  prompt: (s): Prompt =>
    s.step === 'objects'
      ? { key: 'area_objects' }
      : {
          key: s.pts.length ? 'area_next' : 'area_first',
          options: [{ key: 'object', short: 'O' }],
        },
  anchor: (s) => s.pts[s.pts.length - 1] ?? null,
  feed(s, input, ctx: Ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'objects') {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return done({ measure: { kind: 'area', ids: [...ctx.selection] } });
    }
    if (input.kind === 'option' && input.key === 'object')
      return { state: { ...s, step: 'objects' } };
    if (input.kind === 'point') return { state: { ...s, pts: [...s.pts, input.p] } };
    if (input.kind !== 'enter') return stay(s, 'point');
    if (s.pts.length < 3) return s.pts.length ? stay(s, 'areaTooShort') : done();
    return done({ measure: { kind: 'area', pts: flat(s.pts) } });
  },
  preview: (s, cursor): Shape[] =>
    s.step === 'points' && s.pts.length
      ? [{ kind: 'poly', pts: [...s.pts, cursor], closed: true }]
      : [],
};

const listImpl: ToolImpl<ListState> = {
  begin(_tool, sel) {
    if (sel.length) return done({ measure: { kind: 'list', ids: [...sel] } });
    return { state: { tool: 'list' } };
  },
  expects: () => ({ objects: true }),
  prompt: () => ({ key: 'select' }),
  anchor: () => null,
  feed(s, input, ctx: Ctx): Result {
    if (input.kind === 'cancel') return done();
    if (input.kind !== 'enter') return stay(s, 'select');
    if (!ctx.selection.length) return stay(s, 'nothingSelected');
    return done({ measure: { kind: 'list', ids: [...ctx.selection] } });
  },
  preview: () => [],
};

export const MEASURE_IMPLS = {
  dist: distImpl,
  id: idImpl,
  area: areaImpl,
  list: listImpl,
} as const;
