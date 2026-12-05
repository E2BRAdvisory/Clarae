import { describe, expect, it } from 'vitest';
import type { SparklineGroup } from '../app/sheetModel';
import { groupExtent, sparkColor, sparkPaints, sparkShapes } from './sparkline';

const group = (over: Partial<SparklineGroup> = {}): SparklineGroup => ({
  type: 'line',
  displayEmptyCellsAs: 'gap',
  lineWeight: 0.75,
  minAxis: 'individual',
  maxAxis: 'individual',
  sparklines: [],
  ...over,
});

describe('sparkColor', () => {
  it('takes an RGB, a theme color with its tint, or the automatic one', () => {
    expect(sparkColor({ rgb: '#00ff00' }, '#111111')).toBe('#00ff00');
    expect(sparkColor({ theme: 5 }, '#111111')).toBe('#ed7d31');
    expect(sparkColor({ theme: 1, tint: 0.5 }, '#111111')).toBe('#808080');
    expect(sparkColor({ auto: true }, '#111111')).toBe('#111111');
    expect(sparkColor(undefined, '#111111')).toBe('#111111');
  });
});

describe('sparkShapes', () => {
  it('draws a line from the first point to the last, rising with the values', () => {
    const [s] = sparkShapes(group(), { points: [1, 2, 3] }, 10, 20, 64, 20, null);
    expect(s?.t).toBe('line');
    if (s?.t !== 'line') return;
    expect(s.pts).toHaveLength(3);
    expect(s.pts[0]![0]).toBeCloseTo(12);
    expect(s.pts[2]![0]).toBeCloseTo(72);
    expect(s.pts[2]![1]).toBeLessThan(s.pts[0]![1]); // higher on screen
    expect(s.color).toBe('#376092');
  });

  it('breaks the line at a blank, joins it when the group spans, and sets it to zero when asked', () => {
    const pts = { points: [1, null, 3, 4] };
    const lines = (g: SparklineGroup) =>
      sparkShapes(g, pts, 0, 0, 64, 20, null).filter((s) => s.t === 'line');
    expect(lines(group())).toHaveLength(1); // 3,4 is a line; 1 alone is not one
    expect(lines(group({ displayEmptyCellsAs: 'span' }))).toHaveLength(1);
    const zero = lines(group({ displayEmptyCellsAs: 'zero' }))[0];
    expect(zero?.t === 'line' && zero.pts.length).toBe(4);
  });

  it('marks the high, low, first, last and negative points and the markers', () => {
    const dots = sparkShapes(
      group({ high: true, low: true, first: true, last: true }),
      { points: [2, 5, 1, 3] },
      0,
      0,
      64,
      20,
      null,
    ).filter((s) => s.t === 'dot');
    expect(dots).toHaveLength(4);
    const neg = sparkShapes(
      group({ negative: true, markers: true, colorNegative: { rgb: '#ff0000' } }),
      { points: [2, -1, 3] },
      0,
      0,
      64,
      20,
      null,
    ).filter((s) => s.t === 'dot');
    expect(neg).toHaveLength(3);
    expect(neg.find((d) => d.t === 'dot' && d.color === '#ff0000')).toBeDefined();
  });

  it('draws columns from the zero line, up for a gain and down for a loss', () => {
    const rs = sparkShapes(
      group({ type: 'column' }),
      { points: [3, -3, 1] },
      0,
      0,
      60,
      40,
      null,
    ).filter((s) => s.t === 'rect');
    expect(rs).toHaveLength(3);
    const [a, b] = rs;
    if (a?.t !== 'rect' || b?.t !== 'rect') throw new Error('rect');
    expect(a.y + a.h).toBeCloseTo(b.y, 0); // the up bar ends where the down bar starts
  });

  it('draws win/loss bars of one height, none for a zero', () => {
    const rs = sparkShapes(
      group({ type: 'stacked' }),
      { points: [5, -2, 0, 9] },
      0,
      0,
      60,
      40,
      null,
    ).filter((s) => s.t === 'rect');
    expect(rs).toHaveLength(3);
    if (rs[0]?.t === 'rect' && rs[2]?.t === 'rect') expect(rs[0].h).toBe(rs[2].h);
  });

  it('shares the axis of the group, or a fixed one, when it says so', () => {
    const own = sparkShapes(group(), { points: [0, 1] }, 0, 0, 64, 22, null);
    const shared = sparkShapes(
      group({ minAxis: 'group', maxAxis: 'group' }),
      { points: [0, 1] },
      0,
      0,
      64,
      22,
      { min: 0, max: 10 },
    );
    const fixed = sparkShapes(
      group({ minAxis: 'custom', maxAxis: 'custom', manualMin: 0, manualMax: 10 }),
      { points: [0, 1] },
      0,
      0,
      64,
      22,
      null,
    );
    const top = (s: typeof own) => (s[0]?.t === 'line' ? s[0].pts[1]![1] : NaN);
    expect(top(shared)).toBeGreaterThan(top(own)); // the same value sits lower on a taller axis
    expect(top(fixed)).toBeCloseTo(top(shared));
  });

  it('draws the axis, reversed, and nothing in a cell too small or with no numbers', () => {
    const withAxis = sparkShapes(
      group({ displayXAxis: true }),
      { points: [-1, 1] },
      0,
      0,
      64,
      20,
      null,
    );
    expect(withAxis.some((s) => s.t === 'axis')).toBe(true);
    const [fwd] = sparkShapes(group(), { points: [1, 2] }, 0, 0, 64, 20, null);
    const [rev] = sparkShapes(group({ rightToLeft: true }), { points: [1, 2] }, 0, 0, 64, 20, null);
    if (fwd?.t === 'line' && rev?.t === 'line') expect(rev.pts[0]![1]).toBe(fwd.pts[1]![1]);
    expect(sparkShapes(group(), { points: [1, 2] }, 0, 0, 5, 5, null)).toEqual([]);
    expect(sparkShapes(group(), { points: [null, null] }, 0, 0, 64, 20, null)).toEqual([]);
    expect(sparkShapes(group(), { points: [] }, 0, 0, 64, 20, null)).toEqual([]);
  });
});

describe('the groups', () => {
  it('know the extent of their points and list their sparklines by cell', () => {
    const g = group({
      sparklines: [
        { f: 'S!A1:C1', row: 0, col: 3, points: [1, 5, null] },
        { f: 'S!A2:C2', row: 1, col: 3, points: [-2, 3, 4] },
      ],
    });
    expect(groupExtent(g)).toEqual({ min: -2, max: 5 });
    expect(groupExtent(group())).toBeNull();
    const list = sparkPaints([g]);
    expect(list.map((s) => [s.r, s.c])).toEqual([
      [0, 3],
      [1, 3],
    ]);
    expect(list[0]?.shared).toEqual({ min: -2, max: 5 });
  });
});
