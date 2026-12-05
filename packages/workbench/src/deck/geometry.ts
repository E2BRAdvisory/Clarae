// Geometry of the stage: the outline of the preset shapes, snapping to guides, resizing and rotating
// a (possibly rotated) frame. Pure functions, in EMU unless a name says pixels.
import { ROT_UNIT, xfrmOf, type Deck, type Shape, type Slide, type Transform } from './model';

const f = (n: number): string => (Math.round(n * 100) / 100).toString();
const poly = (pts: [number, number][]): string =>
  pts.map(([x, y], i) => `${i ? 'L' : 'M'}${f(x)} ${f(y)}`).join('') + 'Z';

/** SVG path data of a preset in a w x h box (a rectangle for a preset the editor does not draw). */
export function presetPath(geom: string | undefined, w: number, h: number): string {
  const m = Math.min(w, h);
  switch (geom) {
    case 'roundRect': {
      const r = m * (1 / 6);
      return `M${f(r)} 0H${f(w - r)}A${f(r)} ${f(r)} 0 0 1 ${f(w)} ${f(r)}V${f(h - r)}A${f(r)} ${f(r)} 0 0 1 ${f(w - r)} ${f(h)}H${f(r)}A${f(r)} ${f(r)} 0 0 1 0 ${f(h - r)}V${f(r)}A${f(r)} ${f(r)} 0 0 1 ${f(r)} 0Z`;
    }
    case 'ellipse':
      return `M0 ${f(h / 2)}A${f(w / 2)} ${f(h / 2)} 0 1 1 ${f(w)} ${f(h / 2)}A${f(w / 2)} ${f(h / 2)} 0 1 1 0 ${f(h / 2)}Z`;
    case 'triangle':
      return poly([
        [w / 2, 0],
        [w, h],
        [0, h],
      ]);
    case 'rtTriangle':
      return poly([
        [0, 0],
        [0, h],
        [w, h],
      ]);
    case 'diamond':
      return poly([
        [w / 2, 0],
        [w, h / 2],
        [w / 2, h],
        [0, h / 2],
      ]);
    case 'parallelogram':
      return poly([
        [m / 4, 0],
        [w, 0],
        [w - m / 4, h],
        [0, h],
      ]);
    case 'trapezoid':
      return poly([
        [m / 4, 0],
        [w - m / 4, 0],
        [w, h],
        [0, h],
      ]);
    case 'pentagon':
      return poly([
        [w / 2, 0],
        [w, h * 0.38],
        [w * 0.81, h],
        [w * 0.19, h],
        [0, h * 0.38],
      ]);
    case 'hexagon':
      return poly([
        [w / 4, 0],
        [w - w / 4, 0],
        [w, h / 2],
        [w - w / 4, h],
        [w / 4, h],
        [0, h / 2],
      ]);
    case 'octagon': {
      const o = m * 0.2929;
      return poly([
        [o, 0],
        [w - o, 0],
        [w, o],
        [w, h - o],
        [w - o, h],
        [o, h],
        [0, h - o],
        [0, o],
      ]);
    }
    case 'line':
    case 'straightConnector1':
      return `M0 0L${f(w)} ${f(h)}`;
    case 'rightArrow': {
      const hw = Math.min(h / 2, w);
      return poly([
        [0, h / 4],
        [w - hw, h / 4],
        [w - hw, 0],
        [w, h / 2],
        [w - hw, h],
        [w - hw, h * 0.75],
        [0, h * 0.75],
      ]);
    }
    case 'leftArrow': {
      const hw = Math.min(h / 2, w);
      return poly([
        [w, h / 4],
        [hw, h / 4],
        [hw, 0],
        [0, h / 2],
        [hw, h],
        [hw, h * 0.75],
        [w, h * 0.75],
      ]);
    }
    case 'upArrow': {
      const hh = Math.min(w / 2, h);
      return poly([
        [w / 4, h],
        [w / 4, hh],
        [0, hh],
        [w / 2, 0],
        [w, hh],
        [w * 0.75, hh],
        [w * 0.75, h],
      ]);
    }
    case 'downArrow': {
      const hh = Math.min(w / 2, h);
      return poly([
        [w / 4, 0],
        [w / 4, h - hh],
        [0, h - hh],
        [w / 2, h],
        [w, h - hh],
        [w * 0.75, h - hh],
        [w * 0.75, 0],
      ]);
    }
    case 'leftRightArrow': {
      const hw = Math.min(h / 2, w / 2);
      return poly([
        [0, h / 2],
        [hw, 0],
        [hw, h / 4],
        [w - hw, h / 4],
        [w - hw, 0],
        [w, h / 2],
        [w - hw, h],
        [w - hw, h * 0.75],
        [hw, h * 0.75],
        [hw, h],
      ]);
    }
    case 'chevron': {
      const o = m / 2;
      return poly([
        [0, 0],
        [w - o, 0],
        [w, h / 2],
        [w - o, h],
        [0, h],
        [o, h / 2],
      ]);
    }
    case 'homePlate': {
      const o = m / 2;
      return poly([
        [0, 0],
        [w - o, 0],
        [w, h / 2],
        [w - o, h],
        [0, h],
      ]);
    }
    case 'plus': {
      const a = m / 4;
      const xa = (w - 2 * a) / 2;
      const ya = (h - 2 * a) / 2;
      return poly([
        [xa, 0],
        [xa + 2 * a, 0],
        [xa + 2 * a, ya],
        [w, ya],
        [w, ya + 2 * a],
        [xa + 2 * a, ya + 2 * a],
        [xa + 2 * a, h],
        [xa, h],
        [xa, ya + 2 * a],
        [0, ya + 2 * a],
        [0, ya],
        [xa, ya],
      ]);
    }
    case 'star5': {
      const pts: [number, number][] = [];
      for (let i = 0; i < 10; i++) {
        const r = i % 2 === 0 ? 1 : 0.382;
        const a = (-90 + i * 36) * (Math.PI / 180);
        pts.push([w / 2 + (w / 2) * r * Math.cos(a), h / 2 + (h / 2) * r * Math.sin(a)]);
      }
      return poly(pts);
    }
    default:
      return `M0 0H${f(w)}V${f(h)}H0Z`;
  }
}

// ---- guides -------------------------------------------------------------------------------------

export interface Guide {
  axis: 'x' | 'y';
  /** Position in EMU along the axis. */
  pos: number;
}

export interface Targets {
  xs: number[];
  ys: number[];
}

/** The edges and centers the moving shapes snap to: the slide's, and every other shape's. */
export function snapTargets(deck: Deck, slide: Slide, exclude: readonly number[]): Targets {
  const xs = [0, deck.slideW / 2, deck.slideW];
  const ys = [0, deck.slideH / 2, deck.slideH];
  for (const s of slide.shapes) {
    if (exclude.includes(s.id) || s.hidden) continue;
    const t = xfrmOf(s);
    if (!t) continue;
    xs.push(t.x, t.x + t.cx / 2, t.x + t.cx);
    ys.push(t.y, t.y + t.cy / 2, t.y + t.cy);
  }
  return { xs, ys };
}

function snapAxis(start: number, size: number, d: number, targets: number[], tol: number) {
  let best: { delta: number; pos: number } | undefined;
  for (const e of [start + d, start + d + size / 2, start + d + size]) {
    for (const t of targets) {
      const delta = t - e;
      if (Math.abs(delta) <= tol && (!best || Math.abs(delta) < Math.abs(best.delta)))
        best = { delta, pos: t };
    }
  }
  return best;
}

/**
 * Moves a frame by (dx, dy) and pulls it to the closest guide within `tol` on each axis (left,
 * center or right edge against every target; same for the top, middle and bottom).
 */
export function snapMove(
  frame: Pick<Transform, 'x' | 'y' | 'cx' | 'cy'>,
  dx: number,
  dy: number,
  targets: Targets,
  tol: number,
): { dx: number; dy: number; guides: Guide[] } {
  const sx = snapAxis(frame.x, frame.cx, dx, targets.xs, tol);
  const sy = snapAxis(frame.y, frame.cy, dy, targets.ys, tol);
  const guides: Guide[] = [];
  if (sx) guides.push({ axis: 'x', pos: sx.pos });
  if (sy) guides.push({ axis: 'y', pos: sy.pos });
  return { dx: dx + (sx?.delta ?? 0), dy: dy + (sy?.delta ?? 0), guides };
}

// ---- resize and rotate --------------------------------------------------------------------------

export type Handle = 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w' | 'nw';
export const HANDLES: readonly Handle[] = ['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w'];

export const SIGN: Record<Handle, [number, number]> = {
  n: [0, -1],
  ne: [1, -1],
  e: [1, 0],
  se: [1, 1],
  s: [0, 1],
  sw: [-1, 1],
  w: [-1, 0],
  nw: [-1, -1],
};

const rad = (rot: number | undefined): number => (((rot ?? 0) / ROT_UNIT) * Math.PI) / 180;

/**
 * Resizes a frame by dragging a handle by (dx, dy) in slide space. The drag is taken in the frame's
 * own axes, so a rotated shape grows along its sides, and the opposite edge stays where it was on the
 * slide. `keepRatio` is for the corners (a picture, or Shift).
 */
export function resizeFrame(
  t: Transform,
  handle: Handle,
  dx: number,
  dy: number,
  opts: { keepRatio?: boolean; min?: number } = {},
): Transform {
  const min = opts.min ?? 12700;
  const [sx, sy] = SIGN[handle];
  const a = rad(t.rot);
  const cos = Math.cos(a);
  const sin = Math.sin(a);
  const ldx = dx * cos + dy * sin;
  const ldy = -dx * sin + dy * cos;
  let w = sx ? Math.max(min, t.cx + sx * ldx) : t.cx;
  let h = sy ? Math.max(min, t.cy + sy * ldy) : t.cy;
  if (opts.keepRatio && sx && sy && t.cx > 0 && t.cy > 0) {
    const k = Math.max(w / t.cx, h / t.cy);
    w = Math.max(min, t.cx * k);
    h = Math.max(min, t.cy * k);
  }
  const lx = (sx * (w - t.cx)) / 2;
  const ly = (sy * (h - t.cy)) / 2;
  const ccx = t.x + t.cx / 2 + lx * cos - ly * sin;
  const ccy = t.y + t.cy / 2 + lx * sin + ly * cos;
  return {
    ...t,
    x: Math.round(ccx - w / 2),
    y: Math.round(ccy - h / 2),
    cx: Math.round(w),
    cy: Math.round(h),
  };
}

/** The rotation (60000ths of a degree, 0 to 360) of a frame whose handle is at (px, py), snapped to 15 degrees with Shift. */
export function rotationAt(t: Transform, px: number, py: number, snap: boolean): number {
  const cx = t.x + t.cx / 2;
  const cy = t.y + t.cy / 2;
  let deg = (Math.atan2(py - cy, px - cx) * 180) / Math.PI + 90;
  if (snap) deg = Math.round(deg / 15) * 15;
  deg = ((deg % 360) + 360) % 360;
  return Math.round(deg * ROT_UNIT);
}

/** The selection's frames moved by (dx, dy); a shape with no frame of its own gets the inherited one. */
export function moveShape(s: Shape, dx: number, dy: number): Shape {
  const t = xfrmOf(s);
  if (!t) return s;
  return { ...s, xfrm: { ...t, x: Math.round(t.x + dx), y: Math.round(t.y + dy) } };
}
