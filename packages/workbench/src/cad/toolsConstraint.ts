// The constraint tools as pure state machines (ADR-0085): one per type (GCCOINCIDENT, GCHORIZONTAL...,
// DCLINEAR for the distance, DCRADIUS, DCANGULAR). A tool collects what is picked (a click on an object, or
// a typed point that stands for the object there) and, for the dimensional ones, a value; the view finds
// the objects and the parts (an end, a centre, a segment: constraints.ts) and sends the addConstraint op.
import type { Pt } from './geometry';
import type { ConstraintType, Pick } from './constraints';
import { done, positive, stay } from './toolKit';
import type { Expect, Input, Prompt, Result, Shape, ToolImpl } from './tools';

/** The tool of each constraint type. */
export const CONSTRAINT_TOOLS = {
  conCoincident: 'coincident',
  conConcentric: 'concentric',
  conHorizontal: 'horizontal',
  conVertical: 'vertical',
  conParallel: 'parallel',
  conPerpendicular: 'perpendicular',
  conTangent: 'tangent',
  conEqual: 'equal',
  conFix: 'fix',
  conDistance: 'distance',
  conRadius: 'radius',
  conAngle: 'angle',
} as const satisfies Record<string, ConstraintType>;

export type ConstraintToolName = keyof typeof CONSTRAINT_TOOLS;

export const isConstraintTool = (n: string): n is ConstraintToolName => n in CONSTRAINT_TOOLS;

/** What the tool asks the view to do once it is over: find the objects, resolve the parts, add the constraint. */
export interface ConstrainRequest {
  type: ConstraintType;
  picks: Pick[];
  value?: number;
  reference?: boolean;
}

export type ConState = {
  tool: ConstraintToolName;
  step: 'pick' | 'value';
  picks: Pick[];
};

/** How many objects each type takes (distance: two, or one line when Enter ends the picks). */
const ARITY: Record<ConstraintType, number> = {
  coincident: 2,
  concentric: 2,
  horizontal: 1,
  vertical: 1,
  parallel: 2,
  perpendicular: 2,
  tangent: 2,
  equal: 2,
  fix: 1,
  distance: 2,
  radius: 1,
  angle: 2,
};

const DIMENSIONAL_TYPES: ReadonlySet<ConstraintType> = new Set(['distance', 'radius', 'angle']);

const typeOf = (s: ConState): ConstraintType => CONSTRAINT_TOOLS[s.tool];

function impl(): ToolImpl<ConState> {
  return {
    begin: (tool) => ({
      state: { tool: tool as ConstraintToolName, step: 'pick', picks: [] },
    }),
    expects: (s): Expect =>
      s.step === 'value' ? { number: true, text: true } : { object: true, pickPoint: true },
    prompt: (s): Prompt => {
      const type = typeOf(s);
      if (s.step === 'value')
        return {
          key: 'con_value_' + type,
          options: [{ key: 'reference', short: 'R' }],
        };
      return { key: s.picks.length ? 'con_' + type + '_2' : 'con_' + type };
    },
    anchor: (s): Pt | null => s.picks[s.picks.length - 1]?.p ?? null,
    feed(s, input: Input): Result {
      const type = typeOf(s);
      if (input.kind === 'cancel') return done();
      if (s.step === 'value') return feedValue(s, type, input);
      if (input.kind === 'enter') {
        // a distance of one line takes its length: Enter after the first pick
        if (type === 'distance' && s.picks.length === 1) return { state: { ...s, step: 'value' } };
        return done();
      }
      let pick: Pick;
      if (input.kind === 'object') pick = { id: input.id, p: input.p ?? { x: 0, y: 0 } };
      else if (input.kind === 'point') pick = { p: input.p };
      else return stay(s, 'object');
      const picks = [...s.picks, pick];
      if (picks.length < ARITY[type]) return { state: { ...s, picks } };
      if (DIMENSIONAL_TYPES.has(type)) return { state: { ...s, step: 'value', picks } };
      return done({ constrain: { type, picks } });
    },
    preview: (s): Shape[] => s.picks.map((p): Shape => ({ kind: 'mark', p: p.p })),
  };
}

function feedValue(s: ConState, type: ConstraintType, input: Input): Result {
  const request = (value?: number, reference?: boolean): Result =>
    done({
      constrain: {
        type,
        picks: s.picks,
        ...(value !== undefined ? { value } : {}),
        ...(reference ? { reference: true } : {}),
      },
    });
  if (input.kind === 'enter') return request();
  if (input.kind === 'option' && input.key === 'reference') return request(undefined, true);
  const n = input.kind === 'number' ? input.n : NaN;
  if (type === 'angle') {
    if (!Number.isFinite(n)) return stay(s, 'angle');
    return request(n);
  }
  if (!positive(n)) return stay(s, type === 'radius' ? 'radius' : 'distance');
  return request(n);
}

const one = impl();
export const CONSTRAINT_IMPLS = {
  conCoincident: one,
  conConcentric: one,
  conHorizontal: one,
  conVertical: one,
  conParallel: one,
  conPerpendicular: one,
  conTangent: one,
  conEqual: one,
  conFix: one,
  conDistance: one,
  conRadius: one,
  conAngle: one,
} as const;
