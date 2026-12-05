// The data table of a chart and the types a chart can be (ADR-0081): pure operations on the model's table, the
// conversions between the kinds that keep their data (a scatter chart has X values and no categories, a pie one
// series), and the limits the core writes. Nothing here draws or talks to the core.
import i18next from 'i18next';
import type { ChartInfo, ChartTable, Shape, TableSeries } from './model';

/** The kinds the interface can make and change, by group (the editable types of the core, chart.Types()). */
export const CHART_GROUPS = [
  { group: 'column', types: ['column', 'columnStacked', 'columnPercent'] },
  { group: 'bar', types: ['bar', 'barStacked', 'barPercent'] },
  { group: 'line', types: ['line', 'lineMarkers', 'lineStacked'] },
  { group: 'area', types: ['area', 'areaStacked', 'areaPercent'] },
  { group: 'pie', types: ['pie', 'doughnut'] },
  {
    group: 'scatter',
    types: ['scatter', 'scatterLines', 'scatterSmooth', 'scatterLinesNoMarkers'],
  },
] as const;
export const CHART_KINDS: readonly string[] = CHART_GROUPS.flatMap((g) => g.types);
export const LEGENDS = ['', 'r', 'l', 't', 'b', 'tr'] as const;

/** The limits of the core: series and values of a chart, charts of a slide. */
export const MAX_SERIES = 256;
export const MAX_VALUES = 20000;
export const MAX_CHARTS_PER_SLIDE = 500;

export const isScatter = (kind: string): boolean => kind.startsWith('scatter');
export const isPie = (kind: string): boolean => kind === 'pie' || kind === 'doughnut';

/** A chart shape the editor draws (not an opaque one). */
export const isChart = (s: Shape): s is Shape & { chart: ChartInfo } =>
  s.kind === 'chart' && !!s.chart;

/** The number of points of the longest series (the rows of the grid). */
export const rowsOf = (t: ChartTable): number =>
  Math.max(
    t.categories?.length ?? 0,
    ...t.series.map((s) => Math.max(s.values.length, s.x?.length ?? 0)),
  );

export const valueCount = (t: ChartTable): number =>
  t.series.reduce((n, s) => n + s.values.length, 0);

/** A table with four rows, as a new chart starts: categories and two series (one for a pie, X and Y for a scatter). */
export function sampleTable(kind: string): ChartTable {
  const t = (k: string, o: Record<string, unknown> = {}): string => i18next.t(k, o);
  const series = (n: number, values: number[]): TableSeries => ({
    name: t('office.chart.series', { n }),
    values,
  });
  if (isScatter(kind))
    return {
      series: [
        { ...series(1, [2.5, 4, 3, 6]), x: [1, 2, 3, 4] },
        { ...series(2, [1.5, 2, 4.5, 5]), x: [1, 2, 3, 4] },
      ],
    };
  const categories = [1, 2, 3, 4].map((n) => t('office.deck.chart.category', { n }));
  return {
    categories,
    series: isPie(kind)
      ? [series(1, [4.3, 2.5, 3.5, 4.5])]
      : [series(1, [4.3, 2.5, 3.5, 4.5]), series(2, [2.4, 4.4, 1.8, 2.8])],
  };
}

/** The table a chart is changed to when its kind goes from one family to another, keeping the numbers. */
export function convertTable(table: ChartTable, from: string, to: string): ChartTable {
  let out = table;
  if (isScatter(from) && !isScatter(to)) {
    const rows = rowsOf(table);
    const xs = table.series[0]?.x ?? [];
    out = {
      categories: Array.from({ length: rows }, (_, i) =>
        xs[i] === null || xs[i] === undefined ? String(i + 1) : String(xs[i]),
      ),
      series: table.series.map((s) => ({
        ...(s.name !== undefined ? { name: s.name } : {}),
        values: s.values.slice(),
      })),
    };
  } else if (!isScatter(from) && isScatter(to)) {
    const rows = rowsOf(table);
    const xs = Array.from({ length: rows }, (_, i) => {
      const n = Number((table.categories?.[i] ?? '').replace(',', '.'));
      return table.categories?.[i] !== undefined && table.categories[i] !== '' && Number.isFinite(n)
        ? n
        : i + 1;
    });
    out = {
      series: table.series.map((s) => ({
        ...(s.name !== undefined ? { name: s.name } : {}),
        values: s.values.slice(),
        x: xs.slice(),
      })),
    };
  }
  // a pie chart draws one series
  if (isPie(to) && out.series.length > 1) out = { ...out, series: out.series.slice(0, 1) };
  return out;
}

const pad = <T>(list: (T | null)[], n: number): (T | null)[] =>
  list.length >= n ? list : [...list, ...Array.from({ length: n - list.length }, () => null)];

/** The text of a number as the grid shows it. */
export const cellText = (v: number | null | undefined): string =>
  v === null || v === undefined ? '' : String(v);

/** The number a cell text is (a comma or a point for the decimals), null for an empty cell, undefined for text. */
export function parseCell(text: string): number | null | undefined {
  const s = text.trim();
  if (s === '') return null;
  const n = Number(s.replace(',', '.'));
  return Number.isFinite(n) ? n : undefined;
}

const withSeries = (t: ChartTable, i: number, fn: (s: TableSeries) => TableSeries): ChartTable => ({
  ...t,
  series: t.series.map((s, k) => (k === i ? fn(s) : s)),
});

export function setSeriesName(t: ChartTable, i: number, name: string): ChartTable {
  return withSeries(t, i, (s) => ({ ...s, name }));
}

export function setCategory(t: ChartTable, row: number, text: string): ChartTable {
  const cats = pad<string>(t.categories ?? [], row + 1).map((c) => c ?? '');
  cats[row] = text;
  return { ...t, categories: cats };
}

/** One value (`x` the X of a scatter point) set; null makes the point blank. */
export function setValue(
  t: ChartTable,
  i: number,
  row: number,
  v: number | null,
  x = false,
): ChartTable {
  return withSeries(t, i, (s) => {
    if (x) {
      const xs = pad(s.x ?? [], row + 1);
      xs[row] = v;
      return { ...s, x: xs };
    }
    const values = pad(s.values, row + 1);
    values[row] = v;
    return { ...s, values };
  });
}

/** Whether another row (or series) still fits the limits of the core for a chart of `kind`. */
export const canAddRow = (t: ChartTable): boolean => valueCount(t) + t.series.length <= MAX_VALUES;
export const canAddSeries = (t: ChartTable, kind: string): boolean =>
  !isPie(kind) && t.series.length < MAX_SERIES && valueCount(t) + rowsOf(t) <= MAX_VALUES;

export function addRow(t: ChartTable, kind: string): ChartTable {
  if (!canAddRow(t)) return t;
  const rows = rowsOf(t);
  return {
    ...(isScatter(kind)
      ? {}
      : { categories: [...pad<string>(t.categories ?? [], rows).map((c) => c ?? ''), ''] }),
    series: t.series.map((s) => ({
      ...(s.name !== undefined ? { name: s.name } : {}),
      values: [...pad(s.values, rows), null],
      ...(isScatter(kind) ? { x: [...pad(s.x ?? [], rows), null] } : {}),
    })),
  };
}

/** The table without a row; the last row stays (a chart needs a point). */
export function removeRow(t: ChartTable, row: number): ChartTable {
  if (rowsOf(t) <= 1) return t;
  const cut = <T>(l: T[] | undefined): T[] | undefined => l?.filter((_, i) => i !== row);
  return {
    ...(t.categories ? { categories: cut(t.categories) as string[] } : {}),
    series: t.series.map((s) => ({
      ...(s.name !== undefined ? { name: s.name } : {}),
      values: cut(s.values) as (number | null)[],
      ...(s.x ? { x: cut(s.x) as (number | null)[] } : {}),
    })),
  };
}

export function addSeries(t: ChartTable, kind: string): ChartTable {
  if (!canAddSeries(t, kind)) return t;
  const rows = rowsOf(t);
  const n = t.series.length + 1;
  const next: TableSeries = {
    name: i18next.t('office.chart.series', { n }),
    values: Array.from({ length: rows }, () => null),
    ...(isScatter(kind)
      ? { x: (t.series[0]?.x ?? Array.from({ length: rows }, (_, i) => i + 1)).slice() }
      : {}),
  };
  return { ...t, series: [...t.series, next] };
}

/** The table without a series; the last series stays. */
export function removeSeries(t: ChartTable, i: number): ChartTable {
  if (t.series.length <= 1) return t;
  return { ...t, series: t.series.filter((_, k) => k !== i) };
}

/** What the pane changes of a chart: its kind, its titles, its legend and its data. */
export interface ChartPatch {
  kind?: string;
  title?: string;
  catTitle?: string;
  valTitle?: string;
  legend?: string;
  table?: ChartTable;
}

/**
 * The chart with a change applied. The kind and the data only change in a chart the core can edit (the data
 * follow a change of kind: see convertTable). The read-only model of the file is dropped when the shape can be
 * drawn from its table instead; a chart that cannot (a combination, one with no table) keeps it, with the
 * title and the legend the user gave.
 */
export function patchChart(c: ChartInfo, p: ChartPatch): ChartInfo {
  const { model, ...rest } = c;
  const out: ChartInfo = { ...rest };
  if (p.kind !== undefined && c.editable && p.kind !== c.kind && CHART_KINDS.includes(p.kind)) {
    out.kind = p.kind;
    if (c.table) out.table = convertTable(c.table, c.kind, p.kind);
  }
  if (p.title !== undefined) out.title = p.title;
  if (p.catTitle !== undefined) out.catTitle = p.catTitle;
  if (p.valTitle !== undefined) out.valTitle = p.valTitle;
  if (p.legend !== undefined) out.legend = p.legend;
  if (p.table !== undefined && c.editable && c.table) out.table = p.table;
  if (model && !(out.table && CHART_KINDS.includes(out.kind))) {
    out.model = {
      ...model,
      ...(p.title !== undefined ? { title: p.title } : {}),
      ...(p.legend !== undefined ? { legend: { pos: p.legend } } : {}),
    };
    if (p.legend === '') delete out.model.legend;
  }
  return out;
}
