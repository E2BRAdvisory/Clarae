// The pattern previews of the hatch panel (ADR-0078, M45): each pattern of Info.hatchPatterns drawn as segments in
// a square, so the panel paints them on a small canvas with the scale and the angle that are set. Pure geometry,
// tested without a canvas. The engine has the real patterns (hatchlib.go); these only look like them.

/** A segment in the square [0, size]: x1, y1, x2, y2. */
export type Segment = [number, number, number, number];

export interface PatternDraw {
  /** The pattern is a solid fill: the whole square. */
  solid: boolean;
  segments: Segment[];
  /** The marks of a dotted pattern. */
  dots: [number, number][];
}

interface Family {
  /** Direction of the lines, degrees counter-clockwise from the X axis. */
  angle: number;
  /** The distance between the lines, in the unit of the pattern. */
  gap: number;
}

/** The line families of each pattern of the library (the unit of spacing is the scale). */
const FAMILIES: Record<string, Family[]> = {
  LINES45: [{ angle: 45, gap: 1 }],
  LINES135: [{ angle: 135, gap: 1 }],
  HORIZONTAL: [{ angle: 0, gap: 1 }],
  VERTICAL: [{ angle: 90, gap: 1 }],
  CROSS: [
    { angle: 0, gap: 1 },
    { angle: 90, gap: 1 },
  ],
  CROSS45: [
    { angle: 45, gap: 1 },
    { angle: 135, gap: 1 },
  ],
  ANSI31: [{ angle: 45, gap: 1 }],
};

/** The smallest and the largest gap between lines in a preview, in pixels: it stays legible at any scale. */
export const MIN_GAP_PX = 3;
export const MAX_GAP_PX = 14;
/** Pixels of spacing in a preview for a scale of 1. */
export const BASE_GAP_PX = 6;

const rad = (d: number): number => (d * Math.PI) / 180;

/** The part of the line {p: p . n = d} (direction u) inside [0, size]^2, or null. */
function clipLine(
  u: { x: number; y: number },
  n: { x: number; y: number },
  d: number,
  size: number,
): Segment | null {
  // a point of the line, then the parameter range that stays inside the square (Liang-Barsky)
  const p0 = { x: n.x * d, y: n.y * d };
  let t0 = -Infinity;
  let t1 = Infinity;
  for (const [pc, uc] of [
    [p0.x, u.x],
    [p0.y, u.y],
  ] as const) {
    if (Math.abs(uc) < 1e-9) {
      if (pc < 0 || pc > size) return null;
      continue;
    }
    const a = (0 - pc) / uc;
    const b = (size - pc) / uc;
    t0 = Math.max(t0, Math.min(a, b));
    t1 = Math.min(t1, Math.max(a, b));
  }
  if (!(t1 - t0 > 1e-9)) return null;
  return [p0.x + u.x * t0, p0.y + u.y * t0, p0.x + u.x * t1, p0.y + u.y * t1];
}

/** The lines of one family across the square: every line whose offset falls inside it. */
function familyLines(f: Family, turn: number, gap: number, size: number): Segment[] {
  const th = rad(f.angle + turn);
  const u = { x: Math.cos(th), y: Math.sin(th) };
  const n = { x: -Math.sin(th), y: Math.cos(th) };
  // the offsets of the four corners along the normal bound the lines that cross the square
  const ds = [0, size].flatMap((x) => [0, size].map((y) => x * n.x + y * n.y));
  const lo = Math.ceil(Math.min(...ds) / gap);
  const hi = Math.floor(Math.max(...ds) / gap);
  const out: Segment[] = [];
  for (let k = lo; k <= hi; k++) {
    const s = clipLine(u, n, k * gap, size);
    if (s) out.push(s);
  }
  return out;
}

/** The preview gap in pixels for a scale: proportional, kept within what can be seen. */
export const previewGap = (scale: number): number =>
  Math.min(
    MAX_GAP_PX,
    Math.max(MIN_GAP_PX, BASE_GAP_PX * (Number.isFinite(scale) && scale > 0 ? scale : 1)),
  );

/**
 * What to draw for a pattern in a square of `size` pixels: the segments (or the dots, or the fill), with the
 * lines of the pattern turned by `angle` degrees and spaced by the scale. An unknown pattern (a file brings its
 * own) is drawn as plain lines at 45 degrees, so the gallery is never empty.
 */
export function patternDraw(name: string, scale: number, angle: number, size: number): PatternDraw {
  const gap = previewGap(scale);
  const turn = Number.isFinite(angle) ? angle : 0;
  const key = name.toUpperCase();
  if (key === 'SOLID') return { solid: true, segments: [], dots: [] };
  if (key === 'DOTS') {
    const dots: [number, number][] = [];
    const th = rad(turn);
    const c = size / 2;
    const reach = Math.ceil((size * Math.SQRT2) / gap);
    for (let i = -reach; i <= reach; i++)
      for (let j = -reach; j <= reach; j++) {
        const x = i * gap;
        const y = j * gap;
        const px = c + x * Math.cos(th) - y * Math.sin(th);
        const py = c + x * Math.sin(th) + y * Math.cos(th);
        if (px >= 0 && px <= size && py >= 0 && py <= size) dots.push([px, py]);
      }
    return { solid: false, segments: [], dots };
  }
  if (key === 'BRICKS') {
    // courses of horizontal lines, with the joints staggered by half a brick from one course to the next
    const th = rad(turn);
    const u = { x: Math.cos(th), y: Math.sin(th) };
    const n = { x: -Math.sin(th), y: Math.cos(th) };
    const courses = familyLines({ angle: 0, gap: 1 }, turn, gap, size);
    const segments = [...courses];
    const brick = gap * 2;
    const ds = [0, size].flatMap((x) => [0, size].map((y) => x * n.x + y * n.y));
    const lo = Math.ceil(Math.min(...ds) / gap);
    const hi = Math.floor(Math.max(...ds) / gap);
    for (let k = lo; k < hi; k++) {
      // a joint between course k and k + 1, along the direction of the courses every `brick`
      const shift = k % 2 === 0 ? 0 : gap;
      const along = [0, size].flatMap((x) => [0, size].map((y) => x * u.x + y * u.y));
      for (
        let s = Math.ceil((Math.min(...along) - shift) / brick);
        s * brick + shift <= Math.max(...along);
        s++
      ) {
        const a = s * brick + shift;
        const j: Segment = [
          u.x * a + n.x * k * gap,
          u.y * a + n.y * k * gap,
          u.x * a + n.x * (k + 1) * gap,
          u.y * a + n.y * (k + 1) * gap,
        ];
        if (inside(j, size)) segments.push(j);
      }
    }
    return { solid: false, segments, dots: [] };
  }
  const families = FAMILIES[key] ?? FAMILIES.LINES45 ?? [];
  return {
    solid: false,
    segments: families.flatMap((f) => familyLines(f, turn, gap * f.gap, size)),
    dots: [],
  };
}

/** Whether both ends of a segment are in the square (a joint of the bricks that falls outside is dropped). */
function inside(s: Segment, size: number): boolean {
  const ok = (v: number): boolean => v >= -1e-6 && v <= size + 1e-6;
  return s.every(ok);
}
