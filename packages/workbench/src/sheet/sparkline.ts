// The sparklines of a sheet (ADR-0081): the shapes one draws in its cell. Pure geometry: the painter of the
// grid (paint.ts) runs the shapes on the canvas and the tests read them. The values come from the engine
// (SheetAPI.Sparklines), which resolves the ranges; a group shares its style, and its axis when it says so.
import type { SparkColor, SparklineGroup, SparklineItem } from '../app/sheetModel';

export type SparkShape =
  | { t: 'line'; pts: [number, number][]; color: string; width: number }
  | { t: 'rect'; x: number; y: number; w: number; h: number; color: string }
  | { t: 'dot'; x: number; y: number; r: number; color: string }
  | { t: 'axis'; y: number; color: string };

/** The colors of a sparkline the file leaves automatic, as a spreadsheet draws them. */
const AUTO = {
  series: '#376092',
  negative: '#d00000',
  axis: '#000000',
  markers: '#d00000',
  point: '#d00000',
};

/** The Office theme colors 0..9 (light 1, dark 1, light 2, dark 2, the six accents) a sparkline may name. */
const THEME = [
  '#ffffff',
  '#000000',
  '#e7e6e6',
  '#44546a',
  '#4472c4',
  '#ed7d31',
  '#a5a5a5',
  '#ffc000',
  '#5b9bd5',
  '#70ad47',
];

function tint(hex: string, t: number): string {
  if (!t) return hex;
  const n = parseInt(hex.slice(1), 16);
  const ch = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) =>
    Math.round(t < 0 ? v * (1 + t) : v + (255 - v) * t),
  );
  return '#' + ch.map((v) => Math.max(0, Math.min(255, v)).toString(16).padStart(2, '0')).join('');
}

/** A color of a group: its RGB, its theme color with the tint, or the automatic one. */
export function sparkColor(c: SparkColor | undefined, fallback: string): string {
  if (!c || c.auto) return fallback;
  if (c.rgb && /^#[0-9a-f]{6}$/i.test(c.rgb)) return c.rgb;
  if (c.theme !== undefined && THEME[c.theme]) return tint(THEME[c.theme] as string, c.tint ?? 0);
  return fallback;
}

/** The lowest and highest value of every sparkline of a group (the shared axis, when it says so). */
export function groupExtent(g: SparklineGroup): { min: number; max: number } | null {
  let min = Infinity;
  let max = -Infinity;
  for (const s of g.sparklines)
    for (const v of s.points) {
      if (v === null || !Number.isFinite(v)) continue;
      min = Math.min(min, v);
      max = Math.max(max, v);
    }
  return Number.isFinite(min) ? { min, max } : null;
}

const PAD = 2;

/** The shapes of one sparkline in a cell of `w` x `h` pixels at (x, y). */
export function sparkShapes(
  g: SparklineGroup,
  item: Pick<SparklineItem, 'points'>,
  x: number,
  y: number,
  w: number,
  h: number,
  shared: { min: number; max: number } | null,
): SparkShape[] {
  const iw = w - 2 * PAD;
  const ih = h - 2 * PAD;
  if (iw < 4 || ih < 4) return [];
  let pts = item.points;
  if (g.rightToLeft) pts = [...pts].reverse();
  const n = pts.length;
  if (n === 0) return [];
  const finite = pts.filter((v): v is number => v !== null && Number.isFinite(v));
  if (finite.length === 0) return [];
  // the axis: each sparkline its own, the whole group's, or fixed
  let lo = Math.min(...finite);
  let hi = Math.max(...finite);
  if (g.minAxis === 'group' && shared) lo = shared.min;
  if (g.maxAxis === 'group' && shared) hi = shared.max;
  if (g.minAxis === 'custom' && g.manualMin !== undefined) lo = g.manualMin;
  if (g.maxAxis === 'custom' && g.manualMax !== undefined) hi = g.manualMax;
  const win = g.type === 'stacked';
  if (!win && hi === lo) {
    // a flat line sits in the middle
    lo -= 1;
    hi += 1;
  }
  const top = y + PAD;
  const bottom = y + h - PAD;
  const yAt = (v: number): number => bottom - ((v - lo) / (hi - lo || 1)) * ih;
  const out: SparkShape[] = [];
  const zero = lo <= 0 && hi >= 0 ? yAt(0) : lo > 0 ? bottom : top;
  if (g.displayXAxis && lo <= 0 && hi >= 0 && !win)
    out.push({ t: 'axis', y: zero, color: sparkColor(g.colorAxis, AUTO.axis) });
  const seriesColor = sparkColor(g.colorSeries, AUTO.series);
  const mark = (i: number, v: number): string | null => {
    if (g.negative && v < 0) return sparkColor(g.colorNegative, AUTO.negative);
    if (g.high && v === Math.max(...finite)) return sparkColor(g.colorHigh, AUTO.point);
    if (g.low && v === Math.min(...finite)) return sparkColor(g.colorLow, AUTO.point);
    if (g.first && i === firstIndex(pts)) return sparkColor(g.colorFirst, AUTO.point);
    if (g.last && i === lastIndex(pts)) return sparkColor(g.colorLast, AUTO.point);
    return null;
  };
  if (g.type === 'line') {
    const step = n > 1 ? iw / (n - 1) : 0;
    const px = (i: number): number => (n > 1 ? x + PAD + i * step : x + w / 2);
    // a blank breaks the line unless the group spans or zeroes the blanks
    const runs: [number, number][][] = [[]];
    pts.forEach((v, i) => {
      if (v === null || !Number.isFinite(v)) {
        if (g.displayEmptyCellsAs === 'zero') runs[runs.length - 1]?.push([px(i), yAt(0)]);
        else if (g.displayEmptyCellsAs !== 'span' && (runs[runs.length - 1]?.length ?? 0) > 0)
          runs.push([]);
        return;
      }
      runs[runs.length - 1]?.push([px(i), yAt(v)]);
    });
    for (const r of runs) {
      if (r.length > 1)
        out.push({ t: 'line', pts: r, color: seriesColor, width: g.lineWeight || 0.75 });
    }
    pts.forEach((v, i) => {
      if (v === null || !Number.isFinite(v)) return;
      const special = mark(i, v);
      if (special) out.push({ t: 'dot', x: px(i), y: yAt(v), r: 2.5, color: special });
      else if (g.markers)
        out.push({
          t: 'dot',
          x: px(i),
          y: yAt(v),
          r: 2,
          color: sparkColor(g.colorMarkers, AUTO.markers),
        });
    });
    return out;
  }
  // columns and win/loss: a bar per point
  const slot = iw / n;
  const bw = Math.max(1, slot * 0.8);
  pts.forEach((v, i) => {
    if (v === null || !Number.isFinite(v)) return;
    const bx = x + PAD + i * slot + (slot - bw) / 2;
    const color = mark(i, v) ?? seriesColor;
    if (win) {
      if (v === 0) return;
      const half = ih / 2 - 1;
      const mid = y + h / 2;
      out.push({ t: 'rect', x: bx, y: v > 0 ? mid - half : mid + 1, w: bw, h: half, color });
      return;
    }
    const a = yAt(v);
    const ry = Math.min(a, zero);
    out.push({ t: 'rect', x: bx, y: ry, w: bw, h: Math.max(1, Math.abs(a - zero)), color });
  });
  return out;
}

const firstIndex = (pts: readonly (number | null)[]): number =>
  pts.findIndex((v) => v !== null && Number.isFinite(v));
const lastIndex = (pts: readonly (number | null)[]): number => {
  for (let i = pts.length - 1; i >= 0; i--)
    if (pts[i] !== null && Number.isFinite(pts[i])) return i;
  return -1;
};

/** A sparkline ready for the painter: its cell and its group's style. */
export interface SparkPaint {
  r: number;
  c: number;
  group: SparklineGroup;
  item: SparklineItem;
  shared: { min: number; max: number } | null;
}

/** Every sparkline of a set, by the cell it sits in. */
export function sparkPaints(groups: readonly SparklineGroup[]): SparkPaint[] {
  return groups.flatMap((group) => {
    const shared = groupExtent(group);
    return group.sparklines.map((item) => ({ r: item.row, c: item.col, group, item, shared }));
  });
}
