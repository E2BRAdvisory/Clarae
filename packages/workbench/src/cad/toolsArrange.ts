// The arrays (ARRAYRECT, ARRAYPOLAR), DRAWORDER and MATCHPROP as pure state machines (ADR-0078, M45). The arrays
// are copies (the engine does not keep them associative); DRAWORDER takes the objects to the front or the back, or
// right above or under another one; MATCHPROP copies the layer, color, linetype and lineweight of one object
// onto others, from what the engine described (Result.describe, then Input props).
import type { Pt } from './geometry';
import { rotationAbout } from './geometry';
import { done, MAX_ARRAY_ITEMS, stay, wholeCount } from './toolKit';
import type { Ctx, Expect, Memory, Prompt, PromptOption, Result, Shape, ToolImpl } from './tools';

export type ArrayToolState = {
  tool: 'arrayrect' | 'arraypolar';
  step: 'select' | 'rows' | 'cols' | 'rowGap' | 'colGap' | 'center' | 'count' | 'angle';
  ids: string[];
  rows: number;
  cols: number;
  /** Between the rows (dy) and between the columns (dx). */
  rowGap: number;
  colGap: number;
  center: Pt | null;
  count: number;
  angle: number;
  rotate: boolean;
};

export type DrawOrderState = {
  tool: 'draworder';
  step: 'select' | 'mode' | 'ref';
  ids: string[];
  mode: 'above' | 'below';
};

export type MatchState = {
  tool: 'matchprop';
  step: 'source' | 'loading' | 'dest';
  props: Record<string, unknown> | null;
};

export type ArrangeState = ArrayToolState | DrawOrderState | MatchState;

/** The angle between two items of a polar array: a full turn is shared by all the items, less than that by the gaps. */
export const polarStep = (count: number, angle: number): number =>
  Math.abs(angle) >= 360 ? angle / count : angle / Math.max(1, count - 1);

const GHOSTS = 60;

// ---- arrays ----

const arrayFrom = (tool: ArrayToolState['tool'], ids: string[], mem: Memory): ArrayToolState => ({
  tool,
  step: ids.length ? (tool === 'arrayrect' ? 'rows' : 'center') : 'select',
  ids: [...ids],
  rows: mem.arrayRows,
  cols: mem.arrayCols,
  rowGap: mem.arrayRowGap,
  colGap: mem.arrayColGap,
  center: null,
  count: mem.arrayCount,
  angle: mem.arrayAngle,
  rotate: mem.arrayRotate,
});

const arrayImpl: ToolImpl<ArrayToolState> = {
  begin: (tool, sel, mem) => ({
    state: arrayFrom(tool === 'arraypolar' ? 'arraypolar' : 'arrayrect', sel, mem),
  }),
  expects(s): Expect {
    if (s.step === 'select') return { objects: true };
    return s.step === 'center' ? { point: true } : { number: true };
  },
  prompt(s): Prompt {
    switch (s.step) {
      case 'select':
        return {
          key: 'select',
          options: [
            s.tool === 'arrayrect'
              ? { key: 'polar', short: 'P' }
              : { key: 'rectangular', short: 'R' },
          ],
        };
      case 'angle': {
        const options: PromptOption[] = [{ key: 'rotateItems', short: 'R' }];
        return {
          key: s.rotate ? 'array_angle_on' : 'array_angle_off',
          options,
          params: { angle: s.angle },
        };
      }
      case 'rows':
        return { key: 'array_rows', params: { n: s.rows } };
      case 'cols':
        return { key: 'array_cols', params: { n: s.cols } };
      case 'rowGap':
        return { key: 'array_rowGap', params: { n: s.rowGap } };
      case 'colGap':
        return { key: 'array_colGap', params: { n: s.colGap } };
      case 'count':
        return { key: 'array_count', params: { n: s.count } };
      default:
        return { key: 'array_center' };
    }
  },
  anchor: () => null,
  feed(s, input, ctx: Ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'select') {
      if (input.kind === 'option') {
        if (input.key === 'polar') return { state: { ...s, tool: 'arraypolar' } };
        if (input.key === 'rectangular') return { state: { ...s, tool: 'arrayrect' } };
      }
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return {
        state: { ...s, ids: [...ctx.selection], step: s.tool === 'arrayrect' ? 'rows' : 'center' },
      };
    }
    // the numbers: a typed one, or Enter for the one shown in the prompt
    const typed = input.kind === 'number' ? input.n : input.kind === 'enter' ? undefined : NaN;
    if (s.step === 'center') {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'point') return stay(s, 'point');
      return { state: { ...s, step: 'count', center: input.p } };
    }
    if (s.step === 'angle' && input.kind === 'option' && input.key === 'rotateItems')
      return { state: { ...s, rotate: !s.rotate } };
    if (typed !== undefined && !Number.isFinite(typed)) return stay(s, 'number');
    switch (s.step) {
      case 'rows': {
        const rows = typed === undefined ? s.rows : wholeCount(typed);
        return rows === null ? stay(s, 'count') : { state: { ...s, step: 'cols', rows } };
      }
      case 'cols': {
        const cols = typed === undefined ? s.cols : wholeCount(typed);
        if (cols === null) return stay(s, 'count');
        if (s.rows * cols < 2) return stay(s, 'arrayOne');
        if (s.rows * cols > MAX_ARRAY_ITEMS) return stay(s, 'arrayTooLarge');
        return { state: { ...s, step: 'rowGap', cols } };
      }
      case 'rowGap':
        return { state: { ...s, step: 'colGap', rowGap: typed ?? s.rowGap } };
      case 'colGap': {
        const colGap = typed ?? s.colGap;
        return done({
          ops: [
            {
              op: 'array',
              kind: 'rect',
              ids: s.ids,
              rows: s.rows,
              cols: s.cols,
              dx: colGap,
              dy: s.rowGap,
            },
          ],
          remember: {
            arrayRows: s.rows,
            arrayCols: s.cols,
            arrayRowGap: s.rowGap,
            arrayColGap: colGap,
          },
        });
      }
      case 'count': {
        const count = typed === undefined ? s.count : wholeCount(typed);
        if (count === null || count < 2) return stay(s, 'arrayOne');
        if (count > MAX_ARRAY_ITEMS) return stay(s, 'arrayTooLarge');
        return { state: { ...s, step: 'angle', count } };
      }
      case 'angle': {
        const angle = typed ?? s.angle;
        if (angle === 0) return stay(s, 'angle');
        if (!s.center) return done();
        return done({
          ops: [
            {
              op: 'array',
              kind: 'polar',
              ids: s.ids,
              count: s.count,
              baseX: s.center.x,
              baseY: s.center.y,
              angle,
              rotateItems: s.rotate,
            },
          ],
          remember: { arrayCount: s.count, arrayAngle: angle, arrayRotate: s.rotate },
        });
      }
    }
  },
  preview(s): Shape[] {
    // the ghosts of a polar array that turns its items: where each one lands (the others keep their direction
    // and move with the selection, which the view does not know here: no guide for them)
    if (s.tool !== 'arraypolar' || s.step !== 'angle' || !s.center || !s.rotate) return [];
    const step = polarStep(s.count, s.angle);
    const out: Shape[] = [];
    for (let i = 1; i < Math.min(s.count, GHOSTS); i++)
      out.push({ kind: 'ghost', ids: s.ids, m: rotationAbout(step * i, s.center) });
    return out;
  },
};

// ---- DRAWORDER ----

const ORDER_OPTIONS: PromptOption[] = [
  { key: 'front', short: 'F' },
  { key: 'back', short: 'B' },
  { key: 'above', short: 'A' },
  { key: 'below', short: 'U' },
];

const orderImpl: ToolImpl<DrawOrderState> = {
  begin: (_tool, sel) => ({
    state: {
      tool: 'draworder',
      step: sel.length ? 'mode' : 'select',
      ids: [...sel],
      mode: 'above',
    },
  }),
  expects: (s): Expect =>
    s.step === 'select' ? { objects: true } : s.step === 'ref' ? { object: true } : { text: true },
  prompt: (s): Prompt =>
    s.step === 'select'
      ? { key: 'select' }
      : s.step === 'ref'
        ? { key: 'draworder_ref_' + s.mode }
        : { key: 'draworder_mode', options: ORDER_OPTIONS },
  anchor: () => null,
  feed(s, input, ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'select') {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return { state: { ...s, step: 'mode', ids: [...ctx.selection] } };
    }
    if (s.step === 'mode') {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'option') return stay(s, 'drawOrderMode');
      if (input.key === 'front' || input.key === 'back')
        return done({ ops: [{ op: 'drawOrder', ids: s.ids, mode: input.key }] });
      if (input.key === 'above' || input.key === 'below')
        return { state: { ...s, step: 'ref', mode: input.key } };
      return stay(s, 'drawOrderMode');
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'object') return stay(s, 'object');
    if (s.ids.includes(input.id)) return stay(s, 'sameObject');
    return done({ ops: [{ op: 'drawOrder', ids: s.ids, mode: s.mode, ref: input.id }] });
  },
  preview: () => [],
};

// ---- MATCHPROP ----

/** The properties of an object that MATCHPROP copies, as the Props of the setProps op. */
export function matchProps(i: {
  layer: string;
  color: number;
  trueColor: number;
  linetype: string;
  lineweight: number;
}): Record<string, unknown> {
  return {
    layer: i.layer,
    color: i.color,
    trueColor: i.trueColor,
    linetype: i.linetype,
    lineweight: i.lineweight,
  };
}

const matchImpl: ToolImpl<MatchState> = {
  begin: () => ({ state: { tool: 'matchprop', step: 'source', props: null } }),
  expects: (s): Expect => (s.step === 'loading' ? {} : { object: true }),
  prompt: (s): Prompt => ({ key: s.step === 'dest' ? 'matchprop_dest' : 'matchprop_source' }),
  anchor: () => null,
  feed(s, input): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'source') {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'object') return stay(s, 'object');
      return { state: { ...s, step: 'loading' }, describe: input.id };
    }
    if (s.step === 'loading') {
      if (input.kind === 'props') return { state: { ...s, step: 'dest', props: input.props } };
      return stay(s, 'wait');
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'object' || !s.props) return stay(s, 'object');
    // object after object, until Enter: the properties are applied to each click
    return { state: s, ops: [{ op: 'setProps', ids: [input.id], props: s.props }] };
  },
  preview: () => [],
};

export const ARRANGE_IMPLS = {
  arrayrect: arrayImpl,
  arraypolar: arrayImpl,
  draworder: orderImpl,
  matchprop: matchImpl,
} as const;
