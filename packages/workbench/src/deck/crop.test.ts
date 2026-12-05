import { describe, expect, it } from 'vitest';
import { cropByHandle, isNoCrop, NO_CROP } from './crop';
import type { Transform } from './model';

const frame: Transform = { x: 1000, y: 2000, cx: 400000, cy: 200000 };

describe('cropping by a handle', () => {
  it('cuts the left side and moves the frame so the picture that stays does not move', () => {
    const r = cropByHandle(frame, NO_CROP, 'w', 100000, 0);
    expect(r.crop).toEqual({ l: 25000, t: 0, r: 0, b: 0 });
    expect(r.xfrm).toMatchObject({ x: 101000, y: 2000, cx: 300000, cy: 200000 });
  });

  it('cuts the bottom right corner on both axes', () => {
    const r = cropByHandle(frame, NO_CROP, 'se', -200000, -50000);
    expect(r.crop).toEqual({ l: 0, t: 0, r: 50000, b: 25000 });
    expect(r.xfrm).toMatchObject({ x: 1000, y: 2000, cx: 200000, cy: 150000 });
  });

  it('gives back what was cut, and no more than that', () => {
    const cut = { l: 25000, t: 0, r: 0, b: 0 };
    const cropped: Transform = { ...frame, x: 101000, cx: 300000 };
    const back = cropByHandle(cropped, cut, 'w', -50000, 0);
    expect(back.crop.l).toBeLessThan(25000);
    expect(back.crop.l).toBeGreaterThan(0);
    const all = cropByHandle(cropped, cut, 'w', -9_000_000, 0);
    expect(all.crop).toEqual(NO_CROP);
    expect(all.xfrm).toMatchObject({ x: 1000, cx: 400000 });
  });

  it('leaves part of the picture visible', () => {
    const r = cropByHandle(frame, NO_CROP, 'e', -9_000_000, 0);
    expect(r.xfrm.cx).toBeGreaterThan(0);
    expect(r.crop.r).toBeLessThanOrEqual(98000);
  });

  it('cuts a flipped picture on the side that shows at the handle', () => {
    const r = cropByHandle({ ...frame, flipH: true }, NO_CROP, 'w', 100000, 0);
    expect(r.crop).toEqual({ l: 0, t: 0, r: 25000, b: 0 });
    expect(r.xfrm.cx).toBe(300000);
  });

  it('follows the sides of a rotated picture', () => {
    // a quarter turn: a drag along the slide's y axis is along the picture's x axis
    const turned: Transform = { ...frame, rot: 90 * 60000 };
    const r = cropByHandle(turned, NO_CROP, 'e', 0, -100000);
    expect(r.crop.r).toBe(25000);
    expect(r.xfrm.cx).toBe(300000);
  });

  it('knows an empty crop', () => {
    expect(isNoCrop(NO_CROP)).toBe(true);
    expect(isNoCrop({ ...NO_CROP, b: 1 })).toBe(false);
  });
});
