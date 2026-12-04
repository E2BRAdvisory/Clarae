import { describe, expect, it } from 'vitest';
import {
  anchorOf,
  begin,
  expects,
  feed,
  previewOf,
  promptOf,
  type Input,
  type Result,
  type ToolName,
  type ToolState,
} from './tools';

const pt = (x: number, y: number): Input => ({ kind: 'point', p: { x, y } });
const num = (n: number): Input => ({ kind: 'number', n });
const enter: Input = { kind: 'enter' };
const text = (s: string): Input => ({ kind: 'text', text: s });

/** Runs a tool through inputs; returns the last result and every op produced. */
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

const stateOf = (r: Result): ToolState => {
  if (!r.state) throw new Error('tool is over');
  return r.state;
};

describe('line', () => {
  it('makes one op per segment and chains until Enter', () => {
    const { r, ops } = run('line', [pt(0, 0), pt(10, 0), pt(10, 5), enter]);
    expect(ops).toEqual([
      { op: 'add', type: 'line', pts: [0, 0, 10, 0] },
      { op: 'add', type: 'line', pts: [10, 0, 10, 5] },
    ]);
    expect(r.state).toBeNull();
  });

  it('refuses a zero length segment and stays', () => {
    const { r, ops } = run('line', [pt(1, 1), pt(1, 1)]);
    expect(r.error).toBe('zeroLength');
    expect(r.state).not.toBeNull();
    expect(ops).toEqual([]);
  });

  it('is cancelled by Esc without ops', () => {
    const { r, ops } = run('line', [pt(0, 0), { kind: 'cancel' }]);
    expect(r.state).toBeNull();
    expect(ops).toEqual([]);
  });
});

describe('pline', () => {
  it('commits on Enter, and closes with C', () => {
    expect(run('pline', [pt(0, 0), pt(4, 0), pt(4, 3), enter]).ops).toEqual([
      { op: 'add', type: 'polyline', pts: [0, 0, 4, 0, 4, 3] },
    ]);
    expect(run('pline', [pt(0, 0), pt(4, 0), pt(4, 3), text('c')]).ops).toEqual([
      { op: 'add', type: 'polyline', pts: [0, 0, 4, 0, 4, 3], closed: true },
    ]);
  });
  it('needs two points', () => {
    expect(run('pline', [pt(0, 0), enter]).ops).toEqual([]);
    expect(run('pline', [pt(0, 0), text('c')]).r.error).toBe('plineTooShort');
  });
});

describe('circle, arc, rect', () => {
  it('circle takes a radius by number or by point', () => {
    expect(run('circle', [pt(1, 2), num(3)]).ops).toEqual([
      { op: 'add', type: 'circle', pts: [1, 2, 3] },
    ]);
    expect(run('circle', [pt(0, 0), pt(3, 4)]).ops).toEqual([
      { op: 'add', type: 'circle', pts: [0, 0, 5] },
    ]);
    expect(run('circle', [pt(0, 0), num(0)]).r.error).toBe('radius');
    expect(run('circle', [pt(0, 0), num(-1)]).r.error).toBe('radius');
  });

  it('arc is center, start (radius and angle), end angle', () => {
    const { ops } = run('arc', [pt(0, 0), pt(0, 5), pt(-5, 0)]);
    expect(ops).toEqual([{ op: 'add', type: 'arc', pts: [0, 0, 5, 90, 180] }]);
    expect(run('arc', [pt(0, 0), num(2), num(270)]).ops[0]?.pts).toEqual([0, 0, 2, 0, 270]);
    expect(run('arc', [pt(0, 0), pt(1, 0), pt(2, 0)]).r.error).toBe('zeroSweep');
  });

  it('rect is two corners with area', () => {
    expect(run('rect', [pt(0, 0), pt(4, 3)]).ops).toEqual([
      { op: 'add', type: 'rect', pts: [0, 0, 4, 3] },
    ]);
    expect(run('rect', [pt(0, 0), pt(4, 0)]).r.error).toBe('flatRect');
  });
});

describe('text', () => {
  it('asks point, height, rotation, content', () => {
    const { ops } = run('text', [pt(1, 1), num(5), num(30), text('  Hello ')]);
    expect(ops).toEqual([
      { op: 'add', type: 'text', pts: [1, 1], text: 'Hello', height: 5, rotation: 30 },
    ]);
  });
  it('takes the defaults on Enter, and drops an empty text', () => {
    const { ops } = run('text', [pt(0, 0), enter, enter, text('A')]);
    expect(ops[0]).toMatchObject({ height: 2.5, rotation: 0, text: 'A' });
    expect(run('text', [pt(0, 0), enter, enter, text('   ')]).ops).toEqual([]);
  });
  it('reads height and rotation from a point', () => {
    const { ops } = run('text', [pt(0, 0), pt(0, 4), pt(0, 1), text('x')]);
    expect(ops[0]).toMatchObject({ height: 4, rotation: 90 });
  });
});

describe('transforms', () => {
  const sel = ['A', 'B'];

  it('wait for a selection and then Enter', () => {
    let r = begin('move', []);
    expect(expects(stateOf(r))).toEqual({ objects: true });
    r = feed(stateOf(r), enter, { selection: [] });
    expect(r.error).toBe('nothingSelected');
    r = feed(stateOf(r), enter, { selection: sel });
    expect(promptOf(stateOf(r)).key).toBe('base');
  });

  it('skip the selection step when something is selected', () => {
    expect(promptOf(stateOf(begin('move', sel))).key).toBe('base');
  });

  it('move and copy use the displacement of two points', () => {
    expect(run('move', [pt(1, 1), pt(4, 5)], sel).ops).toEqual([
      { op: 'move', ids: sel, dx: 3, dy: 4 },
    ]);
    const { r, ops } = run('copy', [pt(0, 0), pt(1, 0), pt(2, 0), enter], sel);
    expect(ops.map((o) => [o.op, o.dx])).toEqual([
      ['copy', 1],
      ['copy', 2],
    ]);
    expect(r.state).toBeNull();
  });

  it('rotate takes an angle by number or by point', () => {
    expect(run('rotate', [pt(1, 1), num(45)], sel).ops).toEqual([
      { op: 'rotate', ids: sel, baseX: 1, baseY: 1, angle: 45 },
    ]);
    expect(run('rotate', [pt(0, 0), pt(0, 3)], sel).ops[0]?.angle).toBe(90);
  });

  it('scale takes a positive factor', () => {
    expect(run('scale', [pt(0, 0), num(2)], sel).ops).toEqual([
      { op: 'scale', ids: sel, baseX: 0, baseY: 0, factor: 2 },
    ]);
    expect(run('scale', [pt(0, 0), num(0)], sel).r.error).toBe('factor');
  });

  it('erase acts at once on a selection, else waits for Enter', () => {
    const now = begin('erase', sel);
    expect(now.ops).toEqual([{ op: 'erase', ids: sel }]);
    expect(now.state).toBeNull();
    let r = begin('erase', []);
    expect(r.state).not.toBeNull();
    r = feed(stateOf(r), enter, { selection: ['Z'] });
    expect(r.ops).toEqual([{ op: 'erase', ids: ['Z'] }]);
  });
});

describe('offset', () => {
  it('asks distance, object, side, and goes on with the next object', () => {
    let r = begin('offset', []);
    r = feed(stateOf(r), num(2), { selection: [] });
    r = feed(stateOf(r), { kind: 'object', id: 'H1' }, { selection: [] });
    r = feed(stateOf(r), pt(3, 4), { selection: [] });
    expect(r.ops).toEqual([{ op: 'offset', ids: ['H1'], distance: 2, thruX: 3, thruY: 4 }]);
    expect(promptOf(stateOf(r)).key).toBe('offset_object');
    r = feed(stateOf(r), enter, { selection: [] });
    expect(r.state).toBeNull();
  });
  it('refuses a bad distance', () => {
    expect(run('offset', [num(-1)]).r.error).toBe('distance');
  });
});

describe('zoom', () => {
  it('E zooms to the extents', () => {
    expect(run('zoom', [text('E')]).r.action).toBe('zoomExtents');
    expect(run('zoom', [text('q')]).r.error).toBe('zoomOption');
  });
});

describe('preview and anchors', () => {
  it('draws the rubber band without any op', () => {
    const l = stateOf(run('line', [pt(1, 1)]).r);
    expect(anchorOf(l)).toEqual({ x: 1, y: 1 });
    expect(previewOf(l, { x: 5, y: 1 })).toEqual([
      { kind: 'line', a: { x: 1, y: 1 }, b: { x: 5, y: 1 } },
    ]);
    const c = stateOf(run('circle', [pt(0, 0)]).r);
    expect(previewOf(c, { x: 3, y: 4 })).toEqual([{ kind: 'circle', c: { x: 0, y: 0 }, r: 5 }]);
    expect(previewOf(stateOf(begin('line', [])), { x: 0, y: 0 })).toEqual([]);
  });

  it('shows a moved ghost of the selection while moving, rotating and scaling', () => {
    const mv = stateOf(run('move', [pt(0, 0)], ['A']).r);
    const g = previewOf(mv, { x: 2, y: 3 }).find((s) => s.kind === 'ghost');
    expect(g).toMatchObject({ kind: 'ghost', ids: ['A'], m: { e: 2, f: 3 } });
    const sc = stateOf(run('scale', [pt(0, 0)], ['A']).r);
    expect(previewOf(sc, { x: 2, y: 0 }).find((s) => s.kind === 'ghost')).toMatchObject({
      m: { a: 2, d: 2 },
    });
  });
});
