import { describe, expect, it } from 'vitest';
import {
  addComment,
  anchorForSelection,
  commentsOf,
  createCommentSync,
  deleteComment,
  newComment,
  pinPoint,
  reanchor,
  toggleDone,
} from './comments';
import { adoptIds, buildIdMap, type Deck, type SlideComment } from './model';
import { testDeck } from './testFixtures';

const SLIDE = 'ppt/slides/slide1.xml#256';
const at = new Date('2026-12-05T10:00:00.000Z');
const c = (id: string, extra: Partial<SlideComment> = {}): SlideComment => ({
  id,
  author: 'Ada',
  text: `text ${id}`,
  ...extra,
});
const withComments = (list: SlideComment[]): Deck => {
  const d = testDeck();
  d.slides[0] = { ...d.slides[0]!, comments: list };
  return d;
};
const ids = (d: Deck): string[] => commentsOf(d.slides[0]).map((x) => x.id);

describe('comments of a slide', () => {
  it('writes a comment with the author, the time and the anchor; a reply has no anchor', () => {
    const first = newComment({ author: 'Ada', text: 'Hi', anchor: { shapeId: 5 }, now: at });
    expect(first).toMatchObject({
      author: 'Ada',
      text: 'Hi',
      date: '2026-12-05T10:00:00.000Z',
      anchor: { shapeId: 5 },
    });
    expect(first.id).toMatch(/^new:/);
    const reply = newComment({
      author: 'Bob',
      text: 'Yes',
      parentId: first.id,
      anchor: { x: 1, y: 2 },
    });
    expect(reply.parentId).toBe(first.id);
    expect(reply.anchor).toBeUndefined();
    expect(newComment({ author: 'a', text: 'b' }).id).not.toBe(first.id);
  });

  it('adds a first comment at the end and a reply after the last of its thread', () => {
    let d = testDeck();
    d = addComment(d, SLIDE, c('a'));
    d = addComment(d, SLIDE, c('b'));
    d = addComment(d, SLIDE, c('a1', { parentId: 'a' }));
    d = addComment(d, SLIDE, c('a2', { parentId: 'a' }));
    expect(ids(d)).toEqual(['a', 'a1', 'a2', 'b']);
    // a reply to a reply goes to the first comment of the thread
    d = addComment(d, SLIDE, c('a3', { parentId: 'a2' }));
    expect(commentsOf(d.slides[0]).find((x) => x.id === 'a3')?.parentId).toBe('a');
    expect(ids(d)).toEqual(['a', 'a1', 'a2', 'a3', 'b']);
  });

  it('leaves the deck alone for a reply to nothing or a slide that is not there', () => {
    const d = testDeck();
    expect(addComment(d, SLIDE, c('x', { parentId: 'nobody' }))).toBe(d);
    expect(addComment(d, 'nope', c('x'))).toBe(d);
  });

  it('resolves and reopens the thread whichever comment of it is named', () => {
    let d = withComments([c('a'), c('a1', { parentId: 'a' }), c('b')]);
    d = toggleDone(d, SLIDE, 'a1');
    expect(commentsOf(d.slides[0]).map((x) => !!x.done)).toEqual([true, false, false]);
    d = toggleDone(d, SLIDE, 'a');
    expect(commentsOf(d.slides[0]).some((x) => x.done)).toBe(false);
    expect('done' in commentsOf(d.slides[0])[0]!).toBe(false);
  });

  it('deletes a reply alone and a thread with its replies', () => {
    const d = withComments([
      c('a'),
      c('a1', { parentId: 'a' }),
      c('b'),
      c('b1', { parentId: 'b' }),
    ]);
    expect(ids(deleteComment(d, SLIDE, 'a1'))).toEqual(['a', 'b', 'b1']);
    expect(ids(deleteComment(d, SLIDE, 'b'))).toEqual(['a', 'a1']);
    expect(deleteComment(d, SLIDE, 'zzz')).toBe(d);
  });
});

describe('anchors and pins', () => {
  it('anchors to the shape the file knows, to a corner while it is new, to nothing for the slide', () => {
    const d = testDeck();
    const slide = d.slides[0]!;
    expect(anchorForSelection(slide, [5])).toEqual({ shapeId: 5 });
    expect(anchorForSelection(slide, [])).toBeUndefined();
    expect(anchorForSelection(slide, [5, 2])).toBeUndefined();
    expect(anchorForSelection(slide, [404])).toBeUndefined();
    const fresh = {
      ...slide,
      shapes: [
        ...slide.shapes,
        { id: -3, kind: 'shape', xfrm: { x: 100, y: 200, cx: 50, cy: 60 } },
      ],
    };
    expect(anchorForSelection(fresh, [-3])).toEqual({ x: 150, y: 200 });
  });

  it('places the pin at the corner of the shape, at the point, or nowhere', () => {
    const slide = testDeck().slides[0]!;
    expect(pinPoint(slide, { shapeId: 5 })).toEqual({ x: 7000000, y: 4800000 });
    expect(pinPoint(slide, { x: 10, y: 20 })).toEqual({ x: 10, y: 20 });
    expect(pinPoint(slide, undefined)).toBeNull();
    expect(pinPoint(slide, { shapeId: 404 })).toBeNull();
  });

  it('keeps the comments of a deleted shape at the point where it stood', () => {
    const before = withComments([
      c('a', { anchor: { shapeId: 5 } }),
      c('b', { anchor: { shapeId: 2 } }),
    ]);
    const after: Deck = {
      ...before,
      slides: [
        { ...before.slides[0]!, shapes: before.slides[0]!.shapes.filter((s) => s.id !== 5) },
        ...before.slides.slice(1),
      ],
    };
    const out = reanchor(before, after);
    const list = commentsOf(out.slides[0]);
    expect(list[0]!.anchor).toEqual({ x: 7000000, y: 4800000 });
    expect(list[1]!.anchor).toEqual({ shapeId: 2 });
    expect(reanchor(before, before)).toBe(before);
    expect(reanchor(before, after)).not.toBe(after);
  });

  it('drops the anchor of a shape that was never in the file', () => {
    const before = testDeck();
    const after = withComments([c('a', { anchor: { shapeId: 777 } })]);
    expect(commentsOf(reanchor(before, after).slides[0])[0]!.anchor).toBeUndefined();
  });
});

describe('the comments of a save', () => {
  it("sends none while they are the file's, and the whole list once they changed", () => {
    const file = withComments([c('a')]);
    const sync = createCommentSync();
    sync.reset(file);
    const same = sync.forSave(file);
    expect(same.slides[0]!.comments).toBeUndefined();
    expect('comments' in same.slides[0]!).toBe(false);
    const edited = addComment(file, SLIDE, c('b'));
    expect(sync.forSave(edited).slides[0]!.comments?.map((x) => x.id)).toEqual(['a', 'b']);
    // deleting them all sends an empty list, which deletes them in the file
    const none = deleteComment(file, SLIDE, 'a');
    expect(sync.forSave(none).slides[0]!.comments).toEqual([]);
    // the other slides send nothing
    expect(sync.forSave(edited).slides[1]!.comments).toBeUndefined();
  });

  it("sends a new slide's comments only when it has some", () => {
    const file = testDeck();
    const sync = createCommentSync();
    sync.reset(file);
    const next: Deck = {
      ...file,
      slides: [
        ...file.slides,
        { id: 'new:1', layoutId: file.slides[0]!.layoutId, notes: [], shapes: [], comments: [] },
        {
          id: 'new:2',
          layoutId: file.slides[0]!.layoutId,
          notes: [],
          shapes: [],
          comments: [c('z')],
        },
      ],
    };
    const sent = sync.forSave(next);
    expect(sent.slides[2]!.comments).toBeUndefined();
    expect(sent.slides[3]!.comments?.map((x) => x.id)).toEqual(['z']);
  });

  it('is baselined again by the deck the save returns', () => {
    const file = withComments([c('a')]);
    const sync = createCommentSync();
    sync.reset(file);
    const edited = addComment(file, SLIDE, c('b'));
    expect(sync.forSave(edited).slides[0]!.comments).toBeDefined();
    sync.reset(edited);
    expect(sync.forSave(edited).slides[0]!.comments).toBeUndefined();
  });

  it('turns an anchor the core would refuse into the point of the shape, or none', () => {
    const base = testDeck();
    const sync = createCommentSync();
    sync.reset(base);
    const withNew = withComments([
      c('a', { anchor: { shapeId: 5 } }),
      c('b', { anchor: { shapeId: 99 } }),
    ]);
    const sent = sync.forSave(withNew).slides[0]!.comments!;
    expect(sent[0]!.anchor).toEqual({ shapeId: 5 });
    expect(sent[1]!.anchor).toBeUndefined();
    const temp = withComments([c('t', { anchor: { shapeId: -4 } })]);
    temp.slides[0]!.shapes.push({ id: -4, kind: 'shape', xfrm: { x: 10, y: 20, cx: 30, cy: 40 } });
    expect(sync.forSave(temp).slides[0]!.comments![0]!.anchor).toEqual({ x: 40, y: 20 });
  });

  it('adopts the GUIDs the core gave to new comments, in the model and in what refers to them', () => {
    const sent = withComments([c('new:c1'), c('new:c2', { parentId: 'new:c1' }), c('{keep}')]);
    const saved = withComments([c('{g1}'), c('{g2}', { parentId: '{g1}' }), c('{keep}')]);
    saved.slides[0]!.comments![0]!.text = 'text new:c1';
    saved.slides[0]!.comments![1]!.text = 'text new:c2';
    const map = buildIdMap(sent, saved);
    const adopted = adoptIds(sent, map);
    expect(commentsOf(adopted.slides[0]).map((x) => [x.id, x.parentId])).toEqual([
      ['{g1}', undefined],
      ['{g2}', '{g1}'],
      ['{keep}', undefined],
    ]);
    // a slide whose comments the save did not return the same way keeps its own
    const other = buildIdMap(sent, withComments([c('{x}')]));
    expect(adoptIds(sent, other).slides[0]!.comments).toBe(sent.slides[0]!.comments);
  });
});
