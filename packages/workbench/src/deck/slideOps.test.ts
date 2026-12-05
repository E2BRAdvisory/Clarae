import { describe, expect, it } from 'vitest';
import type { Deck, Placeholder, Shape, Slide } from './model';
import {
  changeLayout,
  clearResets,
  matchPlaceholders,
  moveSlidesBefore,
  resetSlide,
  toggleHidden,
} from './slideOps';

const phs = (...list: Placeholder[]): Placeholder[] => list;
const L1 = phs(
  { type: 'title', xfrm: { x: 1, y: 1, cx: 1, cy: 1 } },
  { type: 'body', idx: 1, xfrm: { x: 2, y: 2, cx: 2, cy: 2 } },
  { type: 'ftr', idx: 11 },
);
const L2 = phs(
  { type: 'ctrTitle', xfrm: { x: 5, y: 5, cx: 5, cy: 5 } },
  { type: 'subTitle', idx: 1, xfrm: { x: 6, y: 6, cx: 6, cy: 6 } },
  { type: 'pic', idx: 13, xfrm: { x: 9, y: 9, cx: 9, cy: 9 } },
);
const ph = (id: number, type: string, idx?: number, extra: Partial<Shape> = {}): Shape => ({
  id,
  kind: 'placeholder',
  ph: { type, ...(idx !== undefined ? { idx } : {}) },
  text: {
    paragraphs: [
      {
        runs: [{ text: 't' + id, bold: true, size: 2000 }],
        align: 'ctr',
        bullet: { type: 'none' },
      },
    ],
    anchor: 'ctr',
  },
  derived: { xfrm: { x: 1, y: 1, cx: 1, cy: 1 } },
  ...extra,
});
const slide = (id: string, shapes: Shape[], extra: Partial<Slide> = {}): Slide => ({
  id,
  layoutId: 'L1',
  shapes,
  notes: [],
  ...extra,
});
const deck = (...slides: Slide[]): Deck => ({
  slideW: 10,
  slideH: 10,
  theme: {},
  masters: [
    {
      id: 'm',
      layouts: [
        { id: 'L1', showMasterShapes: true, placeholders: L1 },
        { id: 'L2', showMasterShapes: true, placeholders: L2 },
      ],
    },
  ],
  slides,
});

describe('matchPlaceholders', () => {
  it('matches within the family, by index then type', () => {
    const m = matchPlaceholders([ph(1, 'title'), ph(2, 'body', 1)], L2);
    expect(m.get(1)!.type).toBe('ctrTitle');
    expect(m.get(2)!.type).toBe('subTitle');
  });
  it('leaves a placeholder without counterpart alone, and uses a counterpart once', () => {
    const m = matchPlaceholders([ph(1, 'title'), ph(2, 'title'), ph(3, 'tbl', 4)], L2);
    expect(m.size).toBe(1);
    expect(m.has(1)).toBe(true);
  });
});

describe('changeLayout', () => {
  it('re-points the placeholders, adds the empty ones the new layout has and keeps every shape', () => {
    const rect: Shape = { id: 7, kind: 'shape', geom: 'rect', xfrm: { x: 0, y: 0, cx: 1, cy: 1 } };
    const d = deck(slide('s', [ph(1, 'title'), ph(2, 'body', 1), rect]));
    const out = changeLayout(d, 's', 'L2');
    const s = out.slides[0]!;
    expect(s.layoutId).toBe('L2');
    expect(s.shapes.slice(0, 3).map((x) => x.id)).toEqual([1, 2, 7]);
    expect(s.shapes[0]!.ph).toEqual({ type: 'ctrTitle' });
    expect(s.shapes[0]!.derived!.xfrm).toEqual({ x: 5, y: 5, cx: 5, cy: 5 });
    expect(s.shapes).toHaveLength(4);
    const added = s.shapes[3]!;
    expect(added.id).toBeLessThan(0);
    expect(added.ph).toEqual({ type: 'pic', idx: 13 });
    expect(added.text!.paragraphs).toEqual([{ runs: [] }]);
  });
  it('does nothing for the same layout or one that does not exist', () => {
    const d = deck(slide('s', [ph(1, 'title')]));
    expect(changeLayout(d, 's', 'L1')).toBe(d);
    expect(changeLayout(d, 's', 'nope')).toBe(d);
  });
});

describe('resetSlide', () => {
  it('drops the own format of the placeholders and keeps their text and the other shapes', () => {
    const rect: Shape = {
      id: 7,
      kind: 'shape',
      geom: 'rect',
      xfrm: { x: 0, y: 0, cx: 1, cy: 1 },
      fill: { type: 'none' },
    };
    const moved = ph(1, 'title', undefined, {
      xfrm: { x: 9, y: 9, cx: 3, cy: 3 },
      fill: { type: 'solid' },
    });
    const d = deck(slide('s', [moved, rect]));
    const out = resetSlide(d, 's').slides[0]!;
    expect(out.reset).toBe(true);
    const t = out.shapes[0]!;
    expect(t.xfrm).toBeUndefined();
    expect(t.fill).toBeUndefined();
    expect(t.derived!.xfrm).toEqual({ x: 1, y: 1, cx: 1, cy: 1 });
    expect(t.text!.anchor).toBeUndefined();
    expect(t.text!.paragraphs[0]).toEqual({ runs: [{ text: 't1' }] });
    expect(out.shapes[1]).toBe(rect);
  });
  it('clears the flag after the save', () => {
    const d = resetSlide(deck(slide('s', [ph(1, 'title')])), 's');
    expect(clearResets(d).slides[0]!.reset).toBeUndefined();
    const plain = deck(slide('s', []));
    expect(clearResets(plain)).toBe(plain);
  });
});

describe('hide and move', () => {
  it('hides the slides, then shows them when all of them are hidden', () => {
    const d = deck(slide('a', []), slide('b', []), slide('c', []));
    const h = toggleHidden(d, ['a', 'b']);
    expect(h.slides.map((s) => !!s.hidden)).toEqual([true, true, false]);
    const mixed = toggleHidden(h, ['b', 'c']);
    expect(mixed.slides.map((s) => !!s.hidden)).toEqual([true, true, true]);
    expect(toggleHidden(mixed, ['a', 'b', 'c']).slides.every((s) => !s.hidden)).toBe(true);
  });
  it('moves a block before a slide, or to the end', () => {
    const d = deck(slide('a', []), slide('b', []), slide('c', []), slide('d', []));
    expect(moveSlidesBefore(d, ['a', 'c'], 'd').slides.map((s) => s.id)).toEqual([
      'b',
      'a',
      'c',
      'd',
    ]);
    expect(moveSlidesBefore(d, ['b'], null).slides.map((s) => s.id)).toEqual(['a', 'c', 'd', 'b']);
    expect(moveSlidesBefore(d, ['b'], 'c')).toBe(d);
    expect(moveSlidesBefore(d, ['a'], 'a')).toBe(d);
  });
});
