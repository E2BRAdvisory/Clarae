import { beforeAll, describe, expect, it } from 'vitest';
import { initI18n } from '../i18n';
import {
  MAX_SERIES,
  addRow,
  addSeries,
  canAddSeries,
  convertTable,
  parseCell,
  patchChart,
  removeRow,
  removeSeries,
  rowsOf,
  sampleTable,
  setCategory,
  setSeriesName,
  setValue,
} from './chartOps';
import {
  adoptIds,
  buildIdMap,
  canDuplicate,
  copyShape,
  newChartShape,
  type ChartInfo,
  type Deck,
} from './model';
import { testDeck } from './testFixtures';

beforeAll(() => initI18n('en'));

describe('the data table', () => {
  it('starts with four rows: two series, one for a pie, X and Y for a scatter', () => {
    const t = sampleTable('column');
    expect(t.categories).toEqual(['Category 1', 'Category 2', 'Category 3', 'Category 4']);
    expect(t.series.map((s) => s.name)).toEqual(['Series 1', 'Series 2']);
    expect(sampleTable('pie').series).toHaveLength(1);
    const xy = sampleTable('scatter');
    expect(xy.categories).toBeUndefined();
    expect(xy.series[0]!.x).toEqual([1, 2, 3, 4]);
  });

  it('sets names, categories and values, blank for a null, X for a scatter', () => {
    let t = sampleTable('column');
    t = setSeriesName(t, 1, 'Costs');
    t = setCategory(t, 2, 'Mar');
    t = setValue(t, 0, 1, null);
    expect(t.series[1]!.name).toBe('Costs');
    expect(t.categories![2]).toBe('Mar');
    expect(t.series[0]!.values).toEqual([4.3, null, 3.5, 4.5]);
    const xy = setValue(sampleTable('scatter'), 0, 0, 9, true);
    expect(xy.series[0]!.x![0]).toBe(9);
  });

  it('reads a cell: a comma or a point, empty is blank, text is refused', () => {
    expect(parseCell('2,5')).toBe(2.5);
    expect(parseCell(' 3 ')).toBe(3);
    expect(parseCell('')).toBeNull();
    expect(parseCell('abc')).toBeUndefined();
  });

  it('adds and removes rows and series, keeping one of each and one series for a pie', () => {
    let t = sampleTable('column');
    t = addRow(t, 'column');
    expect(rowsOf(t)).toBe(5);
    expect(t.categories).toHaveLength(5);
    expect(t.series.every((s) => s.values.length === 5 && s.values[4] === null)).toBe(true);
    t = removeRow(t, 0);
    expect(t.categories![0]).toBe('Category 2');
    expect(rowsOf(removeRow({ categories: ['a'], series: [{ values: [1] }] }, 0))).toBe(1);
    t = addSeries(t, 'column');
    expect(t.series).toHaveLength(3);
    expect(t.series[2]!.name).toBe('Series 3');
    expect(removeSeries(t, 0).series).toHaveLength(2);
    expect(removeSeries({ series: [{ values: [1] }] }, 0).series).toHaveLength(1);
    expect(canAddSeries(sampleTable('pie'), 'pie')).toBe(false);
    expect(addSeries(sampleTable('pie'), 'pie').series).toHaveLength(1);
    expect(
      canAddSeries({ series: Array.from({ length: MAX_SERIES }, () => ({ values: [1] })) }, 'line'),
    ).toBe(false);
  });

  it('adds a row to a scatter with a blank X, and a series that shares the X values', () => {
    let t = sampleTable('scatter');
    t = addRow(t, 'scatter');
    expect(t.series[0]!.x).toEqual([1, 2, 3, 4, null]);
    t = addSeries(t, 'scatter');
    expect(t.series[2]!.x).toEqual([1, 2, 3, 4, null]);
  });

  it('follows a change of kind: categories become X and back, a pie keeps its first series', () => {
    const cols = sampleTable('column');
    const xy = convertTable(cols, 'column', 'scatter');
    expect(xy.categories).toBeUndefined();
    expect(xy.series[0]!.x).toEqual([1, 2, 3, 4]); // text categories are the row numbers
    const named = convertTable(
      { categories: ['10', '20'], series: [{ values: [1, 2] }] },
      'line',
      'scatter',
    );
    expect(named.series[0]!.x).toEqual([10, 20]);
    const back = convertTable(named, 'scatter', 'bar');
    expect(back.categories).toEqual(['10', '20']);
    expect(convertTable(cols, 'column', 'pie').series).toHaveLength(1);
    expect(convertTable(cols, 'column', 'line')).toBe(cols);
  });
});

describe('patchChart', () => {
  const chart = (over: Partial<ChartInfo> = {}): ChartInfo => ({
    kind: 'column',
    legend: 'r',
    drawn: true,
    editable: true,
    workbook: true,
    table: sampleTable('column'),
    model: {
      format: 'c',
      kind: 'column',
      drawn: true,
      editable: true,
      plotVisOnly: true,
      plots: [],
    },
    ...over,
  });

  it('drops the model of the file when the chart is drawn from its table, and changes the kind with its data', () => {
    const a = patchChart(chart(), { kind: 'scatter', title: 'Sales' });
    expect(a.model).toBeUndefined();
    expect(a.kind).toBe('scatter');
    expect(a.title).toBe('Sales');
    expect(a.table!.categories).toBeUndefined();
    expect(patchChart(chart(), { legend: '' }).legend).toBe('');
  });

  it('only changes the kind and the data of a chart the core can edit, and keeps the model of one it cannot draw from a table', () => {
    const { table: _t, ...rest } = chart();
    void _t;
    const fixed: ChartInfo = { ...rest, editable: false, kind: 'combo', reason: 'combination' };
    const out = patchChart(fixed, {
      kind: 'pie',
      title: 'Plan',
      legend: 't',
      table: sampleTable('pie'),
    });
    expect(out.kind).toBe('combo');
    expect(out.table).toBeUndefined();
    expect(out.model?.title).toBe('Plan');
    expect(out.model?.legend).toEqual({ pos: 't' });
    expect(patchChart(fixed, { legend: '' }).model?.legend).toBeUndefined();
  });
});

describe('a chart shape in the model', () => {
  const deck = (): Deck => testDeck();
  it('is a new chart in the middle of the slide, without a relationship', () => {
    const s = newChartShape(deck(), 'line', sampleTable('line'));
    expect(s.kind).toBe('chart');
    expect(s.id).toBeLessThan(0);
    expect(s.chart!.rId).toBeUndefined();
    expect(s.chart!.editable).toBe(true);
    expect(s.xfrm!.x + s.xfrm!.cx / 2).toBeCloseTo(deck().slideW / 2, -1);
  });

  it('is copied as a new chart from its table, and one with no table cannot be copied', () => {
    const base = newChartShape(deck(), 'column', sampleTable('column'));
    const saved = { ...base, id: 5, chart: { ...base.chart!, rId: 'rId4' } };
    expect(canDuplicate(saved)).toBe(true);
    const copy = copyShape(saved, 100, 100);
    expect(copy.chart!.rId).toBeUndefined();
    expect(copy.chart!.table).toEqual(saved.chart.table);
    expect(copy.id).toBeLessThan(0);
    expect(saved.chart.rId).toBe('rId4');
    const { table: _drop, ...bare } = saved.chart;
    void _drop;
    expect(canDuplicate({ ...saved, chart: bare })).toBe(false);
  });

  it('takes the part the core made for a new chart, so the next save names it and makes no second one', () => {
    const d = deck();
    const shape = newChartShape(d, 'column', sampleTable('column'));
    const sent: Deck = {
      ...d,
      slides: d.slides.map((s, i) => (i === 0 ? { ...s, shapes: [...s.shapes, shape] } : s)),
    };
    const saved: Deck = {
      ...sent,
      slides: sent.slides.map((s, i) =>
        i === 0
          ? {
              ...s,
              shapes: s.shapes.map((x) =>
                x.id === shape.id ? { ...x, id: 44, chart: { ...x.chart!, rId: 'rId6' } } : x,
              ),
            }
          : s,
      ),
    };
    const out = adoptIds(sent, buildIdMap(sent, saved));
    const got = out.slides[0]!.shapes.at(-1)!;
    expect(got.id).toBe(44);
    expect(got.chart!.rId).toBe('rId6');
    expect(got.chart!.table).toEqual(shape.chart!.table);
    expect(adoptIds(out, buildIdMap(sent, saved)).slides[0]!.shapes.at(-1)).toBe(got);
  });
});
