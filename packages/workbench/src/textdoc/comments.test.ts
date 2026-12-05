// The comments of the document: anchored by a mark (or a point), shown only while the body anchors them.
import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { EditorState, TextSelection } from '@milkdown/kit/prose/state';
import {
  addCommentTransaction,
  anchorIds,
  anchorKey,
  commentPosition,
  commentsAt,
  initialsOf,
  removeCommentTransaction,
  visibleComments,
  type DocComment,
} from './comments';
import { schema } from './schema';

const para = (...c: PMNode[]) => schema.node('paragraph', null, c);
const stateOf = (p: PMNode, from = 1, to = from): EditorState => {
  const s = EditorState.create({ doc: schema.node('doc', null, [p]) });
  return s.apply(s.tr.setSelection(TextSelection.create(s.doc, from, to)));
};

describe('comments', () => {
  it('anchors a comment on a range with a mark and finds it again', () => {
    const state = stateOf(para(schema.text('hello world')), 1, 6);
    const next = state.apply(addCommentTransaction(state, { from: 1, to: 6 }, 'c1')!);
    expect([...anchorIds(next.doc)]).toEqual(['c1']);
    expect(commentPosition(next.doc, 'c1')).toEqual({ from: 1, to: 6 });
    expect(next.doc.textContent).toBe('hello world');
  });

  it('anchors a comment at a point with an anchor node', () => {
    const state = stateOf(para(schema.text('hello')), 3);
    const next = state.apply(addCommentTransaction(state, { from: 3, to: 3 }, 'c2')!);
    expect(anchorKey(anchorIds(next.doc))).toBe('c2');
    expect(next.doc.child(0).childCount).toBe(3);
    expect(commentPosition(next.doc, 'c2')).toEqual({ from: 3, to: 4 });
  });

  it('lets comments overlap', () => {
    let state = stateOf(para(schema.text('abcdef')));
    state = state.apply(addCommentTransaction(state, { from: 1, to: 5 }, 'a')!);
    state = state.apply(addCommentTransaction(state, { from: 3, to: 7 }, 'b')!);
    expect(anchorKey(anchorIds(state.doc))).toBe('a|b');
    state = state.apply(state.tr.setSelection(TextSelection.create(state.doc, 3, 4)));
    expect(commentsAt(state).sort()).toEqual(['a', 'b']);
  });

  it('removes a comment, marks and anchor nodes, and an undo of that is just the reverse transaction', () => {
    let state = stateOf(para(schema.text('abcdef')));
    state = state.apply(addCommentTransaction(state, { from: 1, to: 4 }, 'a')!);
    state = state.apply(addCommentTransaction(state, { from: 5, to: 5 }, 'p')!);
    state = state.apply(removeCommentTransaction(state, 'a'));
    state = state.apply(removeCommentTransaction(state, 'p'));
    expect(anchorIds(state.doc).size).toBe(0);
    expect(state.doc.textContent).toBe('abcdef');
  });

  it('removes a whole thread: the replies the engine anchored on the same text go with it', () => {
    let state = stateOf(para(schema.text('abcdef')));
    state = state.apply(addCommentTransaction(state, { from: 1, to: 4 }, 'root')!);
    state = state.apply(addCommentTransaction(state, { from: 1, to: 4 }, 'reply')!);
    state = state.apply(removeCommentTransaction(state, ['root', 'reply']));
    expect(anchorIds(state.doc).size).toBe(0);
  });

  it('shows a thread only while its first comment is anchored, replies with it', () => {
    const list: DocComment[] = [
      { id: 'r', author: 'A', text: 'root' },
      { id: 'y', author: 'B', text: 'reply', parentId: 'r' },
      { id: 'o', author: 'A', text: 'orphan' },
      { id: 'z', author: 'B', text: 'reply of an orphan', parentId: 'o' },
    ];
    expect(visibleComments(list, new Set(['r'])).map((c) => c.id)).toEqual(['r', 'y']);
    expect(visibleComments(list, new Set())).toEqual([]);
  });

  it('keeps the comments the body cannot anchor, climbing any depth of replies to the root', () => {
    const list: DocComment[] = [
      { id: 'body', author: 'A', text: 'on text' },
      { id: 'note', author: 'A', text: 'anchored in a footnote' },
      { id: 'noteReply', author: 'B', text: 'r1', parentId: 'note' },
      { id: 'noteDeep', author: 'C', text: 'r2', parentId: 'noteReply' },
      { id: 'bodyDeep', author: 'C', text: 'r2 of body', parentId: 'body' },
      { id: 'bodyDeeper', author: 'C', text: 'r3', parentId: 'bodyDeep' },
    ];
    const baseline = { ids: new Set(list.map((c) => c.id)), anchored: new Set(['body']) };
    const ids = (anchored: string[], removed: string[] = []) =>
      visibleComments(list, new Set(anchored), baseline, new Set(removed)).map((c) => c.id);
    // the body anchors its own: nothing leaves the list
    expect(ids(['body'])).toEqual(list.map((c) => c.id));
    // its anchor is gone: that thread leaves, the one in the note stays whole
    expect(ids([])).toEqual(['note', 'noteReply', 'noteDeep']);
    // a thread the user deleted that the body never anchored
    expect(ids(['body'], ['note'])).toEqual(['body', 'bodyDeep', 'bodyDeeper']);
    // a new comment needs its anchor
    const added = [...list, { id: 'new', author: 'A', text: 'n' }];
    expect(visibleComments(added, new Set(['body']), baseline).map((c) => c.id)).not.toContain(
      'new',
    );
  });

  it('refuses a range that holds nothing to comment on', () => {
    const state = EditorState.create({
      doc: schema.node('doc', null, [schema.node('opaque_block')]),
    });
    expect(addCommentTransaction(state, { from: 0, to: 1 }, 'x')).toBeNull();
  });

  it('makes initials from a name', () => {
    expect(initialsOf('Ada Lovelace')).toBe('AL');
    expect(initialsOf('  grace ')).toBe('G');
    expect(initialsOf('')).toBe('');
  });
});
