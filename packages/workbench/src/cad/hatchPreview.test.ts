import { describe, expect, it } from 'vitest';
import { MAX_GAP_PX, MIN_GAP_PX, patternDraw, previewGap } from './hatchPreview';

const SIZE = 40;
const lengthOf = (s: [number, number, number, number]): number =>
  Math.hypot(s[2] - s[0], s[3] - s[1]);

describe('patternDraw', () => {
  it('draws a solid pattern as a fill', () => {
    expect(patternDraw('SOLID', 1, 0, SIZE)).toEqual({ solid: true, segments: [], dots: [] });
  });
  it('spaces the horizontal lines by the preview gap', () => {
    const gap = previewGap(1);
    const d = patternDraw('HORIZONTAL', 1, 0, SIZE);
    expect(d.segments.length).toBeGreaterThan(SIZE / gap - 2);
    for (const s of d.segments) {
      expect(s[1]).toBeCloseTo(s[3]);
      expect(lengthOf(s)).toBeCloseTo(SIZE);
    }
    const ys = d.segments.map((s) => s[1]).sort((a, b) => a - b);
    expect(ys[1]! - ys[0]!).toBeCloseTo(gap);
  });
  it('keeps every segment inside the square, whatever the angle', () => {
    for (const name of ['LINES45', 'LINES135', 'CROSS', 'CROSS45', 'ANSI31', 'BRICKS', 'VERTICAL'])
      for (const angle of [0, 17, 90, 200])
        for (const s of patternDraw(name, 2, angle, SIZE).segments)
          for (const v of s) {
            expect(v).toBeGreaterThanOrEqual(-1e-6);
            expect(v).toBeLessThanOrEqual(SIZE + 1e-6);
          }
  });
  it('turns the lines by the angle of the hatch', () => {
    const d = patternDraw('HORIZONTAL', 1, 90, SIZE);
    for (const s of d.segments) expect(s[0]).toBeCloseTo(s[2]);
    const flat = patternDraw('LINES45', 1, 0, SIZE).segments[0]!;
    const dx = flat[2] - flat[0];
    const dy = flat[3] - flat[1];
    expect(Math.atan2(dy, dx)).toBeCloseTo(Math.PI / 4);
  });
  it('makes a cross of two families, and dots of a grid', () => {
    const cross = patternDraw('CROSS', 1, 0, SIZE).segments;
    expect(cross.some((s) => s[0] === s[2])).toBe(true);
    expect(cross.some((s) => s[1] === s[3])).toBe(true);
    const dots = patternDraw('DOTS', 1, 0, SIZE);
    expect(dots.segments).toEqual([]);
    expect(dots.dots.length).toBeGreaterThan(10);
    for (const [x, y] of dots.dots) {
      expect(x).toBeGreaterThanOrEqual(0);
      expect(y).toBeLessThanOrEqual(SIZE);
    }
  });
  it('draws the courses and the joints of bricks', () => {
    const d = patternDraw('BRICKS', 1, 0, SIZE);
    expect(d.segments.some((s) => s[1] === s[3])).toBe(true);
    expect(d.segments.some((s) => Math.abs(s[0] - s[2]) < 1e-6)).toBe(true);
  });
  it('draws an unknown pattern as lines, so the gallery is never empty', () => {
    expect(patternDraw('MYSTERY', 1, 0, SIZE).segments.length).toBeGreaterThan(0);
  });
  it('keeps the gap legible at any scale and survives a bad one', () => {
    expect(previewGap(0.001)).toBe(MIN_GAP_PX);
    expect(previewGap(1000)).toBe(MAX_GAP_PX);
    expect(previewGap(NaN)).toBeGreaterThanOrEqual(MIN_GAP_PX);
    expect(() => patternDraw('LINES45', -3, NaN, SIZE)).not.toThrow();
  });
});
