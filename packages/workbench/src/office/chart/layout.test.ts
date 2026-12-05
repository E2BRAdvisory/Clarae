import { describe, expect, it } from 'vitest';
import type { ChartModel, ChartPlot, ChartSeries } from '../../app/sheetModel';
import { formatValue, general } from './format';
import { layoutChart, type ChartTheme, type Prim } from './layout';
import { autoColor, schemeColor, seriesColor, shade } from './palette';
import { logTicks, niceNumber, niceTicks, reduceSeries } from './scale';
import { sceneToSvg } from './scene';

const theme: ChartTheme = {
  text: '#111111',
  muted: '#555555',
  grid: '#dddddd',
  axis: '#777777',
  bg: '#ffffff',
  font: 'sans-serif',
};

const series = (
  idx: number,
  vals: (number | null)[],
  over: Partial<ChartSeries> = {},
): ChartSeries => ({
  idx,
  order: idx,
  name: 'S' + (idx + 1),
  cat: { kind: 'str', str: vals.map((_, i) => 'c' + (i + 1)) },
  val: { kind: 'num', num: vals as number[] },
  ...over,
});

const chart = (plots: ChartPlot[], over: Partial<ChartModel> = {}): ChartModel => ({
  format: 'c',
  kind: 'column',
  drawn: true,
  editable: true,
  plotVisOnly: true,
  plots,
  axes: [
    { id: 1, kind: 'cat', pos: 'b' },
    { id: 2, kind: 'val', pos: 'l', gridlines: true },
  ],
  ...over,
});

const bar = (s: ChartSeries[], over: Partial<ChartPlot> = {}): ChartPlot => ({
  type: 'bar',
  dir: 'col',
  grouping: 'clustered',
  axisIds: [1, 2],
  series: s,
  ...over,
});

const of = <T extends Prim['t']>(prims: Prim[], t: T) =>
  prims.filter((p): p is Extract<Prim, { t: T }> => p.t === t);

describe('the scale', () => {
  it('rounds to 1, 2, 5 and 10 times a power of ten', () => {
    expect(niceNumber(0.23, true)).toBeCloseTo(0.2);
    expect(niceNumber(7, true)).toBe(10);
    expect(niceNumber(1200, false)).toBe(2000);
    expect(niceNumber(0, true)).toBe(1);
  });

  it('gives round ticks that cover the data', () => {
    const t = niceTicks(0, 87, 5);
    expect(t.min).toBe(0);
    expect(t.max).toBeGreaterThanOrEqual(87);
    expect(
      t.values.every(
        (v) => Number.isInteger(v / t.step) || Math.abs(v / t.step - Math.round(v / t.step)) < 1e-9,
      ),
    ).toBe(true);
    expect(niceTicks(3, 3, 5).max).toBeGreaterThan(3);
    expect(niceTicks(0, 0, 5).max).toBe(1);
    // a fixed bound is kept
    const fixed = niceTicks(0, 87, 5, { max: 90 });
    expect(fixed.max).toBe(90);
    expect(niceTicks(1, 5, 5, { min: 2 }).min).toBe(2);
    expect(niceTicks(NaN, 1, 5).values.length).toBeGreaterThan(1);
  });

  it('does not leave floating point dust in the ticks', () => {
    const t = niceTicks(0, 0.3, 4);
    for (const v of t.values) expect(String(v).length).toBeLessThan(8);
  });

  it('has powers of ten for a log axis', () => {
    expect(logTicks(3, 4500).values).toEqual([1, 10, 100, 1000, 10000]);
  });

  it('reduces a long series to the lowest and highest of each column, keeping its peaks', () => {
    const n = 20_000;
    const v = Array.from({ length: n }, (_, i) => (i === 7777 ? 1000 : i % 10));
    const r = reduceSeries(v, 100, 5000);
    expect(r.length).toBeLessThanOrEqual(200);
    expect(r.some((p) => p.v === 1000)).toBe(true);
    expect(r.map((p) => p.i)).toEqual([...r.map((p) => p.i)].sort((a, b) => a - b));
    // a series that fits is untouched
    expect(reduceSeries([1, null, 3], 10)).toEqual([
      { i: 0, v: 1 },
      { i: 1, v: null },
      { i: 2, v: 3 },
    ]);
  });
});

describe('number text', () => {
  it('keeps general numbers short and follows the format code', () => {
    expect(general(1234.5678)).toBe('1235');
    expect(general(12.3456)).toBe('12.35');
    expect(general(0.000012)).toBe('1.2e-5');
    expect(formatValue(0.256, '0%')).toBe('26%');
    expect(formatValue(1234.5, '#,##0.00')).toBe('1,234.50');
    expect(formatValue(1234, '"EUR" #,##0')).toContain('1,234');
    expect(formatValue(5, '[$$-409]#,##0')).toBe('$5');
    expect(formatValue(3, 'General')).toBe('3');
    expect(formatValue(NaN, '0')).toBe('');
  });
});

describe('the colors', () => {
  it('uses the color of the series, then its theme color, then the automatic one', () => {
    expect(seriesColor({ color: '#ff0000' }, 0)).toBe('#ff0000');
    expect(seriesColor({ scheme: 'accent2' }, 0)).toBe('#ed7d31');
    expect(seriesColor({}, 1)).toBe('#ed7d31');
    expect(seriesColor({ scheme: 'nonsense' }, 2)).toBe(autoColor(2));
    expect(schemeColor('accent1', ['#010101'])).toBe('#010101');
    expect(autoColor(6)).not.toBe(autoColor(0));
    expect(shade('#808080', 0.5)).toBe('#404040');
  });
});

describe('layoutChart', () => {
  it('draws a column per value, taller for a larger value, on the grid of the axis', () => {
    const c = chart([bar([series(0, [10, 20, 40])])], { title: 'Sales', legend: { pos: 'r' } });
    const s = layoutChart(c, 400, 260, theme);
    const bars = of(s.prims, 'rect').filter((r) => r.title);
    expect(bars).toHaveLength(3);
    expect(bars[0]!.h).toBeLessThan(bars[1]!.h);
    expect(bars[1]!.h).toBeLessThan(bars[2]!.h);
    expect(bars.every((b) => b.fill === '#4472c4')).toBe(true);
    const texts = of(s.prims, 'text').map((t) => t.s);
    expect(texts).toContain('Sales');
    expect(texts).toContain('c1');
    expect(texts).toContain('S1'); // the legend
    expect(texts).toContain('0');
    expect(of(s.prims, 'line').length).toBeGreaterThan(3); // the gridlines and the axes
    expect(s.stats).toEqual({ kind: 'column', series: 1, points: 3, drawn: true });
    // a bar stands on the zero line
    const base = Math.max(...bars.map((b) => b.y + b.h));
    expect(bars.every((b) => Math.abs(b.y + b.h - base) < 0.01)).toBe(true);
  });

  it('puts the series of a clustered column side by side and stacks the others', () => {
    const two = [series(0, [1, 2]), series(1, [3, 4])];
    const cl = layoutChart(chart([bar(two)]), 400, 260, theme);
    const rs = of(cl.prims, 'rect').filter((r) => r.title);
    expect(rs).toHaveLength(4);
    expect(rs[0]!.x).not.toBe(rs[1]!.x);
    const st = layoutChart(
      chart([bar(two, { grouping: 'stacked', overlap: 100 })], { kind: 'columnStacked' }),
      400,
      260,
      theme,
    );
    const rs2 = of(st.prims, 'rect').filter((r) => r.title);
    // the second series of a category sits on the first: same x, higher
    expect(rs2[0]!.x).toBeCloseTo(rs2[2]!.x ?? 0 - 0, 0);
    const first = rs2.find((r) => r.title?.startsWith('S1, c1'))!;
    const second = rs2.find((r) => r.title?.startsWith('S2, c1'))!;
    expect(second.x).toBeCloseTo(first.x);
    expect(second.y + second.h).toBeCloseTo(first.y, 1);
  });

  it('shows 100% stacked columns on a percent axis', () => {
    const c = chart(
      [bar([series(0, [1, 1]), series(1, [3, 1])], { grouping: 'percentStacked', overlap: 100 })],
      { kind: 'columnPercent' },
    );
    const texts = of(layoutChart(c, 400, 260, theme).prims, 'text').map((t) => t.s);
    expect(texts).toContain('100%');
    expect(texts).toContain('0%');
  });

  it('draws bars across, with the categories on the left', () => {
    const c = chart([bar([series(0, [5, 10])], { dir: 'bar' })], {
      kind: 'bar',
      axes: [
        { id: 1, kind: 'cat', pos: 'l' },
        { id: 2, kind: 'val', pos: 'b', gridlines: true },
      ],
    });
    const s = layoutChart(c, 400, 260, theme);
    const rs = of(s.prims, 'rect').filter((r) => r.title);
    expect(rs[0]!.w).toBeLessThan(rs[1]!.w);
    const cat = of(s.prims, 'text').find((t) => t.s === 'c1')!;
    expect(cat.anchor).toBe('end');
  });

  it('breaks a line at a blank, unless the blanks are spanned or zero', () => {
    const line = (blanks: string) =>
      chart(
        [
          {
            type: 'line',
            grouping: 'standard',
            axisIds: [1, 2],
            series: [series(0, [1, 2, null, 4, 5])],
          },
        ],
        {
          kind: 'line',
          dispBlanksAs: blanks,
        },
      );
    const paths = (b: string) =>
      of(layoutChart(line(b), 400, 260, theme).prims, 'path').filter((p) => p.stroke);
    expect(paths('gap')).toHaveLength(2);
    expect(paths('span')).toHaveLength(1);
    expect(paths('zero')).toHaveLength(1);
  });

  it('draws markers on a line that has them and smooth curves on request', () => {
    const c = chart(
      [
        {
          type: 'line',
          grouping: 'standard',
          markers: true,
          axisIds: [1, 2],
          series: [series(0, [1, 3, 2], { smooth: true })],
        },
      ],
      { kind: 'lineMarkers' },
    );
    const s = layoutChart(c, 400, 260, theme);
    expect(of(s.prims, 'circle')).toHaveLength(3);
    expect(of(s.prims, 'path').some((p) => p.d.includes('C'))).toBe(true);
  });

  it('draws an area down to the zero line and a stacked one on the one below', () => {
    const area = chart(
      [
        {
          type: 'area',
          grouping: 'stacked',
          axisIds: [1, 2],
          series: [series(0, [1, 2, 3]), series(1, [1, 1, 1])],
        },
      ],
      { kind: 'areaStacked' },
    );
    const paths = of(layoutChart(area, 400, 260, theme).prims, 'path').filter((p) => p.fill);
    expect(paths).toHaveLength(2);
    expect(paths[0]!.d.endsWith('Z')).toBe(true);
  });

  it('draws the slices of a pie by their share, and rings for a doughnut', () => {
    const pie = chart([{ type: 'pie', series: [series(0, [1, 1, 2])], axisIds: [] }], {
      kind: 'pie',
      axes: [],
      legend: { pos: 'b' },
    });
    const s = layoutChart(pie, 300, 260, theme);
    const wedges = of(s.prims, 'path').filter((p) => p.title);
    expect(wedges).toHaveLength(3);
    expect(wedges[2]!.title).toContain('50%');
    expect(wedges.map((w) => w.fill)).toEqual([autoColor(0), autoColor(1), autoColor(2)]);
    expect(of(s.prims, 'text').map((t) => t.s)).toContain('c3'); // the legend names the slices
    const one = layoutChart(
      chart([{ type: 'pie', series: [series(0, [5])], axisIds: [] }], { kind: 'pie', axes: [] }),
      300,
      260,
      theme,
    );
    expect(of(one.prims, 'circle')).toHaveLength(1); // a whole circle, not an arc that collapses
    const ring = layoutChart(
      chart(
        [
          {
            type: 'doughnut',
            hole: 60,
            series: [series(0, [1, 2]), series(1, [3, 4])],
            axisIds: [],
          },
        ],
        { kind: 'doughnut', axes: [] },
      ),
      300,
      260,
      theme,
    );
    expect(of(ring.prims, 'path').filter((p) => p.title)).toHaveLength(4);
  });

  it('draws a scatter from the x and y values, with the line only when the type has it', () => {
    const xy = (kind: string) =>
      chart(
        [
          {
            type: 'scatter',
            style: 'lineMarker',
            axisIds: [1, 2],
            series: [
              {
                idx: 0,
                order: 0,
                name: 'P',
                xVal: { kind: 'num', num: [1, 2, 3] },
                yVal: { kind: 'num', num: [2, 4, 3] },
              },
            ],
          },
        ],
        {
          kind,
          axes: [
            { id: 1, kind: 'val', pos: 'b' },
            { id: 2, kind: 'val', pos: 'l', gridlines: true },
          ],
        },
      );
    const dots = layoutChart(xy('scatter'), 400, 260, theme);
    expect(of(dots.prims, 'circle')).toHaveLength(3);
    expect(of(dots.prims, 'path').filter((p) => p.stroke)).toHaveLength(0);
    const lines = layoutChart(xy('scatterLines'), 400, 260, theme);
    expect(of(lines.prims, 'path').filter((p) => p.stroke)).toHaveLength(1);
    expect(
      of(layoutChart(xy('scatterLinesNoMarkers'), 400, 260, theme).prims, 'circle'),
    ).toHaveLength(0);
  });

  it('puts a series of a combination on a secondary axis at the right', () => {
    const combo = chart(
      [
        bar([series(0, [1, 2])], { axisIds: [1, 2] }),
        { type: 'line', grouping: 'standard', axisIds: [3, 4], series: [series(1, [100, 400])] },
      ],
      {
        kind: 'combo',
        axes: [
          { id: 1, kind: 'cat', pos: 'b' },
          { id: 2, kind: 'val', pos: 'l', gridlines: true },
          { id: 3, kind: 'cat', pos: 'b', deleted: true },
          { id: 4, kind: 'val', pos: 'r' },
        ],
      },
    );
    const s = layoutChart(combo, 480, 280, theme);
    const labels = of(s.prims, 'text')
      .filter((t) => t.anchor === 'start')
      .map((t) => t.s);
    expect(labels).toContain('400');
    expect(of(s.prims, 'path').some((p) => p.stroke === '#ed7d31')).toBe(true);
  });

  it('writes the titles of the axes, the second one turned', () => {
    const c = chart([bar([series(0, [1, 2])])], {
      axes: [
        { id: 1, kind: 'cat', pos: 'b', title: 'Quarter' },
        { id: 2, kind: 'val', pos: 'l', title: 'EUR', gridlines: true },
      ],
    });
    const texts = of(layoutChart(c, 400, 260, theme).prims, 'text');
    expect(texts.find((t) => t.s === 'Quarter')?.rotate).toBeUndefined();
    expect(texts.find((t) => t.s === 'EUR')?.rotate).toBe(-90);
  });

  it('keeps a reduced series cheap: 100,000 points make a few thousand shapes', () => {
    const big = Array.from({ length: 100_000 }, (_, i) => Math.sin(i / 50) * 100);
    const c = chart(
      [{ type: 'line', grouping: 'standard', axisIds: [1, 2], series: [series(0, big)] }],
      { kind: 'line' },
    );
    const s = layoutChart(c, 600, 300, theme);
    expect(s.prims.length).toBeLessThan(500);
    const d = of(s.prims, 'path').find((p) => p.stroke)!.d;
    expect(d.split('L').length).toBeLessThan(2500);
  });

  it('shows a chart it does not draw as a frame with its title and the reason', () => {
    const radar = chart([{ type: 'radar', series: [series(0, [1, 2])] }], {
      kind: 'other',
      drawn: false,
      editable: false,
      title: 'Skills',
    });
    const s = layoutChart(radar, 300, 200, theme, { note: 'Radar charts are kept, not drawn' });
    const texts = of(s.prims, 'text').map((t) => t.s);
    expect(texts).toContain('Skills');
    expect(texts).toContain('Radar charts are kept, not drawn');
    expect(s.stats.drawn).toBe(false);
    // an empty chart too, and a mix of families
    expect(of(layoutChart(chart([]), 300, 200, theme).prims, 'text').length).toBeGreaterThan(0);
    const mixed = chart([bar([series(0, [1])]), { type: 'scatter', series: [series(1, [1])] }], {
      kind: 'combo',
    });
    expect(layoutChart(mixed, 300, 200, theme).stats.drawn).toBe(false);
  });

  it('is deterministic and never produces NaN', () => {
    const c = chart([bar([series(0, [NaN, 3, null, -4])])]);
    const a = layoutChart(c, 10, 10, theme);
    expect(JSON.stringify(a)).not.toContain('NaN');
    expect(JSON.stringify(a)).toBe(JSON.stringify(layoutChart(c, 10, 10, theme)));
  });
});

describe('sceneToSvg', () => {
  it('writes every text as text, never as markup', () => {
    const c = chart([bar([series(0, [1, 2], { name: '<img src=x onerror=alert(1)>' })])], {
      title: '</text><script>alert(1)</script>',
      legend: { pos: 'r' },
    });
    const svg = sceneToSvg(layoutChart(c, 400, 260, theme), 'sans-serif', 'a "label" & <b>');
    expect(svg.startsWith('<svg ')).toBe(true);
    expect(svg).not.toContain('<script');
    expect(svg).not.toContain('<img');
    expect(svg).toContain('&lt;script&gt;');
    expect(svg).toContain('&quot;label&quot; &amp; &lt;b&gt;');
    expect(svg).not.toContain('style=');
    const doc = new DOMParser().parseFromString(svg, 'image/svg+xml');
    expect(doc.querySelector('parsererror')).toBeNull();
    expect(doc.querySelectorAll('script')).toHaveLength(0);
  });
});
