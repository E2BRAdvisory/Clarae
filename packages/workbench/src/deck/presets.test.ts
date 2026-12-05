import { describe, expect, it } from 'vitest';
import { GENERATED_PRESETS, SHAPE_CATEGORIES, hasPreset, presetGeometry } from './presets';

const SIZES: [number, number][] = [
  [300, 200],
  [100, 400],
  [400, 100],
  [1, 1],
];

describe('presetGeometry', () => {
  it('draws every defined preset into finite path data at any size', () => {
    for (const name of GENERATED_PRESETS) {
      for (const [w, h] of SIZES) {
        const g = presetGeometry(name, w, h);
        expect(g, name).not.toBeNull();
        expect(g!.paths.length, name).toBeGreaterThan(0);
        for (const p of g!.paths) {
          expect(p.d, name).toMatch(/^M/);
          expect(p.d, name).not.toMatch(/NaN|Infinity|undefined/);
        }
        for (const hd of g!.handles) {
          expect(Number.isFinite(hd.x) && Number.isFinite(hd.y), name).toBe(true);
        }
      }
    }
  });

  it('offers only presets that are defined', () => {
    for (const c of SHAPE_CATEGORIES) for (const s of c.shapes) expect(hasPreset(s), s).toBe(true);
    expect(SHAPE_CATEGORIES.flatMap((c) => c.shapes).length).toBeGreaterThanOrEqual(40);
  });

  it('knows nothing about a preset it does not define', () => {
    expect(presetGeometry('cloud', 100, 100)).toBeNull();
    expect(presetGeometry(undefined, 100, 100)).toBeNull();
  });

  it('draws a rounded rectangle with the radius of its adjust value', () => {
    const d = presetGeometry('roundRect', 120, 60)!.paths[0]!.d;
    // 16667/100000 of the short side = 10
    expect(d.startsWith('M0 10A10 10 0 0 1 10 0')).toBe(true);
    const wide = presetGeometry('roundRect', 120, 60, [{ name: 'adj', val: 50000 }])!.paths[0]!.d;
    expect(wide.startsWith('M0 30A30 30 0 0 1 30 0')).toBe(true);
  });

  it('turns a drag of the handle into the adjust value, and back', () => {
    const g = presetGeometry('roundRect', 200, 100)!;
    const h = g.handles[0]!;
    expect(h.x).toBeCloseTo(16.667, 1);
    expect(h.set(h.x, 0)).toEqual({ adj: 16667 });
    expect(h.set(25, 0)).toEqual({ adj: 25000 });
    expect(h.set(-40, 0)).toEqual({ adj: 0 });
    expect(h.set(900, 0)).toEqual({ adj: 50000 });
  });

  it('moves the tip of a callout in both directions', () => {
    const g = presetGeometry('wedgeRectCallout', 200, 100)!;
    const tip = g.handles[0]!;
    expect(tip.x).toBeCloseTo(100 - 0.20833 * 200, 1);
    expect(tip.y).toBeCloseTo(50 + 0.625 * 100, 1);
    expect(tip.set(200, 50)).toEqual({ adj1: 50000, adj2: 0 });
  });

  it('draws the sweep of a pie by its angles', () => {
    const d = presetGeometry('pie', 100, 100)!.paths[0]!.d;
    expect(d).toMatch(/^M100 50A50 50 0 [01] 1 50 0L50 50Z$/);
    const half = presetGeometry('pie', 100, 100, [
      { name: 'adj1', val: 0 },
      { name: 'adj2', val: 10800000 },
    ])!.paths[0]!.d;
    expect(half).toMatch(/^M100 50A50 50 0 [01] 1 0 50L50 50Z$/);
  });

  it('scales a path that has a coordinate space of its own', () => {
    const d = presetGeometry('lightningBolt', 216, 216)!.paths[0]!.d;
    expect(d.startsWith('M84.72 0L128.6 60.8')).toBe(true);
  });

  it('keeps the stars inside the box', () => {
    const d = presetGeometry('star5', 100, 80)!.paths[0]!.d;
    const nums = (d.match(/-?\d+(\.\d+)?/g) ?? []).map(Number);
    expect(Math.min(...nums)).toBeGreaterThanOrEqual(0);
    expect(Math.max(...nums)).toBeLessThanOrEqual(100);
  });
});
