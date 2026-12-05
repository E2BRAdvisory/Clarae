// The layout of a chart (ADR-0081): from the model of the engine (ChartModel) and a size to geometric
// primitives, with no DOM and no React. ChartSvg draws the primitives as SVG elements, the print layer
// serializes them (scene.ts). One function here is the whole drawing: columns and bars (clustered,
// stacked, 100%), lines, areas, pie and doughnut, scatter, and combinations of them as they are met
// (columns plus lines, with a secondary axis). What it does not draw is a frame with the title and the type.
import type {
  ChartAxis,
  ChartModel,
  ChartPlot,
  ChartSeries,
  ChartValues,
} from '../../app/sheetModel';
import { formatValue, general } from './format';
import { autoColor, readableOn, seriesColor } from './palette';
import {
  linearScale,
  logScale,
  logTicks,
  niceTicks,
  reduceSeries,
  type Scale,
  type Ticks,
} from './scale';

export interface ChartTheme {
  /** The text of titles and values. */
  text: string;
  /** The text of axis labels. */
  muted: string;
  /** The gridlines. */
  grid: string;
  /** The axis lines and the border of the chart. */
  axis: string;
  /** The background of the chart and of the marks drawn over a series. */
  bg: string;
  font: string;
  /** The colors accent1..accent6 of the theme of the document, when it brings them. */
  accents?: readonly string[];
}

export type Prim =
  | {
      t: 'rect';
      x: number;
      y: number;
      w: number;
      h: number;
      fill?: string | undefined;
      stroke?: string | undefined;
      sw?: number | undefined;
      opacity?: number | undefined;
      title?: string | undefined;
    }
  | {
      t: 'line';
      x1: number;
      y1: number;
      x2: number;
      y2: number;
      stroke: string;
      sw?: number | undefined;
      dash?: string | undefined;
    }
  | {
      t: 'path';
      d: string;
      fill?: string | undefined;
      stroke?: string | undefined;
      sw?: number | undefined;
      opacity?: number | undefined;
      title?: string | undefined;
    }
  | {
      t: 'circle';
      cx: number;
      cy: number;
      r: number;
      fill?: string | undefined;
      stroke?: string | undefined;
      sw?: number | undefined;
      title?: string | undefined;
    }
  | {
      t: 'text';
      x: number;
      y: number;
      s: string;
      size: number;
      fill: string;
      anchor?: 'start' | 'middle' | 'end' | undefined;
      bold?: boolean | undefined;
      rotate?: number | undefined;
      baseline?: 'middle' | 'hanging' | undefined;
    };

export interface ChartScene {
  width: number;
  height: number;
  prims: Prim[];
  /** What the chart is, for the assistive text: its type, how many series and points. */
  stats: { kind: string; series: number; points: number; drawn: boolean };
}

export interface LayoutOptions {
  /** The text of a chart that is not drawn (the reason), under its title. */
  note?: string;
  /** The name of a series that has none. */
  seriesName?: (n: number) => string;
}

const FONT = 11;
const SMALL = 10;
const TITLE = 14;
/** More points than this in a series are reduced to a pair per pixel column. */
const REDUCE_OVER = 5000;
/** Data labels and tooltips are kept for charts that stay readable. */
const LABELS_MAX = 60;
const TITLES_MAX = 400;

/** The width of a text, estimated (no canvas here): good enough to reserve room for a label. */
export const textWidth = (s: string, size = FONT): number => s.length * size * 0.56;

const clip = (s: string, n: number): string => (s.length > n ? s.slice(0, n - 1) + '…' : s);
const f2 = (v: number): number => Math.round(v * 100) / 100;

const numbers = (d: ChartValues | undefined): (number | null)[] =>
  d && d.kind !== 'str'
    ? (d.num ?? []).map((v) => (v === null || v === undefined || !Number.isFinite(v) ? null : v))
    : [];

const labelsOf = (d: ChartValues | undefined): string[] => {
  if (!d) return [];
  if (d.kind === 'str') return d.str ?? [];
  return (d.num ?? []).map((v) => (v === null || v === undefined ? '' : formatValue(v, d.fmt)));
};

const FAMILIES = new Set(['bar', 'line', 'area', 'pie', 'doughnut', 'scatter']);

interface Ctx {
  chart: ChartModel;
  theme: ChartTheme;
  prims: Prim[];
  opts: LayoutOptions;
  W: number;
  H: number;
}

const name = (s: ChartSeries, n: number, o: LayoutOptions): string =>
  s.name && s.name !== '' ? s.name : (o.seriesName?.(n) ?? 'Series ' + n);

/** Every series of the chart in drawing order, with its plot and its number (its automatic color). */
function allSeries(chart: ChartModel): { s: ChartSeries; plot: ChartPlot; order: number }[] {
  const out: { s: ChartSeries; plot: ChartPlot; order: number }[] = [];
  let n = 0;
  for (const plot of chart.plots)
    for (const s of [...plot.series].sort((a, b) => a.order - b.order))
      out.push({ s, plot, order: n++ });
  return out;
}

function frame(c: Ctx, note: string): ChartScene {
  const { chart, theme, W, H } = c;
  c.prims.push({
    t: 'rect',
    x: 0.5,
    y: 0.5,
    w: W - 1,
    h: H - 1,
    fill: theme.bg,
    stroke: theme.axis,
  });
  const title = chart.title && chart.title !== '' ? chart.title : '';
  const mid = H / 2;
  if (title)
    c.prims.push({
      t: 'text',
      x: W / 2,
      y: mid - 10,
      s: clip(title, Math.max(8, Math.floor(W / 8))),
      size: TITLE,
      bold: true,
      fill: theme.text,
      anchor: 'middle',
      baseline: 'middle',
    });
  const kind = chart.plots[0]?.type ?? chart.kind;
  const line = note !== '' ? note : kind;
  c.prims.push({
    t: 'text',
    x: W / 2,
    y: mid + (title ? 10 : 0),
    s: clip(line, Math.max(8, Math.floor(W / 6.5))),
    size: FONT,
    fill: theme.muted,
    anchor: 'middle',
    baseline: 'middle',
  });
  return { width: W, height: H, prims: c.prims, stats: stats(chart, false) };
}

function stats(chart: ChartModel, drawn: boolean): ChartScene['stats'] {
  const list = chart.plots.flatMap((p) => p.series);
  const points = Math.max(
    0,
    ...list.map((s) =>
      Math.max(s.val?.num?.length ?? 0, s.yVal?.num?.length ?? 0, s.val?.str?.length ?? 0),
    ),
  );
  return { kind: chart.kind, series: list.length, points, drawn };
}

/** The scene of a chart at a size. A chart that cannot be drawn gives a frame with its title and `note`. */
export function layoutChart(
  chart: ChartModel,
  width: number,
  height: number,
  theme: ChartTheme,
  opts: LayoutOptions = {},
): ChartScene {
  const W = Math.max(40, width);
  const H = Math.max(30, height);
  const c: Ctx = { chart, theme, prims: [], opts, W, H };
  const drawable =
    chart.drawn &&
    chart.plots.length > 0 &&
    chart.plots.every((p) => FAMILIES.has(p.type) && p.series.length > 0);
  if (!drawable) return frame(c, opts.note ?? chart.reason ?? '');
  const kinds = new Set(
    chart.plots.map((p) =>
      p.type === 'scatter' ? 'xy' : p.type === 'pie' || p.type === 'doughnut' ? 'pie' : 'cat',
    ),
  );
  if (kinds.size > 1) return frame(c, opts.note ?? chart.reason ?? '');
  c.prims.push({
    t: 'rect',
    x: 0.5,
    y: 0.5,
    w: W - 1,
    h: H - 1,
    fill: theme.bg,
    stroke: theme.axis,
  });

  const box = { l: 10, t: 8, r: W - 10, b: H - 8 };
  if (chart.title && chart.title !== '' && !chart.autoTitleDeleted) {
    c.prims.push({
      t: 'text',
      x: W / 2,
      y: box.t + TITLE / 2 + 2,
      s: clip(chart.title, Math.max(8, Math.floor(W / 8))),
      size: TITLE,
      bold: true,
      fill: theme.text,
      anchor: 'middle',
      baseline: 'middle',
    });
    box.t += TITLE + 12;
  } else if (chart.title && chart.title !== '') {
    box.t += 2;
  }
  const family = kinds.has('pie') ? 'pie' : kinds.has('xy') ? 'xy' : 'cat';
  const legend = legendOf(c, family, box);
  if (family === 'pie') drawPie(c, box);
  else if (family === 'xy') drawXY(c, box);
  else drawCategory(c, box);
  legend();
  return { width: W, height: H, prims: c.prims, stats: stats(chart, true) };
}

// ---- the legend ----

interface Entry {
  text: string;
  color: string;
}

function legendEntries(c: Ctx, family: string): Entry[] {
  const acc = c.theme.accents;
  if (family === 'pie') {
    const s = c.chart.plots[0]?.series[0];
    const cats = labelsOf(s?.cat);
    const n = Math.max(cats.length, numbers(s?.val).length);
    return Array.from({ length: Math.min(n, 60) }, (_, i) => ({
      text: cats[i] ?? String(i + 1),
      color: s?.points?.[i] ? s.points[i] : autoColor(i, acc),
    }));
  }
  return allSeries(c.chart).map(({ s, order }) => ({
    text: name(s, order + 1, c.opts),
    color: seriesColor(s, order, acc),
  }));
}

/** Reserves the room of the legend in `box` and returns the function that draws it once the chart is. */
function legendOf(
  c: Ctx,
  family: string,
  box: { l: number; t: number; r: number; b: number },
): () => void {
  const lg = c.chart.legend;
  if (!lg) return () => undefined;
  const entries = legendEntries(c, family);
  if (entries.length === 0) return () => undefined;
  const pos = lg.pos || 'r';
  const rowH = 16;
  const sw = 10;
  const widths = entries.map((e) => sw + 6 + textWidth(clip(e.text, 24)) + 12);
  const draw = (e: Entry, x: number, y: number): void => {
    c.prims.push({ t: 'rect', x, y: y - sw / 2, w: sw, h: sw, fill: e.color });
    c.prims.push({
      t: 'text',
      x: x + sw + 5,
      y,
      s: clip(e.text, 24),
      size: FONT,
      fill: c.theme.text,
      baseline: 'middle',
    });
  };
  if (pos === 'r' || pos === 'l' || pos === 'tr') {
    const w = Math.min(Math.max(...widths) + 4, (box.r - box.l) / 2);
    const h = Math.min(entries.length * rowH, box.b - box.t);
    const rows = Math.max(1, Math.floor(h / rowH));
    const left = pos === 'l';
    const x = left ? box.l : box.r - w;
    const y0 = pos === 'tr' ? box.t + 4 : (box.t + box.b) / 2 - (rows * rowH) / 2;
    if (!lg.overlay) {
      if (left) box.l += w + 6;
      else box.r -= w + 6;
    }
    return () => entries.slice(0, rows).forEach((e, i) => draw(e, x, y0 + i * rowH + rowH / 2));
  }
  // above or below: rows that wrap
  const avail = box.r - box.l;
  const rowsOf: number[][] = [[]];
  let used = 0;
  widths.forEach((w, i) => {
    if (used + w > avail && (rowsOf[rowsOf.length - 1]?.length ?? 0) > 0) {
      rowsOf.push([]);
      used = 0;
    }
    rowsOf[rowsOf.length - 1]?.push(i);
    used += w;
  });
  const rows = rowsOf.slice(0, 3);
  const h = rows.length * rowH + 4;
  const top = pos === 't';
  const y0 = top ? box.t : box.b - h;
  if (!lg.overlay) {
    if (top) box.t += h + 2;
    else box.b -= h + 2;
  }
  return () =>
    rows.forEach((row, ri) => {
      const total = row.reduce((n, i) => n + (widths[i] ?? 0), 0);
      let x = box.l + (avail - total) / 2;
      for (const i of row) {
        draw(entries[i] as Entry, x, y0 + ri * rowH + rowH / 2 + 2);
        x += widths[i] ?? 0;
      }
    });
}

// ---- axes ----

interface Group {
  axis: ChartAxis | undefined;
  plots: ChartPlot[];
  min: number;
  max: number;
  ticks: Ticks;
  scale: Scale;
  fmt: string;
  side: 'left' | 'right';
}

const axisById = (chart: ChartModel, id: number | undefined): ChartAxis | undefined =>
  id === undefined ? undefined : (chart.axes ?? []).find((a) => a.id === id);

function valueAxisOf(chart: ChartModel, plot: ChartPlot): ChartAxis | undefined {
  for (const id of plot.axisIds ?? []) {
    const a = axisById(chart, id);
    if (a && a.kind === 'val') return a;
  }
  return undefined;
}

function categoryAxisOf(chart: ChartModel, plot: ChartPlot): ChartAxis | undefined {
  for (const id of plot.axisIds ?? []) {
    const a = axisById(chart, id);
    if (a && (a.kind === 'cat' || a.kind === 'date')) return a;
  }
  return (chart.axes ?? []).find((a) => a.kind === 'cat' || a.kind === 'date');
}

/** The sums a stacked plot reaches for one category: [lowest, highest]. */
function stackExtent(plot: ChartPlot, n: number): [number, number] {
  let lo = 0;
  let hi = 0;
  const cols = plot.series.map((s) => numbers(s.val));
  for (let i = 0; i < n; i++) {
    let pos = 0;
    let neg = 0;
    for (const col of cols) {
      const v = col[i];
      if (v === null || v === undefined) continue;
      if (v >= 0) pos += v;
      else neg += v;
    }
    hi = Math.max(hi, pos);
    lo = Math.min(lo, neg);
  }
  return [lo, hi];
}

const stacked = (p: ChartPlot): boolean =>
  p.grouping === 'stacked' || p.grouping === 'percentStacked';
const percent = (p: ChartPlot): boolean => p.grouping === 'percentStacked';

function extentOf(plots: ChartPlot[], n: number): [number, number] {
  let lo = Infinity;
  let hi = -Infinity;
  for (const p of plots) {
    if (percent(p)) {
      lo = Math.min(lo, 0);
      hi = Math.max(hi, 1);
    } else if (stacked(p)) {
      const [a, b] = stackExtent(p, n);
      lo = Math.min(lo, a);
      hi = Math.max(hi, b);
    } else {
      for (const s of p.series)
        for (const v of numbers(s.val)) {
          if (v === null) continue;
          lo = Math.min(lo, v);
          hi = Math.max(hi, v);
        }
    }
    // bars and areas stand on the zero line
    if (p.type === 'bar' || p.type === 'area') {
      lo = Math.min(lo, 0);
      hi = Math.max(hi, 0);
    }
  }
  if (!Number.isFinite(lo) || !Number.isFinite(hi)) return [0, 1];
  // a line that stays far from zero is not drawn from it: a spreadsheet does the same
  if (lo > 0 && lo >= (hi * 5) / 6 && plots.every((p) => p.type === 'line')) return [lo, hi];
  if (lo > 0 && plots.every((p) => p.type === 'line')) return [0, hi];
  return [lo, hi];
}

function groupsOf(c: Ctx, n: number, from: number, to: number, count: number): Group[] {
  const { chart } = c;
  const keys: (ChartAxis | undefined)[] = [];
  const byKey = new Map<ChartAxis | undefined, ChartPlot[]>();
  for (const p of chart.plots) {
    const a = valueAxisOf(chart, p);
    const first = chart.plots[0] ? valueAxisOf(chart, chart.plots[0]) : undefined;
    // a second value axis is a secondary one; a third is folded into the first
    const key = keys.length >= 2 && !keys.includes(a) ? first : a;
    if (!byKey.has(key)) {
      byKey.set(key, []);
      keys.push(key);
    }
    byKey.get(key)?.push(p);
  }
  return keys.map((key, gi) => {
    const plots = byKey.get(key) ?? [];
    let [lo, hi] = extentOf(plots, n);
    const pct = plots.some(percent);
    const fixed = { min: key?.min, max: key?.max };
    const fmtSeries = plots[0]?.series[0]?.val?.fmt ?? '';
    const fmt = pct && !key?.numFmt ? '0%' : (key?.numFmt ?? fmtSeries);
    let ticks: Ticks;
    let scale: Scale;
    const reverse = key?.reverse === true;
    const [a, b] = reverse ? [to, from] : [from, to];
    if (key?.log && lo > 0 && (fixed.min === undefined || fixed.min > 0)) {
      ticks = logTicks(fixed.min ?? lo, fixed.max ?? hi);
      scale = logScale(ticks.min, ticks.max, a, b);
    } else {
      ticks = niceTicks(lo, hi, count, fixed);
      scale = linearScale(ticks.min, ticks.max, a, b);
    }
    lo = ticks.min;
    hi = ticks.max;
    return {
      axis: key,
      plots,
      min: lo,
      max: hi,
      ticks,
      scale,
      fmt,
      side: gi === 0 ? 'left' : 'right',
    };
  });
}

// ---- charts with categories: columns, bars, lines, areas ----

function drawCategory(c: Ctx, box: { l: number; t: number; r: number; b: number }): void {
  const { chart, theme } = c;
  const first = chart.plots[0] as ChartPlot;
  const horizontal = first.type === 'bar' && first.dir === 'bar';
  const series = allSeries(chart);
  const n = Math.max(
    1,
    ...series.map(({ s }) => Math.max(numbers(s.val).length, labelsOf(s.cat).length)),
  );
  const cats = (() => {
    const withCats = series.find(({ s }) => (s.cat?.str?.length ?? s.cat?.num?.length ?? 0) > 0);
    return labelsOf(withCats?.s.cat);
  })();
  const catAxis = categoryAxisOf(chart, first);
  const catTitle = catAxis?.title ?? '';
  const valAxis = valueAxisOf(chart, first);
  const valTitle = valAxis?.title ?? '';

  // First pass with a rough plot area to know the ticks, then the real one once the labels are measured.
  let pl = box.l + 40;
  let pr = box.r - 8;
  let pt = box.t + 6;
  let pb = box.b - 22;
  let groups = groupsOf(c, n, horizontal ? pl : pb, horizontal ? pr : pt, 5);
  const labelW = (g: Group): number =>
    g.axis?.deleted
      ? 0
      : Math.max(...g.ticks.values.map((v) => textWidth(formatValue(v, g.fmt)))) + 8;
  const catLabelW = Math.min(
    120,
    Math.max(0, ...cats.slice(0, 200).map((s) => textWidth(clip(s, 18)))) + 8,
  );
  pl = box.l + (valTitle ? 18 : 0);
  pr = box.r;
  pb = box.b - (catTitle ? 18 : 0);
  if (horizontal) {
    pl += catAxis?.deleted ? 0 : catLabelW;
    pb -= valAxis?.deleted ? 0 : 16;
  } else {
    for (const g of groups) {
      if (g.side === 'left') pl += labelW(g);
      else pr -= labelW(g) + (g.axis?.title ? 18 : 0);
    }
    pb -= catAxis?.deleted ? 0 : 16;
  }
  pt = box.t + 8;
  groups = groupsOf(
    c,
    n,
    horizontal ? pl : pb,
    horizontal ? pr : pt,
    Math.max(3, Math.min(8, Math.floor((horizontal ? pr - pl : pb - pt) / 48))),
  );
  const pw = Math.max(10, pr - pl);
  const ph = Math.max(10, pb - pt);
  const primary = groups[0] as Group;
  const reverseCat = catAxis?.reverse === true;
  const slot = (horizontal ? ph : pw) / n;
  const edge = chart.plots.every((p) => p.type === 'area') && n > 1;
  // the position of a category along its axis (the slot's middle; an area starts on the edge)
  const along = (i: number): number => {
    const k = reverseCat ? n - 1 - i : i;
    if (edge) return horizontal ? pb - (k / (n - 1)) * ph : pl + (k / (n - 1)) * pw;
    return horizontal ? pb - (k + 0.5) * slot : pl + (k + 0.5) * slot;
  };
  const valAt = (g: Group, v: number): number => g.scale.at(v);

  // gridlines of the first value axis
  const grid = primary.axis?.gridlines ?? false;
  for (const v of primary.ticks.values) {
    const p = valAt(primary, v);
    if (grid) {
      c.prims.push(
        horizontal
          ? { t: 'line', x1: p, y1: pt, x2: p, y2: pb, stroke: theme.grid }
          : { t: 'line', x1: pl, y1: p, x2: pr, y2: p, stroke: theme.grid },
      );
    }
  }

  // the series
  const small = n <= LABELS_MAX;
  const barPlots = chart.plots.filter((p) => p.type === 'bar');
  const reduced = n > REDUCE_OVER;
  const cols = Math.max(1, Math.floor(horizontal ? ph : pw));
  let order = 0;
  for (const plot of chart.plots) {
    const g = groups.find((x) => x.plots.includes(plot)) ?? primary;
    const list = [...plot.series].sort((a, b) => a.order - b.order);
    const base = Math.min(Math.max(0, g.min), g.max);
    const baseAt = valAt(g, g.scale.min > 0 ? g.scale.min : base);
    if (plot.type === 'bar') {
      const ns = stacked(plot) ? 1 : list.length;
      const gap = (plot.gapWidth ?? 150) / 100;
      const overlap = (stacked(plot) ? 100 : (plot.overlap ?? 0)) / 100;
      const unit = slot / (ns - (ns - 1) * overlap + gap);
      const group = unit * (ns - (ns - 1) * overlap);
      const start = (slot - group) / 2;
      const pos = new Float64Array(n);
      const neg = new Float64Array(n);
      const totals = percent(plot) ? columnTotals(list, n) : null;
      list.forEach((s, j) => {
        const vals = numbers(s.val);
        const color = seriesColor(s, order + j, theme.accents);
        const sname = name(s, order + j + 1, c.opts);
        const fmt = s.val?.fmt ?? '';
        const points = reduced
          ? reduceSeries(vals, cols, REDUCE_OVER)
          : vals.map((v, i) => ({ i, v }));
        for (const { i, v } of points) {
          if (v === null || v === undefined) continue;
          let x = v;
          if (totals) x = (totals[i] ?? 0) === 0 ? 0 : v / (totals[i] as number);
          let v0 = 0;
          let v1 = x;
          if (stacked(plot)) {
            if (x >= 0) {
              v0 = pos[i] as number;
              pos[i] = v0 + x;
            } else {
              v0 = neg[i] as number;
              neg[i] = v0 + x;
            }
            v1 = v0 + x;
          }
          const a = stacked(plot) ? valAt(g, v0) : baseAt;
          const b = valAt(g, v1);
          const k = reverseCat ? n - 1 - i : i;
          const offset = stacked(plot) ? 0 : j * unit * (1 - overlap);
          const title =
            !reduced && n <= TITLES_MAX
              ? `${sname}, ${cats[i] ?? i + 1}: ${formatValue(v, fmt)}`
              : undefined;
          let r: Prim;
          if (horizontal) {
            const y = pb - (k + 1) * slot + start + offset;
            r = {
              t: 'rect',
              x: Math.min(a, b),
              y,
              w: Math.abs(b - a),
              h: unit,
              fill: color,
              title,
            };
          } else {
            const x0 = pl + k * slot + start + offset;
            const w = reduced ? Math.max(1, pw / points.length) : unit;
            r = { t: 'rect', x: x0, y: Math.min(a, b), w, h: Math.abs(b - a), fill: color, title };
          }
          if (r.t === 'rect' && (r.w > 0 || r.h > 0)) c.prims.push(r);
          if (s.labels && small && !horizontal)
            c.prims.push({
              t: 'text',
              x: pl + k * slot + start + offset + unit / 2,
              y: Math.min(a, b) - 4,
              s: formatValue(v, fmt),
              size: SMALL,
              fill: theme.text,
              anchor: 'middle',
            });
        }
      });
    } else {
      drawLines(c, {
        plot,
        list,
        order,
        g,
        n,
        along,
        horizontal,
        baseAt,
        reduced,
        cols,
        cats,
        small,
        barPlots: barPlots.length,
      });
    }
    order += list.length;
  }

  // axes: the lines, the ticks and the labels
  const axisLine = (x1: number, y1: number, x2: number, y2: number): void => {
    c.prims.push({ t: 'line', x1, y1, x2, y2, stroke: theme.axis });
  };
  if (!catAxis?.deleted) {
    if (horizontal) axisLine(pl, pt, pl, pb);
    else axisLine(pl, pb, pr, pb);
    const maxW = Math.max(1, ...cats.slice(0, 200).map((s) => textWidth(clip(s, 18))));
    const stride = Math.max(
      1,
      Math.ceil((maxW + 6) / Math.max(slot, 1)),
      horizontal ? Math.ceil(14 / Math.max(slot, 1)) : 1,
    );
    const step = Math.max(stride, n > 300 ? Math.ceil(n / 12) : 1);
    for (let i = 0; i < n; i += step) {
      const text = clip(cats[i] ?? String(i + 1), 18);
      const p = along(i);
      c.prims.push(
        horizontal
          ? {
              t: 'text',
              x: pl - 6,
              y: p,
              s: text,
              size: FONT,
              fill: theme.muted,
              anchor: 'end',
              baseline: 'middle',
            }
          : {
              t: 'text',
              x: p,
              y: pb + 4,
              s: text,
              size: FONT,
              fill: theme.muted,
              anchor: 'middle',
              baseline: 'hanging',
            },
      );
    }
  } else if (!horizontal) axisLine(pl, pb, pr, pb);
  for (const g of groups) {
    if (g.axis?.deleted) continue;
    const x = g.side === 'left' ? pl : pr;
    if (horizontal) axisLine(pl, pb, pr, pb);
    else axisLine(x, pt, x, pb);
    for (const v of g.ticks.values) {
      const p = valAt(g, v);
      const text = formatValue(v, g.fmt);
      c.prims.push(
        horizontal
          ? {
              t: 'text',
              x: p,
              y: pb + 4,
              s: text,
              size: FONT,
              fill: theme.muted,
              anchor: 'middle',
              baseline: 'hanging',
            }
          : g.side === 'left'
            ? {
                t: 'text',
                x: pl - 6,
                y: p,
                s: text,
                size: FONT,
                fill: theme.muted,
                anchor: 'end',
                baseline: 'middle',
              }
            : {
                t: 'text',
                x: pr + 6,
                y: p,
                s: text,
                size: FONT,
                fill: theme.muted,
                anchor: 'start',
                baseline: 'middle',
              },
      );
    }
  }
  // axis titles
  if (catTitle !== '')
    c.prims.push(
      horizontal
        ? {
            t: 'text',
            x: box.l + 8,
            y: (pt + pb) / 2,
            s: catTitle,
            size: FONT,
            fill: theme.text,
            anchor: 'middle',
            rotate: -90,
            baseline: 'middle',
          }
        : {
            t: 'text',
            x: (pl + pr) / 2,
            y: box.b - 2,
            s: catTitle,
            size: FONT,
            fill: theme.text,
            anchor: 'middle',
          },
    );
  if (valTitle !== '')
    c.prims.push(
      horizontal
        ? {
            t: 'text',
            x: (pl + pr) / 2,
            y: box.b - 2,
            s: valTitle,
            size: FONT,
            fill: theme.text,
            anchor: 'middle',
          }
        : {
            t: 'text',
            x: box.l + 8,
            y: (pt + pb) / 2,
            s: valTitle,
            size: FONT,
            fill: theme.text,
            anchor: 'middle',
            rotate: -90,
            baseline: 'middle',
          },
    );
  const second = groups[1];
  if (second?.axis?.title && !horizontal)
    c.prims.push({
      t: 'text',
      x: box.r - 8,
      y: (pt + pb) / 2,
      s: second.axis.title,
      size: FONT,
      fill: theme.text,
      anchor: 'middle',
      rotate: 90,
      baseline: 'middle',
    });
}

function columnTotals(list: ChartSeries[], n: number): number[] {
  const t = new Array<number>(n).fill(0);
  for (const s of list) numbers(s.val).forEach((v, i) => (t[i] = (t[i] ?? 0) + Math.abs(v ?? 0)));
  return t;
}

interface LineArgs {
  plot: ChartPlot;
  list: ChartSeries[];
  order: number;
  g: Group;
  n: number;
  along: (i: number) => number;
  horizontal: boolean;
  baseAt: number;
  reduced: boolean;
  cols: number;
  cats: string[];
  small: boolean;
  barPlots: number;
}

/** A smooth curve through the points (a Catmull-Rom spline as cubic segments). */
function smoothPath(pts: { x: number; y: number }[]): string {
  if (pts.length < 3) return 'M' + pts.map((p) => `${f2(p.x)} ${f2(p.y)}`).join('L');
  let d = `M${f2(pts[0]!.x)} ${f2(pts[0]!.y)}`;
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] ?? pts[i]!;
    const p1 = pts[i]!;
    const p2 = pts[i + 1]!;
    const p3 = pts[i + 2] ?? p2;
    const c1x = p1.x + (p2.x - p0.x) / 6;
    const c1y = p1.y + (p2.y - p0.y) / 6;
    const c2x = p2.x - (p3.x - p1.x) / 6;
    const c2y = p2.y - (p3.y - p1.y) / 6;
    d += `C${f2(c1x)} ${f2(c1y)} ${f2(c2x)} ${f2(c2y)} ${f2(p2.x)} ${f2(p2.y)}`;
  }
  return d;
}

function drawLines(c: Ctx, a: LineArgs): void {
  const { plot, list, g, n, along, reduced, cols } = a;
  const isArea = plot.type === 'area';
  const acc = new Float64Array(n);
  const totals = percent(plot) ? columnTotals(list, n) : null;
  const blanks = c.chart.dispBlanksAs ?? 'gap';
  list.forEach((s, j) => {
    const color = seriesColor(s, a.order + j, c.theme.accents);
    const vals = numbers(s.val);
    const sname = name(s, a.order + j + 1, c.opts);
    const fmt = s.val?.fmt ?? '';
    const src = reduced ? reduceSeries(vals, cols, REDUCE_OVER) : vals.map((v, i) => ({ i, v }));
    // runs of consecutive points (a blank breaks a line, unless blanks are spanned or zero)
    const runs: { i: number; x: number; y: number; v: number }[][] = [[]];
    for (const { i, v } of src) {
      let value = v;
      if (value === null || value === undefined) {
        if (blanks === 'zero' || isArea) value = 0;
        else if (blanks === 'span') continue;
        else {
          if ((runs[runs.length - 1]?.length ?? 0) > 0) runs.push([]);
          continue;
        }
      }
      let top = value;
      if (totals) top = (totals[i] ?? 0) === 0 ? 0 : value / (totals[i] as number);
      if (stacked(plot)) {
        acc[i] = (acc[i] ?? 0) + top;
        top = acc[i];
      }
      const y = g.scale.at(top);
      runs[runs.length - 1]?.push({ i, x: along(i), y, v: value });
    }
    const showMarkers =
      !isArea && (plot.markers ? s.marker !== 'none' : !!s.marker && s.marker !== 'none');
    const base = a.horizontal ? 0 : g.scale.at(Math.min(Math.max(0, g.min), g.max));
    for (const run of runs) {
      if (run.length === 0) continue;
      if (run.length === 1 && !showMarkers && !isArea) {
        const p = run[0] as { x: number; y: number };
        c.prims.push({ t: 'circle', cx: p.x, cy: p.y, r: 2, fill: color });
        continue;
      }
      if (isArea) {
        const first = run[0] as { x: number; y: number };
        const last = run[run.length - 1] as { x: number; y: number };
        const lower = stacked(plot) ? lowerEdge(a, j, run, acc, totals, vals) : null;
        let d = 'M' + first.x + ' ' + f2(lower ? (lower[0]?.y ?? base) : base);
        d += run.map((p) => `L${f2(p.x)} ${f2(p.y)}`).join('');
        if (lower)
          d += [...lower]
            .reverse()
            .map((p) => `L${f2(p.x)} ${f2(p.y)}`)
            .join('');
        else d += `L${f2(last.x)} ${f2(base)}`;
        d += 'Z';
        c.prims.push({
          t: 'path',
          d,
          fill: color,
          opacity: stacked(plot) ? 1 : 0.75,
          stroke: color,
          sw: 1,
        });
      } else {
        const d = s.smooth
          ? smoothPath(run)
          : 'M' + run.map((p) => `${f2(p.x)} ${f2(p.y)}`).join('L');
        c.prims.push({ t: 'path', d, stroke: color, sw: 2.25 });
      }
      if (showMarkers && !reduced)
        for (const p of run)
          c.prims.push({
            t: 'circle',
            cx: p.x,
            cy: p.y,
            r: 3.5,
            fill: color,
            stroke: c.theme.bg,
            sw: 1,
            title:
              n <= TITLES_MAX
                ? `${sname}, ${a.cats[p.i] ?? p.i + 1}: ${formatValue(p.v, fmt)}`
                : undefined,
          });
      if (s.labels && a.small)
        for (const p of run)
          c.prims.push({
            t: 'text',
            x: p.x,
            y: p.y - 6,
            s: formatValue(p.v, fmt),
            size: SMALL,
            fill: c.theme.text,
            anchor: 'middle',
          });
    }
  });
}

/** The line a stacked area stands on: the top of the series below it (null for the first series). */
function lowerEdge(
  a: LineArgs,
  j: number,
  run: { i: number; x: number }[],
  acc: Float64Array,
  totals: number[] | null,
  vals: (number | null)[],
): { x: number; y: number }[] | null {
  if (j === 0) return null;
  return run.map((p) => {
    const v = vals[p.i] ?? 0;
    const own = totals ? ((totals[p.i] ?? 0) === 0 ? 0 : v / (totals[p.i] as number)) : v;
    return { x: p.x, y: a.g.scale.at((acc[p.i] ?? 0) - own) };
  });
}

// ---- scatter ----

function drawXY(c: Ctx, box: { l: number; t: number; r: number; b: number }): void {
  const { chart, theme } = c;
  const first = chart.plots[0] as ChartPlot;
  const xAxis = (chart.axes ?? []).find(
    (a) => a.kind === 'val' && (a.pos === 'b' || a.pos === 't'),
  );
  const yAxis =
    (chart.axes ?? []).find((a) => a.kind === 'val' && (a.pos === 'l' || a.pos === 'r')) ??
    valueAxisOf(chart, first);
  const series = allSeries(chart);
  const data = series.map(({ s, order }) => {
    const ys = numbers(s.yVal ?? s.val);
    const xs = numbers(s.xVal);
    const len = Math.max(ys.length, xs.length);
    return {
      s,
      order,
      pts: Array.from({ length: len }, (_, i) => ({
        x: xs[i] ?? (s.xVal ? null : i + 1),
        y: ys[i] ?? null,
      })),
    };
  });
  let x0 = Infinity;
  let x1 = -Infinity;
  let y0 = Infinity;
  let y1 = -Infinity;
  for (const { pts } of data)
    for (const p of pts) {
      if (p.x !== null) {
        x0 = Math.min(x0, p.x);
        x1 = Math.max(x1, p.x);
      }
      if (p.y !== null) {
        y0 = Math.min(y0, p.y);
        y1 = Math.max(y1, p.y);
      }
    }
  if (!Number.isFinite(x0)) [x0, x1] = [0, 1];
  if (!Number.isFinite(y0)) [y0, y1] = [0, 1];
  if (y0 > 0 && y0 < (y1 * 5) / 6) y0 = 0;
  const xFmt = xAxis?.numFmt ?? first.series[0]?.xVal?.fmt ?? '';
  const yFmt = yAxis?.numFmt ?? first.series[0]?.yVal?.fmt ?? first.series[0]?.val?.fmt ?? '';
  const xTitle = xAxis?.title ?? '';
  const yTitle = yAxis?.title ?? '';
  let yt = niceTicks(y0, y1, 5, { min: yAxis?.min, max: yAxis?.max });
  const pl =
    box.l +
    (yTitle ? 18 : 0) +
    Math.max(...yt.values.map((v) => textWidth(formatValue(v, yFmt)))) +
    8;
  const pr = box.r - 10;
  const pt = box.t + 8;
  const pb = box.b - 18 - (xTitle ? 18 : 0);
  yt = niceTicks(y0, y1, Math.max(3, Math.min(8, Math.floor((pb - pt) / 48))), {
    min: yAxis?.min,
    max: yAxis?.max,
  });
  const xt = niceTicks(x0, x1, Math.max(3, Math.min(8, Math.floor((pr - pl) / 70))), {
    min: xAxis?.min,
    max: xAxis?.max,
  });
  const sx = linearScale(xt.min, xt.max, pl, pr);
  const sy = linearScale(yt.min, yt.max, pb, pt);
  for (const v of yt.values)
    if (yAxis?.gridlines ?? true)
      c.prims.push({ t: 'line', x1: pl, y1: sy.at(v), x2: pr, y2: sy.at(v), stroke: theme.grid });
  for (const v of xt.values)
    if (xAxis?.gridlines)
      c.prims.push({ t: 'line', x1: sx.at(v), y1: pt, x2: sx.at(v), y2: pb, stroke: theme.grid });
  const lines =
    chart.kind === 'scatter'
      ? false
      : chart.kind.startsWith('scatter')
        ? true
        : !/^marker/.test(first.style ?? '');
  const markers = chart.kind !== 'scatterLinesNoMarkers';
  const cols = Math.max(1, Math.floor(pr - pl));
  for (const { s, order, pts } of data) {
    const color = seriesColor(s, order, theme.accents);
    const sname = name(s, order + 1, c.opts);
    const smooth = chart.kind === 'scatterSmooth' || s.smooth === true;
    const reduced = pts.length > REDUCE_OVER;
    const use = reduced
      ? reduceSeries(
          pts.map((p) => p.y),
          cols,
          REDUCE_OVER,
        ).map((p) => ({ x: pts[p.i]?.x ?? null, y: p.v }))
      : pts;
    const run: { x: number; y: number }[][] = [[]];
    for (const p of use) {
      if (p.x === null || p.y === null) {
        if ((run[run.length - 1]?.length ?? 0) > 0) run.push([]);
        continue;
      }
      run[run.length - 1]?.push({ x: sx.at(p.x), y: sy.at(p.y) });
    }
    for (const r of run) {
      if (lines && r.length > 1)
        c.prims.push({
          t: 'path',
          d: smooth ? smoothPath(r) : 'M' + r.map((p) => `${f2(p.x)} ${f2(p.y)}`).join('L'),
          stroke: color,
          sw: 2,
        });
      if (markers && !reduced)
        r.forEach((p) =>
          c.prims.push({
            t: 'circle',
            cx: p.x,
            cy: p.y,
            r: 3.5,
            fill: color,
            stroke: theme.bg,
            sw: 1,
            title:
              use.length <= TITLES_MAX
                ? `${sname}: ${general(xt.min + ((p.x - pl) / (pr - pl || 1)) * (xt.max - xt.min))}, ${general(yt.min + ((pb - p.y) / (pb - pt || 1)) * (yt.max - yt.min))}`
                : undefined,
          }),
        );
      else if (markers && reduced && r.length === 1)
        c.prims.push({ t: 'circle', cx: r[0]!.x, cy: r[0]!.y, r: 2, fill: color });
    }
  }
  c.prims.push({ t: 'line', x1: pl, y1: pb, x2: pr, y2: pb, stroke: theme.axis });
  c.prims.push({ t: 'line', x1: pl, y1: pt, x2: pl, y2: pb, stroke: theme.axis });
  if (!xAxis?.deleted)
    for (const v of xt.values)
      c.prims.push({
        t: 'text',
        x: sx.at(v),
        y: pb + 4,
        s: formatValue(v, xFmt),
        size: FONT,
        fill: theme.muted,
        anchor: 'middle',
        baseline: 'hanging',
      });
  if (!yAxis?.deleted)
    for (const v of yt.values)
      c.prims.push({
        t: 'text',
        x: pl - 6,
        y: sy.at(v),
        s: formatValue(v, yFmt),
        size: FONT,
        fill: theme.muted,
        anchor: 'end',
        baseline: 'middle',
      });
  if (xTitle)
    c.prims.push({
      t: 'text',
      x: (pl + pr) / 2,
      y: box.b - 2,
      s: xTitle,
      size: FONT,
      fill: theme.text,
      anchor: 'middle',
    });
  if (yTitle)
    c.prims.push({
      t: 'text',
      x: box.l + 8,
      y: (pt + pb) / 2,
      s: yTitle,
      size: FONT,
      fill: theme.text,
      anchor: 'middle',
      rotate: -90,
      baseline: 'middle',
    });
}

// ---- pie and doughnut ----

const polar = (cx: number, cy: number, r: number, a: number): [number, number] => [
  cx + r * Math.cos(a),
  cy + r * Math.sin(a),
];

function wedge(cx: number, cy: number, r0: number, r1: number, a0: number, a1: number): string {
  const large = a1 - a0 > Math.PI ? 1 : 0;
  const [x1, y1] = polar(cx, cy, r1, a0);
  const [x2, y2] = polar(cx, cy, r1, a1);
  if (r0 <= 0)
    return `M${f2(cx)} ${f2(cy)}L${f2(x1)} ${f2(y1)}A${f2(r1)} ${f2(r1)} 0 ${large} 1 ${f2(x2)} ${f2(y2)}Z`;
  const [x3, y3] = polar(cx, cy, r0, a1);
  const [x4, y4] = polar(cx, cy, r0, a0);
  return `M${f2(x1)} ${f2(y1)}A${f2(r1)} ${f2(r1)} 0 ${large} 1 ${f2(x2)} ${f2(y2)}L${f2(x3)} ${f2(y3)}A${f2(r0)} ${f2(r0)} 0 ${large} 0 ${f2(x4)} ${f2(y4)}Z`;
}

function drawPie(c: Ctx, box: { l: number; t: number; r: number; b: number }): void {
  const { theme } = c;
  const plot = c.chart.plots[0] as ChartPlot;
  const donut = plot.type === 'doughnut';
  const rings = donut ? plot.series : plot.series.slice(0, 1);
  const cx = (box.l + box.r) / 2;
  const cy = (box.t + box.b) / 2;
  const R = Math.max(10, Math.min(box.r - box.l, box.b - box.t) / 2 - 6);
  const hole = donut ? Math.min(90, Math.max(10, plot.hole ?? 50)) / 100 : 0;
  rings.forEach((s, k) => {
    const vals = numbers(s.val).map((v) => (v === null ? 0 : Math.abs(v)));
    const cats = labelsOf(s.cat);
    const total = vals.reduce((n, v) => n + v, 0);
    const r0 = R * (hole + ((1 - hole) * k) / rings.length);
    const r1 = R * (hole + ((1 - hole) * (k + 1)) / rings.length);
    if (total <= 0) {
      c.prims.push({
        t: 'text',
        x: cx,
        y: cy,
        s: '—',
        size: FONT,
        fill: theme.muted,
        anchor: 'middle',
        baseline: 'middle',
      });
      return;
    }
    let a = -Math.PI / 2;
    vals.forEach((v, i) => {
      if (v <= 0) return;
      const sweep = (v / total) * Math.PI * 2;
      const color = s.points?.[i] ? s.points[i] : autoColor(i, theme.accents);
      const title = `${cats[i] ?? i + 1}: ${formatValue(v, s.val?.fmt)} (${Math.round((v / total) * 1000) / 10}%)`;
      if (sweep >= Math.PI * 2 - 1e-6) {
        c.prims.push({ t: 'circle', cx, cy, r: r1, fill: color, stroke: theme.bg, sw: 1, title });
        if (r0 > 0) c.prims.push({ t: 'circle', cx, cy, r: r0, fill: theme.bg });
      } else
        c.prims.push({
          t: 'path',
          d: wedge(cx, cy, r0, r1, a, a + sweep),
          fill: color,
          stroke: theme.bg,
          sw: 1,
          title,
        });
      if (s.labels && vals.length <= LABELS_MAX && sweep > 0.15) {
        const [lx, ly] = polar(cx, cy, (r0 + r1) / 2, a + sweep / 2);
        c.prims.push({
          t: 'text',
          x: lx,
          y: ly,
          s: formatValue(v, s.val?.fmt),
          size: SMALL,
          fill: readableOn(color),
          anchor: 'middle',
          baseline: 'middle',
        });
      }
      a += sweep;
    });
  });
}
