import { describe, expect, it } from 'vitest';
import { parseCommand, parseInput } from './commandParser';
import {
  begin,
  expects,
  feed,
  promptOf,
  previewOf,
  type Input,
  type Result,
  type ToolName,
  type ToolState,
} from './tools';
import { CONSTRAINT_TOOLS } from './toolsConstraint';

const ctx = { selection: [] as string[] };
const start = (name: ToolName): ToolState => {
  const r = begin(name, []);
  if (!r.state) throw new Error('no state');
  return r.state;
};
const step = (s: ToolState, input: Input): Result => feed(s, input, ctx);
const obj = (id: string, x = 0, y = 0): Input => ({ kind: 'object', id, p: { x, y } });

describe('MVIEW', () => {
  it('takes two corners and makes an addViewport op', () => {
    const a = step(start('mview'), { kind: 'point', p: { x: 10, y: 10 } });
    expect(promptOf(a.state as ToolState).key).toBe('mview_second');
    const b = step(a.state as ToolState, { kind: 'point', p: { x: 110, y: 90 } });
    expect(b.state).toBeNull();
    expect(b.ops).toEqual([{ op: 'addViewport', rect: [10, 10, 110, 90] }]);
  });

  it('refuses a rectangle with no area and shows the rubber band', () => {
    const a = step(start('mview'), { kind: 'point', p: { x: 10, y: 10 } }).state as ToolState;
    expect(step(a, { kind: 'point', p: { x: 10, y: 50 } }).error).toBe('flatRect');
    expect(previewOf(a, { x: 20, y: 30 })).toEqual([
      {
        kind: 'poly',
        pts: [
          { x: 10, y: 10 },
          { x: 20, y: 10 },
          { x: 20, y: 30 },
          { x: 10, y: 30 },
        ],
        closed: true,
      },
    ]);
    expect(step(a, { kind: 'enter' }).state).toBeNull();
  });

  it('has its aliases', () => {
    expect(parseCommand('MV')).toEqual({ kind: 'tool', tool: 'mview' });
    expect(parseCommand('mview')).toEqual({ kind: 'tool', tool: 'mview' });
  });
});

describe('the window of a plot', () => {
  it('gives the corners drawn, or none when it is cancelled', () => {
    const a = step(start('plotwindow'), { kind: 'point', p: { x: 0, y: 0 } }).state as ToolState;
    expect(step(a, { kind: 'point', p: { x: 40, y: 30 } }).plotWindow).toEqual({
      a: { x: 0, y: 0 },
      b: { x: 40, y: 30 },
    });
    expect(step(a, { kind: 'cancel' }).state).toBeNull();
    expect(step(start('plotwindow'), { kind: 'enter' }).plotWindow).toBeNull();
  });
});

describe('the constraint tools', () => {
  it('has the twelve tools and the names AutoCAD gives them', () => {
    expect(Object.values(CONSTRAINT_TOOLS)).toHaveLength(12);
    for (const [word, tool] of [
      // (word, tool)
      ['gccoincident', 'conCoincident'],
      ['gcconcentric', 'conConcentric'],
      ['gchorizontal', 'conHorizontal'],
      ['gcvertical', 'conVertical'],
      ['gcparallel', 'conParallel'],
      ['gcperpendicular', 'conPerpendicular'],
      ['gctangent', 'conTangent'],
      ['gcequal', 'conEqual'],
      ['gcfix', 'conFix'],
      ['dclinear', 'conDistance'],
      ['dcaligned', 'conDistance'],
      ['dcradius', 'conRadius'],
      ['dcangular', 'conAngle'],
    ] as const)
      expect(parseCommand(word)).toEqual({ kind: 'tool', tool });
  });

  it('a geometric one ends when it has what it needs', () => {
    const a = step(start('conParallel'), obj('A', 1, 1));
    expect(promptOf(a.state as ToolState).key).toBe('con_parallel_2');
    const b = step(a.state as ToolState, obj('B', 2, 2));
    expect(b.state).toBeNull();
    expect(b.constrain).toEqual({
      type: 'parallel',
      picks: [
        { id: 'A', p: { x: 1, y: 1 } },
        { id: 'B', p: { x: 2, y: 2 } },
      ],
    });
    const h = step(start('conHorizontal'), obj('A', 3, 0));
    expect(h.constrain).toMatchObject({ type: 'horizontal', picks: [{ id: 'A' }] });
  });

  it('a typed point stands for the object there', () => {
    const s = start('conHorizontal');
    expect(expects(s)).toEqual({ object: true, pickPoint: true });
    expect(parseInput(s, '5,0', null)).toEqual({ kind: 'point', p: { x: 5, y: 0 } });
    expect(step(s, { kind: 'point', p: { x: 5, y: 0 } }).constrain).toEqual({
      type: 'horizontal',
      picks: [{ p: { x: 5, y: 0 } }],
    });
    // nothing else is understood at the pick
    expect(step(s, { kind: 'number', n: 3 }).error).toBe('object');
  });

  it('a dimensional one asks for the value: a number, Enter for the measure now, or a reference', () => {
    let s = step(start('conDistance'), obj('A', 0, 0)).state as ToolState;
    s = step(s, obj('B', 9, 9)).state as ToolState;
    expect(promptOf(s)).toMatchObject({
      key: 'con_value_distance',
      options: [{ key: 'reference' }],
    });
    expect(expects(s)).toEqual({ number: true, text: true });
    expect(step(s, { kind: 'number', n: 50 }).constrain).toMatchObject({
      type: 'distance',
      value: 50,
    });
    const measure = step(s, { kind: 'enter' }).constrain;
    expect(measure?.type).toBe('distance');
    expect(measure && 'value' in measure).toBe(false);
    expect(step(s, { kind: 'option', key: 'reference' }).constrain).toMatchObject({
      reference: true,
    });
    expect(step(s, { kind: 'number', n: 0 }).error).toBe('distance');
    expect(step(s, { kind: 'number', n: -4 }).error).toBe('distance');
    expect(step(s, { kind: 'point', p: { x: 1, y: 1 } }).error).toBe('distance');
  });

  it('a distance of one line takes Enter after the pick', () => {
    const a = step(start('conDistance'), obj('A', 5, 0)).state as ToolState;
    const v = step(a, { kind: 'enter' });
    expect(v.state).toMatchObject({ tool: 'conDistance', step: 'value' });
    expect(step(v.state as ToolState, { kind: 'number', n: 12 }).constrain).toEqual({
      type: 'distance',
      picks: [{ id: 'A', p: { x: 5, y: 0 } }],
      value: 12,
    });
    // Enter before any pick ends the tool
    expect(step(start('conDistance'), { kind: 'enter' }).state).toBeNull();
  });

  it('the radius must be positive and the angle may be any number', () => {
    const r = step(start('conRadius'), obj('C', 1, 1)).state as ToolState;
    expect(step(r, { kind: 'number', n: 0 }).error).toBe('radius');
    expect(step(r, { kind: 'number', n: 7 }).constrain).toMatchObject({ type: 'radius', value: 7 });
    let g = step(start('conAngle'), obj('A', 0, 0)).state as ToolState;
    g = step(g, obj('B', 1, 1)).state as ToolState;
    expect(step(g, { kind: 'number', n: -30 }).constrain).toMatchObject({
      type: 'angle',
      value: -30,
    });
    expect(step(g, { kind: 'text', text: 'x' }).error).toBe('angle');
  });

  it('marks the picks while it waits', () => {
    const a = step(start('conCoincident'), obj('A', 3, 4)).state as ToolState;
    expect(previewOf(a, { x: 0, y: 0 })).toEqual([{ kind: 'mark', p: { x: 3, y: 4 } }]);
  });
});
