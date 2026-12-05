import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState } from '@milkdown/kit/prose/state';
import { EditorView } from '@milkdown/kit/prose/view';
import { undo } from '@milkdown/kit/prose/history';
import { initI18n } from '../i18n';
import { createState } from './editing';
import { docFind, findMatches, findState } from './find';
import { schema } from './schema';

const q = (
  text: string,
  o: Partial<{ matchCase: boolean; wholeWord: boolean; regex: boolean }> = {},
) => ({
  text,
  matchCase: false,
  wholeWord: false,
  regex: false,
  ...o,
});

const para = (...parts: (string | PMNode)[]): PMNode =>
  schema.node(
    'paragraph',
    null,
    parts.map((p) => (typeof p === 'string' ? schema.text(p) : p)),
  );

function mount(blocks: PMNode[]): EditorView {
  const el = document.createElement('div');
  document.body.append(el);
  const view: EditorView = new EditorView(el, {
    state: createState(schema.node('doc', null, blocks)),
    dispatchTransaction(tr) {
      view.updateState(view.state.apply(tr));
    },
  });
  return view;
}

describe('findMatches', () => {
  const doc = schema.node('doc', null, [
    para('Cat cat CAT category'),
    para('a ', schema.node('field', { instr: 'PAGE', result: '1' }), ' cat'),
  ]);

  it('is case insensitive by default and finds across blocks', () => {
    expect(findMatches(doc, q('cat'))).toHaveLength(5);
  });
  it('matches case and whole words', () => {
    expect(findMatches(doc, q('cat', { matchCase: true }))).toHaveLength(3);
    expect(findMatches(doc, q('cat', { wholeWord: true }))).toHaveLength(4);
  });
  it('takes a regular expression, and rejects an invalid one', () => {
    expect(findMatches(doc, q('c[a-z]t', { regex: true }))).toHaveLength(5);
    expect(() => findMatches(doc, q('(', { regex: true }))).toThrow();
  });
  it('treats text literally unless asked', () => {
    const d = schema.node('doc', null, [para('a.c abc')]);
    expect(findMatches(d, q('a.c'))).toHaveLength(1);
    expect(findMatches(d, q('a.c', { regex: true }))).toHaveLength(2);
  });
  it('never matches an atom or an empty query, and skips empty matches', () => {
    expect(findMatches(doc, q(''))).toEqual([]);
    expect(findMatches(doc, q('x*', { regex: true }))).toEqual([]);
  });
  it('matches across a change of marks', () => {
    const d = schema.node('doc', null, [
      schema.node('paragraph', null, [
        schema.text('he'),
        schema.text('llo', [schema.marks.bold!.create()]),
      ]),
    ]);
    const [m] = findMatches(d, q('hello'));
    expect([m!.from, m!.to]).toEqual([1, 6]);
  });
});

describe('find and replace in a view', () => {
  it('counts, steps and wraps', async () => {
    const view = mount([para('one two one two one')]);
    const find = docFind({ current: view });
    expect(await find.search(q('one'))).toEqual({ count: 3, current: 0 });
    find.next();
    expect(findState(view.state)!.current).toBe(1);
    find.prev();
    find.prev();
    expect(findState(view.state)!.current).toBe(2);
    view.destroy();
  });

  it('draws the matches as decorations without changing the document', async () => {
    const view = mount([para('one two one')]);
    const before = view.state.doc;
    await docFind({ current: view }).search(q('one'));
    expect(view.dom.querySelectorAll('.td-find')).toHaveLength(2);
    expect(view.dom.querySelectorAll('.td-find-current')).toHaveLength(1);
    expect(view.state.doc).toBe(before);
    view.destroy();
  });

  it('replaces all in one undo step, keeping the marks', async () => {
    const view = mount([
      schema.node('paragraph', null, [schema.text('cat dog cat', [schema.marks.bold!.create()])]),
      para('a cat'),
    ]);
    const find = docFind({ current: view });
    await find.search(q('cat'));
    expect(await find.replace('tiger', true)).toBe(3);
    expect(view.state.doc.textContent).toBe('tiger dog tigera tiger');
    expect(view.state.doc.firstChild!.firstChild!.marks).toHaveLength(1);
    let s: EditorState = view.state;
    undo(s, (tr) => (s = s.apply(tr)));
    expect(s.doc.textContent).toBe('cat dog cata cat');
    view.destroy();
  });

  it('replaces one match and moves to the next', async () => {
    const view = mount([para('aa bb aa')]);
    const find = docFind({ current: view });
    await find.search(q('aa'));
    expect(await find.replace('x', false)).toBe(1);
    expect(view.state.doc.textContent).toBe('x bb aa');
    expect(findState(view.state)!.matches).toHaveLength(1);
    view.destroy();
  });

  it('expands groups of a regular expression', async () => {
    const view = mount([para('2026-12-05')]);
    const find = docFind({ current: view });
    await find.search(q('(\\d+)-(\\d+)-(\\d+)', { regex: true }));
    await find.replace('$3/$2/$1 ($&)', true);
    expect(view.state.doc.textContent).toBe('05/12/2026 (2026-12-05)');
    view.destroy();
  });

  it('deletes with an empty replacement, and an empty query clears the highlight', async () => {
    const view = mount([para('a b a')]);
    const find = docFind({ current: view });
    await find.search(q('a'));
    await find.replace('', true);
    expect(view.state.doc.textContent).toBe(' b ');
    expect(await find.search(q(''))).toEqual({ count: 0, current: -1 });
    view.destroy();
  });

  it('rejects an invalid expression', async () => {
    const view = mount([para('x')]);
    await expect(docFind({ current: view }).search(q('(', { regex: true }))).rejects.toBeInstanceOf(
      Error,
    );
    view.destroy();
  });
});

describe('limits and incremental updates', () => {
  initI18n('en');
  it('refuses a pattern that is too long, with a message the user can read', async () => {
    const view = mount([para('x')]);
    await expect(docFind({ current: view }).search(q('a'.repeat(501)))).rejects.toThrow(/too long/);
    view.destroy();
  });

  it('does not search a block past its limit', () => {
    const long = 'a'.repeat(100_000) + 'needle';
    const d = schema.node('doc', null, [para(long), para('needle')]);
    expect(findMatches(d, q('needle'))).toHaveLength(1);
  });

  it('after an edit looks again only where it happened, and the matches stay right', async () => {
    const view = mount([para('cat one'), para('two cat'), para('cat three')]);
    await docFind({ current: view }).search(q('cat'));
    expect(findState(view.state)!.matches).toHaveLength(3);
    const before = findState(view.state)!.matches;
    // typing in the middle paragraph: the other two matches are kept (moved), the middle one is searched again
    const mid = view.state.doc.child(0).nodeSize + 1;
    view.dispatch(view.state.tr.insertText('big ', mid));
    let ms = findState(view.state)!.matches;
    expect(ms.map((m) => view.state.doc.textBetween(m.from, m.to))).toEqual(['cat', 'cat', 'cat']);
    expect(ms[0]).toEqual(before[0]);
    expect(ms[2]!.from).toBe(before[2]!.from + 4);
    // breaking a word: a new match appears, deleting text removes one
    view.dispatch(view.state.tr.insertText('cat', mid));
    ms = findState(view.state)!.matches;
    expect(ms).toHaveLength(4);
    view.dispatch(view.state.tr.delete(1, 1 + 'cat one'.length));
    ms = findState(view.state)!.matches;
    expect(ms.map((m) => view.state.doc.textBetween(m.from, m.to))).toEqual(['cat', 'cat', 'cat']);
    // the full search gives the same answer as the incremental one
    const full = findMatches(view.state.doc, q('cat')).map((m) => [m.from, m.to]);
    expect(ms.map((m) => [m.from, m.to])).toEqual(full);
    view.destroy();
  });

  it('a join of two paragraphs finds a match across the new text', async () => {
    const view = mount([para('ca'), para('t')]);
    await docFind({ current: view }).search(q('cat'));
    expect(findState(view.state)!.matches).toHaveLength(0);
    view.dispatch(view.state.tr.delete(3, 5));
    expect(findState(view.state)!.matches).toHaveLength(1);
    view.destroy();
  });
});
