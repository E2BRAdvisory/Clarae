import { describe, expect, it } from 'vitest';
import {
  adoptIds,
  applyPlainText,
  buildIdMap,
  canDuplicate,
  colorHex,
  copyShape,
  duplicateSlide,
  insertSlide,
  isNewSlide,
  moveSlide,
  newSlide,
  plainText,
  reorderShapes,
  resolveRun,
  setNotes,
  deleteSlide,
  type Deck,
  type Shape,
  type TextBody,
} from './model';
import { LAYOUT_ID, testDeck } from './testFixtures';

const body = (...lines: string[]): TextBody => ({
  paragraphs: lines.map((l) => ({ runs: l ? [{ text: l }] : [] })),
});

describe('applyPlainText', () => {
  it('returns the same body when the text did not change', () => {
    const b = body('a', 'b');
    expect(applyPlainText(b, 'a\nb')).toBe(b);
  });

  it('keeps the paragraphs that did not change, with their marks and identity', () => {
    const b: TextBody = {
      paragraphs: [
        { runs: [{ text: 'Title', bold: true, size: 3200 }], align: 'ctr' },
        { runs: [{ text: 'old', italic: true }], level: 1 },
        { runs: [{ text: 'last' }] },
      ],
    };
    const out = applyPlainText(b, 'Title\nnew text\nlast');
    expect(out.paragraphs[0]).toBe(b.paragraphs[0]);
    expect(out.paragraphs[2]).toBe(b.paragraphs[2]);
    // the changed paragraph keeps its level and the marks of its first run
    expect(out.paragraphs[1]).toEqual({ runs: [{ italic: true, text: 'new text' }], level: 1 });
  });

  it('adds and removes paragraphs', () => {
    const b = body('one', 'two');
    expect(plainText(applyPlainText(b, 'one\ntwo\nthree'))).toBe('one\ntwo\nthree');
    expect(plainText(applyPlainText(b, 'two'))).toBe('two');
    expect(plainText(applyPlainText(b, ''))).toBe('');
    expect(applyPlainText(b, '').paragraphs).toHaveLength(1);
  });

  it('turns a typed newline into a paragraph that inherits the formatting around it', () => {
    const b: TextBody = {
      paragraphs: [{ runs: [{ text: 'ab', bold: true }], bullet: { type: 'char', char: '-' } }],
    };
    const out = applyPlainText(b, 'a\nb');
    expect(out.paragraphs.map((p) => p.runs[0]?.text)).toEqual(['a', 'b']);
    expect(out.paragraphs.every((p) => p.runs[0]?.bold && p.bullet?.char === '-')).toBe(true);
  });

  it('shows a soft break as a line, and keeps it when its paragraph is untouched', () => {
    const b: TextBody = {
      paragraphs: [
        { runs: [{ text: 'a' }, { break: true }, { text: 'b' }] },
        { runs: [{ text: 'c' }] },
      ],
    };
    expect(plainText(b)).toBe('a\nb\nc');
    const out = applyPlainText(b, 'a\nb\nchanged');
    expect(out.paragraphs[0]).toBe(b.paragraphs[0]);
    expect(plainText(out)).toBe('a\nb\nchanged');
  });

  it('makes a body out of nothing', () => {
    expect(applyPlainText(undefined, 'hi').paragraphs[0]?.runs[0]?.text).toBe('hi');
  });
});

describe('style resolution', () => {
  const deck = testDeck();
  it('resolves theme colors through the aliases and falls back to ink', () => {
    expect(colorHex(deck.theme, { scheme: 'tx1' }, '#123456')).toBe('#000000');
    expect(colorHex(deck.theme, { scheme: 'bg1' }, '#123456')).toBe('#FFFFFF');
    expect(colorHex(deck.theme, { hex: '#ABCDEF', scheme: 'accent1' }, '#0')).toBe('#ABCDEF');
    expect(colorHex(deck.theme, { scheme: 'nope' }, '#123456')).toBe('#123456');
  });
  it('puts a run over its level: absent inherits, present wins', () => {
    const lvl = { size: 4400, bold: true, font: '+mj-lt' };
    expect(resolveRun(deck.theme, lvl, {})).toMatchObject({
      size: 4400,
      bold: true,
      font: 'Calibri Light',
    });
    expect(resolveRun(deck.theme, lvl, { size: 2000, bold: false })).toMatchObject({
      size: 2000,
      bold: false,
    });
    expect(resolveRun(deck.theme, {}, {})).toMatchObject({
      size: 1800,
      font: 'Calibri',
      color: '#000000',
    });
  });
});

describe('slides', () => {
  it('a new slide has the layout placeholders but no date, footer or number', () => {
    const s = newSlide(testDeck(), LAYOUT_ID);
    expect(isNewSlide(s.id)).toBe(true);
    expect(s.shapes.map((x) => x.ph)).toEqual([{ type: 'title' }, { idx: 1 }]);
    expect(s.shapes.every((x) => x.id < 0 && x.kind === 'placeholder')).toBe(true);
    expect(s.shapes[0]?.derived?.xfrm?.cx).toBe(10515600);
  });

  it('a copy of a slide of the file starts from it; a copy of a new slide has nothing to start from', () => {
    const deck = testDeck();
    const first = duplicateSlide(deck, deck.slides[0]!.id)!;
    const copy = first.deck.slides[1]!;
    expect(copy.duplicateOf).toBe(deck.slides[0]!.id);
    expect(copy.shapes[0]!.id).toBe(2); // ids kept: the copy is patched over the original part
    expect(first.deck.slides).toHaveLength(3);
    const again = duplicateSlide(first.deck, copy.id)!;
    expect(again.deck.slides[2]!.duplicateOf).toBe(deck.slides[0]!.id);
    const fresh = insertSlide(deck, newSlide(deck, LAYOUT_ID), 2);
    const fromNew = duplicateSlide(fresh, fresh.slides[2]!.id)!;
    expect(fromNew.deck.slides[3]!.duplicateOf).toBeUndefined();
  });

  it('moves, deletes (never the last one) and edits notes', () => {
    const deck = testDeck();
    expect(moveSlide(deck, 0, 1).slides.map((s) => s.id)).toEqual([
      deck.slides[1]!.id,
      deck.slides[0]!.id,
    ]);
    expect(moveSlide(deck, 0, 99).slides[1]).toBe(deck.slides[0]);
    const one = deleteSlide(deck, deck.slides[0]!.id);
    expect(one.slides).toHaveLength(1);
    expect(deleteSlide(one, one.slides[0]!.id)).toBe(one);
    expect(setNotes(deck, deck.slides[0]!.id, 'a\nb').slides[0]!.notes).toEqual(['a', 'b']);
    expect(setNotes(deck, deck.slides[0]!.id, '').slides[0]!.notes).toEqual([]);
    expect(setNotes(deck, deck.slides[0]!.id, 'Say hello')).toBe(deck);
  });
});

describe('reorderShapes', () => {
  const mk = (...ids: number[]): Shape[] => ids.map((id) => ({ id, kind: 'shape' }));
  const ids = (s: Shape[]): number[] => s.map((x) => x.id);
  it('brings to front and back keeping the relative order', () => {
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [2, 1], 'front'))).toEqual([3, 4, 1, 2]);
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [3, 4], 'back'))).toEqual([3, 4, 1, 2]);
  });
  it('moves one step past the neighbour that is not selected', () => {
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [2], 'forward'))).toEqual([1, 3, 2, 4]);
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [2], 'backward'))).toEqual([2, 1, 3, 4]);
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [4], 'forward'))).toEqual([1, 2, 3, 4]);
    expect(ids(reorderShapes(mk(1, 2, 3, 4), [2, 3], 'forward'))).toEqual([1, 4, 2, 3]);
  });
});

describe('adopting the ids of a save', () => {
  const sentDeck = (): Deck => {
    const d = testDeck();
    const fresh = newSlide(d, LAYOUT_ID);
    const pic: Shape = {
      id: -50,
      kind: 'picture',
      xfrm: { x: 0, y: 0, cx: 10, cy: 10 },
      picture: { media: { contentType: 'image/png', data: 'AA==' } },
    };
    return insertSlide(
      {
        ...d,
        slides: d.slides.map((s, i) => (i === 1 ? { ...s, shapes: [...s.shapes, pic] } : s)),
      },
      fresh,
      2,
    );
  };

  it('maps new slide and shape ids by position and takes the relationship id of a new picture', () => {
    const sent = sentDeck();
    const saved = JSON.parse(JSON.stringify(sent)) as Deck;
    saved.slides[2]!.id = 'ppt/slides/slide3.xml#258';
    saved.slides[2]!.shapes.forEach((s, i) => (s.id = 2 + i));
    saved.slides[1]!.shapes[1]!.id = 4;
    saved.slides[1]!.shapes[1]!.picture = { rId: 'rId7' };
    const map = buildIdMap(sent, saved);
    const out = adoptIds(sent, map);
    expect(out.slides[2]!.id).toBe('ppt/slides/slide3.xml#258');
    expect(out.slides[2]!.shapes.map((s) => s.id)).toEqual([2, 3]);
    expect(out.slides[1]!.shapes[1]).toMatchObject({ id: 4, picture: { rId: 'rId7' } });
    expect(out.slides[1]!.shapes[1]!.picture?.media).toBeUndefined();
    // what did not change keeps its identity (thumbnails do not redraw)
    expect(out.slides[0]).toBe(sent.slides[0]);
    expect(adoptIds(out, map).slides[0]).toBe(sent.slides[0]);
  });

  it('adopts into a deck edited since the save, and drops duplicateOf once the slide is in the file', () => {
    const base = testDeck();
    const dup = duplicateSlide(base, base.slides[0]!.id)!;
    const saved = JSON.parse(JSON.stringify(dup.deck)) as Deck;
    saved.slides[1]!.id = 'ppt/slides/slide3.xml#258';
    delete saved.slides[1]!.duplicateOf;
    const map = buildIdMap(dup.deck, saved);
    const edited = setNotes(dup.deck, dup.slideId, 'later');
    const out = adoptIds(edited, map);
    expect(out.slides[1]!.id).toBe('ppt/slides/slide3.xml#258');
    expect(out.slides[1]!.duplicateOf).toBeUndefined();
    expect(out.slides[1]!.notes).toEqual(['later']);
  });

  it('leaves a slide alone when the counts of shapes differ', () => {
    const sent = testDeck();
    const saved = JSON.parse(JSON.stringify(sent)) as Deck;
    saved.slides[0]!.shapes.pop();
    const out = adoptIds(sent, buildIdMap(sent, saved));
    expect(out.slides[0]!.shapes).toEqual(sent.slides[0]!.shapes);
  });
});

describe('copying shapes', () => {
  const group: Shape = {
    id: 20,
    kind: 'group',
    xfrm: { x: 0, y: 0, cx: 10, cy: 10 },
    children: [
      { id: 21, kind: 'shape' },
      { id: 22, kind: 'group', children: [{ id: 23, kind: 'shape' }] },
    ],
  };

  it('gives every shape of a copied group an id of its own', () => {
    const c = copyShape(group, 5, 5);
    const ids: number[] = [];
    const walk = (s: Shape): void => (ids.push(s.id), (s.children ?? []).forEach(walk));
    walk(c);
    expect(ids).toHaveLength(4);
    expect(new Set(ids).size).toBe(4);
    expect(ids.every((i) => i < 0)).toBe(true);
    expect(c.xfrm).toMatchObject({ x: 5, y: 5 });
    expect(group.children![0]!.id).toBe(21);
  });

  it('cannot duplicate what is tied to parts of its slide, or a placeholder', () => {
    const chart: Shape = {
      id: 1,
      kind: 'opaque',
      opaque: { label: 'chart', raw: '<c:chart r:id="rId2"/>' },
    };
    const custom: Shape = {
      id: 2,
      kind: 'opaque',
      opaque: { label: 'custom-geometry', raw: '<a:custGeom/>' },
    };
    expect(canDuplicate(chart)).toBe(false);
    expect(canDuplicate(custom)).toBe(true);
    expect(canDuplicate({ id: 3, kind: 'placeholder' })).toBe(false);
    expect(canDuplicate({ id: 4, kind: 'group', children: [chart] })).toBe(false);
    expect(canDuplicate(group)).toBe(true);
  });
});
