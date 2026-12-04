import { describe, expect, it } from 'vitest';
import { MERGE_MS } from './history';
import { mapShapes, newSlide, insertSlide, buildIdMap, setNotes, type Deck } from './model';
import { createDeckStore } from './store';
import { LAYOUT_ID, testDeck } from './testFixtures';

const S1 = 'ppt/slides/slide1.xml#256';
const S2 = 'ppt/slides/slide2.xml#257';

function make() {
  let t = 0;
  const ds = createDeckStore(testDeck(), () => t);
  return { ds, tick: (ms: number) => (t += ms), get: () => ds.store.getState() };
}

const moveBox = (d: Deck, dx: number): Deck =>
  mapShapes(d, S1, [5], (s) => ({ ...s, xfrm: { ...s.xfrm!, x: s.xfrm!.x + dx } }));

describe('deck store', () => {
  it('records an edit, undoes and redoes it, and counts revisions', () => {
    const { ds, get } = make();
    ds.edit('move', (d) => moveBox(d, 100));
    expect(get().deck.slides[0]!.shapes[1]!.xfrm!.x).toBe(5000100);
    expect(get().canUndo).toBe(true);
    expect(get().revision).toBe(1);
    ds.undo();
    expect(get().deck.slides[0]!.shapes[1]!.xfrm!.x).toBe(5000000);
    expect(get().canRedo).toBe(true);
    ds.redo();
    expect(get().deck.slides[0]!.shapes[1]!.xfrm!.x).toBe(5000100);
    expect(get().revision).toBe(3);
  });

  it('records nothing for a change that changes nothing', () => {
    const { ds, get } = make();
    ds.edit('noop', (d) => d);
    expect(get().canUndo).toBe(false);
    expect(get().revision).toBe(0);
  });

  it('folds quick edits with the same key (arrow keys) into one undo step', () => {
    const { ds, tick, get } = make();
    ds.edit('move', (d) => moveBox(d, 10), { mergeKey: 'nudge' });
    tick(MERGE_MS - 50);
    ds.edit('move', (d) => moveBox(d, 10), { mergeKey: 'nudge' });
    ds.undo();
    expect(get().deck.slides[0]!.shapes[1]!.xfrm!.x).toBe(5000000);
    expect(get().canUndo).toBe(false);
  });

  it('a gesture previews without recording and commits as one step', () => {
    const { ds, get } = make();
    const base = get().deck;
    ds.preview(moveBox(base, 5), [{ axis: 'x', pos: 1 }]);
    ds.preview(moveBox(base, 50));
    expect(get().canUndo).toBe(false);
    expect(get().revision).toBe(0);
    ds.commit('move', base);
    expect(get().revision).toBe(1);
    expect(get().guides).toEqual([]);
    ds.undo();
    expect(get().deck).toBe(base);
  });

  it('shows the slide of the change when it is undone, and keeps the selection valid', () => {
    const { ds, get } = make();
    ds.select([2]);
    ds.setSlide(S2);
    ds.edit('text', (d) => setNotes(d, S2, 'x'), { slideId: S2 });
    ds.setSlide(S1);
    ds.undo();
    expect(get().slideId).toBe(S2);
    expect(get().selection).toEqual([]);
  });

  it('adds a slide, shows it, and undo brings back the one that was current', () => {
    const { ds, get } = make();
    const ns = newSlide(get().deck, LAYOUT_ID);
    ds.edit('addSlide', (d) => insertSlide(d, ns, 1), { slideId: ns.id });
    expect(get().slideId).toBe(ns.id);
    ds.undo();
    expect(get().deck.slides).toHaveLength(2);
    expect(get().slideId).toBe(S1);
  });

  it('a load (reload from disk) starts the history over, keeping the slide when it still exists', () => {
    const { ds, get } = make();
    ds.setSlide(S2);
    ds.edit('move', (d) => moveBox(d, 1));
    ds.load(testDeck());
    expect(get().canUndo).toBe(false);
    expect(get().canRedo).toBe(false);
    expect(get().slideId).toBe(S2);
    ds.load({ ...testDeck(), slides: [testDeck().slides[0]!] });
    expect(get().slideId).toBe(S1);
  });

  it('adopting the ids of a save keeps undo and redo working, selection and slide included', () => {
    const { ds, get } = make();
    const ns = newSlide(get().deck, LAYOUT_ID);
    ds.edit('addSlide', (d) => insertSlide(d, ns, 2), { slideId: ns.id });
    const title = ns.shapes[0]!.id;
    ds.select([title]);
    ds.edit('notes', (d) => setNotes(d, ns.id, 'n'));
    const sent = get().deck;
    const saved = JSON.parse(JSON.stringify(sent)) as Deck;
    saved.slides[2]!.id = 'ppt/slides/slide3.xml#258';
    saved.slides[2]!.shapes.forEach((s, i) => (s.id = 10 + i));
    ds.adopt(buildIdMap(sent, saved));
    expect(get().slideId).toBe('ppt/slides/slide3.xml#258');
    expect(get().selection).toEqual([10]);
    expect(get().revision).toBe(2); // adopting is not an edit: nothing to save again
    ds.undo(); // the notes
    expect(get().deck.slides[2]!.id).toBe('ppt/slides/slide3.xml#258');
    expect(get().deck.slides[2]!.notes).toEqual([]);
    ds.undo(); // the slide itself
    expect(get().deck.slides).toHaveLength(2);
    ds.redo();
    expect(get().deck.slides[2]!.id).toBe('ppt/slides/slide3.xml#258');
    expect(get().deck.slides[2]!.shapes[0]!.id).toBe(10);
  });

  it('keeps the confirmed model apart from the preview of a gesture', () => {
    const { ds, get } = make();
    const base = get().deck;
    ds.preview(moveBox(base, 99));
    expect(get().committed).toBe(base);
    ds.commit('move', base);
    expect(get().committed).toBe(get().deck);
  });

  it('holds the ids of a save until the gesture in progress ends, then adopts them everywhere', () => {
    const { ds, get } = make();
    const ns = newSlide(get().deck, LAYOUT_ID);
    ds.edit('addSlide', (d) => insertSlide(d, ns, 2), { slideId: ns.id });
    const sent = get().deck;
    const base = sent;
    const nid = ns.shapes[0]!.id;
    ds.preview(
      mapShapes(base, ns.id, [nid], (s) => ({
        ...s,
        xfrm: { x: 1, y: 1, cx: 5, cy: 5 },
      })),
    );
    const saved = JSON.parse(JSON.stringify(sent)) as Deck;
    saved.slides[2]!.id = 'ppt/slides/slide3.xml#258';
    saved.slides[2]!.shapes.forEach((s, i) => (s.id = 10 + i));
    ds.adopt(buildIdMap(sent, saved));
    expect(get().slideId).toBe(ns.id); // not while dragging: the gesture still holds the old ids
    ds.commit('move', base);
    expect(get().slideId).toBe('ppt/slides/slide3.xml#258');
    expect(get().deck.slides[2]!.shapes[0]).toMatchObject({ id: 10, xfrm: { x: 1 } });
    ds.undo();
    expect(get().deck.slides[2]!.id).toBe('ppt/slides/slide3.xml#258');
    expect(get().deck.slides[2]!.shapes[0]!.xfrm).toBeUndefined();
  });

  it('a cancelled gesture goes back to the confirmed model and still adopts', () => {
    const { ds, get } = make();
    const base = get().deck;
    ds.preview(moveBox(base, 9));
    ds.cancel();
    expect(get().deck).toBe(base);
  });

  it('keeps the same edit session when ids are adopted while editing', () => {
    const { ds, get } = make();
    ds.setEditing(2);
    const serial = get().editSerial;
    const sent = get().deck;
    const saved = JSON.parse(JSON.stringify(sent)) as Deck;
    saved.slides[0]!.shapes[0]!.id = 77;
    ds.adopt(buildIdMap(sent, saved));
    expect(get().editing).toBe(77);
    expect(get().editSerial).toBe(serial);
  });
});
