// Pure geometry of the drawing viewport (ADR-0078): the view transform between drawing units (y up)
// and screen pixels (y down), zoom and pan, the similarity transforms the tool previews use, and
// the colors of the engine's styles. No DOM here, so it is all unit-tested.
import type { CadModel } from '../app/api';

export type Prim = CadModel.RenderPrimitive;
export type Style = CadModel.Style;

export interface Pt {
  x: number;
  y: number;
}

export interface Box {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

/** What the viewport shows: the drawing point at the center of the canvas and the scale. */
export interface View {
  cx: number;
  cy: number;
  /** Pixels per drawing unit. */
  ppu: number;
}

/** The canvas size in CSS pixels. */
export interface Size {
  w: number;
  h: number;
}

export const MIN_PPU = 1e-6;
export const MAX_PPU = 1e7;

const clampPpu = (p: number): number => Math.min(MAX_PPU, Math.max(MIN_PPU, p));

export function toScreen(v: View, s: Size, p: Pt): Pt {
  return { x: s.w / 2 + (p.x - v.cx) * v.ppu, y: s.h / 2 - (p.y - v.cy) * v.ppu };
}

export function toWorld(v: View, s: Size, sx: number, sy: number): Pt {
  return { x: v.cx + (sx - s.w / 2) / v.ppu, y: v.cy - (sy - s.h / 2) / v.ppu };
}

/** The drawing window the canvas shows. */
export function visibleBox(v: View, s: Size): Box {
  const hw = s.w / 2 / v.ppu;
  const hh = s.h / 2 / v.ppu;
  return { minX: v.cx - hw, minY: v.cy - hh, maxX: v.cx + hw, maxY: v.cy + hh };
}

/** Grows a box by a fraction of its size on every side (the guard band of a viewport query). */
export function growBox(b: Box, fraction: number): Box {
  const dx = (b.maxX - b.minX) * fraction;
  const dy = (b.maxY - b.minY) * fraction;
  return { minX: b.minX - dx, minY: b.minY - dy, maxX: b.maxX + dx, maxY: b.maxY + dy };
}

export function boxContains(outer: Box, inner: Box): boolean {
  return (
    inner.minX >= outer.minX &&
    inner.minY >= outer.minY &&
    inner.maxX <= outer.maxX &&
    inner.maxY <= outer.maxY
  );
}

/** Pans by a pixel offset: the drawing follows the pointer. */
export function panBy(v: View, dxPx: number, dyPx: number): View {
  return { cx: v.cx - dxPx / v.ppu, cy: v.cy + dyPx / v.ppu, ppu: v.ppu };
}

/** Zooms by a factor keeping the drawing point under (sx, sy) where it is. */
export function zoomAt(v: View, s: Size, sx: number, sy: number, factor: number): View {
  const ppu = clampPpu(v.ppu * factor);
  const before = toWorld(v, s, sx, sy);
  // the point under the cursor must stay under it: solve toWorld(v', sx, sy) = before for the center
  return { cx: before.x - (sx - s.w / 2) / ppu, cy: before.y + (sy - s.h / 2) / ppu, ppu };
}

/** The view that shows a box with a margin; an empty or invalid box gives a neutral view. */
export function fitBox(b: { valid?: boolean } & Box, s: Size, margin = 0.06): View {
  if (b.valid === false || !Number.isFinite(b.minX + b.maxX + b.minY + b.maxY))
    return { cx: 0, cy: 0, ppu: 1 };
  const w = b.maxX - b.minX;
  const h = b.maxY - b.minY;
  const cx = (b.minX + b.maxX) / 2;
  const cy = (b.minY + b.maxY) / 2;
  if (w <= 0 && h <= 0) return { cx, cy, ppu: 10 };
  const usableW = Math.max(1, s.w * (1 - 2 * margin));
  const usableH = Math.max(1, s.h * (1 - 2 * margin));
  const ppu = Math.min(w > 0 ? usableW / w : Infinity, h > 0 ? usableH / h : Infinity);
  return { cx, cy, ppu: clampPpu(ppu) };
}

/** The smallest 1, 2 or 5 times a power of ten that is at least `min`. */
export function niceStep(min: number): number {
  if (!(min > 0) || !Number.isFinite(min)) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(min)));
  for (const m of [1, 2, 5, 10]) if (m * p >= min * (1 - 1e-12)) return m * p;
  return 10 * p;
}

/** The grid spacing in drawing units for a scale: at least `minPx` pixels apart. */
export function gridStep(ppu: number, minPx = 14): number {
  return niceStep(minPx / ppu);
}

/** A coordinate for display: up to 4 decimals, no trailing zeros. */
export function formatNum(n: number): string {
  if (!Number.isFinite(n)) return '-';
  return String(parseFloat(n.toFixed(4)));
}

export const distance = (a: Pt, b: Pt): number => Math.hypot(b.x - a.x, b.y - a.y);

/** Angle of the vector a -> b in degrees, counter-clockwise, in (-180, 180]. */
export const angleDeg = (a: Pt, b: Pt): number =>
  (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI;

/**
 * Constrains a point to the horizontal or vertical axis through the anchor, whichever is closer
 * (the ortho mode).
 */
export function orthoPoint(anchor: Pt, p: Pt): Pt {
  return Math.abs(p.x - anchor.x) >= Math.abs(p.y - anchor.y)
    ? { x: p.x, y: anchor.y }
    : { x: anchor.x, y: p.y };
}

/** The polar increments the status bar offers, in degrees. */
export const POLAR_STEPS = [15, 30, 45, 90] as const;

/**
 * Polar tracking: when the direction from the anchor is within a few degrees of a multiple of the
 * increment, the point goes onto that ray (at the same distance). Otherwise it is returned as it is.
 */
export function polarPoint(
  anchor: Pt,
  p: Pt,
  stepDeg: number,
  tolDeg = Math.min(5, stepDeg / 4),
): Pt {
  const d = distance(anchor, p);
  if (d === 0 || !(stepDeg > 0)) return p;
  const a = angleDeg(anchor, p);
  const k = Math.round(a / stepDeg);
  const snapped = k * stepDeg;
  if (Math.abs(a - snapped) > tolDeg) return p;
  const r = (snapped * Math.PI) / 180;
  return { x: anchor.x + d * Math.cos(r), y: anchor.y + d * Math.sin(r) };
}

// ---- similarity transforms (move, rotate, scale: what the tools preview) ----

/** x' = a x + c y + e, y' = b x + d y + f; only similarities are built here. */
export interface Affine {
  a: number;
  b: number;
  c: number;
  d: number;
  e: number;
  f: number;
}

export const IDENTITY: Affine = { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 };

export const translation = (dx: number, dy: number): Affine => ({ ...IDENTITY, e: dx, f: dy });

export function rotationAbout(deg: number, base: Pt): Affine {
  const r = (deg * Math.PI) / 180;
  const cos = Math.cos(r);
  const sin = Math.sin(r);
  return {
    a: cos,
    b: sin,
    c: -sin,
    d: cos,
    e: base.x - cos * base.x + sin * base.y,
    f: base.y - sin * base.x - cos * base.y,
  };
}

export const scaleAbout = (k: number, base: Pt): Affine => ({
  a: k,
  b: 0,
  c: 0,
  d: k,
  e: base.x * (1 - k),
  f: base.y * (1 - k),
});

export const applyAffine = (m: Affine, p: Pt): Pt => ({
  x: m.a * p.x + m.c * p.y + m.e,
  y: m.b * p.x + m.d * p.y + m.f,
});

/** A primitive moved by a similarity; the arcs, ellipses and texts turn and grow with it. */
export function xformPrim(p: Prim, m: Affine): Prim {
  const s = Math.hypot(m.a, m.b);
  const th = Math.atan2(m.b, m.a);
  // a reflection (MIRROR): angles are taken about the axis, and an arc runs the other way round
  const flip = m.a * m.d - m.b * m.c < 0;
  const q = p.pts;
  const at = (i: number): Pt => applyAffine(m, { x: q[i] ?? 0, y: q[i + 1] ?? 0 });
  let pts: number[];
  switch (p.kind) {
    case 'arc': {
      const c = at(0);
      pts = flip
        ? [c.x, c.y, (q[2] ?? 0) * s, th - (q[4] ?? 0), th - (q[3] ?? 0)]
        : [c.x, c.y, (q[2] ?? 0) * s, (q[3] ?? 0) + th, (q[4] ?? 0) + th];
      break;
    }
    case 'circle': {
      const c = at(0);
      pts = [c.x, c.y, (q[2] ?? 0) * s];
      break;
    }
    case 'ellipse': {
      const c = at(0);
      pts = flip
        ? [c.x, c.y, (q[2] ?? 0) * s, (q[3] ?? 0) * s, th - (q[4] ?? 0), -(q[6] ?? 0), -(q[5] ?? 0)]
        : [c.x, c.y, (q[2] ?? 0) * s, (q[3] ?? 0) * s, (q[4] ?? 0) + th, q[5] ?? 0, q[6] ?? 0];
      break;
    }
    case 'text': {
      const c = at(0);
      pts = [c.x, c.y, (q[2] ?? 0) * s, (q[3] ?? 0) + th, q[4] ?? 1, q[5] ?? 0, q[6] ?? 0];
      break;
    }
    default: {
      pts = [];
      for (let i = 0; i + 1 < q.length; i += 2) {
        const r = at(i);
        pts.push(r.x, r.y);
      }
    }
  }
  return { ...p, pts };
}

// ---- colors ----

/** The theme colors the canvas needs, read from the CSS tokens (never literals). */
export interface Theme {
  bg: string;
  /** What the engine's color 7 ("white or black") becomes: readable on the background. */
  fg: string;
  grid: string;
  accent: string;
  danger: string;
  muted: string;
}

const hex = (n: number): string => '#' + (n & 0xffffff).toString(16).padStart(6, '0');

/** The CSS color of a style: color 7 follows the theme, any other is the engine's RGB. */
export function styleColor(st: Style | undefined, theme: Theme): string {
  if (!st) return theme.fg;
  if (st.aci === 7) return theme.fg;
  return hex(st.color);
}

/** Line width in pixels of a lineweight in millimetres: thin lines stay one pixel. */
export function strokeWidth(weightMm: number): number {
  if (!(weightMm > 0)) return 1;
  return Math.min(3, Math.max(1, weightMm * 4));
}

/** Bounding box of a set of primitives (for a "zoom to selection"-like use and for tests). */
export function primBox(prims: Prim[]): Box | null {
  let b: Box | null = null;
  const add = (x: number, y: number, r = 0): void => {
    if (!Number.isFinite(x + y)) return;
    if (!b) b = { minX: x - r, minY: y - r, maxX: x + r, maxY: y + r };
    else {
      b.minX = Math.min(b.minX, x - r);
      b.minY = Math.min(b.minY, y - r);
      b.maxX = Math.max(b.maxX, x + r);
      b.maxY = Math.max(b.maxY, y + r);
    }
  };
  for (const p of prims) {
    if (p.kind === 'circle' || p.kind === 'arc') add(p.pts[0] ?? 0, p.pts[1] ?? 0, p.pts[2] ?? 0);
    else if (p.kind === 'ellipse')
      add(p.pts[0] ?? 0, p.pts[1] ?? 0, Math.max(p.pts[2] ?? 0, p.pts[3] ?? 0));
    else if (p.kind === 'text') add(p.pts[0] ?? 0, p.pts[1] ?? 0);
    else for (let i = 0; i + 1 < p.pts.length; i += 2) add(p.pts[i] ?? 0, p.pts[i + 1] ?? 0);
  }
  return b;
}
