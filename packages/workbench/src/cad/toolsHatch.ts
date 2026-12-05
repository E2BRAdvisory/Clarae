// HATCH as a pure state machine (ADR-0078, M45; the "third wave" of apps/desktop/internal/office/cad/doc.go).
// The boundary is the closed area around a point the user clicks (the engine finds it among the curves of the
// drawing) or the closed objects of the selection. The pattern, its scale and its angle are not asked at the
// prompt: the panel of the tool sets them in the memory of the view, and each op reads them when it is made.
import { done, HATCH_DEFAULTS, stay } from './toolKit';
import type { Ctx, Expect, OpSpec, Prompt, Result, Shape, ToolImpl } from './tools';
import type { Pt } from './geometry';

export type HatchState = { tool: 'hatch'; step: 'pick' | 'objects' };

/** The add op of a hatch with the settings of the panel, for a point or for the closed objects. */
export function hatchOp(ctx: Ctx, where: { pt: Pt } | { ids: string[] }): OpSpec {
  const pattern = ctx.memory?.hatchPattern ?? HATCH_DEFAULTS.pattern;
  const solid = pattern === 'SOLID';
  return {
    op: 'add',
    type: 'hatch',
    ...('pt' in where ? { pts: [where.pt.x, where.pt.y] } : { ids: [...where.ids] }),
    pattern,
    // a solid fill has no lines to space or turn
    ...(solid
      ? {}
      : {
          patternScale: ctx.memory?.hatchScale ?? HATCH_DEFAULTS.scale,
          patternAngle: ctx.memory?.hatchAngle ?? HATCH_DEFAULTS.angle,
        }),
  };
}

const hatchImpl: ToolImpl<HatchState> = {
  begin: () => ({ state: { tool: 'hatch', step: 'pick' } }),
  expects: (s): Expect => (s.step === 'objects' ? { objects: true } : { point: true }),
  prompt: (s): Prompt =>
    s.step === 'objects'
      ? { key: 'hatch_objects' }
      : { key: 'hatch_pick', options: [{ key: 'objects', short: 'O' }] },
  anchor: () => null,
  feed(s, input, ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'objects') {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      // back to picking points, until Enter: the objects were used up
      return {
        state: { ...s, step: 'pick' },
        ops: [hatchOp(ctx, { ids: ctx.selection })],
        clearSelection: true,
      };
    }
    if (input.kind === 'enter') return done();
    if (input.kind === 'option' && input.key === 'objects')
      return { state: { ...s, step: 'objects' } };
    if (input.kind !== 'point') return stay(s, 'point');
    // one hatch per click, and the tool goes on: the rooms of a plan
    return { state: s, ops: [hatchOp(ctx, { pt: input.p })] };
  },
  preview: (s, cursor): Shape[] => (s.step === 'pick' ? [{ kind: 'mark', p: cursor }] : []),
};

export const HATCH_IMPLS = { hatch: hatchImpl } as const;
