// Fills and outlines (ADR-0080): what a Fill, a Gradient and a Color of the model look like as CSS and SVG
// paint, and the values the format pane starts from when the user changes the kind of a fill. Pure functions.
import {
  colorHex,
  type Color,
  type Fill,
  type Gradient,
  type GradientStop,
  type Theme,
} from './model';

/** Opacity (0 to 1) of a color; the model keeps it in thousandths of a percent. */
export const alphaOf = (c: Color | undefined): number =>
  c?.alpha === undefined ? 1 : Math.min(Math.max(c.alpha / 100000, 0), 1);

const hex6 = (hex: string): string => {
  const h = hex.replace('#', '');
  return h.length === 3
    ? h
        .split('')
        .map((x) => x + x)
        .join('')
    : h.slice(0, 6).padEnd(6, '0');
};

/** "rgb(...)" or "rgba(...)" for a hex color and an opacity. */
export function rgba(hex: string, a: number): string {
  const h = hex6(hex);
  if (a >= 1) return `#${h}`;
  const n = parseInt(h, 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${Math.round(a * 1000) / 1000})`;
}

/** The CSS color of a model color (theme colors resolved, opacity included). */
export const colorCss = (theme: Theme, c: Color | undefined, fallback: string): string =>
  rgba(colorHex(theme, c, fallback), alphaOf(c));

const stops = (theme: Theme, g: Gradient): GradientStop[] =>
  [...g.stops].sort((a, b) => a.pos - b.pos);

/** A CSS background for a gradient (the stops in order; a linear one at the angle of the file). */
export function gradientCss(theme: Theme, g: Gradient, fallback = '#808080'): string {
  const list = stops(theme, g)
    .map((s) => `${colorCss(theme, s.color, fallback)} ${Math.round(s.pos / 1000)}%`)
    .join(', ');
  if (g.kind === 'linear')
    return `linear-gradient(${Math.round(((g.angle ?? 0) / 60000 + 90) * 100) / 100}deg, ${list})`;
  return `radial-gradient(circle at 50% 50%, ${list})`;
}

/** The CSS `background` of a fill; `fallback` is what none and the kinds the model keeps whole show. */
export function fillCss(theme: Theme, fill: Fill | undefined, fallback: string): string {
  if (!fill) return fallback;
  if (fill.type === 'solid') return colorCss(theme, fill.color, fallback);
  if (fill.type === 'gradient' && fill.gradient) return gradientCss(theme, fill.gradient);
  return fallback;
}

export interface SvgGradient {
  kind: 'linear' | 'radial';
  x1: number;
  y1: number;
  x2: number;
  y2: number;
  stops: { offset: number; color: string; opacity: number }[];
}

/** An SVG gradient (box units) for a gradient of the model. */
export function svgGradient(theme: Theme, g: Gradient, fallback = '#808080'): SvgGradient {
  const a = (((g.angle ?? 0) / 60000) * Math.PI) / 180;
  const c = Math.cos(a) / 2;
  const s = Math.sin(a) / 2;
  return {
    kind: g.kind === 'linear' ? 'linear' : 'radial',
    x1: 0.5 - c,
    y1: 0.5 - s,
    x2: 0.5 + c,
    y2: 0.5 + s,
    stops: stops(theme, g).map((st) => ({
      offset: Math.min(Math.max(st.pos / 100000, 0), 1),
      color: colorHex(theme, st.color, fallback),
      opacity: alphaOf(st.color),
    })),
  };
}

// ---- the values the format pane edits ------------------------------------------------------------------

/** The color of a fill, or of the first stop of its gradient (what the pane's color button shows). */
export function fillColorOf(fill: Fill | undefined): Color | undefined {
  if (!fill) return undefined;
  if (fill.type === 'solid') return fill.color;
  if (fill.type === 'gradient') return fill.gradient?.stops[0]?.color;
  return undefined;
}

export const withAlpha = (c: Color | undefined, alpha: number): Color => {
  const out: Color = { ...(c ?? { hex: '#4472C4' }) };
  if (alpha >= 1) delete out.alpha;
  else out.alpha = Math.round(Math.min(Math.max(alpha, 0), 1) * 100000);
  return out;
};

/** A lighter or darker `hex`, to give a new gradient a second stop. */
export function shade(hex: string, by: number): string {
  const n = parseInt(hex6(hex), 16);
  const ch = (v: number): number => Math.round(by >= 0 ? v + (255 - v) * by : v * (1 + by));
  const out = (ch((n >> 16) & 255) << 16) | (ch((n >> 8) & 255) << 8) | ch(n & 255);
  return '#' + out.toString(16).padStart(6, '0').toUpperCase();
}

/** The fill the pane makes when the user picks a kind (the color of the fill before is kept). */
export function fillOfKind(
  theme: Theme,
  before: Fill | undefined,
  kind: 'none' | 'solid' | 'linear' | 'radial',
): Fill {
  if (kind === 'none') return { type: 'none' };
  const color = fillColorOf(before) ?? { hex: '#4472C4' };
  if (kind === 'solid') return { type: 'solid', color };
  const hex = colorHex(theme, color, '#4472C4');
  const g: Gradient = {
    kind,
    ...(kind === 'linear' ? { angle: 5400000, scaled: false } : {}),
    rotWithShape: true,
    stops: [
      { pos: 0, color },
      { pos: 100000, color: { hex: shade(hex, 0.6) } },
    ],
  };
  return { type: 'gradient', gradient: g };
}

/** A gradient with a stop set, added or removed; the order by position is kept (2 stops at least). */
export function setStop(g: Gradient, i: number, patch: Partial<GradientStop>): Gradient {
  const list = g.stops.map((s, k) => (k === i ? { ...s, ...patch } : s));
  return { ...g, stops: list };
}
export function addStop(g: Gradient): Gradient {
  const sorted = [...g.stops].sort((a, b) => a.pos - b.pos);
  let at = 0;
  let gap = -1;
  for (let i = 0; i + 1 < sorted.length; i++) {
    const d = sorted[i + 1]!.pos - sorted[i]!.pos;
    if (d > gap) {
      gap = d;
      at = i;
    }
  }
  const a = sorted[at];
  const b = sorted[at + 1];
  if (!a || !b || g.stops.length >= 16) return g;
  return {
    ...g,
    stops: [
      ...g.stops,
      { pos: Math.round((a.pos + b.pos) / 2), ...(a.color ? { color: a.color } : {}) },
    ],
  };
}
export function removeStop(g: Gradient, i: number): Gradient {
  return g.stops.length <= 2 ? g : { ...g, stops: g.stops.filter((_, k) => k !== i) };
}

export const CAP_CSS: Record<string, 'butt' | 'round' | 'square'> = {
  flat: 'butt',
  rnd: 'round',
  sq: 'square',
};
