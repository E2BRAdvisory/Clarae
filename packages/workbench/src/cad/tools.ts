// The drawing tools as small state machines (ADR-0078). A tool never touches the engine or the DOM:
// it is fed points, numbers, texts and picked objects, and answers with its next state, the prompt
// to show, a rubber-band preview in drawing units and, when it is done, the ops for Apply. The view
// runs them and draws the preview without any IPC. Pure, so it is all tested without a canvas.
//
// The second wave (M44) is in three modules this one dispatches to: toolsModify.ts (TRIM, EXTEND,
// FILLET, CHAMFER, MIRROR, STRETCH, BREAK, JOIN, EXPLODE), toolsDraw.ts (ELLIPSE, POINT, SPLINE, POLYGON,
// MTEXT, XLINE, RAY and the constructed circles and arcs) and toolsMeasure.ts (DIST, AREA, LIST, ID).
//
// The third wave (M45) is in four more: toolsHatch.ts (HATCH), toolsDim.ts (the six dimensions), toolsBlock.ts
// (BLOCK and INSERT) and toolsArrange.ts (the arrays, DRAWORDER and MATCHPROP).
//
// The fourth wave (ADR-0084, ADR-0085) adds toolsLayout.ts (MVIEW, and the window of a plot drawn on the screen) and
// toolsConstraint.ts (the twelve constraint tools: they pick objects, the view works out the parts).
import type { Affine, Pt } from './geometry';
import { angleDeg, distance, rotationAbout, scaleAbout, translation } from './geometry';
import { done, HATCH_DEFAULTS, norm360, positive, stay } from './toolKit';
import { ARRANGE_IMPLS, type ArrangeState } from './toolsArrange';
import { BLOCK_IMPLS, type BlockToolState, type InsertState } from './toolsBlock';
import { CONSTRAINT_IMPLS, type ConState, type ConstrainRequest } from './toolsConstraint';
import { DIM_IMPLS, type DimState } from './toolsDim';
import { constructState, DRAW_IMPLS, type DrawState } from './toolsDraw';
import { HATCH_IMPLS, type HatchState } from './toolsHatch';
import { LAYOUT_IMPLS, type MviewState, type PlotWindowState } from './toolsLayout';
import { MEASURE_IMPLS, type MeasureState } from './toolsMeasure';
import { MODIFY_IMPLS, type ModifyState } from './toolsModify';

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
  | 'zoom'
  | 'trim'
  | 'extend'
  | 'fillet'
  | 'chamfer'
  | 'mirror'
  | 'stretch'
  | 'break'
  | 'join'
  | 'explode'
  | 'ellipse'
  | 'point'
  | 'spline'
  | 'polygon'
  | 'mtext'
  | 'xline'
  | 'ray'
  | 'dist'
  | 'area'
  | 'list'
  | 'id'
  | 'hatch'
  | 'dimlinear'
  | 'dimaligned'
  | 'dimangular'
  | 'dimradius'
  | 'dimdiameter'
  | 'dimordinate'
  | 'block'
  | 'insert'
  | 'arrayrect'
  | 'arraypolar'
  | 'draworder'
  | 'matchprop'
  | 'mview'
  | 'plotwindow'
  | 'conCoincident'
  | 'conConcentric'
  | 'conHorizontal'
  | 'conVertical'
  | 'conParallel'
  | 'conPerpendicular'
  | 'conTangent'
  | 'conEqual'
  | 'conFix'
  | 'conDistance'
  | 'conRadius'
  | 'conAngle';

/** Commands that run at once, with no steps. */
export type CommandAction = 'undo' | 'redo' | 'zoomExtents' | 'zoomPrevious' | 'editText';

/** What the tools remember from one run to the next (the radius of FILLET, the sides of POLYGON...). */
export interface Memory {
  radius: number;
  chamfer1: number;
  chamfer2: number;
  sides: number;
  /** HATCH: the pattern (a name of Info.hatchPatterns), its scale and its angle in degrees. */
  hatchPattern: string;
  hatchScale: number;
  hatchAngle: number;
  /** BLOCK: what becomes of the objects (keep, convert to an insert, delete). */
  blockMode: 'keep' | 'convert' | 'delete';
  /** INSERT: the block, the scale and the rotation of the last one. */
  insertName: string;
  insertScale: number;
  insertRotation: number;
  /** The arrays: rows, columns and their spacing; items and angle of the polar one. */
  arrayRows: number;
  arrayCols: number;
  arrayRowGap: number;
  arrayColGap: number;
  arrayCount: number;
  arrayAngle: number;
  arrayRotate: boolean;
}
export const DEFAULT_MEMORY: Memory = {
  radius: 0,
  chamfer1: 1,
  chamfer2: 1,
  sides: 4,
  hatchPattern: HATCH_DEFAULTS.pattern,
  hatchScale: HATCH_DEFAULTS.scale,
  hatchAngle: HATCH_DEFAULTS.angle,
  blockMode: 'convert',
  insertName: '',
  insertScale: 1,
  insertRotation: 0,
  arrayRows: 3,
  arrayCols: 4,
  arrayRowGap: 10,
  arrayColGap: 10,
  arrayCount: 6,
  arrayAngle: 360,
  arrayRotate: true,
};

/** A circle or arc the engine constructs (CadAPI.Construct). */
export interface ConstructRequest {
  kind: 'circle-2p' | 'circle-3p' | 'circle-ttr' | 'arc-3p';
  pts?: number[];
  ids?: string[];
  radius?: number;
  picks?: number[];
}

/** A measurement the engine makes (CadAPI.Measure). */
export interface MeasureRequest {
  kind: 'dist' | 'area' | 'list' | 'id';
  pts?: number[];
  ids?: string[];
}

/** The ops of cad.Op that the tools produce (plain objects: the binding takes JSON). */
export interface OpSpec {
  op:
    | 'add'
    | 'move'
    | 'copy'
    | 'rotate'
    | 'scale'
    | 'erase'
    | 'offset'
    | 'trim'
    | 'extend'
    | 'fillet'
    | 'chamfer'
    | 'mirror'
    | 'stretch'
    | 'break'
    | 'join'
    | 'explode'
    | 'setProps'
    | 'setHatch'
    | 'setDimText'
    | 'setDimStyle'
    | 'block'
    | 'insert'
    | 'setAttribute'
    | 'array'
    | 'drawOrder'
    | 'addViewport';
  /** addViewport: the rectangle on the sheet (x1 y1 x2 y2, mm) and the layout (the view fills it in). */
  rect?: number[];
  layout?: string;
  type?:
    | 'line'
    | 'polyline'
    | 'circle'
    | 'arc'
    | 'rect'
    | 'text'
    | 'ellipse'
    | 'point'
    | 'spline'
    | 'polygon'
    | 'mtext'
    | 'xline'
    | 'ray'
    | 'hatch'
    | 'dimension';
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
  edges?: string[];
  extendEdges?: boolean;
  picks?: number[];
  radius?: number;
  distance2?: number;
  noTrim?: boolean;
  deleteSource?: boolean;
  sides?: number;
  circumscribed?: boolean;
  edge?: boolean;
  degree?: number;
  fit?: boolean;
  width?: number;
  attach?: number;
  /** HATCH (add, setHatch). */
  pattern?: string;
  patternScale?: number;
  patternAngle?: number;
  /** Dimensions: the kind (linear, aligned, angular, angular3p, radius, diameter, ordinate), the axis; arrays: rect or polar. */
  kind?: string;
  axis?: 'x' | 'y';
  /** BLOCK, INSERT (the name), setAttribute (the tag), setDimStyle; the mode of BLOCK and DRAWORDER. */
  name?: string;
  mode?: string;
  factorY?: number;
  attributes?: Record<string, string>;
  ref?: string;
  rows?: number;
  cols?: number;
  count?: number;
  rotateItems?: boolean;
  props?: Record<string, unknown>;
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
  /** With object: typed coordinates stand for the object at that point (the constraint tools). */
  pickPoint?: boolean;
}

export type Input =
  | { kind: 'point'; p: Pt }
  | { kind: 'number'; n: number }
  | { kind: 'text'; text: string }
  /** A click on an object; p is where it was clicked (TRIM, EXTEND, FILLET... need it). */
  | { kind: 'object'; id: string; p?: Pt }
  /** One of the options of the prompt, by key. */
  | { kind: 'option'; key: string }
  /** Ids the view found for the tool (the objects of a crossing window). */
  | { kind: 'ids'; ids: string[] }
  /** What the engine described for MATCHPROP: the properties of the source object. */
  | { kind: 'props'; props: Record<string, unknown> }
  | { kind: 'enter' }
  | { kind: 'cancel' };

/** Translated by the view as office.cad.prompt.<key>. */
export interface Prompt {
  key: string;
  params?: Record<string, string | number>;
  /**
   * The options of the step, shown in square brackets (office.cad.option.<key>) and accepted typed, by
   * the key, the letter (short) or the translated name, or clicked.
   */
  options?: PromptOption[];
}

export interface PromptOption {
  key: string;
  /** The letter (or sign) that picks it when typed; the first letter of the key by default. */
  short?: string;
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
  | { tool: 'zoom'; step: 'option' | 'corner1' | 'corner2'; c1: Pt | null }
  | ModifyState
  | DrawState
  | MeasureState
  | HatchState
  | DimState
  | BlockToolState
  | InsertState
  | ArrangeState
  | MviewState
  | PlotWindowState
  | ConState;

export interface Result {
  /** The tool after the input; null when it is over. */
  state: ToolState | null;
  /** Ops to apply as one undoable step. */
  ops?: OpSpec[];
  /** A command to run once the tool is over. */
  action?: CommandAction;
  /** A circle or arc to ask the engine for; the nearest solution is added. */
  construct?: ConstructRequest;
  /** A measurement to ask the engine for and print. */
  measure?: MeasureRequest;
  /** The view describes this object and feeds its properties back (MATCHPROP). */
  describe?: string;
  /** The view finds the objects of this crossing window and feeds them back as ids. */
  crossing?: { a: Pt; b: Pt };
  /** ZOOM Window: the corners, in drawing units. */
  zoomWindow?: { a: Pt; b: Pt };
  /** Values to keep for the next run of a tool. */
  remember?: Partial<Memory>;
  /** The selection was used up (TRIM took it as the boundary): the view clears it. */
  clearSelection?: boolean;
  /** PLOT window: the corners drawn (null: cancelled), the dialog reopens with them. */
  plotWindow?: { a: Pt; b: Pt } | null;
  /** A constraint to add: the view finds the objects and the parts of the picks, then sends the op. */
  constrain?: ConstrainRequest;
  /** office.cad.error.<key>: the input was not accepted and the tool stays as it was. */
  error?: string;
}

export interface Ctx {
  /** The ids selected in the view. */
  selection: string[];
  /** What the tools remembered (default: DEFAULT_MEMORY). */
  memory?: Memory;
  /** The blocks of the drawing (Info.blocks): INSERT and BLOCK need their names, base points and attributes. */
  blocks?: BlockRef[];
}

/** What a tool needs to know of a block: the part of CadModel.BlockInfo it reads. */
export interface BlockRef {
  name: string;
  baseX: number;
  baseY: number;
  bounds: { valid: boolean; minX: number; minY: number; maxX: number; maxY: number };
  attributes?: {
    tag: string;
    prompt?: string;
    value: string;
    constant?: boolean;
    invisible?: boolean;
  }[];
}

/** What a tool of the modules it dispatches to provides; the module picks by the name of the tool. */
export interface ToolImpl<S> {
  begin(tool: ToolName, selection: string[], memory: Memory): Result;
  expects(s: S): Expect;
  prompt(s: S): Prompt;
  anchor(s: S): Pt | null;
  feed(s: S, input: Input, ctx: Ctx): Result;
  preview(s: S, cursor: Pt): Shape[];
}

type ExtraState =
  | ModifyState
  | DrawState
  | MeasureState
  | HatchState
  | DimState
  | BlockToolState
  | InsertState
  | ArrangeState
  | MviewState
  | PlotWindowState
  | ConState;
const IMPLS: Record<ExtraState['tool'], ToolImpl<never>> = {
  ...MODIFY_IMPLS,
  ...DRAW_IMPLS,
  ...MEASURE_IMPLS,
  ...HATCH_IMPLS,
  ...DIM_IMPLS,
  ...BLOCK_IMPLS,
  ...ARRANGE_IMPLS,
  ...LAYOUT_IMPLS,
  ...CONSTRAINT_IMPLS,
};
const implOf = (s: ExtraState): ToolImpl<ExtraState> => IMPLS[s.tool];
const isExtraName = (n: ToolName): n is ExtraState['tool'] & ToolName => n in IMPLS;
const isExtra = (s: ToolState): s is ExtraState => s.tool in IMPLS;

/** The tool of the toolbar and the command line a state belongs to (a constructed circle is a CIRCLE). */
export function nameOf(s: ToolState): ToolName {
  if (s.tool === 'construct') return s.kind === 'arc-3p' ? 'arc' : 'circle';
  return s.tool;
}

export const DEFAULT_TEXT_HEIGHT = 2.5;

/** Old call shape of the first wave: ops and a command. */
const finish = (ops?: OpSpec[], action?: CommandAction): Result =>
  done({ ...(ops ? { ops } : {}), ...(action ? { action } : {}) });

/** Starts a tool. With a selection already made, the tools that need one skip asking for it. */
export function begin(
  tool: ToolName,
  selection: string[],
  memory: Memory = DEFAULT_MEMORY,
): Result {
  if (isExtraName(tool)) return begin2(tool, selection, memory);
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
      return ids.length ? finish([{ op: 'erase', ids }]) : { state: { tool } };
    case 'offset':
      return { state: { tool, step: 'distance', distance: 0, id: '' } };
    case 'zoom':
      return { state: { tool, step: 'option', c1: null } };
  }
  return { state: null };
}

/** The tools of the modules: they start the way their module says (the name picks the variant). */
function begin2(tool: ExtraState['tool'], selection: string[], memory: Memory): Result {
  const impl = IMPLS[tool] as unknown as ToolImpl<ExtraState>;
  return impl.begin(tool as ToolName, selection, memory);
}

/** What the tool waits for. */
export function expects(s: ToolState): Expect {
  if (isExtra(s)) return implOf(s).expects(s);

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
      return s.step === 'option' ? { text: true, point: true } : { point: true };
  }
  return {};
}

/** The prompt of the current step. */
export function promptOf(s: ToolState): Prompt {
  if (isExtra(s)) return implOf(s).prompt(s);
  switch (s.tool) {
    case 'line':
      return { key: s.last ? 'lineNext' : 'lineFirst' };
    case 'pline':
      return { key: s.pts.length ? 'plineNext' : 'plineFirst' };
    case 'circle':
      return s.center
        ? { key: 'circleRadius' }
        : {
            key: 'circleCenter',
            options: [
              { key: '3p', short: '3' },
              { key: '2p', short: '2' },
              { key: 'ttr', short: 'T' },
            ],
          };
    case 'arc':
      if (!s.center) return { key: 'arcCenter', options: [{ key: '3p', short: '3' }] };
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
      return s.step === 'option'
        ? {
            key: 'zoom',
            options: [
              { key: 'extents', short: 'E' },
              { key: 'window', short: 'W' },
              { key: 'previous', short: 'P' },
            ],
          }
        : { key: 'zoom_' + s.step };
  }
}

/** The last point the tool holds: the origin of "@dx,dy", of ortho and of the rubber band. */
export function anchorOf(s: ToolState): Pt | null {
  if (isExtra(s)) return implOf(s).anchor(s);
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
    case 'zoom':
      return s.step === 'corner2' ? s.c1 : null;
    default:
      return null;
  }
}

/** Feeds the tool one input. */
export function feed(s: ToolState, input: Input, ctx: Ctx): Result {
  if (input.kind === 'cancel') return finish();
  if (isExtra(s)) return implOf(s).feed(s, input, ctx);
  switch (s.tool) {
    case 'line': {
      if (input.kind === 'enter') return finish();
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
        if (s.pts.length < 2) return close ? stay(s, 'plineTooShort') : finish();
        return finish([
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
        if (input.kind === 'option') return optionTool('circle', input.key) ?? stay(s, 'point');
        if (input.kind !== 'point') return input.kind === 'enter' ? finish() : stay(s, 'point');
        return { state: { tool: 'circle', center: input.p } };
      }
      const r =
        input.kind === 'point'
          ? distance(s.center, input.p)
          : input.kind === 'number'
            ? input.n
            : NaN;
      if (input.kind === 'enter') return finish();
      if (!positive(r)) return stay(s, 'radius');
      return finish([{ op: 'add', type: 'circle', pts: [s.center.x, s.center.y, r] }]);
    }
    case 'arc': {
      if (!s.center) {
        if (input.kind === 'option') return optionTool('arc', input.key) ?? stay(s, 'point');
        if (input.kind !== 'point') return input.kind === 'enter' ? finish() : stay(s, 'point');
        return { state: { tool: 'arc', center: input.p, r: 0, a0: 0, start: false } };
      }
      if (input.kind === 'enter') return finish();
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
      return finish([{ op: 'add', type: 'arc', pts: [s.center.x, s.center.y, s.r, s.a0, a1] }]);
    }
    case 'rect': {
      if (input.kind === 'enter') return finish();
      if (input.kind !== 'point') return stay(s, 'point');
      if (!s.corner) return { state: { tool: 'rect', corner: input.p } };
      if (input.p.x === s.corner.x || input.p.y === s.corner.y) return stay(s, 'flatRect');
      return finish([
        { op: 'add', type: 'rect', pts: [s.corner.x, s.corner.y, input.p.x, input.p.y] },
      ]);
    }
    case 'text': {
      switch (s.step) {
        case 'at':
          if (input.kind === 'enter') return finish();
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
          if (input.kind === 'enter') return finish();
          if (input.kind !== 'text' || !s.at) return stay(s, 'text');
          const text = input.text.trim();
          if (!text) return finish();
          return finish([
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
      return finish([{ op: 'erase', ids: [...ctx.selection] }]);
    }
    case 'offset': {
      if (s.step === 'distance') {
        if (input.kind === 'enter') return finish();
        if (input.kind !== 'number' || !positive(input.n)) return stay(s, 'distance');
        return { state: { ...s, step: 'object', distance: input.n } };
      }
      if (input.kind === 'enter') return finish();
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
    case 'zoom':
      return feedZoom(s, input);
  }
  return finish();
}

/** The circle and arc options that start a construction (3P, 2P, TTR). */
function optionTool(tool: 'circle' | 'arc', key: string): Result | null {
  const kinds = {
    circle: { '2p': 'circle-2p', '3p': 'circle-3p', ttr: 'circle-ttr' },
    arc: { '3p': 'arc-3p' },
  } as const;
  const table: Record<string, ConstructRequest['kind']> = kinds[tool];
  const kind = table[key];
  return kind ? { state: constructState(kind) } : null;
}

function feedZoom(s: Extract<ToolState, { tool: 'zoom' }>, input: Input): Result {
  if (input.kind === 'enter') return finish();
  if (s.step === 'option') {
    const word =
      input.kind === 'option'
        ? input.key
        : input.kind === 'text'
          ? input.text.trim().toLowerCase()
          : '';
    if (input.kind === 'point') return { state: { ...s, step: 'corner2', c1: input.p } };
    if (word.startsWith('e')) return finish(undefined, 'zoomExtents');
    if (word.startsWith('p')) return finish(undefined, 'zoomPrevious');
    if (word.startsWith('w')) return { state: { ...s, step: 'corner1' } };
    return stay(s, 'zoomOption');
  }
  if (input.kind !== 'point') return stay(s, 'point');
  if (s.step === 'corner1') return { state: { ...s, step: 'corner2', c1: input.p } };
  const a = s.c1;
  if (!a || a.x === input.p.x || a.y === input.p.y) return stay(s, 'flatRect');
  return done({ zoomWindow: { a, b: input.p } });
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
  if (input.kind === 'enter') return finish();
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
  if (!base) return finish();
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
      return s.tool === 'copy' ? { state: s, ops: [op] } : finish([op]);
    }
    case 'rotate': {
      const a =
        input.kind === 'number' ? input.n : input.kind === 'point' ? angleDeg(base, input.p) : NaN;
      if (!Number.isFinite(a)) return stay(s, 'angle');
      return finish([{ op: 'rotate', ids: s.ids, baseX: base.x, baseY: base.y, angle: a }]);
    }
    case 'scale': {
      const k =
        input.kind === 'number' ? input.n : input.kind === 'point' ? distance(base, input.p) : NaN;
      if (!positive(k)) return stay(s, 'factor');
      return finish([{ op: 'scale', ids: s.ids, baseX: base.x, baseY: base.y, factor: k }]);
    }
  }
}

/** The rubber band for the cursor at `cursor` (already snapped and constrained by the view). */
export function previewOf(s: ToolState, cursor: Pt): Shape[] {
  if (isExtra(s)) return implOf(s).preview(s, cursor);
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
    case 'zoom':
      return s.step === 'corner2' && s.c1
        ? [
            {
              kind: 'poly',
              pts: [s.c1, { x: cursor.x, y: s.c1.y }, cursor, { x: s.c1.x, y: cursor.y }],
              closed: true,
            },
          ]
        : [];
    default:
      return [];
  }
}
