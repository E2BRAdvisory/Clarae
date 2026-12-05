// The charts and the pivot tables of the sheet as the view handles them (ADR-0081, ADR-0082): where a chart
// sits on the grid and how a drag becomes a new anchor, the commands the interface sends, a preview of a
// chart from the cells selected, and the helpers of the Fields pane of a pivot. Pure: no React, no engine.
import type { SheetModel } from '../app/api';
import type {
  ChartAnchor,
  ChartModel,
  ChartPlot,
  ChartSeries,
  PivotDataSpec,
  PivotInfo,
  PivotOp,
} from '../app/sheetModel';
import { MAX_COL, MAX_ROW, contains, type Geometry, type Rect } from './model';

type Op = SheetModel.Op;

/** EMU per pixel at 96 dpi: the unit of the offsets and sizes of an anchor. */
export const EMU_PX = 9525;

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** The smallest chart the interface lets a drag make, in pixels. */
export const MIN_CHART_W = 80;
export const MIN_CHART_H = 60;

// ---- anchors ----

const at = (geo: Geometry, col: number, colOff: number, row: number, rowOff: number) => ({
  x: geo.cols.offset(col) + (colOff / EMU_PX) * geo.zoom,
  y: geo.rows.offset(row) + (rowOff / EMU_PX) * geo.zoom,
});

/**
 * Where an anchor is on the grid, in pixels from the top left of cell A1 (the scroll and the headers
 * are the caller's). Null for an anchor that says nothing usable.
 */
export function anchorBox(a: ChartAnchor, geo: Geometry): Box | null {
  const px = (emu: number | undefined): number => ((emu ?? 0) / EMU_PX) * geo.zoom;
  if (a.kind === 'twoCell' && a.from && a.to) {
    const p = at(geo, a.from.col, a.from.colOff ?? 0, a.from.row, a.from.rowOff ?? 0);
    const q = at(geo, a.to.col, a.to.colOff ?? 0, a.to.row, a.to.rowOff ?? 0);
    return { x: p.x, y: p.y, w: Math.max(1, q.x - p.x), h: Math.max(1, q.y - p.y) };
  }
  if (a.kind === 'oneCell' && a.from && a.ext) {
    const p = at(geo, a.from.col, a.from.colOff ?? 0, a.from.row, a.from.rowOff ?? 0);
    return { x: p.x, y: p.y, w: Math.max(1, px(a.ext.cx)), h: Math.max(1, px(a.ext.cy)) };
  }
  if (a.kind === 'absolute' && a.pos && a.ext)
    return {
      x: px(a.pos.x),
      y: px(a.pos.y),
      w: Math.max(1, px(a.ext.cx)),
      h: Math.max(1, px(a.ext.cy)),
    };
  return null;
}

/** The cell that holds a position of the grid and the offset inside it, in EMU. */
function cellAt(axis: Geometry['cols'], pos: number, limit: number, zoom: number) {
  const i = axis.indexAt(Math.max(0, pos), limit);
  return { i, off: Math.max(0, Math.round(((pos - axis.offset(i)) / zoom) * EMU_PX)) };
}

/** The anchor of the same kind that puts the chart where `box` is. */
export function anchorFromBox(a: ChartAnchor, box: Box, geo: Geometry): ChartAnchor {
  const from = (): NonNullable<ChartAnchor['from']> => {
    const c = cellAt(geo.cols, box.x, MAX_COL, geo.zoom);
    const r = cellAt(geo.rows, box.y, MAX_ROW, geo.zoom);
    return { col: c.i, colOff: c.off, row: r.i, rowOff: r.off };
  };
  const ext = {
    cx: Math.round((box.w / geo.zoom) * EMU_PX),
    cy: Math.round((box.h / geo.zoom) * EMU_PX),
  };
  const base = a.editAs ? { editAs: a.editAs } : {};
  if (a.kind === 'twoCell') {
    const c = cellAt(geo.cols, box.x + box.w, MAX_COL, geo.zoom);
    const r = cellAt(geo.rows, box.y + box.h, MAX_ROW, geo.zoom);
    return {
      kind: 'twoCell',
      from: from(),
      to: { col: c.i, colOff: c.off, row: r.i, rowOff: r.off },
      ...base,
    };
  }
  if (a.kind === 'oneCell') return { kind: 'oneCell', from: from(), ext, ...base };
  return {
    kind: 'absolute',
    pos: { x: Math.round((box.x / geo.zoom) * EMU_PX), y: Math.round((box.y / geo.zoom) * EMU_PX) },
    ext,
    ...base,
  };
}

export type Handle = 'move' | 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw';
export const HANDLES: readonly Exclude<Handle, 'move'>[] = [
  'nw',
  'n',
  'ne',
  'e',
  'se',
  's',
  'sw',
  'w',
];

/** The box a drag of `handle` by (dx, dy) pixels makes, kept at a size that can be seen and on the grid. */
export function dragBox(box: Box, handle: Handle, dx: number, dy: number): Box {
  if (handle === 'move') return { ...box, x: Math.max(0, box.x + dx), y: Math.max(0, box.y + dy) };
  let { x, y, w, h } = box;
  if (handle.includes('e')) w = Math.max(MIN_CHART_W, w + dx);
  if (handle.includes('s')) h = Math.max(MIN_CHART_H, h + dy);
  if (handle.includes('w')) {
    const nw = Math.max(MIN_CHART_W, w - dx);
    x = Math.max(0, x + (w - nw));
    w = nw;
  }
  if (handle.includes('n')) {
    const nh = Math.max(MIN_CHART_H, h - dy);
    y = Math.max(0, y + (h - nh));
    h = nh;
  }
  return { x, y, w, h };
}

/** The anchor a key press makes: the chart moved by whole cells, or (with Shift) made bigger or smaller. */
export function nudgedAnchor(
  a: ChartAnchor,
  geo: Geometry,
  dCol: number,
  dRow: number,
  resize: boolean,
): ChartAnchor | null {
  const box = anchorBox(a, geo);
  if (!box) return null;
  const step = (axis: Geometry['cols'], pos: number, d: number, limit: number): number => {
    const i = axis.indexAt(pos, limit);
    return d === 0 ? 0 : d > 0 ? axis.size(i) : -axis.size(Math.max(0, i - 1));
  };
  const dx = step(geo.cols, box.x, dCol, MAX_COL);
  const dy = step(geo.rows, box.y, dRow, MAX_ROW);
  return anchorFromBox(a, dragBox(box, resize ? 'se' : 'move', dx, dy), geo);
}

// ---- commands of the charts ----

export const CHART_TYPES = [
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

export const ALL_CHART_TYPES: readonly string[] = CHART_TYPES.flatMap((g) => g.types);

/** The positions of a legend: "" is none. */
export const LEGEND_POSITIONS = ['', 'r', 'l', 't', 'b', 'tr'] as const;

export interface NewChart {
  type: string;
  title: string;
  seriesInRows: boolean;
  legend: string;
}

export const addChartOp = (sheet: string, range: Rect, c: NewChart): Op => ({
  op: 'addChart',
  sheet,
  range: { ...range },
  chart: {
    type: c.type,
    seriesInRows: c.seriesInRows,
    legend: c.legend,
    ...(c.title !== '' ? { title: c.title } : {}),
  },
});

export const setChartOp = (chartId: string, chart: NonNullable<Op['chart']>): Op => ({
  op: 'setChart',
  chartId,
  chart,
});

export const moveChartOp = (chartId: string, anchor: ChartAnchor): Op => ({
  op: 'moveChart',
  chartId,
  chart: { anchor },
});

export const deleteChartOp = (chartId: string): Op => ({ op: 'deleteChart', chartId });

/** The charts of a sheet, in the order the engine lists them. */
export const chartsOnSheet = <T extends { sheet: string }>(all: readonly T[], sheet: string): T[] =>
  all.filter((c) => c.sheet === sheet);

/** The type the chart model says the interface can change to ("combo" and "other" are not among them). */
export const editableType = (c: ChartModel): string | null =>
  c.editable && ALL_CHART_TYPES.includes(c.kind) ? c.kind : null;

// ---- the series of a chart ----

/** Where the values of a series are: its y values for a scatter, else its values. */
export const valuesRef = (s: ChartSeries): string => s.yVal?.f ?? s.val?.f ?? '';
/** Where its categories are: its x values for a scatter, else its categories. */
export const categoriesRef = (s: ChartSeries): string => s.xVal?.f ?? s.cat?.f ?? '';

export interface SeriesEdit {
  name?: string;
  val?: string;
  cat?: string;
  color?: string;
}

type SeriesList = NonNullable<NonNullable<Op['chart']>['series']>;

/**
 * The new list of series of a chart with one series changed, as setChart wants it: every series keeps
 * itself (from) and what the model does not say; `edit` is the change of the one at `index`.
 */
export function seriesPatch(chart: ChartModel, index: number, edit: SeriesEdit): SeriesList {
  const xy = chart.plots[0]?.type === 'scatter';
  return chart.plots
    .flatMap((p) => p.series)
    .map((s, i) => {
      const spec: Record<string, unknown> = { from: s.idx };
      if (i !== index) return spec;
      if (edit.name !== undefined) spec.name = edit.name;
      if (edit.color !== undefined) spec.color = edit.color;
      if (edit.val !== undefined) spec[xy ? 'yVal' : 'val'] = edit.val;
      if (edit.cat !== undefined) spec[xy ? 'xVal' : 'cat'] = edit.cat;
      return spec;
    });
}

/** The list of series without the one at `index`, or with it moved one place. */
export function seriesReorder(
  chart: ChartModel,
  index: number,
  move: 'remove' | 'up' | 'down',
): SeriesList {
  const list = chart.plots.flatMap((p) => p.series).map((s) => ({ from: s.idx }));
  if (move === 'remove') list.splice(index, 1);
  else {
    const to = move === 'up' ? index - 1 : index + 1;
    if (to >= 0 && to < list.length) {
      const [x] = list.splice(index, 1);
      if (x) list.splice(to, 0, x);
    }
  }
  return list;
}

// ---- a preview from the cells ----

/** A number as a cell shows it (thousands marks, a percent sign, a currency sign), or null for a text. */
export function parseCellNumber(text: string): number | null {
  let s = text.trim().replace(/[\s\xa0€$£¥]/g, '');
  if (s === '') return null;
  const pct = s.endsWith('%');
  if (pct) s = s.slice(0, -1);
  const neg = /^\(.*\)$/.test(s);
  if (neg) s = s.slice(1, -1);
  const dot = s.lastIndexOf('.');
  const comma = s.lastIndexOf(',');
  // the last of the two marks is the decimal one; a single mark followed by three digits is a thousands mark
  if (dot >= 0 && comma >= 0)
    s = dot > comma ? s.replace(/,/g, '') : s.replace(/\./g, '').replace(',', '.');
  else if (comma >= 0)
    s = /^-?\d{1,3}(,\d{3})+$/.test(s) ? s.replace(/,/g, '') : s.replace(',', '.');
  else if (dot >= 0 && /^-?\d{1,3}(\.\d{3}){2,}$/.test(s)) s = s.replace(/\./g, '');
  if (!/^-?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i.test(s)) return null;
  const v = Number(s) * (neg ? -1 : 1);
  return Number.isFinite(v) ? (pct ? v / 100 : v) : null;
}

export interface Layout {
  family: string;
  dir?: string;
  grouping?: string;
  markers?: boolean;
  style?: string;
  hole?: number;
}

export const LAYOUT: Record<string, Layout> = {
  column: { family: 'bar', dir: 'col', grouping: 'clustered' },
  columnStacked: { family: 'bar', dir: 'col', grouping: 'stacked' },
  columnPercent: { family: 'bar', dir: 'col', grouping: 'percentStacked' },
  bar: { family: 'bar', dir: 'bar', grouping: 'clustered' },
  barStacked: { family: 'bar', dir: 'bar', grouping: 'stacked' },
  barPercent: { family: 'bar', dir: 'bar', grouping: 'percentStacked' },
  line: { family: 'line', grouping: 'standard' },
  lineMarkers: { family: 'line', grouping: 'standard', markers: true },
  lineStacked: { family: 'line', grouping: 'stacked' },
  area: { family: 'area', grouping: 'standard' },
  areaStacked: { family: 'area', grouping: 'stacked' },
  areaPercent: { family: 'area', grouping: 'percentStacked' },
  pie: { family: 'pie' },
  doughnut: { family: 'doughnut', hole: 50 },
  scatter: { family: 'scatter', style: 'marker' },
  scatterLines: { family: 'scatter', style: 'lineMarker' },
  scatterSmooth: { family: 'scatter', style: 'smoothMarker' },
  scatterLinesNoMarkers: { family: 'scatter', style: 'line' },
};

/**
 * A chart model of the cells of a block (their texts), to draw the choices of the gallery before the
 * engine makes the chart: a first row of text names the series, a first column of text gives the
 * categories, the rest are the numbers; `inRows` reads the block turned around.
 */
export function previewChart(
  block: readonly (readonly string[])[],
  type: string,
  inRows: boolean,
  opts: { title?: string; legend?: string } = {},
): ChartModel | null {
  let grid = block.map((r) => [...r]);
  if (inRows) {
    const w = Math.max(0, ...grid.map((r) => r.length));
    grid = Array.from({ length: w }, (_, c) => grid.map((r) => r[c] ?? ''));
  }
  if (grid.length === 0 || (grid[0]?.length ?? 0) === 0) return null;
  const isNum = (s: string | undefined): boolean => parseCellNumber(s ?? '') !== null;
  const head = grid[0] as string[];
  const hasHeader = head.slice(1).some((s) => s !== '' && !isNum(s)) && grid.length > 1;
  const body = hasHeader ? grid.slice(1) : grid;
  const firstCol = body.map((r) => r[0] ?? '');
  const hasCats =
    body.length > 0 && firstCol.every((s) => !isNum(s)) && (head.length > 1 || !hasHeader);
  const L = LAYOUT[type] ?? { family: 'bar', dir: 'col', grouping: 'clustered' };
  const xy = L.family === 'scatter';
  const numericX = xy && firstCol.length > 0 && firstCol.every(isNum);
  const c0 = hasCats || numericX ? 1 : 0;
  const width = Math.max(...body.map((r) => r.length), head.length);
  const series: ChartSeries[] = [];
  for (let c = c0; c < width && series.length < 20; c++) {
    const nums = body.map((r) => parseCellNumber(r[c] ?? ''));
    if (nums.every((v) => v === null)) continue;
    const s: ChartSeries = {
      idx: series.length,
      order: series.length,
      name: hasHeader ? (head[c] ?? '') : '',
      val: { kind: 'num', num: nums as number[] },
    };
    if (numericX) {
      s.xVal = { kind: 'num', num: firstCol.map((v) => parseCellNumber(v)) as number[] };
      s.yVal = s.val as NonNullable<ChartSeries['val']>;
    } else if (hasCats) s.cat = { kind: 'str', str: firstCol };
    series.push(s);
  }
  if (series.length === 0) return null;
  const plot: ChartPlot = {
    type: L.family,
    series,
    ...(L.dir ? { dir: L.dir } : {}),
    ...(L.grouping ? { grouping: L.grouping } : {}),
    ...(L.markers ? { markers: true } : {}),
    ...(L.style ? { style: L.style } : {}),
    ...(L.hole ? { hole: L.hole } : {}),
    axisIds: [1, 2],
  };
  const pie = L.family === 'pie' || L.family === 'doughnut';
  const barH = L.dir === 'bar';
  return {
    format: 'c',
    kind: type,
    drawn: true,
    editable: true,
    plotVisOnly: true,
    plots: [plot],
    axes: pie
      ? []
      : xy
        ? [
            { id: 1, kind: 'val', pos: 'b', gridlines: false },
            { id: 2, kind: 'val', pos: 'l', gridlines: true },
          ]
        : [
            { id: 1, kind: 'cat', pos: barH ? 'l' : 'b' },
            { id: 2, kind: 'val', pos: barH ? 'b' : 'l', gridlines: true },
          ],
    ...(opts.title ? { title: opts.title } : {}),
    ...(opts.legend ? { legend: { pos: opts.legend } } : {}),
  };
}

// ---- pivot tables ----

/** The name of a sheet as a reference writes it: quoted when it has more than letters and digits. */
export const sheetRef = (name: string): string =>
  /^[A-Za-z_][A-Za-z0-9_.]*$/.test(name) && !/^[A-Za-z]{1,3}\d+$/.test(name)
    ? name
    : "'" + name.replace(/'/g, "''") + "'";

/** A source range as the engine reads it ("Sheet1!A1:D100"). */
export function sourceRef(sheet: string, r: Rect, colName: (c: number) => string): string {
  return `${sheetRef(sheet)}!${colName(r.c1)}${r.r1 + 1}:${colName(r.c2)}${r.r2 + 1}`;
}

export const PIVOT_FUNCTIONS = ['sum', 'count', 'average', 'min', 'max'] as const;
export type PivotZone = 'pages' | 'cols' | 'rows' | 'data';
export const PIVOT_ZONES: readonly PivotZone[] = ['pages', 'cols', 'rows', 'data'];

type PivotPatch = NonNullable<Op['pivot']>;

export const addPivotOp = (sheet: string, row: number, col: number, pivot: PivotPatch): Op => ({
  op: 'addPivot',
  sheet,
  row,
  col,
  pivot,
});
export const setPivotOp = (pivotId: string, pivot: PivotPatch): Op => ({
  op: 'setPivot',
  pivotId,
  pivot,
});
export const refreshPivotOp = (pivotId: string): Op => ({ op: 'refreshPivot', pivotId });
export const deletePivotOp = (pivotId: string): Op => ({ op: 'deletePivot', pivotId });

/** The pivot table whose cells (page filters included) hold a cell of a sheet. */
export function pivotAt(
  all: readonly PivotInfo[],
  sheet: string,
  r: number,
  c: number,
): PivotInfo | undefined {
  return all.find((p) => p.sheet === sheet && contains(p.area, r, c));
}

/** The pivot table that holds any cell of a range (what a command that writes must not touch). */
export function touchesPivot(
  all: readonly PivotInfo[],
  sheet: string,
  r: Rect,
): PivotInfo | undefined {
  return all.find(
    (p) =>
      p.sheet === sheet &&
      p.area.r1 <= r.r2 &&
      r.r1 <= p.area.r2 &&
      p.area.c1 <= r.c2 &&
      r.c1 <= p.area.c2,
  );
}

/** The zone a field is in: filters, columns, rows, or none (a field can also be a value, shown apart). */
export function zoneOf(p: PivotInfo, field: number): Exclude<PivotZone, 'data'> | null {
  if (p.pages.some((x) => x.field === field)) return 'pages';
  if (p.cols.includes(field)) return 'cols';
  if (p.rows.includes(field)) return 'rows';
  return null;
}

const pagesOf = (p: PivotInfo): { field: number; item?: string }[] =>
  p.pages.map((x) => ({ field: x.field, ...(x.item !== undefined ? { item: x.item } : {}) }));

const dataOf = (p: PivotInfo): PivotDataSpec[] =>
  p.data.map((d) => ({
    field: d.field,
    fn: d.fn,
    name: d.name,
    ...(d.numFmt ? { numFmt: d.numFmt } : {}),
  }));

/**
 * The change of a pivot that puts a field in a zone (or takes it out with `to` null). A field is on one
 * axis only; a value field is added with the sum and a name the engine makes.
 */
export function placeField(p: PivotInfo, field: number, to: PivotZone | null): PivotOp {
  // a value field is an addition: the field stays where it is
  if (to === 'data') return { data: [...dataOf(p), { field, fn: 'sum' }] };
  const rows = p.rows.filter((f) => f !== field);
  const cols = p.cols.filter((f) => f !== field);
  const pages = pagesOf(p).filter((x) => x.field !== field);
  const data = dataOf(p);
  if (to === 'rows') rows.push(field);
  else if (to === 'cols') cols.push(field);
  else if (to === 'pages') pages.push({ field });
  return { rows, cols, pages, data };
}

/** Takes the value field at `index` out. */
export function removeData(p: PivotInfo, index: number): PivotOp {
  return { data: dataOf(p).filter((_, i) => i !== index) };
}

/** Moves a field of a zone one place up or down within it; null when it is at the edge. */
export function moveWithin(
  p: PivotInfo,
  zone: PivotZone,
  index: number,
  delta: -1 | 1,
): PivotOp | null {
  const swap = <T>(list: readonly T[]): T[] | null => {
    const to = index + delta;
    if (to < 0 || to >= list.length) return null;
    const out = [...list];
    const [x] = out.splice(index, 1);
    out.splice(to, 0, x as T);
    return out;
  };
  if (zone === 'rows') {
    const l = swap(p.rows);
    return l && { rows: l };
  }
  if (zone === 'cols') {
    const l = swap(p.cols);
    return l && { cols: l };
  }
  if (zone === 'pages') {
    const l = swap(pagesOf(p));
    return l && { pages: l };
  }
  const l = swap(dataOf(p));
  return l && { data: l };
}

/** A value field with something changed, in the list of the value fields. */
export function changeData(p: PivotInfo, index: number, change: Partial<PivotDataSpec>): PivotOp {
  return { data: dataOf(p).map((d, i) => (i === index ? { ...d, ...change } : d)) };
}

/** One page filter set to an item (undefined: all). */
export function changePage(p: PivotInfo, field: number, item: string | undefined): PivotOp {
  return {
    pages: pagesOf(p).map((x) => {
      if (x.field !== field) return x;
      return item === undefined ? { field } : { field, item };
    }),
  };
}

/** The hidden items of a field with one shown or hidden. */
export function toggleItem(p: PivotInfo, field: number, item: string, show: boolean): PivotOp {
  const hidden = new Set(p.fields[field]?.hidden ?? []);
  if (show) hidden.delete(item);
  else hidden.add(item);
  return { fields: [{ field, hidden: [...hidden] }] };
}

/** The first field of the source that holds text and the first that holds numbers: the default of a new pivot. */
export function defaultFields(
  header: readonly string[],
  firstRow: readonly ({ k?: string | undefined; t: string } | undefined)[],
): { row: number; value: number } {
  const isNum = (i: number): boolean =>
    firstRow[i]?.k === 'n' || parseCellNumber(firstRow[i]?.t ?? '') !== null;
  let value = header.findIndex((_, i) => isNum(i));
  let row = header.findIndex((_, i) => !isNum(i));
  if (value < 0) value = Math.max(0, header.length - 1);
  if (row < 0) row = value === 0 ? Math.min(1, header.length - 1) : 0;
  return { row, value };
}
