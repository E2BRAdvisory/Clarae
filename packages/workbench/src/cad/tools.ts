// The drawing tools as small state machines (ADR-0078). A tool never touches the engine or the DOM:
// it is fed points, numbers, texts and picked objects, and answers with its next state, the prompt
// to show, a rubber-band preview in drawing units and, when it is done, the ops for Apply. The view
// runs them and draws the preview without any IPC. Pure, so it is all tested without a canvas.
//
// Left out because the engine has no op for them: STRETCH, TRIM, EXTEND, FILLET, MIRROR, HATCH and
// the dimensions. Only what cad.Op can express is here.
import type { Affine, Pt } from './geometry';
import { angleDeg, distance, rotationAbout, scaleAbout, translation } from './geometry';

export type ToolName =
  | 'line'
  | 'pline'
  | 'circle'
  | 'arc'
  | 'rect'
  | 'text'
  | 'move'
  | 'copy'
  | 'rotate'
  | 'scale'
  | 'erase'
  | 'offset'
  | 'zoom';

/** Commands that run at once, with no steps. */
export type CommandAction = 'undo' | 'redo' | 'zoomExtents';

/** The ops of cad.Op that the tools produce (plain objects: the binding takes JSON). */
export interface OpSpec {
  op: 'add' | 'move' | 'copy' | 'rotate' | 'scale' | 'erase' | 'offset';
  type?: 'line' | 'polyline' | 'circle' | 'arc' | 'rect' | 'text';
  pts?: number[];
  closed?: boolean;
  text?: string;
  height?: number;
  rotation?: number;
  ids?: string[];
  dx?: number;
  dy?: number;
  baseX?: number;
  baseY?: number;
  angle?: number;
  factor?: number;
  distance?: number;
  thruX?: number;
  thruY?: number;
}

/** What the next click or the next typed text means to the active tool. */
export interface Expect {
  /** A point (a click, "x,y", "@dx,dy", "d<a"). */
  point?: boolean;
  /** A plain number (a distance, an angle, a factor). */
  number?: boolean;
  /** Free text: option letters or the content of a TEXT. */
  text?: boolean;
  /** A set of objects: clicks and boxes add to the selection, Enter confirms it. */
  objects?: boolean;
  /** One object: a click picks it. */
  object?: boolean;
}

export type Input =
  | { kind: 'point'; p: Pt }
  | { kind: 'number'; n: number }
  | { kind: 'text'; text: string }
  | { kind: 'object'; id: string }
  | { kind: 'enter' }
  | { kind: 'cancel' };

/** Translated by the view as office.cad.prompt.<key>. */
export interface Prompt {
  key: string;
  params?: Record<string, string | number>;
}

/** The rubber band, in drawing units. Angles are degrees, counter-clockwise. */
export type Shape =
  | { kind: 'line'; a: Pt; b: Pt }
  | { kind: 'poly'; pts: Pt[]; closed?: boolean }
  | { kind: 'circle'; c: Pt; r: number }
  | { kind: 'arc'; c: Pt; r: number; a0: number; a1: number }
  | { kind: 'ghost'; ids: string[]; m: Affine }
  | { kind: 'mark'; p: Pt };

export type ToolState =
  | { tool: 'line'; last: Pt | null }
  | { tool: 'pline'; pts: Pt[] }
  | { tool: 'circle'; center: Pt | null }
  | { tool: 'arc'; center: Pt | null; r: number; a0: number; start: boolean }
  | { tool: 'rect'; corner: Pt | null }
  | {
      tool: 'text';
      step: 'at' | 'height' | 'rotation' | 'content';
      at: Pt | null;
      height: number;
      rotation: number;
    }
  | { tool: 'move' | 'copy'; step: 'select' | 'base' | 'dest'; ids: string[]; base: Pt | null }
  | { tool: 'rotate'; step: 'select' | 'base' | 'angle'; ids: string[]; base: Pt | null }
  | { tool: 'scale'; step: 'select' | 'base' | 'factor'; ids: string[]; base: Pt | null }
  | { tool: 'erase' }
  | { tool: 'offset'; step: 'distance' | 'object' | 'side'; distance: number; id: string }
  | { tool: 'zoom' };

export interface Result {
  /** The tool after the input; null when it is over. */
  state: ToolState | null;
  /** Ops to apply as one undoable step. */
  ops?: OpSpec[];
  /** A command to run once the tool is over. */
  action?: CommandAction;
  /** office.cad.error.<key>: the input was not accepted and the tool stays as it was. */
  error?: string;
}

export interface Ctx {
  /** The ids selected in the view. */
  selection: string[];
}

export const DEFAULT_TEXT_HEIGHT = 2.5;

const stay = (state: ToolState, error: string): Result => ({ state, error });
const done = (ops?: OpSpec[], action?: CommandAction): Result => ({
  state: null,
  ...(ops ? { ops } : {}),
  ...(action ? { action } : {}),
});

/** Starts a tool. With a selection already made, the tools that need one skip asking for it. */
export function begin(tool: ToolName, selection: string[]): Result {
  const ids = [...selection];
  const selecting = (
    t: 'move' | 'copy' | 'rotate' | 'scale',
  ): Extract<ToolState, { ids: string[] }> => ({
    tool: t,
    step: ids.length ? 'base' : 'select',
    ids,
    base: null,
  });
  switch (tool) {
    case 'line':
      return { state: { tool, last: null } };
    case 'pline':
      return { state: { tool, pts: [] } };
    case 'circle':
      return { state: { tool, center: null } };
    case 'arc':
      return { state: { tool, center: null, r: 0, a0: 0, start: false } };
    case 'rect':
      return { state: { tool, corner: null } };
    case 'text':
      return { state: { tool, step: 'at', at: null, height: DEFAULT_TEXT_HEIGHT, rotation: 0 } };
    case 'move':
    case 'copy':
    case 'rotate':
    case 'scale':
      return { state: selecting(tool) };
    case 'erase':
      return ids.length ? done([{ op: 'erase', ids }]) : { state: { tool } };
    case 'offset':
      return { state: { tool, step: 'distance', distance: 0, id: '' } };
    case 'zoom':
      return { state: { tool } };
  }
}

/** What the tool waits for. */
export function expects(s: ToolState): Expect {
  switch (s.tool) {
    case 'line':
    case 'rect':
      return { point: true };
    case 'pline':
      return { point: true, text: true };
    case 'circle':
      return s.center ? { point: true, number: true } : { point: true };
    case 'arc':
      if (!s.center) return { point: true };
      return { point: true, number: true };
    case 'text':
      switch (s.step) {
        case 'at':
          return { point: true };
        case 'height':
        case 'rotation':
          return { point: true, number: true };
        case 'content':
          return { text: true };
      }
      return {};
    case 'move':
    case 'copy':
    case 'rotate':
    case 'scale':
      if (s.step === 'select') return { objects: true };
      if (s.step === 'base') return { point: true };
      return s.tool === 'move' || s.tool === 'copy'
        ? { point: true }
        : { point: true, number: true };
    case 'erase':
      return { objects: true };
    case 'offset':
      if (s.step === 'distance') return { number: true };
      return s.step === 'object' ? { object: true } : { point: true };
    case 'zoom':
      return { text: true };
  }
}

/** The prompt of the current step. */
export function promptOf(s: ToolState): Prompt {
  switch (s.tool) {
    case 'line':
      return { key: s.last ? 'lineNext' : 'lineFirst' };
    case 'pline':
      return { key: s.pts.length ? 'plineNext' : 'plineFirst' };
    case 'circle':
      return { key: s.center ? 'circleRadius' : 'circleCenter' };
    case 'arc':
      if (!s.center) return { key: 'arcCenter' };
      return { key: s.start ? 'arcEnd' : 'arcStart' };
    case 'rect':
      return { key: s.corner ? 'rectOther' : 'rectFirst' };
    case 'text':
      return { key: `text_${s.step}`, params: { height: s.height } };
    case 'move':
    case 'copy':
    case 'rotate':
    case 'scale':
      if (s.step === 'select') return { key: 'select' };
      if (s.step === 'base') return { key: 'base' };
      return { key: `${s.tool}_${s.step}` };
    case 'erase':
      return { key: 'select' };
    case 'offset':
      return { key: `offset_${s.step}`, params: { distance: s.distance } };
    case 'zoom':
      return { key: 'zoom' };
  }
}

/** The last point the tool holds: the origin of "@dx,dy", of ortho and of the rubber band. */
export function anchorOf(s: ToolState): Pt | null {
  switch (s.tool) {
    case 'line':
      return s.last;
    case 'pline':
      return s.pts[s.pts.length - 1] ?? null;
    case 'circle':
    case 'arc':
      return s.center;
    case 'rect':
      return s.corner;
    case 'text':
      return s.step === 'at' ? null : s.at;
    case 'move':
    case 'copy':
    case 'rotate':
    case 'scale':
      return s.step === 'select' ? null : s.base;
    default:
      return null;
  }
}

const positive = (n: number): boolean => Number.isFinite(n) && n > 0;
const norm360 = (a: number): number => ((a % 360) + 360) % 360;

/** Feeds the tool one input. */
export function feed(s: ToolState, input: Input, ctx: Ctx): Result {
  if (input.kind === 'cancel') return done();
  switch (s.tool) {
    case 'line': {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'point') return stay(s, 'point');
      if (!s.last) return { state: { tool: 'line', last: input.p } };
      if (distance(s.last, input.p) === 0) return stay(s, 'zeroLength');
      return {
        // one op per segment, so UNDO takes back the last one, and the chain goes on
        state: { tool: 'line', last: input.p },
        ops: [{ op: 'add', type: 'line', pts: [s.last.x, s.last.y, input.p.x, input.p.y] }],
      };
    }
    case 'pline': {
      if (input.kind === 'point') {
        const prev = s.pts[s.pts.length - 1];
        if (prev && distance(prev, input.p) === 0) return stay(s, 'zeroLength');
        return { state: { tool: 'pline', pts: [...s.pts, input.p] } };
      }
      const close = input.kind === 'text' && input.text.trim().toLowerCase().startsWith('c');
      if (input.kind === 'enter' || close) {
        if (s.pts.length < 2) return close ? stay(s, 'plineTooShort') : done();
        return done([
          {
            op: 'add',
            type: 'polyline',
            pts: s.pts.flatMap((p) => [p.x, p.y]),
            ...(close && s.pts.length > 2 ? { closed: true } : {}),
          },
        ]);
      }
      return stay(s, 'point');
    }
    case 'circle': {
      if (!s.center) {
        if (input.kind !== 'point') return input.kind === 'enter' ? done() : stay(s, 'point');
        return { state: { tool: 'circle', center: input.p } };
      }
      const r =
        input.kind === 'point'
          ? distance(s.center, input.p)
          : input.kind === 'number'
            ? input.n
            : NaN;
      if (input.kind === 'enter') return done();
      if (!positive(r)) return stay(s, 'radius');
      return done([{ op: 'add', type: 'circle', pts: [s.center.x, s.center.y, r] }]);
    }
    case 'arc': {
      if (!s.center) {
        if (input.kind !== 'point') return input.kind === 'enter' ? done() : stay(s, 'point');
        return { state: { tool: 'arc', center: input.p, r: 0, a0: 0, start: false } };
      }
      if (input.kind === 'enter') return done();
      if (!s.start) {
        const r =
          input.kind === 'point'
            ? distance(s.center, input.p)
            : input.kind === 'number'
              ? input.n
              : NaN;
        if (!positive(r)) return stay(s, 'radius');
        const a0 = input.kind === 'point' ? norm360(angleDeg(s.center, input.p)) : 0;
        return { state: { ...s, r, a0, start: true } };
      }
      const a1 =
        input.kind === 'point'
          ? norm360(angleDeg(s.center, input.p))
          : input.kind === 'number'
            ? norm360(input.n)
            : NaN;
      if (!Number.isFinite(a1)) return stay(s, 'angle');
      if (a1 === s.a0) return stay(s, 'zeroSweep');
      return done([{ op: 'add', type: 'arc', pts: [s.center.x, s.center.y, s.r, s.a0, a1] }]);
    }
    case 'rect': {
      if (input.kind === 'enter') return done();
      if (input.kind !== 'point') return stay(s, 'point');
      if (!s.corner) return { state: { tool: 'rect', corner: input.p } };
      if (input.p.x === s.corner.x || input.p.y === s.corner.y) return stay(s, 'flatRect');
      return done([
        { op: 'add', type: 'rect', pts: [s.corner.x, s.corner.y, input.p.x, input.p.y] },
      ]);
    }
    case 'text': {
      switch (s.step) {
        case 'at':
          if (input.kind === 'enter') return done();
          if (input.kind !== 'point') return stay(s, 'point');
          return { state: { ...s, step: 'height', at: input.p } };
        case 'height': {
          if (input.kind === 'enter') return { state: { ...s, step: 'rotation' } };
          const h =
            input.kind === 'number'
              ? input.n
              : input.kind === 'point' && s.at
                ? distance(s.at, input.p)
                : NaN;
          if (!positive(h)) return stay(s, 'height');
          return { state: { ...s, step: 'rotation', height: h } };
        }
        case 'rotation': {
          if (input.kind === 'enter') return { state: { ...s, step: 'content' } };
          const a =
            input.kind === 'number'
              ? input.n
              : input.kind === 'point' && s.at
                ? angleDeg(s.at, input.p)
                : NaN;
          if (!Number.isFinite(a)) return stay(s, 'angle');
          return { state: { ...s, step: 'content', rotation: a } };
        }
        case 'content': {
          if (input.kind === 'enter') return done();
          if (input.kind !== 'text' || !s.at) return stay(s, 'text');
          const text = input.text.trim();
          if (!text) return done();
          return done([
            {
              op: 'add',
              type: 'text',
              pts: [s.at.x, s.at.y],
              text,
              height: s.height,
              rotation: s.rotation,
            },
          ]);
        }
      }
      return stay(s, 'point');
    }
    case 'move':
    case 'copy':
    case 'rotate':
    case 'scale':
      return feedTransform(s, input, ctx);
    case 'erase': {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return done([{ op: 'erase', ids: [...ctx.selection] }]);
    }
    case 'offset': {
      if (s.step === 'distance') {
        if (input.kind === 'enter') return done();
        if (input.kind !== 'number' || !positive(input.n)) return stay(s, 'distance');
        return { state: { ...s, step: 'object', distance: input.n } };
      }
      if (input.kind === 'enter') return done();
      if (s.step === 'object') {
        if (input.kind !== 'object') return stay(s, 'object');
        return { state: { ...s, step: 'side', id: input.id } };
      }
      if (input.kind !== 'point') return stay(s, 'point');
      return {
        // back to picking the next object, until Enter: the offset of a chain of walls
        state: { ...s, step: 'object', id: '' },
        ops: [
          {
            op: 'offset',
            ids: [s.id],
            distance: s.distance,
            thruX: input.p.x,
            thruY: input.p.y,
          },
        ],
      };
    }
    case 'zoom': {
      if (input.kind === 'enter') return done();
      if (input.kind === 'text' && input.text.trim().toLowerCase().startsWith('e'))
        return done(undefined, 'zoomExtents');
      return stay(s, 'zoomOption');
    }
  }
}

function feedTransform(
  s: Extract<ToolState, { tool: 'move' | 'copy' | 'rotate' | 'scale' }>,
  input: Input,
  ctx: Ctx,
): Result {
  if (s.step === 'select') {
    if (input.kind !== 'enter') return stay(s, 'select');
    if (!ctx.selection.length) return stay(s, 'nothingSelected');
    return { state: { ...s, step: 'base', ids: [...ctx.selection] } };
  }
  if (input.kind === 'enter') return done();
  if (s.step === 'base') {
    if (input.kind !== 'point') return stay(s, 'point');
    return {
      state: {
        ...s,
        step: s.tool === 'rotate' ? 'angle' : s.tool === 'scale' ? 'factor' : 'dest',
        base: input.p,
      } as ToolState,
    };
  }
  const base = s.base;
  if (!base) return done();
  switch (s.tool) {
    case 'move':
    case 'copy': {
      if (input.kind !== 'point') return stay(s, 'point');
      const op: OpSpec = {
        op: s.tool,
        ids: s.ids,
        dx: input.p.x - base.x,
        dy: input.p.y - base.y,
      };
      // COPY goes on from the same base until Enter, MOVE is over
      return s.tool === 'copy' ? { state: s, ops: [op] } : done([op]);
    }
    case 'rotate': {
      const a =
        input.kind === 'number' ? input.n : input.kind === 'point' ? angleDeg(base, input.p) : NaN;
      if (!Number.isFinite(a)) return stay(s, 'angle');
      return done([{ op: 'rotate', ids: s.ids, baseX: base.x, baseY: base.y, angle: a }]);
    }
    case 'scale': {
      const k =
        input.kind === 'number' ? input.n : input.kind === 'point' ? distance(base, input.p) : NaN;
      if (!positive(k)) return stay(s, 'factor');
      return done([{ op: 'scale', ids: s.ids, baseX: base.x, baseY: base.y, factor: k }]);
    }
  }
}

/** The rubber band for the cursor at `cursor` (already snapped and constrained by the view). */
export function previewOf(s: ToolState, cursor: Pt): Shape[] {
  switch (s.tool) {
    case 'line':
      return s.last ? [{ kind: 'line', a: s.last, b: cursor }] : [];
    case 'pline':
      return s.pts.length ? [{ kind: 'poly', pts: [...s.pts, cursor] }] : [];
    case 'circle':
      return s.center ? [{ kind: 'circle', c: s.center, r: distance(s.center, cursor) }] : [];
    case 'arc': {
      if (!s.center) return [];
      if (!s.start)
        return [
          { kind: 'line', a: s.center, b: cursor },
          { kind: 'circle', c: s.center, r: distance(s.center, cursor) },
        ];
      return [
        { kind: 'line', a: s.center, b: cursor },
        { kind: 'arc', c: s.center, r: s.r, a0: s.a0, a1: norm360(angleDeg(s.center, cursor)) },
      ];
    }
    case 'rect': {
      const c = s.corner;
      if (!c) return [];
      return [
        {
          kind: 'poly',
          pts: [c, { x: cursor.x, y: c.y }, cursor, { x: c.x, y: cursor.y }],
          closed: true,
        },
      ];
    }
    case 'text':
      return s.at && s.step !== 'at' ? [{ kind: 'mark', p: s.at }] : [];
    case 'move':
    case 'copy': {
      if (s.step !== 'dest' || !s.base) return [];
      return [
        { kind: 'line', a: s.base, b: cursor },
        { kind: 'ghost', ids: s.ids, m: translation(cursor.x - s.base.x, cursor.y - s.base.y) },
      ];
    }
    case 'rotate': {
      if (s.step !== 'angle' || !s.base) return [];
      return [
        { kind: 'line', a: s.base, b: cursor },
        { kind: 'ghost', ids: s.ids, m: rotationAbout(angleDeg(s.base, cursor), s.base) },
      ];
    }
    case 'scale': {
      if (s.step !== 'factor' || !s.base) return [];
      const k = distance(s.base, cursor);
      return [
        { kind: 'line', a: s.base, b: cursor },
        ...(k > 0 ? [{ kind: 'ghost' as const, ids: s.ids, m: scaleAbout(k, s.base) }] : []),
      ];
    }
    default:
      return [];
  }
}
