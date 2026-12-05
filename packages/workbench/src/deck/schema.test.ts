import { beforeAll, describe, expect, it } from 'vitest';
import { initI18n } from '../i18n';
import { adoptIds, buildIdMap, type Deck, type Shape } from './model';
import {
  VIEW_LAYOUT,
  adoptSchema,
  cleanName,
  deleteLayout,
  duplicateLayout,
  findLayout,
  layoutUse,
  mergeSchema,
  moveLayout,
  newPlaceholder,
  projectSchema,
  readOnlyReason,
  renameLayout,
  setShowMasterShapes,
  setTextStyle,
} from './schema';
import { LAYOUT_ID, MASTER_ID, SECOND_LAYOUT_ID, testSchemaDeck } from './testFixtures';

const MASTER = MASTER_ID;
const SECOND = SECOND_LAYOUT_ID;
const schemaDeck = testSchemaDeck;

beforeAll(() => initI18n('en'));

describe('projectSchema', () => {
  it('makes a slide of the master and of each layout, each on a layout that only tells about the master', () => {
    const d = projectSchema(schemaDeck());
    expect(d.slides.map((s) => s.id)).toEqual([MASTER, LAYOUT_ID, SECOND]);
    const layouts = d.masters[0]!.layouts;
    expect(layouts.map((l) => l.id)).toEqual(
      [MASTER, LAYOUT_ID, SECOND].map((i) => VIEW_LAYOUT + i),
    );
    // the master's own tree is the slide; under a layout its non-placeholder shapes show when asked
    expect(layouts.map((l) => l.showMasterShapes)).toEqual([false, true, false]);
    expect(d.masters[0]!.shapes).toHaveLength(1);
  });

  it('gives a placeholder with no geometry of its own the one its layout resolved, and a master the levels of its styles', () => {
    const d = projectSchema(schemaDeck());
    const body = d.slides[1]!.shapes.find((s) => s.id === 3)!;
    expect(body.derived?.xfrm).toEqual({ x: 838200, y: 1825625, cx: 10515600, cy: 4351338 });
    const title = d.slides[0]!.shapes.find((s) => s.id === 2)!;
    expect(title.derived?.levels?.[0]?.size).toBe(4400);
  });
});

describe('mergeSchema', () => {
  it('writes back the tree and the background of the parts that changed, and nothing else', () => {
    const real = schemaDeck();
    const base = projectSchema(real);
    expect(mergeSchema(real, base, base)).toBe(real);
    const edited: Deck = {
      ...base,
      slides: base.slides.map((s) =>
        s.id === SECOND
          ? {
              ...s,
              shapes: [...s.shapes, { id: -1, kind: 'shape', geom: 'rect' }],
              background: { type: 'solid' },
            }
          : s,
      ),
    };
    const out = mergeSchema(real, edited, base);
    const layout = findLayout(out, SECOND)!.layout;
    expect(layout.tree).toHaveLength(1);
    expect(layout.shapes).toHaveLength(1);
    expect(layout.background).toEqual({ type: 'solid' });
    expect(findLayout(out, LAYOUT_ID)!.layout).toBe(findLayout(real, LAYOUT_ID)!.layout);
    expect(out.masters[0]!.textStyles).toBe(real.masters[0]!.textStyles);
  });

  it('keeps the placeholders of a layout as its tree says them (a new slide reads them)', () => {
    const real = schemaDeck();
    const base = projectSchema(real);
    const ph = newPlaceholder(real, [], 'body', false);
    const edited: Deck = {
      ...base,
      slides: base.slides.map((s) => (s.id === SECOND ? { ...s, shapes: [ph] } : s)),
    };
    const layout = findLayout(mergeSchema(real, edited, base), SECOND)!.layout;
    expect(layout.placeholders).toHaveLength(1);
    expect(layout.placeholders[0]).toMatchObject({ type: 'body', idx: 10 });
  });
});

describe('the list of layouts', () => {
  it('renames, shows the master shapes and moves, refusing what the core refuses', () => {
    let d = schemaDeck();
    d = renameLayout(d, SECOND, '  Closing\x07 ');
    expect(findLayout(d, SECOND)!.layout.name).toBe('Closing');
    expect(renameLayout(d, SECOND, '   ')).toBe(d);
    expect(cleanName('x'.repeat(300))).toHaveLength(255);
    d = setShowMasterShapes(d, SECOND, true);
    expect(findLayout(d, SECOND)!.layout.showMasterShapes).toBe(true);
    expect(setShowMasterShapes(d, SECOND, true)).toBe(d);
    d = moveLayout(d, SECOND, 0);
    expect(d.masters[0]!.layouts.map((l) => l.id)).toEqual([SECOND, LAYOUT_ID]);
    expect(moveLayout(d, SECOND, 0)).toBe(d);
    expect(moveLayout(d, SECOND, 99).masters[0]!.layouts.map((l) => l.id)).toEqual([
      LAYOUT_ID,
      SECOND,
    ]);
  });

  it('duplicates a layout right after its source with a handle, its tree renumbered and the name asked for', () => {
    const d = schemaDeck();
    const r = duplicateLayout(d, LAYOUT_ID, 'Copy of it')!;
    const ids = r.deck.masters[0]!.layouts.map((l) => l.id);
    expect(ids).toEqual([LAYOUT_ID, r.id, SECOND]);
    expect(r.id).toMatch(/^new-layout:/);
    const copy = findLayout(r.deck, r.id)!.layout;
    expect(copy.name).toBe('Copy of it');
    expect(copy.duplicateOf).toBe(LAYOUT_ID);
    expect(copy.showMasterShapes).toBe(true);
    expect(copy.tree).toHaveLength(2);
    // ids of its own, the placeholders (type, index) as they were
    expect(copy.tree!.every((s) => s.id < 0)).toBe(true);
    expect(copy.tree![1]!.ph).toEqual({ idx: 1 });
    expect(copy.placeholders).toHaveLength(2);
    // an empty name keeps the source's
    const keep = duplicateLayout(d, LAYOUT_ID, '')!;
    expect(findLayout(keep.deck, keep.id)!.layout.name).toBe('Title and Content');
  });

  it('starts a copy of a layout that is not saved yet from the layout of the file it came from', () => {
    const first = duplicateLayout(schemaDeck(), LAYOUT_ID, 'One')!;
    const second = duplicateLayout(first.deck, first.id, 'Two')!;
    expect(findLayout(second.deck, second.id)!.layout.duplicateOf).toBe(LAYOUT_ID);
    expect(findLayout(second.deck, second.id)!.layout.name).toBe('Two');
    expect(second.deck.masters[0]!.layouts.map((l) => l.name)).toEqual([
      'Title and Content',
      'One',
      'Two',
      'Section',
    ]);
  });

  it('refuses to duplicate in a read-only master or layout', () => {
    const d = schemaDeck();
    d.masters[0]!.layouts[1]!.readOnly = 'it has no shape tree';
    expect(duplicateLayout(d, SECOND, 'x')).toBeNull();
    expect(readOnlyReason(d, SECOND)).toBe('it has no shape tree');
    expect(readOnlyReason(d, LAYOUT_ID)).toBe('');
    d.masters[0]!.readOnly = 'ids';
    expect(readOnlyReason(d, LAYOUT_ID)).toBe('ids');
    expect(readOnlyReason(d, MASTER)).toBe('ids');
  });

  it('deletes an unused layout, and says why not for one in use, the last one or a read-only one', () => {
    const d = schemaDeck();
    expect(layoutUse(d, LAYOUT_ID)).toBe(2);
    expect(deleteLayout(d, LAYOUT_ID)).toEqual({ refused: 'in-use', count: 2 });
    const gone = deleteLayout(d, SECOND);
    expect('deck' in gone && gone.deck.masters[0]!.layouts.map((l) => l.id)).toEqual([LAYOUT_ID]);
    expect('next' in gone && gone.next).toBe(LAYOUT_ID);
    const single = schemaDeck();
    single.masters[0]!.layouts.pop();
    single.slides = [];
    expect(deleteLayout(single, LAYOUT_ID)).toEqual({ refused: 'last' });
    expect(deleteLayout(d, 'nope')).toEqual({ refused: 'unknown' });
    d.masters[0]!.layouts[1]!.readOnly = 'x';
    expect(deleteLayout(d, SECOND)).toEqual({ refused: 'read-only' });
  });
});

describe('placeholders', () => {
  it('takes the first free index from 10 up, none for a title or a master placeholder, and a field for the number', () => {
    const d = schemaDeck();
    const tree: Shape[] = [
      { id: 1, kind: 'placeholder', ph: { type: 'body', idx: 10 } },
      { id: 2, kind: 'placeholder', ph: { type: 'body', idx: 11 } },
    ];
    expect(newPlaceholder(d, tree, 'body', false).ph).toEqual({ type: 'body', idx: 12 });
    expect(newPlaceholder(d, tree, 'title', false).ph).toEqual({ type: 'title' });
    expect(newPlaceholder(d, tree, 'body', true).ph).toEqual({ type: 'body' });
    const num = newPlaceholder(d, [], 'sldNum', false);
    expect(num.text?.paragraphs[0]?.runs[0]?.field).toBe('slidenum');
    const pic = newPlaceholder(d, [], 'pic', false);
    expect(pic.text?.paragraphs[0]?.runs[0]?.text).toBe('Click to add a picture');
    expect(pic.id).toBeLessThan(0);
    expect(pic.xfrm?.cx).toBeGreaterThan(0);
  });
});

describe('the text styles of the master', () => {
  it('changes one level, adds and takes off fields, and keeps the others', () => {
    const d = schemaDeck();
    const a = setTextStyle(d, MASTER, 'body', 1, { size: 2400, italic: true });
    expect(a.masters[0]!.textStyles!.body[1]).toEqual({ size: 2400, italic: true });
    expect(a.masters[0]!.textStyles!.body[0]).toBe(d.masters[0]!.textStyles!.body[0]);
    expect(a.masters[0]!.textStyles!.title).toBe(d.masters[0]!.textStyles!.title);
    const b = setTextStyle(a, MASTER, 'body', 1, { italic: null, size: 0 });
    expect(b.masters[0]!.textStyles!.body[1]).toEqual({ size: 0 });
    expect(setTextStyle(a, MASTER, 'body', 1, { size: 2400 })).toBe(a);
    expect(setTextStyle(d, MASTER, 'body', 9, { size: 1 })).toBe(d);
    d.masters[0]!.readOnly = 'x';
    expect(setTextStyle(d, MASTER, 'body', 0, { size: 1 })).toBe(d);
  });
});

describe('what a save gives back', () => {
  /** The deck as the core returns it after a save that created the layout `handle`. */
  const savedWith = (sent: Deck, handle: string, real: string): Deck => ({
    ...sent,
    masters: sent.masters.map((m) => ({
      ...m,
      layouts: m.layouts.map((l) => {
        if (l.id !== handle) return l;
        const { duplicateOf: _d, ...rest } = l;
        void _d;
        return { ...rest, id: real, tree: (l.tree ?? []).map((s, i) => ({ ...s, id: 20 + i })) };
      }),
    })),
  });

  it('gives the new layout the part the core made, in the slides that name it and in the shapes of its tree', () => {
    const base = schemaDeck();
    const r = duplicateLayout(base, LAYOUT_ID, 'Wide')!;
    const sent: Deck = {
      ...r.deck,
      slides: r.deck.slides.map((s, i) => (i === 1 ? { ...s, layoutId: r.id } : s)),
    };
    const saved = savedWith(sent, r.id, 'ppt/slideLayouts/slideLayout4.xml');
    const map = buildIdMap(sent, saved);
    expect(map.layouts.get(r.id)).toBe('ppt/slideLayouts/slideLayout4.xml');
    const out = adoptIds(sent, map);
    const layout = findLayout(out, 'ppt/slideLayouts/slideLayout4.xml')!.layout;
    expect(layout.duplicateOf).toBeUndefined();
    expect(layout.tree!.map((s) => s.id)).toEqual([20, 21]);
    expect(out.slides[1]!.layoutId).toBe('ppt/slideLayouts/slideLayout4.xml');
    expect(out.slides[0]!.layoutId).toBe(LAYOUT_ID);
    // adopting twice changes nothing
    expect(adoptIds(out, map)).toBe(out);
  });

  it('adopts the placeholders, the shapes and what the slides inherit, and leaves what the user edits', () => {
    const live = schemaDeck();
    const saved = schemaDeck();
    const layout = saved.masters[0]!.layouts[0]!;
    layout.placeholders = [{ type: 'title', xfrm: { x: 1, y: 2, cx: 3, cy: 4 } }];
    saved.slides[0]!.shapes[0]!.derived = { xfrm: { x: 1, y: 2, cx: 3, cy: 4 } };
    saved.masters[0]!.layouts[0]!.name = 'Renamed meanwhile elsewhere';
    const out = adoptSchema(live, saved);
    expect(findLayout(out, LAYOUT_ID)!.layout.placeholders).toEqual(layout.placeholders);
    expect(findLayout(out, LAYOUT_ID)!.layout.name).toBe('Title and Content');
    expect(out.slides[0]!.shapes[0]!.derived?.xfrm).toEqual({ x: 1, y: 2, cx: 3, cy: 4 });
    expect(out.slides[1]).toBe(live.slides[1]);
    expect(adoptSchema(out, saved)).toBe(out);
    expect(adoptSchema(live, live)).toBe(live);
  });
});
