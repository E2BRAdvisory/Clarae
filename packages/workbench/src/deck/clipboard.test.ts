import { beforeEach, describe, expect, it } from 'vitest';
import {
  clearClip,
  copyShapes,
  copySlides,
  getClip,
  shapesToPaste,
  slidesToPaste,
} from './clipboard';
import { MediaCache } from './media';
import type { Deck, Shape, Slide } from './model';

const media = (): MediaCache =>
  new MediaCache((_o, rId) => Promise.resolve({ contentType: 'image/png', data: 'AAAA' + rId }));
const rect = (id: number): Shape => ({
  id,
  kind: 'shape',
  geom: 'rect',
  xfrm: { x: 0, y: 0, cx: 10, cy: 10 },
});
const pic = (id: number): Shape => ({
  id,
  kind: 'picture',
  xfrm: { x: 5, y: 5, cx: 10, cy: 10 },
  picture: { rId: 'rId2' },
});
const ph: Shape = {
  id: 9,
  kind: 'placeholder',
  ph: { type: 'title' },
  derived: { xfrm: { x: 1, y: 1, cx: 2, cy: 2 } },
};
const slide = (id: string, shapes: Shape[], extra: Partial<Slide> = {}): Slide => ({
  id,
  layoutId: 'L1',
  shapes,
  notes: [],
  ...extra,
});
const deck = (...slides: Slide[]): Deck => ({
  slideW: 100,
  slideH: 100,
  theme: {},
  masters: [
    {
      id: 'm',
      layouts: [
        {
          id: 'L1',
          name: 'One',
          showMasterShapes: true,
          placeholders: [{ type: 'title', xfrm: { x: 7, y: 7, cx: 9, cy: 9 } }],
        },
      ],
    },
  ],
  slides,
});

beforeEach(() => clearClip());

describe('shapes', () => {
  it('copies shapes, skipping the ones tied to the slide, and carries the pictures', async () => {
    const s = slide('a', [rect(1), pic(2), ph]);
    const { clip, skipped } = copyShapes({}, s, [1, 2, 9], media());
    expect(skipped).toBe(1);
    await clip!.ready;
    const shapes = (getClip() as { shapes: Shape[] }).shapes;
    expect(shapes.map((x) => x.id)).toEqual([1, 2]);
    expect(shapes[1]!.picture).toEqual({ media: { contentType: 'image/png', data: 'AAAArId2' } });
  });

  it('pastes with new ids, a little more aside each time', async () => {
    const { clip } = copyShapes({}, slide('a', [rect(1)]), [1], media());
    await clip!.ready;
    const c = clip as Clip;
    const one = shapesToPaste(c, 20);
    const two = shapesToPaste(c, 20);
    expect(one[0]!.id).toBeLessThan(0);
    expect(one[0]!.id).not.toBe(two[0]!.id);
    expect(one[0]!.xfrm!.x).toBe(20);
    expect(two[0]!.xfrm!.x).toBe(40);
  });

  it('copies nothing when nothing can be copied', () => {
    const r = copyShapes({}, slide('a', [ph]), [9], media());
    expect(r.clip).toBeNull();
    expect(getClip()).toBeNull();
  });
});

describe('slides', () => {
  it('pastes into the same deck as a duplicate of the original', async () => {
    const origin = {};
    const d = deck(slide('p#1', [rect(1), pic(2)]), slide('p#2', []));
    const clip = copySlides(origin, d, ['p#1'], media())!;
    await clip.ready;
    const out = slidesToPaste(clip as never, origin, d);
    expect(out).toHaveLength(1);
    expect(out[0]!.duplicateOf).toBe('p#1');
    expect(out[0]!.id).toMatch(/^new:/);
    expect(out[0]!.shapes[1]!.picture).toEqual({ rId: 'rId2' });
    // the shapes keep their ids (they are per slide): the core carries the copy over from the original part
    expect(out[0]!.shapes.map((s) => s.id)).toEqual([1, 2]);
  });

  it('puts a cut slide back as it was when it is pasted in its own deck, once', async () => {
    const origin = {};
    const first = slide('p#1', [rect(1)]);
    const d0 = deck(first, slide('p#2', []));
    const clip = copySlides(origin, d0, ['p#1'], media(), true)!;
    await clip.ready;
    const gone = deck(slide('p#2', []));
    const [back] = slidesToPaste(clip as never, origin, gone);
    expect(back).toEqual(first);
    const again = slidesToPaste(clip as never, origin, deck(first, slide('p#2', [])));
    expect(again[0]!.id).toMatch(/^new:/);
    expect(again[0]!.duplicateOf).toBe('p#1');
  });

  it('counts the shapes that cannot travel to another presentation', async () => {
    const chart: Shape = {
      id: 4,
      kind: 'opaque',
      opaque: { label: 'chart', raw: '<c r:id="rId5"/>' },
      xfrm: { x: 0, y: 0, cx: 1, cy: 1 },
    };
    const clip = copySlides({}, deck(slide('p#1', [rect(1), chart])), ['p#1'], media())!;
    await clip.ready;
    expect((clip as { skipped: number }).skipped).toBe(1);
  });

  it('pastes into another deck on a layout of that deck, with bytes and adapted placeholders', async () => {
    const d1 = deck(slide('p#1', [rect(1), pic(2), ph], { layoutId: 'foreign' }));
    const clip = copySlides({}, d1, ['p#1'], media())!;
    await clip.ready;
    const d2 = deck(slide('q#1', []));
    const out = slidesToPaste(clip as never, {}, d2)[0]!;
    expect(out.duplicateOf).toBeUndefined();
    expect(out.layoutId).toBe('L1');
    expect(out.shapes[1]!.picture!.media).toBeTruthy();
    expect(out.shapes[1]!.picture!.rId).toBeUndefined();
    expect(out.shapes[2]!.derived!.xfrm).toEqual({ x: 7, y: 7, cx: 9, cy: 9 });
  });

  it('makes a text box of a placeholder the target layout lacks', async () => {
    const odd: Shape = { ...ph, ph: { type: 'body', idx: 5 } };
    const d1 = deck(slide('p#1', [odd]));
    const clip = copySlides({}, d1, ['p#1'], media())!;
    await clip.ready;
    const out = slidesToPaste(clip as never, {}, deck(slide('q#1', [])))[0]!;
    expect(out.shapes[0]!.kind).toBe('textbox');
    expect(out.shapes[0]!.xfrm).toEqual({ x: 1, y: 1, cx: 2, cy: 2 });
  });
});

type Clip = Parameters<typeof shapesToPaste>[0];
