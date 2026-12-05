import { describe, expect, it } from 'vitest';
import { chartModelOf } from './chartModel';
import { slideChartTheme } from './ChartNode';
import type { ChartInfo } from './model';
import { testDeck } from './testFixtures';

const info = (over: Partial<ChartInfo>): ChartInfo => ({
  kind: 'column',
  drawn: true,
  editable: true,
  workbook: true,
  ...over,
});

describe('chartModelOf', () => {
  it('draws the model of the file while the shape is as it was read', () => {
    const model = {
      format: 'c',
      kind: 'column',
      drawn: true,
      editable: true,
      plotVisOnly: true,
      plots: [],
    };
    expect(chartModelOf(info({ model }))).toBe(model);
  });

  it('makes a bar chart from the table, with categories, titles and legend', () => {
    const m = chartModelOf(
      info({
        kind: 'barStacked',
        title: 'Sales',
        catTitle: 'Year',
        valTitle: 'EUR',
        legend: 'b',
        table: { categories: ['a', 'b'], series: [{ name: 'S', values: [1, null] }] },
      }),
    )!;
    expect(m.title).toBe('Sales');
    expect(m.legend).toEqual({ pos: 'b' });
    expect(m.plots[0]).toMatchObject({ type: 'bar', dir: 'bar', grouping: 'stacked' });
    expect(m.plots[0]!.series[0]).toMatchObject({
      name: 'S',
      val: { kind: 'num', num: [1, null] },
      cat: { kind: 'str', str: ['a', 'b'] },
    });
    expect(m.axes!.map((a) => [a.kind, a.pos, a.title])).toEqual([
      ['cat', 'l', 'Year'],
      ['val', 'b', 'EUR'],
    ]);
  });

  it('makes a scatter chart from the X values, a pie with no axes, and nothing without data', () => {
    const xy = chartModelOf(
      info({ kind: 'scatterLines', table: { series: [{ values: [2, 3], x: [1, 5] }] } }),
    )!;
    expect(xy.plots[0]!.series[0]!.xVal).toEqual({ kind: 'num', num: [1, 5] });
    expect(xy.plots[0]).toMatchObject({ type: 'scatter', style: 'lineMarker' });
    const pie = chartModelOf(
      info({ kind: 'pie', table: { categories: ['a'], series: [{ values: [1] }] } }),
    )!;
    expect(pie.axes).toEqual([]);
    expect(chartModelOf(info({ table: { series: [] } }))).toBeNull();
    expect(chartModelOf(info({ kind: 'combo' }))).toBeNull();
  });
});

describe('slideChartTheme', () => {
  it('has the ink and paper of the slide and the six accents of its theme', () => {
    const d = testDeck();
    d.theme.colors = { dk1: '#111111', lt1: '#fefefe', accent1: '#aa0000', accent2: '#00aa00' };
    const t = slideChartTheme(d.theme);
    expect(t.text).toBe('#111111');
    expect(t.bg).toBe('#fefefe');
    expect(t.accents).toHaveLength(6);
    expect(t.accents!.slice(0, 2)).toEqual(['#aa0000', '#00aa00']);
    expect(t.font).toContain('Calibri');
  });
});
