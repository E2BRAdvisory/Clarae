import { describe, expect, it } from 'vitest';
import { matchOption, parseCommand, parseInput } from './commandParser';
import {
  begin,
  DEFAULT_MEMORY,
  expects,
  feed,
  previewOf,
  promptOf,
  type BlockRef,
  type Input,
  type Memory,
  type Result,
  type ToolName,
} from './tools';
import { autoAngle, dimLineFeet, ordinateAxis, sweepHolds } from './toolsDim';
import { blockNameError, insertOutline, type InsertState } from './toolsBlock';
import { matchProps, polarStep } from './toolsArrange';
import { hatchOp } from './toolsHatch';

const pt = (x: number, y: number): Input => ({ kind: 'point', p: { x, y } });
const num = (n: number): Input => ({ kind: 'number', n });
const text = (s: string): Input => ({ kind: 'text', text: s });
const enter: Input = { kind: 'enter' };
const opt = (key: string): Input => ({ kind: 'option', key });
const obj = (id: string, x = 0, y = 0): Input => ({ kind: 'object', id, p: { x, y } });

interface Extra {
  selection?: string[];
  memory?: Partial<Memory>;
  blocks?: BlockRef[];
}

function run(tool: ToolName, inputs: Input[], extra: Extra = {}) {
  const selection = extra.selection ?? [];
  const memory: Memory = { ...DEFAULT_MEMORY, ...extra.memory };
  let r: Result = begin(tool, selection, memory);
  const ops = [...(r.ops ?? [])];
  const remembered: Partial<Memory> = {};
  const errors: string[] = [];
  for (const i of inputs) {
    if (!r.state) break;
    r = feed(r.state, i, { selection, memory, ...(extra.blocks ? { blocks: extra.blocks } : {}) });
    ops.push(...(r.ops ?? []));
    Object.assign(remembered, r.remember ?? {});
    if (r.error) errors.push(r.error);
  }
  return { r, ops, remembered, errors };
}

const PLATE: BlockRef = {
  name: 'PLATE',
  baseX: 1,
  baseY: 2,
  bounds: { valid: true, minX: 0, minY: 0, maxX: 10, maxY: 4 },
  attributes: [
    { tag: 'NUM', prompt: 'Number', value: '7' },
    { tag: 'MAT', value: 'steel' },
    { tag: 'FIX', value: 'x', constant: true },
  ],
};

describe('hatch', () => {
  it('hatches the area around each point with the settings of the panel, until Enter', () => {
    const memory = { hatchPattern: 'CROSS', hatchScale: 2, hatchAngle: 30 };
    const { ops, r } = run('hatch', [pt(12, 7), pt(40, 7), enter], { memory });
    expect(ops).toEqual([
      {
        op: 'add',
        type: 'hatch',
        pts: [12, 7],
        pattern: 'CROSS',
        patternScale: 2,
        patternAngle: 30,
      },
      {
        op: 'add',
        type: 'hatch',
        pts: [40, 7],
        pattern: 'CROSS',
        patternScale: 2,
        patternAngle: 30,
      },
    ]);
    expect(r.state).toBeNull();
  });
  it('leaves the scale and the angle out of a solid fill', () => {
    const { ops } = run('hatch', [pt(1, 1)], { memory: { hatchPattern: 'SOLID' } });
    expect(ops).toEqual([{ op: 'add', type: 'hatch', pts: [1, 1], pattern: 'SOLID' }]);
  });
  it('takes the closed objects of the selection with the Objects option and Enter', () => {
    const { ops, r } = run('hatch', [opt('objects'), enter], { selection: ['C1', 'P2'] });
    expect(ops).toEqual([
      {
        op: 'add',
        type: 'hatch',
        ids: ['C1', 'P2'],
        pattern: 'ANSI31',
        patternScale: 1,
        patternAngle: 0,
      },
    ]);
    // back to picking points, the selection used up
    expect(r.clearSelection).toBe(true);
    expect(r.state).toMatchObject({ tool: 'hatch', step: 'pick' });
  });
  it('asks for a selection when there is none, and refuses the wrong input', () => {
    expect(run('hatch', [opt('objects'), enter]).errors).toEqual(['nothingSelected']);
    expect(run('hatch', [num(3)]).errors).toEqual(['point']);
    expect(promptOf(begin('hatch', [], DEFAULT_MEMORY).state!).options?.map((o) => o.key)).toEqual([
      'objects',
    ]);
  });
  it('reads the memory at each op, so the panel can change it while the tool runs', () => {
    const a = hatchOp(
      { selection: [], memory: { ...DEFAULT_MEMORY, hatchScale: 4 } },
      { pt: { x: 0, y: 0 } },
    );
    const b = hatchOp(
      { selection: [], memory: { ...DEFAULT_MEMORY, hatchScale: 9 } },
      { pt: { x: 0, y: 0 } },
    );
    expect([a.patternScale, b.patternScale]).toEqual([4, 9]);
  });
});

describe('linear and aligned dimensions', () => {
  it('chooses the direction by where the dimension line is dropped', () => {
    const above = run('dimlinear', [pt(0, 0), pt(10, 4), pt(5, 12)]).ops;
    expect(above).toEqual([
      { op: 'add', type: 'dimension', kind: 'linear', pts: [0, 0, 10, 4, 5, 12], angle: 0 },
    ]);
    const beside = run('dimlinear', [pt(0, 0), pt(10, 4), pt(25, 2)]).ops;
    expect(beside[0]).toMatchObject({ kind: 'linear', angle: 90 });
    expect(autoAngle({ x: 0, y: 0 }, { x: 10, y: 4 }, { x: 5, y: 12 })).toBe(0);
  });
  it('forces the orientation with the options, and a rotated one with an angle', () => {
    expect(
      run('dimlinear', [pt(0, 0), pt(10, 4), opt('vertical'), pt(5, 12)]).ops[0],
    ).toMatchObject({ angle: 90 });
    expect(
      run('dimlinear', [pt(0, 0), pt(10, 4), opt('horizontal'), pt(25, 2)]).ops[0],
    ).toMatchObject({ angle: 0 });
    const turned = run('dimlinear', [pt(0, 0), pt(10, 4), opt('rotated'), num(30), pt(5, 12)])
      .ops[0];
    expect(turned).toMatchObject({ kind: 'linear', angle: 30 });
    // two points give the angle from the first extension origin
    const byPoints = run('dimlinear', [pt(0, 0), pt(10, 4), opt('rotated'), pt(10, 10), pt(5, 12)])
      .ops[0];
    expect(byPoints).toMatchObject({ angle: 45 });
  });
  it('takes a replacement text with the Text option; Enter alone shows the measurement again', () => {
    const op = run('dimlinear', [pt(0, 0), pt(10, 0), opt('text'), text('about <>'), pt(5, 5)])
      .ops[0];
    expect(op).toMatchObject({ text: 'about <>' });
    const none = run('dimlinear', [
      pt(0, 0),
      pt(10, 0),
      opt('text'),
      text('x'),
      opt('text'),
      enter,
      pt(5, 5),
    ]).ops[0];
    expect(none).not.toHaveProperty('text');
  });
  it('aligned has no angle and no orientation options', () => {
    const { ops } = run('dimaligned', [pt(0, 0), pt(3, 4), pt(5, 0)]);
    expect(ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'aligned', pts: [0, 0, 3, 4, 5, 0] },
    ]);
    const s = run('dimaligned', [pt(0, 0), pt(3, 4)]).r.state!;
    expect(promptOf(s).options?.map((o) => o.key)).toEqual(['text']);
    const linear = run('dimlinear', [pt(0, 0), pt(3, 4)]).r.state!;
    expect(promptOf(linear).options?.map((o) => o.key)).toEqual([
      'text',
      'horizontal',
      'vertical',
      'rotated',
    ]);
  });
  it('refuses two equal points and shows the lines of the dimension while the line is placed', () => {
    expect(run('dimlinear', [pt(1, 1), pt(1, 1)]).errors).toEqual(['zeroLength']);
    const s = run('dimlinear', [pt(0, 0), pt(10, 0)]).r.state!;
    const shapes = previewOf(s, { x: 5, y: 6 });
    expect(shapes).toHaveLength(3);
    expect(shapes[2]).toEqual({ kind: 'line', a: { x: 0, y: 6 }, b: { x: 10, y: 6 } });
  });
  it('puts the feet of the extension lines on the dimension line', () => {
    const [a, b] = dimLineFeet({ x: 0, y: 0 }, { x: 10, y: 4 }, { x: 5, y: 12 }, 0);
    expect(a).toEqual({ x: 0, y: 12 });
    expect(b).toEqual({ x: 10, y: 12 });
    const [c, d] = dimLineFeet({ x: 0, y: 0 }, { x: 3, y: 4 }, { x: 5, y: 0 }, 90);
    expect(c.x).toBeCloseTo(5);
    expect(d.x).toBeCloseTo(5);
    expect(c.y).toBeCloseTo(0);
    expect(d.y).toBeCloseTo(4);
  });
});

describe('angular dimensions', () => {
  it('measures two lines and a point of the arc', () => {
    const { ops } = run('dimangular', [obj('L1'), obj('L2'), pt(3, 3)]);
    expect(ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'angular', ids: ['L1', 'L2'], pts: [3, 3] },
    ]);
  });
  it('refuses the same line twice', () => {
    expect(run('dimangular', [obj('L1'), obj('L1')]).errors).toEqual(['sameObject']);
  });
  it('measures three points, the vertex first', () => {
    const { ops } = run('dimangular', [opt('vertex'), pt(0, 0), pt(10, 0), pt(0, 10), pt(4, 4)]);
    expect(ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'angular3p', pts: [0, 0, 10, 0, 0, 10, 4, 4] },
    ]);
  });
  it('shows the sides and the arc that holds the cursor', () => {
    const s = run('dimangular', [opt('vertex'), pt(0, 0), pt(10, 0), pt(0, 10)]).r.state!;
    const inside = previewOf(s, { x: 3, y: 3 });
    expect(inside.filter((x) => x.kind === 'line')).toHaveLength(2);
    expect(inside.find((x) => x.kind === 'arc')).toMatchObject({ a0: 0, a1: 90 });
    const outside = previewOf(s, { x: -3, y: -3 });
    expect(outside.find((x) => x.kind === 'arc')).toMatchObject({ a0: 90, a1: 0 });
    expect(sweepHolds(350, 20, 5)).toBe(true);
    expect(sweepHolds(350, 20, 180)).toBe(false);
  });
});

describe('radius, diameter and ordinate dimensions', () => {
  it('dimensions a circle toward a point', () => {
    expect(run('dimradius', [obj('C1'), pt(9, 9)]).ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'radius', ids: ['C1'], pts: [9, 9] },
    ]);
    expect(run('dimdiameter', [obj('C1'), opt('text'), text('Ø<>'), pt(9, 9)]).ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'diameter', ids: ['C1'], pts: [9, 9], text: 'Ø<>' },
    ]);
    expect(run('dimradius', [pt(1, 1)]).errors).toEqual(['object']);
  });
  it('lets the direction of the leader pick the datum, or the options force it', () => {
    expect(run('dimordinate', [pt(5, 5), pt(5, 20)]).ops).toEqual([
      { op: 'add', type: 'dimension', kind: 'ordinate', axis: 'x', pts: [0, 0, 5, 5, 5, 20] },
    ]);
    expect(run('dimordinate', [pt(5, 5), pt(20, 5)]).ops[0]).toMatchObject({ axis: 'y' });
    expect(run('dimordinate', [pt(5, 5), opt('ydatum'), pt(5, 20)]).ops[0]).toMatchObject({
      axis: 'y',
    });
    expect(ordinateAxis({ x: 0, y: 0 }, { x: 1, y: 9 })).toBe('x');
    expect(run('dimordinate', [pt(5, 5), pt(5, 5)]).errors).toEqual(['zeroLength']);
  });
  it('says what each step expects', () => {
    expect(expects(begin('dimradius', [], DEFAULT_MEMORY).state!)).toEqual({ object: true });
    expect(expects(begin('dimordinate', [], DEFAULT_MEMORY).state!)).toEqual({ point: true });
    expect(expects(run('dimlinear', [pt(0, 0), pt(1, 0), opt('text')]).r.state!)).toEqual({
      text: true,
    });
  });
});

describe('block', () => {
  it('makes a block from the selection: base point, then the name', () => {
    const { ops, remembered } = run('block', [pt(1, 2), text('Plate2')], {
      selection: ['A', 'B'],
      blocks: [PLATE],
    });
    expect(ops).toEqual([
      { op: 'block', name: 'Plate2', ids: ['A', 'B'], baseX: 1, baseY: 2, mode: 'convert' },
    ]);
    expect(remembered).toEqual({ blockMode: 'convert' });
  });
  it('asks for the selection first when there is none', () => {
    const { ops } = run('block', [enter, pt(0, 0), text('X')], { selection: [] });
    expect(ops).toEqual([]);
    const s = begin('block', [], DEFAULT_MEMORY).state!;
    expect(feed(s, enter, { selection: [] }).error).toBe('nothingSelected');
    expect(feed(s, enter, { selection: ['A'] }).state).toMatchObject({ step: 'base', ids: ['A'] });
  });
  it('changes what becomes of the objects at the base point, and remembers it', () => {
    const a = run('block', [opt('keep'), pt(0, 0), text('K')], { selection: ['A'] });
    expect(a.ops[0]).toMatchObject({ mode: 'keep' });
    expect(a.remembered).toEqual({ blockMode: 'keep' });
    expect(
      run('block', [opt('delete'), pt(0, 0), text('D')], { selection: ['A'] }).ops[0],
    ).toMatchObject({ mode: 'delete' });
    // the prompt tells the mode
    const s = begin('block', ['A'], { ...DEFAULT_MEMORY, blockMode: 'delete' }).state!;
    expect(promptOf(s).key).toBe('block_base_delete');
  });
  it('refuses a name that is empty, invalid or taken, in any case', () => {
    const errs = (name: string) =>
      run('block', [pt(0, 0), text(name)], { selection: ['A'], blocks: [PLATE] }).errors;
    expect(errs('  ')).toEqual(['blockName']);
    expect(errs('*D1')).toEqual(['blockNameInvalid']);
    expect(errs('a/b')).toEqual(['blockNameInvalid']);
    expect(errs('plate')).toEqual(['blockExists']);
    expect(blockNameError('Fine', [PLATE])).toBeNull();
    expect(blockNameError('a"b', [])).toBe('blockNameInvalid');
  });
});

describe('insert', () => {
  const at = (rest: Input[], extra: Extra = {}) =>
    run('insert', [text('plate'), ...rest], { blocks: [PLATE], ...extra });
  it('asks the values of the attributes one by one, the constant one has its own', () => {
    const { ops, remembered, r } = at([pt(20, 5), text('42'), enter]);
    expect(ops).toEqual([
      {
        op: 'insert',
        name: 'PLATE',
        pts: [20, 5],
        factor: 1,
        factorY: 1,
        angle: 0,
        attributes: { NUM: '42', MAT: 'steel' },
      },
    ]);
    expect(remembered).toEqual({ insertName: 'PLATE', insertScale: 1, insertRotation: 0 });
    expect(r.state).toBeNull();
  });
  it('prompts with the label of the attribute and its default', () => {
    const s = at([pt(0, 0)]).r.state!;
    expect(promptOf(s)).toEqual({ key: 'insert_attr', params: { tag: 'Number', value: '7' } });
    const next = feed(s, text('1'), { selection: [] }).state!;
    expect(promptOf(next)).toEqual({ key: 'insert_attr', params: { tag: 'MAT', value: 'steel' } });
  });
  it('inserts a block with no attributes at once, with the scale and the rotation of the options', () => {
    const plain: BlockRef = { ...PLATE, name: 'PLAIN', attributes: [] };
    const { ops } = run(
      'insert',
      [text('plain'), opt('scale'), num(2), opt('rotate'), num(90), pt(3, 4)],
      {
        blocks: [plain],
      },
    );
    expect(ops).toEqual([
      { op: 'insert', name: 'PLAIN', pts: [3, 4], factor: 2, factorY: 2, angle: 90 },
    ]);
  });
  it('takes the rotation from two points', () => {
    const plain: BlockRef = { ...PLATE, name: 'PLAIN', attributes: [] };
    const { ops } = run('insert', [text('plain'), opt('rotate'), pt(0, 0), pt(0, 5), pt(1, 1)], {
      blocks: [plain],
    });
    expect(ops[0]).toMatchObject({ angle: 90 });
  });
  it('starts from the scale and the rotation of the last run, and Enter takes the last block', () => {
    const s = begin('insert', [], {
      ...DEFAULT_MEMORY,
      insertName: 'PLATE',
      insertScale: 3,
      insertRotation: 45,
    }).state!;
    expect(promptOf(s)).toEqual({ key: 'insert_name_last', params: { name: 'PLATE' } });
    const r = feed(s, enter, { selection: [], blocks: [PLATE] });
    expect(r.state).toMatchObject({ step: 'point', name: 'PLATE', scale: 3, rotation: 45 });
  });
  it('refuses an unknown block, a bad scale and an empty name with nothing to default to', () => {
    expect(run('insert', [text('nope')], { blocks: [PLATE] }).errors).toEqual(['blockUnknown']);
    expect(at([opt('scale'), num(0)]).errors).toEqual(['factor']);
    expect(run('insert', [text(' ')], { blocks: [PLATE] }).errors).toEqual(['text']);
    expect(run('insert', [enter], { blocks: [PLATE] }).r.state).toBeNull();
  });
  it('shows the box of the block turned and scaled at the cursor', () => {
    const s = at([]).r.state as InsertState;
    // the box is 10 by 4 with its base at (1, 2): the base point lands on the cursor
    const outline = insertOutline({ ...s, scale: 2, rotation: 90 }, { x: 100, y: 100 });
    expect(outline).toHaveLength(4);
    const first = outline[0]!;
    // corner (0, 0) is (-1, -2) from the base: scaled (-2, -4), turned by 90 degrees (4, -2)
    expect(first.x).toBeCloseTo(104);
    expect(first.y).toBeCloseTo(98);
    expect(previewOf(s, { x: 0, y: 0 }).some((x) => x.kind === 'poly')).toBe(true);
  });
});

describe('arrays', () => {
  it('makes a rectangular array of the selection from the numbers asked, Enter keeping the shown ones', () => {
    const { ops, remembered } = run('arrayrect', [num(2), num(5), num(7), num(11)], {
      selection: ['A'],
    });
    expect(ops).toEqual([
      { op: 'array', kind: 'rect', ids: ['A'], rows: 2, cols: 5, dx: 11, dy: 7 },
    ]);
    expect(remembered).toEqual({ arrayRows: 2, arrayCols: 5, arrayRowGap: 7, arrayColGap: 11 });
    const defaults = run('arrayrect', [enter, enter, enter, enter], { selection: ['A'] }).ops;
    expect(defaults).toEqual([
      { op: 'array', kind: 'rect', ids: ['A'], rows: 3, cols: 4, dx: 10, dy: 10 },
    ]);
  });
  it('asks for the selection first, and can switch to the polar one', () => {
    const s = begin('arrayrect', [], DEFAULT_MEMORY).state!;
    const polar = feed(s, opt('polar'), { selection: [] }).state!;
    expect(polar).toMatchObject({ tool: 'arraypolar', step: 'select' });
    const centre = feed(polar, enter, { selection: ['A', 'B'] }).state!;
    expect(centre).toMatchObject({ step: 'center', ids: ['A', 'B'] });
    expect(
      promptOf(feed(s, opt('polar'), { selection: [] }).state!).options?.map((o) => o.key),
    ).toEqual(['rectangular']);
  });
  it('makes a polar array: centre, items, angle, and whether the items turn', () => {
    const { ops, remembered } = run('arraypolar', [pt(5, 5), num(6), num(360)], {
      selection: ['A'],
    });
    expect(ops).toEqual([
      {
        op: 'array',
        kind: 'polar',
        ids: ['A'],
        count: 6,
        baseX: 5,
        baseY: 5,
        angle: 360,
        rotateItems: true,
      },
    ]);
    expect(remembered).toEqual({ arrayCount: 6, arrayAngle: 360, arrayRotate: true });
    const fixed = run('arraypolar', [pt(0, 0), enter, opt('rotateItems'), enter], {
      selection: ['A'],
    }).ops;
    expect(fixed[0]).toMatchObject({ count: 6, angle: 360, rotateItems: false });
    const s = run('arraypolar', [pt(0, 0), num(4)], { selection: ['A'] }).r.state!;
    expect(promptOf(s).key).toBe('array_angle_on');
    expect(promptOf(feed(s, opt('rotateItems'), { selection: [] }).state!).key).toBe(
      'array_angle_off',
    );
  });
  it('refuses what the engine would, before sending it', () => {
    expect(run('arrayrect', [num(0)], { selection: ['A'] }).errors).toEqual(['count']);
    expect(run('arrayrect', [num(1), num(1)], { selection: ['A'] }).errors).toEqual(['arrayOne']);
    expect(run('arrayrect', [num(200), num(200)], { selection: ['A'] }).errors).toEqual([
      'arrayTooLarge',
    ]);
    expect(run('arraypolar', [pt(0, 0), num(1)], { selection: ['A'] }).errors).toEqual([
      'arrayOne',
    ]);
    expect(run('arraypolar', [pt(0, 0), num(30000)], { selection: ['A'] }).errors).toEqual([
      'arrayTooLarge',
    ]);
    expect(run('arraypolar', [pt(0, 0), num(4), num(0)], { selection: ['A'] }).errors).toEqual([
      'angle',
    ]);
    expect(run('arrayrect', [opt('nothing')], { selection: ['A'] }).errors).toEqual(['number']);
  });
  it('shows where the turned items land', () => {
    const s = run('arraypolar', [pt(0, 0), num(4)], { selection: ['A'] }).r.state!;
    const ghosts = previewOf(s, { x: 0, y: 0 });
    expect(ghosts).toHaveLength(3);
    expect(polarStep(4, 360)).toBe(90);
    expect(polarStep(4, 180)).toBe(60);
  });
});

describe('draw order', () => {
  it('puts the selection in front or at the back at once', () => {
    expect(run('draworder', [opt('front')], { selection: ['A', 'B'] }).ops).toEqual([
      { op: 'drawOrder', ids: ['A', 'B'], mode: 'front' },
    ]);
    expect(run('draworder', [opt('back')], { selection: ['A'] }).ops).toEqual([
      { op: 'drawOrder', ids: ['A'], mode: 'back' },
    ]);
  });
  it('asks for the object to go above or under', () => {
    expect(run('draworder', [opt('above'), obj('R')], { selection: ['A'] }).ops).toEqual([
      { op: 'drawOrder', ids: ['A'], mode: 'above', ref: 'R' },
    ]);
    expect(run('draworder', [opt('below'), obj('R')], { selection: ['A'] }).ops[0]).toMatchObject({
      mode: 'below',
    });
    expect(run('draworder', [opt('above'), obj('A')], { selection: ['A'] }).errors).toEqual([
      'sameObject',
    ]);
    const s = run('draworder', [opt('below')], { selection: ['A'] }).r.state!;
    expect(promptOf(s).key).toBe('draworder_ref_below');
  });
  it('selects first when nothing is selected, and refuses text at the mode step', () => {
    const s = begin('draworder', [], DEFAULT_MEMORY).state!;
    expect(feed(s, enter, { selection: [] }).error).toBe('nothingSelected');
    expect(feed(s, enter, { selection: ['A'] }).state).toMatchObject({ step: 'mode' });
    const mode = begin('draworder', ['A'], DEFAULT_MEMORY).state!;
    expect(feed(mode, text('zz'), { selection: ['A'] }).error).toBe('drawOrderMode');
  });
});

describe('match properties', () => {
  const info = { layer: 'WALLS', color: 1, trueColor: -1, linetype: 'DASHED', lineweight: 50 };
  it('describes the source, then copies its properties onto each object clicked, until Enter', () => {
    let r = begin('matchprop', [], DEFAULT_MEMORY);
    r = feed(r.state!, obj('S'), { selection: [] });
    expect(r.describe).toBe('S');
    // nothing is accepted while the engine answers
    expect(feed(r.state!, obj('X'), { selection: [] }).error).toBe('wait');
    r = feed(r.state!, { kind: 'props', props: matchProps(info) }, { selection: [] });
    const a = feed(r.state!, obj('T1'), { selection: [] });
    expect(a.ops).toEqual([
      {
        op: 'setProps',
        ids: ['T1'],
        props: { layer: 'WALLS', color: 1, trueColor: -1, linetype: 'DASHED', lineweight: 50 },
      },
    ]);
    expect(a.state).not.toBeNull();
    expect(feed(a.state!, enter, { selection: [] }).state).toBeNull();
  });
  it('wants an object at both steps', () => {
    expect(run('matchprop', [pt(1, 1)]).errors).toEqual(['object']);
  });
});

describe('command line', () => {
  it('reads the aliases of the third wave', () => {
    const tools: Record<string, string> = {
      h: 'hatch',
      bh: 'hatch',
      hatch: 'hatch',
      dli: 'dimlinear',
      dal: 'dimaligned',
      dan: 'dimangular',
      dra: 'dimradius',
      ddi: 'dimdiameter',
      dor: 'dimordinate',
      b: 'block',
      i: 'insert',
      ar: 'arrayrect',
      arrayrect: 'arrayrect',
      arraypolar: 'arraypolar',
      dr: 'draworder',
      ma: 'matchprop',
    };
    for (const [word, tool] of Object.entries(tools))
      expect(parseCommand(word)).toEqual({ kind: 'tool', tool });
  });
  it('takes a typed option at each new step, and a typed name or number where one is asked', () => {
    const labels = { objects: 'Objects', vertex: 'Vertex' };
    expect(parseInput(begin('hatch', [], DEFAULT_MEMORY).state!, 'o', null, labels)).toEqual({
      kind: 'option',
      key: 'objects',
    });
    expect(parseInput(begin('dimangular', [], DEFAULT_MEMORY).state!, 'v', null, labels)).toEqual({
      kind: 'option',
      key: 'vertex',
    });
    const name = begin('insert', [], DEFAULT_MEMORY).state!;
    expect(parseInput(name, 'Plate', null)).toEqual({ kind: 'text', text: 'Plate' });
    const rows = begin('arrayrect', ['A'], DEFAULT_MEMORY).state!;
    expect(parseInput(rows, '4', null)).toEqual({ kind: 'number', n: 4 });
    expect(parseInput(rows, '', null)).toEqual({ kind: 'enter' });
    const mode = begin('draworder', ['A'], DEFAULT_MEMORY).state!;
    expect(matchOption(promptOf(mode).options ?? [], 'u')).toBe('below');
    expect(matchOption(promptOf(mode).options ?? [], 'f')).toBe('front');
  });
});
