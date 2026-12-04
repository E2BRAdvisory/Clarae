import { describe, expect, it } from 'vitest';
import { presetPath, resizeFrame, rotationAt, snapMove } from './geometry';
import { ROT_UNIT } from './model';

describe('presetPath', () => {
  it('draws every preset the editor offers, and a rectangle for the others', () => {
    for (const g of [
      'rect',
      'roundRect',
      'ellipse',
      'triangle',
      'diamond',
      'hexagon',
      'rightArrow',
      'chevron',
      'star5',
      'line',
      'plus',
      'octagon',
    ])
      expect(presetPath(g, 100, 50)).toMatch(/^M/);
    expect(presetPath('somethingElse', 10, 10)).toBe('M0 0H10V10H0Z');
    expect(presetPath('triangle', 100, 50)).toBe('M50 0L100 50L0 50Z');
  });
});

describe('snapMove', () => {
  const targets = { xs: [0, 500, 1000], ys: [0, 300, 600] };
  it('pulls the left, center or right edge to a guide within the tolerance', () => {
    const r = snapMove({ x: 100, y: 100, cx: 200, cy: 100 }, 395, 0, targets, 10);
    // center would be 100+395+100 = 595... left edge 495 is 5 from 500
    expect(r.dx).toBe(400);
    expect(r.guides).toContainEqual({ axis: 'x', pos: 500 });
    expect(r.dy).toBe(0);
  });
  it('does not move what is out of reach, and guides each axis on its own', () => {
    const r = snapMove({ x: 100, y: 100, cx: 200, cy: 100 }, 40, 193, targets, 5);
    expect(r.dx).toBe(40);
    expect(r.guides.some((g) => g.axis === 'x')).toBe(false);
    // middle: 100+193+50 = 343 is 43 from 300: no; bottom 393: no
    expect(r.dy).toBe(193);
    const s = snapMove({ x: 0, y: 0, cx: 100, cy: 100 }, 0, 249, targets, 5); // middle 299 -> 300
    expect(s.dy).toBe(250);
    expect(s.guides).toEqual([
      { axis: 'x', pos: 0 },
      { axis: 'y', pos: 300 },
    ]);
  });
});

describe('resizeFrame', () => {
  it('grows from the south-east corner keeping the north-west one', () => {
    const f = resizeFrame({ x: 100, y: 100, cx: 400, cy: 200 }, 'se', 50, 30, { min: 1 });
    expect(f).toMatchObject({ x: 100, y: 100, cx: 450, cy: 230 });
  });
  it('keeps the opposite edge when dragging a west handle, and a minimum size', () => {
    const f = resizeFrame({ x: 100, y: 100, cx: 400, cy: 200 }, 'w', -100, 0, { min: 1 });
    expect(f).toMatchObject({ x: 0, cx: 500 });
    const g = resizeFrame({ x: 100, y: 100, cx: 400, cy: 200 }, 'w', 100000, 0, { min: 50 });
    expect(g.cx).toBe(50);
    expect(g.x + g.cx).toBe(500);
  });
  it('keeps the ratio from a corner', () => {
    const f = resizeFrame({ x: 0, y: 0, cx: 400, cy: 200 }, 'se', 200, 0, {
      keepRatio: true,
      min: 1,
    });
    expect(f.cx / f.cy).toBeCloseTo(2);
  });
  it('resizes along the sides of a rotated shape and pins the opposite corner on the slide', () => {
    const t = { x: 1000, y: 1000, cx: 400, cy: 200, rot: 90 * ROT_UNIT };
    // Turned a quarter, the shape's east is the slide's south: dragging down widens it.
    const f = resizeFrame(t, 'e', 0, 100, { min: 1 });
    expect(f.cx).toBe(500);
    expect(f.cy).toBe(200);
    // the west edge (the slide's north edge of the turned shape) did not move: center moved 50 along "down"
    const cx0 = t.x + t.cx / 2;
    const cy0 = t.y + t.cy / 2;
    expect(f.x + f.cx / 2).toBeCloseTo(cx0);
    expect(f.y + f.cy / 2).toBeCloseTo(cy0 + 50);
  });
});

describe('rotationAt', () => {
  const t = { x: 0, y: 0, cx: 200, cy: 200 };
  it('is 0 with the pointer above the center, 90 to its right', () => {
    expect(rotationAt(t, 100, -500, false)).toBe(0);
    expect(rotationAt(t, 900, 100, false)).toBe(90 * ROT_UNIT);
  });
  it('snaps to 15 degrees with Shift and stays in 0..360', () => {
    expect(rotationAt(t, 900, 150, true) % (15 * ROT_UNIT)).toBe(0);
    const left = rotationAt(t, -500, 100, false);
    expect(left).toBe(270 * ROT_UNIT);
  });
});
