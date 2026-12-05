// BLOCK and INSERT as pure state machines (ADR-0078, M45). BLOCK makes a definition from the selected objects
// (name, base point and what becomes of the originals); INSERT places one with a scale, a rotation and the values
// of its attributes, which it asks for one by one at the prompt. The blocks of the drawing (Info.blocks) reach
// the tools through Ctx.blocks. The palette of blocks (BlocksPalette.tsx) starts INSERT with the name already
// typed, so the two ways in share one machine.
import type { Pt } from './geometry';
import { angleDeg, applyAffine, distance, rotationAbout } from './geometry';
import { done, positive, stay } from './toolKit';
import type { BlockRef, Ctx, Expect, Prompt, PromptOption, Result, Shape, ToolImpl } from './tools';

export type BlockMode = 'keep' | 'convert' | 'delete';

export type BlockToolState = {
  tool: 'block';
  step: 'select' | 'base' | 'name';
  ids: string[];
  base: Pt | null;
  mode: BlockMode;
};

/** An attribute the insert asks a value for. */
export interface AttrAsk {
  tag: string;
  prompt: string;
  value: string;
}

export type InsertState = {
  tool: 'insert';
  step: 'name' | 'point' | 'scale' | 'rotation' | 'attr';
  /** The default of the name step: the last block inserted. */
  last: string;
  name: string;
  /** The base point and the box of the block, for the rubber band. */
  base: Pt;
  box: { minX: number; minY: number; maxX: number; maxY: number } | null;
  scale: number;
  rotation: number;
  at: Pt | null;
  ask: AttrAsk[];
  /** The index of the attribute being asked, and the values given so far (by tag). */
  asked: number;
  values: Record<string, string>;
};

/** The characters a block name cannot have (the engine refuses them: doc.go, "Blocks"). */
const BAD_NAME = /[<>/\\":;?*|=`]/;

/** The reason a name cannot be a new block's, as the key of office.cad.error.<key>; null when it can. */
export function blockNameError(name: string, blocks: readonly BlockRef[]): string | null {
  const n = name.trim();
  if (!n) return 'blockName';
  if (n.startsWith('*') || BAD_NAME.test(n)) return 'blockNameInvalid';
  if (blocks.some((b) => b.name.toUpperCase() === n.toUpperCase())) return 'blockExists';
  return null;
}

/** The block with this name (the engine compares them without regard to case), or undefined. */
export const findBlock = (
  blocks: readonly BlockRef[] | undefined,
  name: string,
): BlockRef | undefined => blocks?.find((b) => b.name.toUpperCase() === name.trim().toUpperCase());

/** The attributes of a block that an insert asks a value for: the constant ones have theirs. */
export const askedAttributes = (b: BlockRef): AttrAsk[] =>
  (b.attributes ?? [])
    .filter((a) => !a.constant)
    .map((a) => ({ tag: a.tag, prompt: a.prompt || a.tag, value: a.value }));

const BLOCK_MODES: PromptOption[] = [
  { key: 'keep', short: 'K' },
  { key: 'convert', short: 'C' },
  { key: 'delete', short: 'D' },
];

const blockImpl: ToolImpl<BlockToolState> = {
  begin: (_tool, sel, mem) => ({
    state: {
      tool: 'block',
      step: sel.length ? 'base' : 'select',
      ids: [...sel],
      base: null,
      mode: mem.blockMode,
    },
  }),
  expects: (s): Expect =>
    s.step === 'select' ? { objects: true } : s.step === 'base' ? { point: true } : { text: true },
  prompt(s): Prompt {
    if (s.step === 'select') return { key: 'select' };
    // the mode is changed at the base point, where the options cannot be taken for a name
    if (s.step === 'base') return { key: 'block_base_' + s.mode, options: BLOCK_MODES };
    return { key: 'block_name' };
  },
  anchor: (s) => (s.step === 'name' ? s.base : null),
  feed(s, input, ctx): Result {
    if (input.kind === 'cancel') return done();
    if (s.step === 'select') {
      if (input.kind !== 'enter') return stay(s, 'select');
      if (!ctx.selection.length) return stay(s, 'nothingSelected');
      return { state: { ...s, step: 'base', ids: [...ctx.selection] } };
    }
    if (s.step === 'base') {
      if (input.kind === 'enter') return done();
      if (input.kind === 'option') {
        const mode = BLOCK_MODES.find((m) => m.key === input.key)?.key as BlockMode | undefined;
        return mode ? { state: { ...s, mode }, remember: { blockMode: mode } } : stay(s, 'point');
      }
      if (input.kind !== 'point') return stay(s, 'point');
      return { state: { ...s, step: 'name', base: input.p } };
    }
    if (input.kind === 'enter') return done();
    if (input.kind !== 'text' || !s.base) return stay(s, 'text');
    const name = input.text.trim();
    const bad = blockNameError(name, ctx.blocks ?? []);
    if (bad) return stay(s, bad);
    return done({
      ops: [{ op: 'block', name, ids: s.ids, baseX: s.base.x, baseY: s.base.y, mode: s.mode }],
      remember: { blockMode: s.mode },
    });
  },
  preview: () => [],
};

// ---- INSERT ----

const boxOf = (b: BlockRef): InsertState['box'] =>
  b.bounds.valid
    ? { minX: b.bounds.minX, minY: b.bounds.minY, maxX: b.bounds.maxX, maxY: b.bounds.maxY }
    : null;

/** The outline of the box of a block put at `at` with a scale and a rotation (the rubber band of INSERT). */
export function insertOutline(s: InsertState, at: Pt): Pt[] {
  if (!s.box) return [];
  const { minX, minY, maxX, maxY } = s.box;
  const turn = rotationAbout(s.rotation, { x: 0, y: 0 });
  return [
    { x: minX, y: minY },
    { x: maxX, y: minY },
    { x: maxX, y: maxY },
    { x: minX, y: maxY },
  ].map((p) => {
    const r = applyAffine(turn, { x: (p.x - s.base.x) * s.scale, y: (p.y - s.base.y) * s.scale });
    return { x: r.x + at.x, y: r.y + at.y };
  });
}

const insertOptions: PromptOption[] = [
  { key: 'scale', short: 'S' },
  { key: 'rotate', short: 'R' },
];

/** The insert op once the point and the attributes are known. */
function insertDone(s: InsertState, at: Pt, values: Record<string, string>): Result {
  return done({
    ops: [
      {
        op: 'insert',
        name: s.name,
        pts: [at.x, at.y],
        factor: s.scale,
        factorY: s.scale,
        angle: s.rotation,
        ...(Object.keys(values).length ? { attributes: values } : {}),
      },
    ],
    remember: { insertName: s.name, insertScale: s.scale, insertRotation: s.rotation },
  });
}

const insertImpl: ToolImpl<InsertState> = {
  begin: (_tool, _sel, mem) => ({
    state: {
      tool: 'insert',
      step: 'name',
      last: mem.insertName,
      name: '',
      base: { x: 0, y: 0 },
      box: null,
      scale: mem.insertScale,
      rotation: mem.insertRotation,
      at: null,
      ask: [],
      asked: 0,
      values: {},
    },
  }),
  expects(s): Expect {
    if (s.step === 'name' || s.step === 'attr') return { text: true };
    if (s.step === 'point') return { point: true };
    return s.step === 'rotation' ? { point: true, number: true } : { number: true };
  },
  prompt(s): Prompt {
    switch (s.step) {
      case 'name':
        return { key: s.last ? 'insert_name_last' : 'insert_name', params: { name: s.last } };
      case 'point':
        return { key: 'insert_point', options: insertOptions, params: { name: s.name } };
      case 'attr': {
        const a = s.ask[s.asked];
        return { key: 'insert_attr', params: { tag: a?.prompt ?? '', value: a?.value ?? '' } };
      }
      default:
        return { key: 'insert_' + s.step };
    }
  },
  anchor: (s) => (s.step === 'rotation' ? s.at : null),
  feed(s, input, ctx: Ctx): Result {
    if (input.kind === 'cancel') return done();
    switch (s.step) {
      case 'name': {
        if (input.kind === 'enter' && !s.last) return done();
        const typed = input.kind === 'text' ? input.text : input.kind === 'enter' ? s.last : '';
        if (!typed.trim()) return stay(s, 'text');
        const b = findBlock(ctx.blocks, typed);
        if (!b) return stay(s, 'blockUnknown');
        return {
          state: {
            ...s,
            step: 'point',
            name: b.name,
            base: { x: b.baseX, y: b.baseY },
            box: boxOf(b),
            ask: askedAttributes(b),
          },
        };
      }
      case 'point':
        if (input.kind === 'enter') return done();
        if (input.kind === 'option') {
          if (input.key === 'scale') return { state: { ...s, step: 'scale' } };
          if (input.key === 'rotate') return { state: { ...s, step: 'rotation', at: null } };
          return stay(s, 'point');
        }
        if (input.kind !== 'point') return stay(s, 'point');
        if (s.ask.length)
          return { state: { ...s, step: 'attr', at: input.p, asked: 0, values: {} } };
        return insertDone(s, input.p, {});
      case 'scale': {
        if (input.kind === 'enter') return { state: { ...s, step: 'point' } };
        if (input.kind !== 'number' || !positive(input.n)) return stay(s, 'factor');
        return { state: { ...s, step: 'point', scale: input.n } };
      }
      case 'rotation': {
        if (input.kind === 'enter') return { state: { ...s, step: 'point' } };
        const a =
          input.kind === 'number'
            ? input.n
            : input.kind === 'point' && s.at
              ? angleDeg(s.at, input.p)
              : NaN;
        // a point is only an angle once there is a base for it: the first one is the base
        if (input.kind === 'point' && !s.at) return { state: { ...s, at: input.p } };
        if (!Number.isFinite(a)) return stay(s, 'angle');
        return { state: { ...s, step: 'point', rotation: a, at: null } };
      }
      case 'attr': {
        const i = s.asked;
        const a = s.ask[i];
        if (!a || !s.at) return done();
        // Enter keeps the default of the attribute
        const value = input.kind === 'text' ? input.text : input.kind === 'enter' ? a.value : null;
        if (value === null) return stay(s, 'text');
        const values = { ...s.values, [a.tag]: value };
        if (i + 1 < s.ask.length) return { state: { ...s, asked: i + 1, values } };
        return insertDone(s, s.at, values);
      }
    }
  },
  preview(s, cursor): Shape[] {
    if (s.step === 'point') {
      const pts = insertOutline(s, cursor);
      return pts.length
        ? [
            { kind: 'poly', pts, closed: true },
            { kind: 'mark', p: cursor },
          ]
        : [{ kind: 'mark', p: cursor }];
    }
    if (s.step === 'rotation' && s.at && distance(s.at, cursor) > 0)
      return [
        { kind: 'line', a: s.at, b: cursor },
        {
          kind: 'poly',
          pts: insertOutline({ ...s, rotation: angleDeg(s.at, cursor) }, s.at),
          closed: true,
        },
      ];
    return [];
  },
};

// The scale and rotation of the palette are typed numbers: they are checked here, so a bad one never
// reaches the tool as the memory of the last run.
/** Whether a scale and a rotation typed in the palette can start an insert. */
export const insertParamsOk = (scale: number, rotation: number): boolean =>
  positive(scale) && Number.isFinite(rotation);

export const BLOCK_IMPLS = { block: blockImpl, insert: insertImpl } as const;
