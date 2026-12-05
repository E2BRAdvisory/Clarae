import { describe, expect, it } from 'vitest';
import { matchOption, parseInput } from './commandParser';
import { begin, feed, previewOf, promptOf, type Input, type Result, type ToolName } from './tools';
import { reflection } from './toolsModify';
import { polygonPoints } from './toolsDraw';

const pt = (x: number, y: number): Input => ({ kind: 'point', p: { x, y } });
const num = (n: number): Input => ({ kind: 'number', n });
const enter: Input = { kind: 'enter' };
const opt = (key: string): Input => ({ kind: 'option', key });
const obj = (id: string, x: number, y: number): Input => ({ kind: 'object', id, p: { x, y } });

function run(tool: ToolName, inputs: Input[], selection: string[] = []) {
  let r: Result = begin(tool, selection);
  const ops = [...(r.ops ?? [])];
  for (const i of inputs) {
    if (!r.state) break;
    r = feed(r.state, i, { selection });
    ops.push(...(r.ops ?? []));
  }
  return { r, ops };
}

describe('trim and extend', () => {
  it('takes the selection as edges and trims each click, until Enter', () => {
    const { r, ops } = run('trim', [enter, obj('A', 8, 0), obj('B', 0, 3), enter], ['E1', 'E2']);
    expect(ops).toEqual([
      { op: 'trim', ids: ['A'], edges: ['E1', 'E2'], picks: [8, 0] },
      { op: 'trim', ids: ['B'], edges: ['E1', 'E2'], picks: [0, 3] },
    ]);
    expect(r.state).toBeNull();
  });
  it('Enter with no edges means every object; the Edge option extends them', () => {
    const { ops, r } = run('extend', [enter, opt('edge'), obj('A', 3, 0)]);
    expect(ops).toEqual([{ op: 'extend', ids: ['A'], extendEdges: true, picks: [3, 0] }]);
    expect(r.clearSelection).toBeUndefined();
  });
});

describe('fillet and chamfer', () => {
  it('asks the radius as an option and remembers it', () => {
    const a = run('fillet', [opt('radius'), num(2)]);
    expect(a.r.remember).toEqual({ radius: 2 });
    const b = run('fillet', [opt('radius'), num(2), obj('A', 1, 0), obj('B', 0, 1)]);
    expect(b.ops).toEqual([{ op: 'fillet', ids: ['A', 'B'], radius: 2, picks: [1, 0, 0, 1] }]);
  });
  it('refuses the same object twice and a negative radius', () => {
    expect(run('fillet', [obj('A', 0, 0), obj('A', 1, 1)]).r.error).toBe('sameObject');
    expect(run('fillet', [opt('radius'), num(-1)]).r.error).toBe('distanceZero');
  });
  it('chamfer takes two distances and can keep the originals', () => {
    const { ops } = run('chamfer', [
      opt('distance'),
      num(2),
      num(3),
      opt('trim'),
      obj('A', 1, 0),
      obj('B', 0, 1),
    ]);
    expect(ops).toEqual([
      {
        op: 'chamfer',
        ids: ['A', 'B'],
        distance: 2,
        distance2: 3,
        picks: [1, 0, 0, 1],
        noTrim: true,
      },
    ]);
  });
});

describe('mirror, stretch, break, join, explode', () => {
  it('mirror asks whether to delete the source, No by default', () => {
    expect(run('mirror', [pt(0, 0), pt(0, 5), enter], ['A']).ops).toEqual([
      { op: 'mirror', ids: ['A'], pts: [0, 0, 0, 5] },
    ]);
    expect(run('mirror', [pt(0, 0), pt(0, 5), opt('yes')], ['A']).ops[0]).toMatchObject({
      deleteSource: true,
    });
  });
  it('mirror previews the objects reflected across the axis', () => {
    const r = begin('mirror', ['A']);
    const s = feed(r.state!, pt(0, 0), { selection: ['A'] }).state!;
    const shapes = previewOf(s, { x: 1, y: 0 });
    expect(shapes[1]).toMatchObject({ kind: 'ghost', ids: ['A'] });
    const m = reflection({ x: 0, y: 0 }, { x: 1, y: 0 });
    expect(m.d).toBeCloseTo(-1);
  });
  it('stretch asks the engine for the crossing window, then the move', () => {
    let r = begin('stretch', []);
    r = feed(r.state!, pt(0, 0), { selection: [] });
    r = feed(r.state!, pt(10, 10), { selection: [] });
    expect(r.crossing).toEqual({ a: { x: 0, y: 0 }, b: { x: 10, y: 10 } });
    r = feed(r.state!, { kind: 'ids', ids: ['A'] }, { selection: [] });
    r = feed(r.state!, pt(0, 0), { selection: [] });
    r = feed(r.state!, pt(5, 0), { selection: [] });
    expect(r.ops).toEqual([{ op: 'stretch', ids: ['A'], pts: [0, 0, 10, 10], dx: 5, dy: 0 }]);
  });
  it('stretch with nothing in the window starts the window again', () => {
    let r = begin('stretch', []);
    r = feed(r.state!, pt(0, 0), { selection: [] });
    r = feed(r.state!, pt(10, 10), { selection: [] });
    r = feed(r.state!, { kind: 'ids', ids: [] }, { selection: [] });
    expect(r.error).toBe('nothingFound');
    expect(promptOf(r.state!).key).toBe('stretch_c1');
  });
  it('break at one point or between two', () => {
    expect(run('break', [obj('A', 4, 1), pt(7, 5)]).ops).toEqual([
      { op: 'break', ids: ['A'], pts: [4, 1, 7, 5] },
    ]);
    expect(run('break', [obj('A', 4, 1), opt('atPoint')]).ops).toEqual([
      { op: 'break', ids: ['A'], pts: [4, 1] },
    ]);
    expect(run('break', [obj('A', 4, 1), opt('first'), pt(2, 1), pt(6, 1)]).ops).toEqual([
      { op: 'break', ids: ['A'], pts: [2, 1, 6, 1] },
    ]);
  });
  it('join needs two objects; explode goes straight on with a selection', () => {
    expect(run('join', [enter], ['A']).r.error).toBe('joinTwo');
    expect(run('join', [], ['A', 'B']).ops).toEqual([{ op: 'join', ids: ['A', 'B'] }]);
    expect(run('explode', [], ['P']).ops).toEqual([{ op: 'explode', ids: ['P'] }]);
    expect(run('explode', [enter], []).r.error).toBe('nothingSelected');
  });
});

describe('the new drawing tools', () => {
  it('ellipse by center and axis; the longer axis wins', () => {
    expect(run('ellipse', [pt(0, 0), pt(10, 0), num(5)]).ops).toEqual([
      { op: 'add', type: 'ellipse', pts: [0, 0, 10, 0, 0.5] },
    ]);
    const swapped = run('ellipse', [pt(0, 0), pt(4, 0), num(8)]).ops[0];
    expect(swapped?.pts?.[4]).toBeCloseTo(0.5);
    expect(swapped?.pts?.[3]).toBeCloseTo(8);
  });
  it('ellipse by axis endpoints finds the center', () => {
    const { ops } = run('ellipse', [opt('axis'), pt(0, 0), pt(10, 0), num(2.5)]);
    expect(ops).toEqual([{ op: 'add', type: 'ellipse', pts: [5, 0, 5, 0, 0.5] }]);
  });
  it('point goes on until Enter', () => {
    const { ops, r } = run('point', [pt(1, 1), pt(2, 2), enter]);
    expect(ops).toHaveLength(2);
    expect(r.state).toBeNull();
  });
  it('spline by control or fit points, closed on request', () => {
    expect(run('spline', [pt(0, 0), pt(1, 1), pt(2, 0), pt(3, 1), enter]).ops).toEqual([
      { op: 'add', type: 'spline', pts: [0, 0, 1, 1, 2, 0, 3, 1], degree: 3 },
    ]);
    expect(run('spline', [opt('fit'), pt(0, 0), pt(1, 1), enter]).ops[0]).toMatchObject({
      fit: true,
      degree: 1,
    });
    expect(run('spline', [pt(0, 0), pt(1, 1), enter]).r.error).toBe('splineTooShort');
    expect(run('spline', [pt(0, 0), pt(1, 1), pt(2, 0), opt('close')]).ops[0]).toMatchObject({
      closed: true,
    });
  });
  it('polygon: sides, center, inscribed or circumscribed, or one edge', () => {
    expect(run('polygon', [num(6), pt(0, 0), enter, pt(5, 0)]).ops).toEqual([
      { op: 'add', type: 'polygon', sides: 6, pts: [0, 0, 5, 0] },
    ]);
    expect(run('polygon', [num(5), pt(0, 0), opt('circumscribed'), num(2)]).ops[0]).toMatchObject({
      circumscribed: true,
      pts: [0, 0, 2, 0],
    });
    expect(run('polygon', [num(3), opt('edge'), pt(0, 0), pt(4, 0)]).ops).toEqual([
      { op: 'add', type: 'polygon', sides: 3, edge: true, pts: [0, 0, 4, 0] },
    ]);
    expect(run('polygon', [num(2)]).r.error).toBe('sides');
    expect(run('polygon', [num(5), pt(0, 0), enter, pt(1, 0)]).ops).toHaveLength(1);
    const remembered = run('polygon', [num(7)]).r.remember;
    expect(remembered).toEqual({ sides: 7 });
    expect(polygonPoints({ x: 0, y: 0 }, { x: 1, y: 0 }, 4, false)).toHaveLength(4);
  });
  it('mtext: a box and the text, top left corner first', () => {
    const { ops } = run('mtext', [pt(10, 0), pt(0, 6), { kind: 'text', text: 'a\\Pb' }]);
    expect(ops).toEqual([
      {
        op: 'add',
        type: 'mtext',
        pts: [0, 6],
        text: 'a\nb',
        height: 2.5,
        width: 10,
        attach: 1,
      },
    ]);
  });
  it('xline and ray make one line per point through, until Enter', () => {
    expect(run('xline', [pt(0, 0), pt(1, 1), pt(1, 0), enter]).ops).toEqual([
      { op: 'add', type: 'xline', pts: [0, 0, 1, 1] },
      { op: 'add', type: 'xline', pts: [0, 0, 1, 0] },
    ]);
    expect(run('ray', [pt(0, 0), pt(2, 0)]).ops[0]).toMatchObject({ type: 'ray' });
  });
  it('circles and arcs by construction ask the engine and keep to the order of the picks', () => {
    expect(run('circle', [opt('3p'), pt(0, 0), pt(2, 0), pt(1, 1)]).r.construct).toEqual({
      kind: 'circle-3p',
      pts: [0, 0, 2, 0, 1, 1],
    });
    expect(run('circle', [opt('2p'), pt(0, 0), pt(4, 0)]).r.construct).toEqual({
      kind: 'circle-2p',
      pts: [0, 0, 4, 0],
    });
    expect(run('arc', [opt('3p'), pt(0, 0), pt(1, 1), pt(2, 0)]).r.construct?.kind).toBe('arc-3p');
    const ttr = run('circle', [opt('ttr'), obj('A', 1, 0), obj('B', 0, 1), num(3)]).r.construct;
    expect(ttr).toEqual({ kind: 'circle-ttr', ids: ['A', 'B'], radius: 3, picks: [1, 0, 0, 1] });
  });
});

describe('measure tools', () => {
  it('dist, id, area by points or by objects, list', () => {
    expect(run('dist', [pt(0, 0), pt(3, 4)]).r.measure).toEqual({
      kind: 'dist',
      pts: [0, 0, 3, 4],
    });
    expect(run('id', [pt(1, 2)]).r.measure).toEqual({ kind: 'id', pts: [1, 2] });
    expect(run('area', [pt(0, 0), pt(4, 0), pt(4, 3), enter]).r.measure).toEqual({
      kind: 'area',
      pts: [0, 0, 4, 0, 4, 3],
    });
    expect(run('area', [pt(0, 0), enter]).r.error).toBe('areaTooShort');
    expect(run('area', [opt('object'), enter], ['A']).r.measure).toEqual({
      kind: 'area',
      ids: ['A'],
    });
    expect(run('list', [], ['A', 'B']).r.measure).toEqual({ kind: 'list', ids: ['A', 'B'] });
  });
});

describe('zoom options', () => {
  it('window takes two corners; previous and extents run at once', () => {
    expect(run('zoom', [opt('window'), pt(0, 0), pt(10, 5)]).r.zoomWindow).toEqual({
      a: { x: 0, y: 0 },
      b: { x: 10, y: 5 },
    });
    expect(run('zoom', [pt(0, 0), pt(2, 2)]).r.zoomWindow).toBeDefined();
    expect(run('zoom', [opt('previous')]).r.action).toBe('zoomPrevious');
    expect(run('zoom', [opt('extents')]).r.action).toBe('zoomExtents');
  });
});

describe('options typed at the prompt', () => {
  const fillet = begin('fillet', []).state!;
  it('match by key, letter, translated name or a unique prefix', () => {
    const o = promptOf(fillet).options ?? [];
    expect(matchOption(o, 'r')).toBe('radius');
    expect(matchOption(o, 'Radius')).toBe('radius');
    expect(matchOption(o, 'raggio', { radius: 'Raggio' })).toBe('radius');
    expect(matchOption(o, 'rad')).toBe('radius');
    expect(matchOption(o, 'x')).toBeNull();
    expect(parseInput(fillet, 't', null)).toEqual({ kind: 'option', key: 'trim' });
  });
});
