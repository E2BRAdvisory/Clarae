import { describe, expect, it } from 'vitest';
import { gripAt, gripPreview, type GripSet } from './grips';

const line: GripSet = {
  id: 'L',
  type: 'LINE',
  editable: true,
  grips: [
    { index: 0, kind: 'endpoint', x: 0, y: 0 },
    { index: 1, kind: 'endpoint', x: 10, y: 0 },
    { index: 2, kind: 'midpoint', x: 5, y: 0 },
  ],
};
const circle: GripSet = {
  id: 'C',
  type: 'CIRCLE',
  editable: true,
  grips: [
    { index: 0, kind: 'center', x: 0, y: 0 },
    { index: 1, kind: 'quadrant', x: 2, y: 0 },
  ],
};

describe('gripAt', () => {
  it('finds the nearest editable grip within the aperture', () => {
    expect(gripAt([line], { x: 9.8, y: 0.1 }, 0.5)).toMatchObject({ id: 'L', index: 1 });
    expect(gripAt([line], { x: 50, y: 50 }, 0.5)).toBeNull();
  });
  it('ignores the grips of an object that cannot be edited', () => {
    expect(gripAt([{ ...line, editable: false }], { x: 0, y: 0 }, 1)).toBeNull();
  });
});

describe('gripPreview', () => {
  it('moves a line by its end: a line from the other end to the pointer', () => {
    const g = gripAt([line], { x: 10, y: 0 }, 1)!;
    expect(gripPreview(line, g, { x: 12, y: 3 })).toEqual([
      { kind: 'line', a: line.grips[0], b: { x: 12, y: 3 } },
    ]);
  });
  it('shows the object moved for the middle of a line and for a center', () => {
    const mid = gripAt([line], { x: 5, y: 0 }, 0.1)!;
    expect(gripPreview(line, mid, { x: 6, y: 1 })[0]).toMatchObject({ kind: 'ghost', ids: ['L'] });
    const c = gripAt([circle], { x: 0, y: 0 }, 0.1)!;
    expect(gripPreview(circle, c, { x: 1, y: 1 })[0]).toMatchObject({ kind: 'ghost', ids: ['C'] });
  });
  it('a quadrant of a circle shows its new radius', () => {
    const q = gripAt([circle], { x: 2, y: 0 }, 0.1)!;
    expect(gripPreview(circle, q, { x: 0, y: 5 })[0]).toEqual({
      kind: 'circle',
      c: circle.grips[0],
      r: 5,
    });
  });
  it('is only the mark when the set is not known', () => {
    const g = gripAt([line], { x: 0, y: 0 }, 1)!;
    expect(gripPreview(undefined, g, { x: 1, y: 1 })).toEqual([
      { kind: 'mark', p: { x: 1, y: 1 } },
    ]);
  });
});
