import { describe, expect, it } from 'vitest';
import {
  applyAffine,
  fitBox,
  formatNum,
  gridStep,
  niceStep,
  orthoPoint,
  polarPoint,
  POLAR_STEPS,
  panBy,
  rotationAbout,
  scaleAbout,
  styleColor,
  toScreen,
  toWorld,
  visibleBox,
  xformPrim,
  zoomAt,
  type Prim,
  type Theme,
} from './geometry';

const size = { w: 800, h: 600 };
const theme: Theme = { bg: 'b', fg: 'FG', grid: 'g', accent: 'a', danger: 'd', muted: 'm' };

describe('view transform', () => {
  it('flips y and round-trips', () => {
    const v = { cx: 10, cy: 20, ppu: 4 };
    const s = toScreen(v, size, { x: 12, y: 21 });
    expect(s).toEqual({ x: 408, y: 296 });
    const w = toWorld(v, size, s.x, s.y);
    expect(w.x).toBeCloseTo(12);
    expect(w.y).toBeCloseTo(21);
  });

  it('shows a window of the drawing', () => {
    const b = visibleBox({ cx: 0, cy: 0, ppu: 2 }, size);
    expect(b).toEqual({ minX: -200, minY: -150, maxX: 200, maxY: 150 });
  });

  it('pans with the pointer', () => {
    const v = panBy({ cx: 0, cy: 0, ppu: 2 }, 20, 10);
    expect(v).toEqual({ cx: -10, cy: 5, ppu: 2 });
  });

  it('zooms keeping the point under the cursor', () => {
    const v = { cx: 3, cy: -2, ppu: 5 };
    const before = toWorld(v, size, 123, 456);
    const z = zoomAt(v, size, 123, 456, 1.7);
    expect(z.ppu).toBeCloseTo(8.5);
    const after = toWorld(z, size, 123, 456);
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
  });

  it('fits extents with a margin, and survives an empty or flat box', () => {
    const v = fitBox({ valid: true, minX: 0, minY: 0, maxX: 100, maxY: 50 }, size);
    expect(v.cx).toBe(50);
    expect(v.cy).toBe(25);
    const b = visibleBox(v, size);
    expect(b.maxX - b.minX).toBeGreaterThan(100);
    expect(fitBox({ valid: false, minX: 0, minY: 0, maxX: 0, maxY: 0 }, size)).toEqual({
      cx: 0,
      cy: 0,
      ppu: 1,
    });
    const flat = fitBox({ valid: true, minX: 0, minY: 5, maxX: 100, maxY: 5 }, size);
    expect(flat.ppu).toBeGreaterThan(0);
    expect(Number.isFinite(flat.ppu)).toBe(true);
  });
});

describe('grid', () => {
  it('picks 1, 2 or 5 times a power of ten', () => {
    expect(niceStep(0.13)).toBe(0.2);
    expect(niceStep(3)).toBe(5);
    expect(niceStep(7)).toBe(10);
    expect(niceStep(10)).toBe(10);
    expect(niceStep(0)).toBe(1);
  });
  it('keeps the dots apart on screen', () => {
    for (const ppu of [0.01, 0.5, 3, 250])
      expect(gridStep(ppu) * ppu).toBeGreaterThanOrEqual(14 - 1e-9);
  });
});

describe('ortho and formatting', () => {
  it('constrains to the nearer axis', () => {
    expect(orthoPoint({ x: 0, y: 0 }, { x: 10, y: 3 })).toEqual({ x: 10, y: 0 });
    expect(orthoPoint({ x: 1, y: 1 }, { x: 2, y: 9 })).toEqual({ x: 1, y: 9 });
  });
  it('trims numbers', () => {
    expect(formatNum(1.50004)).toBe('1.5');
    expect(formatNum(3)).toBe('3');
    expect(formatNum(NaN)).toBe('-');
  });
});

describe('similarity transforms of primitives', () => {
  const prim = (kind: string, pts: number[]): Prim => ({ id: 'a', hash: 1, kind, pts, style: 0 });

  it('rotates a point about a base', () => {
    const p = applyAffine(rotationAbout(90, { x: 1, y: 1 }), { x: 2, y: 1 });
    expect(p.x).toBeCloseTo(1);
    expect(p.y).toBeCloseTo(2);
  });

  it('moves a line and scales a circle about its base', () => {
    const l = xformPrim(prim('line', [0, 0, 1, 1]), { a: 1, b: 0, c: 0, d: 1, e: 5, f: 6 });
    expect(l.pts).toEqual([5, 6, 6, 7]);
    const c = xformPrim(prim('circle', [2, 2, 1]), scaleAbout(3, { x: 0, y: 0 }));
    expect(c.pts).toEqual([6, 6, 3]);
  });

  it('turns arcs and texts with the rotation', () => {
    const a = xformPrim(prim('arc', [0, 0, 1, 0, 1]), rotationAbout(90, { x: 0, y: 0 }));
    expect(a.pts[3]).toBeCloseTo(Math.PI / 2);
    expect(a.pts[4]).toBeCloseTo(1 + Math.PI / 2);
    const t = xformPrim(prim('text', [0, 0, 2, 0, 1, 0, 0]), scaleAbout(2, { x: 0, y: 0 }));
    expect(t.pts[2]).toBe(4);
  });
});

describe('colors', () => {
  it('shows color 7 in the theme foreground and the rest as RGB', () => {
    expect(styleColor({ color: 0xffffff, aci: 7, weight: 0 }, theme)).toBe('FG');
    expect(styleColor({ color: 0xff0000, aci: 1, weight: 0 }, theme)).toBe('#ff0000');
    expect(styleColor({ color: 0x0000ff, aci: 0, weight: 0 }, theme)).toBe('#0000ff');
    expect(styleColor(undefined, theme)).toBe('FG');
  });
});

describe('polar tracking', () => {
  it('puts a point on the nearest ray of the increment when it is close to one', () => {
    const p = polarPoint({ x: 0, y: 0 }, { x: 10, y: 0.5 }, 45);
    expect(p.y).toBeCloseTo(0);
    expect(p.x).toBeCloseTo(Math.hypot(10, 0.5));
    const q = polarPoint({ x: 0, y: 0 }, { x: 10, y: 9 }, 45);
    expect(q.x).toBeCloseTo(q.y);
  });
  it('leaves a point away from every ray alone', () => {
    const p = { x: 10, y: 3 };
    expect(polarPoint({ x: 0, y: 0 }, p, 45)).toBe(p);
    expect(polarPoint({ x: 1, y: 1 }, { x: 1, y: 1 }, 45)).toEqual({ x: 1, y: 1 });
  });
  it('offers 15, 30, 45 and 90 degrees', () => {
    expect([...POLAR_STEPS]).toEqual([15, 30, 45, 90]);
  });
});

describe('xformPrim by a reflection', () => {
  it('reflects an arc across the x axis: the sweep runs the other way', () => {
    const m = { a: 1, b: 0, c: 0, d: -1, e: 0, f: 0 };
    const arc = { id: '', hash: 0, kind: 'arc', pts: [0, 0, 1, 0.5, 1.5], style: 0 } as Prim;
    const r = xformPrim(arc, m);
    expect(r.pts[3]).toBeCloseTo(-1.5);
    expect(r.pts[4]).toBeCloseTo(-0.5);
  });
});
