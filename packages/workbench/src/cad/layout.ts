// Pure helpers of the layouts, the viewports and the plot of the technical drawing editor (ADR-0084): the
// standard scales, how a viewport's scale is read and written, the sheet's rectangles, which viewport a click
// is in, and the request the plot dialog builds. No DOM and no IPC, so it is all unit-tested.
import type { CadModel } from '../app/api';
import type { Pt } from './geometry';

export type LayoutInfo = CadModel.LayoutInfo;
export type ViewportInfo = CadModel.LayoutViewport;
export type PaperSize = CadModel.PaperSize;

/** num millimetres of paper for den drawing units (1:50 is 1 / 50, 2:1 is 2 / 1). */
export interface Ratio {
  num: number;
  den: number;
}

/** The standard scales of the lists (ISO and architectural), from the largest to the smallest. */
export const STANDARD_SCALES: readonly Ratio[] = [
  { num: 100, den: 1 },
  { num: 50, den: 1 },
  { num: 20, den: 1 },
  { num: 10, den: 1 },
  { num: 5, den: 1 },
  { num: 2, den: 1 },
  { num: 1, den: 1 },
  { num: 1, den: 2 },
  { num: 1, den: 5 },
  { num: 1, den: 10 },
  { num: 1, den: 20 },
  { num: 1, den: 50 },
  { num: 1, den: 100 },
  { num: 1, den: 200 },
  { num: 1, den: 500 },
  { num: 1, den: 1000 },
];

const near = (a: number, b: number): boolean =>
  Math.abs(a - b) <= 1e-6 * Math.max(Math.abs(a), Math.abs(b), 1e-12);

/** "1:50", "2:1"; whole numbers as they are, others up to 4 decimals. */
export function scaleLabel(r: Ratio): string {
  const f = (n: number): string => String(parseFloat(n.toFixed(4)));
  return f(r.num) + ':' + f(r.den);
}

/** The ratio of a scale given as paper millimetres per model unit: 0.02 is 1:50, 2 is 2:1. */
export function ratioOf(paperPerUnit: number): Ratio | null {
  if (!(paperPerUnit > 0) || !Number.isFinite(paperPerUnit)) return null;
  const std = STANDARD_SCALES.find((s) => near(s.num / s.den, paperPerUnit));
  if (std) return { ...std };
  // a scale that is not on the list: 1:n below one, n:1 above, rounded to four decimals
  const round = (n: number): number => parseFloat(n.toFixed(4));
  return paperPerUnit >= 1
    ? { num: round(paperPerUnit), den: 1 }
    : { num: 1, den: round(1 / paperPerUnit) };
}

/** The standard scale equal to a ratio, or null (the scale is a custom one). */
export function standardScale(r: Ratio | null): Ratio | null {
  if (!r) return null;
  return STANDARD_SCALES.find((s) => near(s.num / s.den, r.num / r.den)) ?? null;
}

/** "1:50", "1/50", "2:1", "1 = 50" or a lone "50" (1:50); null when it is not a scale above zero. */
export function parseScale(text: string): Ratio | null {
  const m = /^\s*([0-9]*\.?[0-9]+)\s*(?:[:/=]\s*([0-9]*\.?[0-9]+))?\s*$/.exec(text);
  if (!m) return null;
  const a = Number(m[1]);
  const b = m[2] === undefined ? undefined : Number(m[2]);
  const r = b === undefined ? { num: 1, den: a } : { num: a, den: b };
  return r.num > 0 && r.den > 0 && Number.isFinite(r.num / r.den) ? r : null;
}

/** A name for a new layout: "Layout1", "Layout2"... the first that no layout has (case-insensitive). */
export function newLayoutName(names: readonly string[], base = 'Layout'): string {
  const taken = new Set(names.map((n) => n.toLowerCase()));
  for (let i = 1; ; i++) if (!taken.has((base + i).toLowerCase())) return base + i;
}

/** The layouts of the tabs (not the Model one, which is the drawing itself). */
export const sheetsOf = (layouts: readonly LayoutInfo[]): LayoutInfo[] =>
  layouts.filter((l) => !l.model);

export interface Rect {
  x1: number;
  y1: number;
  x2: number;
  y2: number;
}

/** A viewport's rectangle on the sheet (x1 y1 x2 y2, normalised). */
export function rectOf(v: Pick<ViewportInfo, 'rect'>): Rect | null {
  const [a, b, c, d] = v.rect;
  if (![a, b, c, d].every((n) => typeof n === 'number' && Number.isFinite(n))) return null;
  return {
    x1: Math.min(a as number, c as number),
    y1: Math.min(b as number, d as number),
    x2: Math.max(a as number, c as number),
    y2: Math.max(b as number, d as number),
  };
}

/**
 * The viewport under a point of the sheet: the one drawn last among those that hold it, except the system
 * one; the smallest wins when the choice is a tie of position (a viewport inside another).
 */
export function viewportAt(vps: readonly ViewportInfo[], p: Pt): ViewportInfo | null {
  let best: ViewportInfo | null = null;
  let bestArea = Infinity;
  for (const v of vps) {
    if (v.system) continue;
    const r = rectOf(v);
    if (!r || p.x < r.x1 || p.x > r.x2 || p.y < r.y1 || p.y > r.y2) continue;
    const area = (r.x2 - r.x1) * (r.y2 - r.y1);
    if (area <= bestArea) {
      best = v;
      bestArea = area;
    }
  }
  return best;
}

/** The printable rectangle of a layout's sheet, in mm: the paper minus the margins (l, b, r, t). */
export function printableRect(l: Pick<LayoutInfo, 'paper'>): Rect {
  const m = l.paper.margins;
  return { x1: m.l, y1: m.b, x2: l.paper.w - m.r, y2: l.paper.h - m.t };
}

/** Orientation of a sheet: landscape when it is wider than tall. */
export const orientationOf = (w: number, h: number): 'landscape' | 'portrait' =>
  w >= h ? 'landscape' : 'portrait';

/** The side of a named sheet as the engine lists it (landscape: the longer side is the width). */
export function paperDims(
  papers: readonly PaperSize[],
  name: string,
  orientation: 'landscape' | 'portrait',
): { w: number; h: number } | null {
  const p = papers.find((s) => s.name === name);
  if (!p) return null;
  const long = Math.max(p.w, p.h);
  const short = Math.min(p.w, p.h);
  return orientation === 'landscape' ? { w: long, h: short } : { w: short, h: long };
}

/** The name of the standard sheet with these sides (either orientation), or '' for a custom one. */
export function paperName(papers: readonly PaperSize[], w: number, h: number): string {
  const [a, b] = [Math.max(w, h), Math.min(w, h)];
  return papers.find((p) => near(Math.max(p.w, p.h), a) && near(Math.min(p.w, p.h), b))?.name ?? '';
}

export type PlotArea = 'layout' | 'extents' | 'limits' | 'view' | 'display' | 'window';
export type PlotColor = 'color' | 'gray' | 'mono';

/** What the plot dialog edits. */
export interface PlotSettings {
  source: 'layout' | 'model';
  /** A name of the engine's list, or '' for the sides given. */
  paper: string;
  w: number;
  h: number;
  orientation: 'landscape' | 'portrait';
  /** Rotation of the plot on the physical sheet (0, 90, 180, 270): a layout's page setup. */
  rotation: 0 | 90 | 180 | 270;
  /** The paper units the layout stores its page setup in: 0 inches, 1 millimetres. */
  units: 0 | 1;
  /** left, bottom, right, top (mm). */
  margins: [number, number, number, number];
  area: PlotArea;
  window: [number, number, number, number] | null;
  fit: boolean;
  scale: Ratio;
  center: boolean;
  lineweights: boolean;
  minLineMM: number;
  color: PlotColor;
}

export const DEFAULT_PLOT: PlotSettings = {
  source: 'model',
  paper: 'A4',
  w: 297,
  h: 210,
  orientation: 'landscape',
  rotation: 0,
  units: 1,
  margins: [5, 5, 5, 5],
  area: 'extents',
  window: null,
  fit: true,
  scale: { num: 1, den: 1 },
  center: true,
  lineweights: true,
  minLineMM: 0.05,
  color: 'color',
};

/** The settings a layout holds, as the plot dialog starts from them. */
export function settingsOf(l: LayoutInfo, papers: readonly PaperSize[]): PlotSettings {
  const { w, h } = l.paper;
  const m = l.paper.margins;
  const area = (['layout', 'extents', 'limits', 'view', 'display', 'window'] as const).find(
    (a) => a === l.plotArea,
  );
  const win = l.window && l.window.length === 4 ? l.window : null;
  return {
    ...DEFAULT_PLOT,
    source: 'layout',
    paper: paperName(papers, w, h),
    w,
    h,
    orientation: orientationOf(w, h),
    rotation: ([0, 90, 180, 270] as const).find((r) => r === l.rotation) ?? 0,
    units: l.paper.units === 0 ? 0 : 1,
    margins: [m.l, m.b, m.r, m.t],
    area: area ?? 'layout',
    window: win ? [win[0] ?? 0, win[1] ?? 0, win[2] ?? 0, win[3] ?? 0] : null,
    fit: l.fit,
    scale: l.fit ? DEFAULT_PLOT.scale : { num: l.scale.num, den: l.scale.den },
    center: l.center,
  };
}

const finite = (n: number): boolean => Number.isFinite(n);

/** The first thing wrong with the settings, as a key of office.cad.plot.invalid.<key>, or ''. */
export function plotProblem(s: PlotSettings): string {
  if (s.source === 'model' || s.paper === '') {
    if (![s.w, s.h].every((n) => finite(n) && n >= 1 && n <= 20000)) return 'paper';
  }
  if (!s.margins.every((m) => finite(m) && m >= 0)) return 'margins';
  if (s.margins[0] + s.margins[2] >= s.w || s.margins[1] + s.margins[3] >= s.h) return 'margins';
  if (!s.fit && !(s.scale.num > 0 && s.scale.den > 0 && finite(s.scale.num / s.scale.den)))
    return 'scale';
  if (s.area === 'window') {
    const w = s.window;
    if (!w || w.some((n) => !finite(n)) || w[0] === w[2] || w[1] === w[3]) return 'window';
  }
  if (!(finite(s.minLineMM) && s.minLineMM >= 0 && s.minLineMM <= 5)) return 'minLine';
  return '';
}

/** The setPageSetup op of the settings of a layout (the fields the dialog edits). */
export function pageSetupOp(s: PlotSettings, layout: string): Record<string, unknown> {
  return {
    op: 'setPageSetup',
    layout,
    paper: s.paper ? { name: s.paper } : { w: s.w, h: s.h },
    pageRotation: s.rotation,
    units: s.units,
    margins: [...s.margins],
    plotArea: s.area,
    ...(s.area === 'window' && s.window ? { window: [...s.window] } : {}),
    scale: s.fit ? { num: 0, den: 0 } : { num: s.scale.num, den: s.scale.den },
    plotCenter: s.center,
  };
}

/** The CadAPI.Plot request of the settings (a layout takes its paper, scale and area from the layout). */
export function plotRequest(s: PlotSettings, layout: string): CadModel.PlotRequest {
  const base = {
    margins: [...s.margins],
    lineweights: s.lineweights,
    minLineMM: s.minLineMM,
    color: s.color,
  };
  if (s.source === 'layout')
    return { source: 'layout', layout, ...base } as unknown as CadModel.PlotRequest;
  return {
    source: 'model',
    area: s.area,
    ...(s.area === 'window' && s.window ? { window: [...s.window] } : {}),
    paper: s.paper ? { name: s.paper } : { w: s.w, h: s.h },
    orientation: s.orientation,
    scale: s.fit ? { num: 0, den: 0 } : { num: s.scale.num, den: s.scale.den },
    center: s.center,
    ...base,
  } as unknown as CadModel.PlotRequest;
}

/** The size in millimetres an SVG of the plot declares (width and height in mm), or null. */
export function svgSizeMM(svg: string): { w: number; h: number } | null {
  const tag = /<svg\b[^>]*>/.exec(svg)?.[0];
  if (!tag) return null;
  const mm = (attr: string): number => {
    const m = new RegExp('\\s' + attr + '="([0-9.]+)mm"').exec(tag);
    return m ? Number(m[1]) : NaN;
  };
  const w = mm('width');
  const h = mm('height');
  return w > 0 && h > 0 ? { w, h } : null;
}

/**
 * The stylesheet of the print layer for a sheet of w x h mm: the page is that size with no margin and the
 * picture fills it at its own size, so the dialog's "100%" gives the scale. The browser may still shrink it
 * (a print dialog set to "fit to page"): documented in the plot dialog.
 */
export function plotPrintCss(base: string, w: number, h: number): string {
  const f = (n: number): string => String(Math.round(n * 1e4) / 1e4);
  return `${base}
@media print {
  @page { size: ${f(w)}mm ${f(h)}mm; margin: 0; }
  #clarae-print { padding: 0; margin: 0; }
  #clarae-print .cad-print { display: block; width: ${f(w)}mm; height: ${f(h)}mm; max-width: none; margin: 0; padding: 0; overflow: hidden; break-inside: avoid; }
  #clarae-print .cad-print svg { display: block; width: ${f(w)}mm; height: ${f(h)}mm; max-width: none; max-height: none; margin: 0; }
}`;
}
