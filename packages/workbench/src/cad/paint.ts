// Canvas painting of the drawing (ADR-0078 §3): the primitives batched by style, the grid, and the
// overlay marks (selection, rubber band, snap marker). Colors come from the theme tokens, read by the
// caller. Nothing here keeps state, so the Viewport (viewport.ts) can call it on any frame.
import type { CadModel } from '../app/api';
import {
  gridStep,
  strokeWidth,
  styleColor,
  toScreen,
  visibleBox,
  xformPrim,
  type Pt,
  type Size,
  type Theme,
  type View,
} from './geometry';
import type { ConstraintMark } from './constraints';
import type { Shape } from './tools';

type Prim = CadModel.RenderPrimitive;
type Style = CadModel.Style;

/** Reads the theme colors from the CSS tokens of an element (they change with the theme). */
export function readTheme(el: Element): Theme {
  const cs = getComputedStyle(el);
  const v = (name: string): string => cs.getPropertyValue(name).trim();
  return {
    bg: v('--bg') || cs.backgroundColor,
    fg: v('--text') || cs.color,
    grid: v('--border') || cs.color,
    accent: v('--accent-bright') || v('--accent') || cs.color,
    danger: v('--danger') || cs.color,
    muted: v('--text-muted') || cs.color,
  };
}

/** Prims per style, kept apart: fills go first, then the strokes by style, then the texts. */
export interface Buckets {
  fills: Map<number, Prim[]>;
  strokes: Map<number, Prim[]>;
  texts: Prim[];
}

export function bucket(groups: Iterable<Prim[]>): Buckets {
  const b: Buckets = { fills: new Map(), strokes: new Map(), texts: [] };
  const push = (m: Map<number, Prim[]>, p: Prim): void => {
    const l = m.get(p.style);
    if (l) l.push(p);
    else m.set(p.style, [p]);
  };
  for (const ps of groups)
    for (const p of ps) {
      if (p.kind === 'fill') push(b.fills, p);
      else if (p.kind === 'text') b.texts.push(p);
      else push(b.strokes, p);
    }
  return b;
}

const MAX_TEXTS = 4000;
const MAX_RADIUS_PX = 1e7;
const TAU = Math.PI * 2;

/** Adds a primitive's outline to the current path. */
function trace(ctx: CanvasRenderingContext2D, p: Prim, v: View, s: Size): void {
  const q = p.pts;
  const ppu = v.ppu;
  const X = (x: number): number => s.w / 2 + (x - v.cx) * ppu;
  const Y = (y: number): number => s.h / 2 - (y - v.cy) * ppu;
  switch (p.kind) {
    case 'line':
      ctx.moveTo(X(q[0] ?? 0), Y(q[1] ?? 0));
      ctx.lineTo(X(q[2] ?? 0), Y(q[3] ?? 0));
      break;
    case 'polyline':
      if (q.length < 4) break;
      ctx.moveTo(X(q[0] ?? 0), Y(q[1] ?? 0));
      for (let i = 2; i + 1 < q.length; i += 2) ctx.lineTo(X(q[i] ?? 0), Y(q[i + 1] ?? 0));
      if (p.closed) ctx.closePath();
      break;
    case 'circle': {
      const r = (q[2] ?? 0) * ppu;
      if (!(r < MAX_RADIUS_PX)) break;
      const cx = X(q[0] ?? 0);
      const cy = Y(q[1] ?? 0);
      ctx.moveTo(cx + r, cy);
      ctx.arc(cx, cy, r, 0, TAU);
      break;
    }
    case 'arc': {
      const r = (q[2] ?? 0) * ppu;
      if (!(r < MAX_RADIUS_PX)) break;
      const cx = X(q[0] ?? 0);
      const cy = Y(q[1] ?? 0);
      const a0 = q[3] ?? 0;
      const a1 = q[4] ?? 0;
      // y is flipped on screen: the engine's counter-clockwise sweep is the canvas's anticlockwise one
      // of the negated angles
      ctx.moveTo(cx + r * Math.cos(a0), cy - r * Math.sin(a0));
      ctx.arc(cx, cy, r, -a0, -a1, true);
      break;
    }
    case 'ellipse': {
      const rx = (q[2] ?? 0) * ppu;
      const ry = (q[3] ?? 0) * ppu;
      if (!(Math.max(rx, ry) < MAX_RADIUS_PX)) break;
      const cx = X(q[0] ?? 0);
      const cy = Y(q[1] ?? 0);
      const rot = q[4] ?? 0;
      const t0 = q[5] ?? 0;
      const t1 = q[6] ?? 0;
      const ex = rx * Math.cos(t0);
      const ey = ry * Math.sin(t0);
      ctx.moveTo(
        cx + ex * Math.cos(rot) - ey * Math.sin(rot),
        cy - (ex * Math.sin(rot) + ey * Math.cos(rot)),
      );
      ctx.ellipse(cx, cy, rx, ry, -rot, -t0, -t1, true);
      break;
    }
    case 'point': {
      const x = X(q[0] ?? 0);
      const y = Y(q[1] ?? 0);
      ctx.moveTo(x - 3, y);
      ctx.lineTo(x + 3, y);
      ctx.moveTo(x, y - 3);
      ctx.lineTo(x, y + 3);
      break;
    }
    case 'lod_point':
      ctx.rect(X(q[0] ?? 0) - 0.5, Y(q[1] ?? 0) - 0.5, 1, 1);
      break;
  }
}

/** The rings of a fill primitive, as one path painted with the even-odd rule. */
function traceFill(ctx: CanvasRenderingContext2D, p: Prim, v: View, s: Size): void {
  const rings = p.rings && p.rings.length ? p.rings : [Math.floor(p.pts.length / 2)];
  let at = 0;
  for (const n of rings) {
    for (let i = 0; i < n; i++) {
      const x = s.w / 2 + ((p.pts[(at + i) * 2] ?? 0) - v.cx) * v.ppu;
      const y = s.h / 2 - ((p.pts[(at + i) * 2 + 1] ?? 0) - v.cy) * v.ppu;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
    at += n;
  }
}

function setDash(ctx: CanvasRenderingContext2D, st: Style | undefined, ppu: number): void {
  const d = st?.dash;
  if (!d || !d.length) return void ctx.setLineDash([]);
  const px = d.map((x) => Math.max(Math.abs(x) * ppu, 0.5));
  // a pattern finer than a few pixels is a solid line to the eye, and costs a lot to stroke
  ctx.setLineDash(px.reduce((a, b) => a + b, 0) < 3 ? [] : px);
}

function drawText(ctx: CanvasRenderingContext2D, p: Prim, v: View, s: Size): void {
  const q = p.pts;
  const h = (q[2] ?? 0) * v.ppu;
  if (!p.text || !(h >= 3) || h > 2000) return;
  const x = s.w / 2 + ((q[0] ?? 0) - v.cx) * v.ppu;
  const y = s.h / 2 - ((q[1] ?? 0) - v.cy) * v.ppu;
  const hAlign = q[5] ?? 0;
  const vAlign = q[6] ?? 0;
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(-(q[3] ?? 0));
  ctx.scale(q[4] || 1, 1);
  // the engine's height is the cap height; a font is about 40% taller
  ctx.font = `${h / 0.72}px sans-serif`;
  ctx.textAlign = hAlign === 1 || hAlign === 4 ? 'center' : hAlign === 2 ? 'right' : 'left';
  ctx.textBaseline =
    vAlign === 1 ? 'bottom' : vAlign === 2 ? 'middle' : vAlign === 3 ? 'top' : 'alphabetic';
  ctx.fillText(p.text, 0, 0);
  ctx.restore();
}

/** Paints the drawing: fills, then strokes by style, then texts. */
export function paintPrims(
  ctx: CanvasRenderingContext2D,
  b: Buckets,
  styles: Style[],
  v: View,
  s: Size,
  theme: Theme,
): void {
  for (const [si, ps] of b.fills) {
    ctx.fillStyle = styleColor(styles[si], theme);
    ctx.globalAlpha = 0.35;
    ctx.beginPath();
    for (const p of ps) traceFill(ctx, p, v, s);
    ctx.fill('evenodd');
    ctx.globalAlpha = 1;
  }
  for (const [si, ps] of b.strokes) {
    const st = styles[si];
    const color = styleColor(st, theme);
    ctx.strokeStyle = color;
    ctx.fillStyle = color;
    ctx.lineWidth = strokeWidth(st?.weight ?? 0);
    setDash(ctx, st, v.ppu);
    ctx.beginPath();
    for (const p of ps) trace(ctx, p, v, s);
    ctx.stroke();
    // the entities under 1.5 px are rects: they need a fill, not a stroke
    if (ps.some((p) => p.kind === 'lod_point')) ctx.fill();
  }
  ctx.setLineDash([]);
  let texts = 0;
  for (const p of b.texts) {
    if (texts++ >= MAX_TEXTS) break;
    ctx.fillStyle = styleColor(styles[p.style], theme);
    drawText(ctx, p, v, s);
  }
}

/** Dots of the grid, when they are at least a few pixels apart. */
export function paintGrid(ctx: CanvasRenderingContext2D, v: View, s: Size, theme: Theme): void {
  const step = gridStep(v.ppu);
  if (step * v.ppu < 8) return;
  const box = visibleBox(v, s);
  const x0 = Math.ceil(box.minX / step);
  const x1 = Math.floor(box.maxX / step);
  const y0 = Math.ceil(box.minY / step);
  const y1 = Math.floor(box.maxY / step);
  if ((x1 - x0 + 1) * (y1 - y0 + 1) > 40000) return;
  ctx.fillStyle = theme.grid;
  ctx.beginPath();
  for (let i = x0; i <= x1; i++)
    for (let j = y0; j <= y1; j++) {
      const p = toScreen(v, s, { x: i * step, y: j * step });
      ctx.rect(Math.round(p.x), Math.round(p.y), 1, 1);
    }
  ctx.fill();
}

/** What the overlay shows besides the drawing, all in drawing units. */
export interface OverlayState {
  /** Selected and editable. */
  selected: Set<string>;
  /** Selected but not editable (an extruded entity): shown apart. */
  locked: Set<string>;
  preview: Shape[];
  snap: { x: number; y: number; kind: string; label?: string } | null;
  /** The grips of the selection (drawing units); hot is the one being dragged. */
  grips: { x: number; y: number; hot?: boolean; locked?: boolean }[];
  /** The selection rectangle, in drawing units; crossing is dashed. */
  box: { a: Pt; b: Pt; crossing: boolean } | null;
  /** The signs of the constraints (ADR-0085), at drawing points; empty when they are hidden. */
  marks: ConstraintMark[];
}

export const emptyOverlay = (): OverlayState => ({
  selected: new Set(),
  locked: new Set(),
  preview: [],
  snap: null,
  grips: [],
  box: null,
  marks: [],
});

function strokeSet(
  ctx: CanvasRenderingContext2D,
  prims: Prim[],
  v: View,
  s: Size,
  color: string,
  width: number,
  dash: number[],
): void {
  if (!prims.length) return;
  ctx.strokeStyle = color;
  ctx.fillStyle = color;
  ctx.lineWidth = width;
  ctx.setLineDash(dash);
  ctx.beginPath();
  for (const p of prims) trace(ctx, p, v, s);
  ctx.stroke();
  ctx.setLineDash([]);
}

function shapeToPrims(sh: Shape): Prim[] {
  const mk = (kind: string, pts: number[], closed = false): Prim => ({
    id: '',
    hash: 0,
    kind,
    pts,
    style: 0,
    closed,
  });
  switch (sh.kind) {
    case 'line':
      return [mk('line', [sh.a.x, sh.a.y, sh.b.x, sh.b.y])];
    case 'poly':
      return [
        mk(
          'polyline',
          sh.pts.flatMap((p) => [p.x, p.y]),
          !!sh.closed,
        ),
      ];
    case 'circle':
      return [mk('circle', [sh.c.x, sh.c.y, sh.r])];
    case 'arc':
      return [mk('arc', [sh.c.x, sh.c.y, sh.r, (sh.a0 * Math.PI) / 180, (sh.a1 * Math.PI) / 180])];
    default:
      return [];
  }
}

const SNAP_PX = 6;

/** The marker of each kind of snap, in the shapes AutoCAD users know; the label says it in words. */
function paintSnap(
  ctx: CanvasRenderingContext2D,
  v: View,
  s: Size,
  snap: { x: number; y: number; kind: string; label?: string },
  color: string,
  text: string,
): void {
  const p = toScreen(v, s, snap);
  const r = SNAP_PX;
  ctx.strokeStyle = color;
  ctx.lineWidth = 2;
  ctx.setLineDash([]);
  ctx.beginPath();
  switch (snap.kind) {
    case 'midpoint':
      ctx.moveTo(p.x, p.y - r);
      ctx.lineTo(p.x + r, p.y + r);
      ctx.lineTo(p.x - r, p.y + r);
      ctx.closePath();
      break;
    case 'center':
      ctx.arc(p.x, p.y, r, 0, TAU);
      break;
    case 'quadrant':
      ctx.moveTo(p.x, p.y - r);
      ctx.lineTo(p.x + r, p.y);
      ctx.lineTo(p.x, p.y + r);
      ctx.lineTo(p.x - r, p.y);
      ctx.closePath();
      break;
    case 'intersection':
      ctx.moveTo(p.x - r, p.y - r);
      ctx.lineTo(p.x + r, p.y + r);
      ctx.moveTo(p.x + r, p.y - r);
      ctx.lineTo(p.x - r, p.y + r);
      break;
    case 'perpendicular':
      // the right angle
      ctx.moveTo(p.x - r, p.y - r);
      ctx.lineTo(p.x - r, p.y + r);
      ctx.lineTo(p.x + r, p.y + r);
      ctx.moveTo(p.x - r, p.y);
      ctx.lineTo(p.x, p.y);
      ctx.lineTo(p.x, p.y + r);
      break;
    case 'tangent':
      // a circle with its tangent
      ctx.arc(p.x, p.y, r - 1, 0, TAU);
      ctx.moveTo(p.x - r - 2, p.y - r - 1);
      ctx.lineTo(p.x + r + 2, p.y - r - 1);
      break;
    case 'node':
      ctx.arc(p.x, p.y, r, 0, TAU);
      ctx.moveTo(p.x - r, p.y - r);
      ctx.lineTo(p.x + r, p.y + r);
      ctx.moveTo(p.x + r, p.y - r);
      ctx.lineTo(p.x - r, p.y + r);
      break;
    case 'insertion':
      // two squares, one on the other
      ctx.rect(p.x - r, p.y - r, r, r);
      ctx.rect(p.x, p.y, r, r);
      break;
    case 'extension':
      // a plus with a dashed tail
      ctx.moveTo(p.x - r, p.y);
      ctx.lineTo(p.x + r, p.y);
      ctx.moveTo(p.x, p.y - r);
      ctx.lineTo(p.x, p.y + r);
      break;
    case 'parallel':
      ctx.moveTo(p.x - r, p.y + 2);
      ctx.lineTo(p.x + r, p.y - r);
      ctx.moveTo(p.x - r, p.y + r);
      ctx.lineTo(p.x + r, p.y - 2);
      break;
    default:
      ctx.rect(p.x - r, p.y - r, r * 2, r * 2);
  }
  ctx.stroke();
  if (snap.label) {
    ctx.fillStyle = text;
    ctx.font = '11px sans-serif';
    ctx.textBaseline = 'top';
    ctx.fillText(snap.label, p.x + r + 4, p.y + r + 2);
  }
}

const MARK_PAD = 3;
const MARK_GAP = 2;

/**
 * The signs of the constraints: a small label with the glyph or the number near the geometry it ties. Signs
 * that fall on the same spot are set side by side; those outside the canvas are not painted.
 */
function paintMarks(
  ctx: CanvasRenderingContext2D,
  v: View,
  s: Size,
  marks: readonly ConstraintMark[],
  theme: Theme,
): void {
  if (!marks.length) return;
  ctx.font = '11px sans-serif';
  ctx.textBaseline = 'middle';
  ctx.textAlign = 'left';
  ctx.setLineDash([]);
  ctx.lineWidth = 1;
  const used = new Map<string, number>();
  for (const m of marks) {
    const p = toScreen(v, s, m);
    if (p.x < -40 || p.y < -20 || p.x > s.w + 40 || p.y > s.h + 20) continue;
    const key = Math.round(p.x / 8) + ',' + Math.round(p.y / 8);
    const used0 = used.get(key) ?? 0;
    const w = ctx.measureText(m.text).width + MARK_PAD * 2;
    used.set(key, used0 + w + MARK_GAP);
    const x = p.x + 6 + used0;
    const y = p.y - 12;
    const color =
      m.tone === 'danger' ? theme.danger : m.tone === 'muted' ? theme.muted : theme.accent;
    ctx.fillStyle = theme.bg;
    ctx.globalAlpha = 0.9;
    ctx.fillRect(x, y - 7, w, 14);
    ctx.globalAlpha = 1;
    ctx.strokeStyle = color;
    ctx.strokeRect(x + 0.5, y - 6.5, w - 1, 13);
    ctx.fillStyle = m.tone === 'normal' ? theme.fg : color;
    ctx.fillText(m.text, x + MARK_PAD, y + 0.5);
  }
}

const GRIP_HALF = 4;

/** The grips of the selection: small filled squares; the hot one is solid and larger, a locked one hollow. */
function paintGrips(
  ctx: CanvasRenderingContext2D,
  v: View,
  s: Size,
  grips: OverlayState['grips'],
  theme: Theme,
): void {
  for (const g of grips) {
    const p = toScreen(v, s, g);
    const h = g.hot ? GRIP_HALF + 2 : GRIP_HALF;
    ctx.beginPath();
    ctx.rect(p.x - h, p.y - h, h * 2, h * 2);
    ctx.lineWidth = 1.5;
    if (g.locked) {
      ctx.strokeStyle = theme.danger;
      ctx.stroke();
    } else {
      ctx.fillStyle = g.hot ? theme.danger : theme.accent;
      ctx.fill();
      ctx.strokeStyle = theme.bg;
      ctx.stroke();
    }
  }
}

/** Paints the overlay: selection, rubber band, ghosts of a transform, snap marker, selection box. */
export function paintOverlay(
  ctx: CanvasRenderingContext2D,
  o: OverlayState,
  cache: (ids: Iterable<string>) => Prim[],
  v: View,
  s: Size,
  theme: Theme,
): void {
  strokeSet(ctx, cache(o.selected), v, s, theme.accent, 2.5, []);
  strokeSet(ctx, cache(o.locked), v, s, theme.danger, 2, [5, 4]);
  for (const sh of o.preview) {
    if (sh.kind === 'ghost') {
      const moved = cache(sh.ids).map((p) => xformPrim(p, sh.m));
      ctx.globalAlpha = 0.7;
      strokeSet(ctx, moved, v, s, theme.accent, 1.5, []);
      ctx.globalAlpha = 1;
    } else if (sh.kind === 'mark') {
      const p = toScreen(v, s, sh.p);
      ctx.strokeStyle = theme.accent;
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.moveTo(p.x - 5, p.y);
      ctx.lineTo(p.x + 5, p.y);
      ctx.moveTo(p.x, p.y - 5);
      ctx.lineTo(p.x, p.y + 5);
      ctx.stroke();
    } else {
      strokeSet(ctx, shapeToPrims(sh), v, s, theme.accent, 1.5, [6, 4]);
    }
  }
  if (o.box) {
    const a = toScreen(v, s, o.box.a);
    const b = toScreen(v, s, o.box.b);
    const x = Math.min(a.x, b.x);
    const y = Math.min(a.y, b.y);
    ctx.globalAlpha = 0.12;
    ctx.fillStyle = o.box.crossing ? theme.fg : theme.accent;
    ctx.fillRect(x, y, Math.abs(b.x - a.x), Math.abs(b.y - a.y));
    ctx.globalAlpha = 1;
    ctx.strokeStyle = theme.accent;
    ctx.lineWidth = 1;
    ctx.setLineDash(o.box.crossing ? [5, 4] : []);
    ctx.strokeRect(x + 0.5, y + 0.5, Math.abs(b.x - a.x), Math.abs(b.y - a.y));
    ctx.setLineDash([]);
  }
  paintMarks(ctx, v, s, o.marks, theme);
  paintGrips(ctx, v, s, o.grips, theme);
  if (o.snap) paintSnap(ctx, v, s, o.snap, theme.accent, theme.fg);
}
