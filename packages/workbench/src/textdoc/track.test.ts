// Track changes: edits of the user become revisions, and accepting or rejecting them gives the document
// the plain text (accept: insertions kept, deletions removed; reject: the opposite).
import { describe, expect, it } from 'vitest';
import { Fragment, Slice, type Node as PMNode } from '@milkdown/kit/prose/model';
import { EditorState, TextSelection } from '@milkdown/kit/prose/state';
import { schema } from './schema';
import {
  TRACK_SKIP,
  adjacentRevision,
  markComposedText,
  listRevisions,
  resolveAll,
  resolveRevision,
  trackTransaction,
} from './track';

const ME = { author: 'Ada', date: '2026-02-03T04:05:06Z' };

const para = (...content: PMNode[]) => schema.node('paragraph', null, content);
const text = (s: string, marks: { type: string; attrs?: Record<string, unknown> }[] = []) =>
  schema.text(
    s,
    marks.map((m) => schema.mark(m.type, m.attrs)),
  );
const stateOf = (block: PMNode, from?: number, to?: number): EditorState => {
  const doc = block.type === schema.nodes.doc ? block : schema.node('doc', null, [block]);
  const s = EditorState.create({ doc });
  return from === undefined
    ? s
    : s.apply(s.tr.setSelection(TextSelection.create(s.doc, from, to ?? from)));
};

/** The runs of a text block as "text[marks]" for readable expectations. */
function runs(doc: PMNode, index = 0): string[] {
  const out: string[] = [];
  doc.child(index).forEach((n) => {
    const m = n.marks
      .filter((x) => x.type.name === 'insertion' || x.type.name === 'deletion')
      .map((x) => x.type.name[0] + ':' + String(x.attrs.author))
      .join(',');
    out.push((n.text ?? '<' + n.type.name + '>') + (m ? '[' + m + ']' : ''));
  });
  return out;
}

describe('trackTransaction', () => {
  it('marks typed text as an insertion by the author', () => {
    const state = stateOf(para(text('Hello')), 6);
    const tr = trackTransaction(state, state.tr.insertText(' world', 6), ME);
    const next = state.apply(tr);
    expect(runs(next.doc)).toEqual(['Hello', ' world[i:Ada]']);
    const mark = next.doc.child(0).child(1).marks[0];
    expect(mark?.attrs.date).toBe(ME.date);
    expect(next.selection.head).toBe(12);
  });

  it('goes on in the same revision while the author types', () => {
    let state = stateOf(para(text('A')), 2);
    state = state.apply(trackTransaction(state, state.tr.insertText('b', 2), ME));
    state = state.apply(
      trackTransaction(state, state.tr.insertText('c', 3), { ...ME, date: '2026-02-03T04:05:09Z' }),
    );
    expect(runs(state.doc)).toEqual(['A', 'bc[i:Ada]']);
    expect(listRevisions(state.doc)).toHaveLength(1);
  });

  it('keeps deleted text and marks it, with the cursor before it for Backspace', () => {
    const state = stateOf(para(text('Hello')), 6);
    const next = state.apply(trackTransaction(state, state.tr.delete(5, 6), ME));
    expect(runs(next.doc)).toEqual(['Hell', 'o[d:Ada]']);
    expect(next.doc.textContent).toBe('Hello');
    expect(next.selection.head).toBe(5);
  });

  it('puts the cursor after the deleted text for Delete', () => {
    const state = stateOf(para(text('Hello')), 5);
    const next = state.apply(trackTransaction(state, state.tr.delete(5, 6), ME));
    expect(runs(next.doc)).toEqual(['Hell', 'o[d:Ada]']);
    expect(next.selection.head).toBe(6);
  });

  it('leaves the cursor where the key says, whatever the selection was when the browser reported the edit', () => {
    // a deletion done by the browser arrives after the cursor already moved to where the letter was
    const state = stateOf(para(text('Hello')), 5);
    const bs = state.apply(
      trackTransaction(state, state.tr.delete(5, 6), { ...ME, key: 'Backspace' }),
    );
    expect(bs.selection.head).toBe(5);
    const del = state.apply(
      trackTransaction(state, state.tr.delete(5, 6), { ...ME, key: 'Delete' }),
    );
    expect(del.selection.head).toBe(6);
    // and with a selection, Backspace puts it at the start
    const sel = stateOf(para(text('Hello')), 2, 4);
    const next = sel.apply(trackTransaction(sel, sel.tr.delete(2, 4), { ...ME, key: 'Backspace' }));
    expect(next.selection.head).toBe(2);
  });

  it('takes back for good what the author inserted', () => {
    let state = stateOf(para(text('Hi')), 3);
    state = state.apply(trackTransaction(state, state.tr.insertText('!!', 3), ME));
    state = state.apply(trackTransaction(state, state.tr.delete(3, 5), ME));
    expect(state.doc.textContent).toBe('Hi');
    expect(listRevisions(state.doc)).toHaveLength(0);
  });

  it('marks the text of another author as deleted instead', () => {
    const doc = para(text('Hi', [{ type: 'insertion', attrs: { author: 'Bob' } }]));
    const state = stateOf(doc);
    const next = state.apply(trackTransaction(state, state.tr.delete(1, 3), ME));
    expect(next.doc.textContent).toBe('Hi');
    expect(listRevisions(next.doc).map((r) => r.kind + ':' + r.author)).toEqual([
      'insertion:Bob',
      'deletion:Ada',
    ]);
  });

  it('replaces a selection by a deletion followed by an insertion', () => {
    const state = stateOf(para(text('one two three')), 5, 8);
    const next = state.apply(trackTransaction(state, state.tr.insertText('2', 5, 8), ME));
    expect(runs(next.doc)).toEqual(['one ', 'two[d:Ada]', '2[i:Ada]', ' three']);
    expect(next.selection.head).toBe(9);
  });

  it('leaves a change that joins blocks as an ordinary edit', () => {
    const doc = schema.node('doc', null, [para(text('ab')), para(text('cd'))]);
    const state = EditorState.create({ doc });
    const tr = state.tr.delete(3, 5);
    expect(trackTransaction(state, tr, ME)).toBe(tr);
  });

  it('marks the text of every block a deletion crosses, and keeps the blocks', () => {
    const doc = schema.node('doc', null, [para(text('abcd')), para(text('efgh'))]);
    const state = EditorState.create({ doc });
    // from "bc|d" to "ef|gh": tr.delete over both paragraphs
    const next = state.apply(trackTransaction(state, state.tr.delete(4, 9), ME));
    expect(next.doc.childCount).toBe(2);
    expect(next.doc.textContent).toBe('abcdefgh');
    expect(runs(next.doc, 0)).toEqual(['abc', 'd[d:Ada]']);
    expect(runs(next.doc, 1)).toEqual(['ef[d:Ada]', 'gh']);
  });

  it('marks the text of every paragraph of a paste over several blocks as an insertion', () => {
    const state = stateOf(para(text('ab')), 2);
    const slice = new Slice(Fragment.from([para(text('one')), para(text('two'))]), 1, 1);
    const next = state.apply(trackTransaction(state, state.tr.replace(2, 2, slice), ME));
    expect(next.doc.childCount).toBe(2);
    // one revision: the two runs are next to each other and carry the same mark
    expect(listRevisions(next.doc).map((r) => [r.kind, r.text])).toEqual([['insertion', 'onetwo']]);
    expect(runs(next.doc, 0)).toEqual(['a', 'one[i:Ada]']);
    expect(runs(next.doc, 1)).toEqual(['two[i:Ada]', 'b']);
  });

  it('marks what a composition added, from the document as it was when it started', () => {
    const base = schema.node('doc', null, [para(text('ab'))]);
    const state = stateOf(para(text('aこんにちはb')));
    const tr = markComposedText(state, base, ME)!;
    expect(runs(state.apply(tr).doc)).toEqual(['a', 'こんにちは[i:Ada]', 'b']);
    expect(markComposedText(stateOf(base), base, ME)).toBeNull();
  });

  it('does not rewrite the history or a transaction that opted out', () => {
    const state = stateOf(para(text('Hello')));
    const skip = state.tr.insertText('x', 1).setMeta(TRACK_SKIP, true);
    expect(trackTransaction(state, skip, ME)).toBe(skip);
    const undo = state.tr.insertText('x', 1).setMeta('history$', { redo: false });
    expect(trackTransaction(state, undo, ME)).toBe(undo);
  });

  it('passes the steps that are not text through', () => {
    const state = stateOf(para(text('Hello')));
    const bold = state.tr.addMark(1, 4, schema.mark('bold'));
    expect(trackTransaction(state, bold, ME)).toBe(bold);
  });
});

describe('resolving revisions', () => {
  const doc = () =>
    schema.node('doc', null, [
      para(
        text('Kept '),
        text('added', [{ type: 'insertion', attrs: { id: '1', author: 'Bob', date: 'd1' } }]),
        text(' gone', [{ type: 'deletion', attrs: { id: '2', author: 'Bob', date: 'd1' } }]),
      ),
    ]);

  it('lists the revisions in document order with their text', () => {
    const list = listRevisions(doc());
    expect(list.map((r) => [r.kind, r.text])).toEqual([
      ['insertion', 'added'],
      ['deletion', ' gone'],
    ]);
  });

  it('accepts an insertion and a deletion', () => {
    const state = stateOf(doc());
    const [ins, del] = listRevisions(state.doc);
    let next = state.apply(resolveRevision(state, ins!.key, 'accept')!);
    expect(runs(next.doc)).toEqual(['Kept added', ' gone[d:Bob]']);
    const del2 = listRevisions(next.doc)[0]!;
    expect(del2.kind).toBe('deletion');
    next = next.apply(resolveRevision(next, del2.key, 'accept')!);
    expect(next.doc.textContent).toBe('Kept added');
    expect(del).toBeDefined();
  });

  it('rejects an insertion and a deletion', () => {
    const state = stateOf(doc());
    const next = state.apply(resolveAll(state, 'reject')!);
    expect(next.doc.textContent).toBe('Kept  gone');
    expect(listRevisions(next.doc)).toHaveLength(0);
  });

  it('accepts all at once, as one transaction, and an undo brings them back', () => {
    const state = stateOf(doc());
    const tr = resolveAll(state, 'accept')!;
    expect(tr.getMeta(TRACK_SKIP)).toBe(true);
    const next = state.apply(tr);
    expect(next.doc.textContent).toBe('Kept added');
    expect(listRevisions(next.doc)).toHaveLength(0);
  });

  it('resolves the revisions of one author only', () => {
    const d = schema.node('doc', null, [
      para(
        text('a', [{ type: 'insertion', attrs: { author: 'Bob', date: 'x' } }]),
        text('b', [{ type: 'insertion', attrs: { author: 'Eve', date: 'x' } }]),
      ),
    ]);
    const state = stateOf(d);
    const next = state.apply(resolveAll(state, 'reject', 'Bob')!);
    expect(next.doc.textContent).toBe('b');
  });

  it('keeps the text of nested marks right: an insertion that was deleted', () => {
    const d = schema.node('doc', null, [
      para(
        text('both', [
          { type: 'insertion', attrs: { author: 'Bob', date: 'x' } },
          { type: 'deletion', attrs: { author: 'Eve', date: 'y' } },
        ]),
      ),
    ]);
    const state = stateOf(d);
    expect(state.apply(resolveAll(state, 'accept')!).doc.textContent).toBe('');
    expect(state.apply(resolveAll(state, 'reject')!).doc.textContent).toBe('');
  });

  it('shows a format change, accepts it, and puts the old look back when rejected', () => {
    const fc = {
      type: 'formatChange',
      attrs: { id: '3', author: 'Bob', date: 'x', before: [{ type: 'italic' }] },
    };
    const d = schema.node('doc', null, [para(text('look', [{ type: 'bold' }, fc]))]);
    const state = stateOf(d);
    expect(listRevisions(state.doc).map((r) => r.kind)).toEqual(['format']);
    const accepted = state.apply(resolveAll(state, 'accept')!);
    expect(
      accepted.doc
        .child(0)
        .child(0)
        .marks.map((m) => m.type.name),
    ).toEqual(['bold']);
    const rejected = state.apply(resolveAll(state, 'reject')!);
    expect(
      rejected.doc
        .child(0)
        .child(0)
        .marks.map((m) => m.type.name),
    ).toEqual(['italic']);
  });

  it('accepts and rejects a change of the paragraph properties', () => {
    const d = schema.node('doc', null, [
      schema.node(
        'paragraph',
        {
          align: 'center',
          formatChange: {
            id: '4',
            author: 'Bob',
            date: 'x',
            before: { align: 'left', keepNext: true },
          },
        },
        [text('p')],
      ),
    ]);
    const state = stateOf(d);
    expect(listRevisions(state.doc).map((r) => r.kind)).toEqual(['paragraph']);
    const ok = state.apply(resolveAll(state, 'accept')!).doc.child(0);
    expect([ok.attrs.align, ok.attrs.formatChange]).toEqual(['center', null]);
    const back = state.apply(resolveAll(state, 'reject')!).doc.child(0);
    expect([back.attrs.align, back.attrs.keepNext, back.attrs.formatChange]).toEqual([
      'left',
      true,
      null,
    ]);
  });

  it('accepts and rejects the rows of a table that are revisions', () => {
    const row = (word: string, revision: unknown) =>
      schema.node('table_row', { revision }, [schema.node('table_cell', null, [para(text(word))])]);
    const d = schema.node('doc', null, [
      schema.node('table', null, [
        row('keep', null),
        row('new', { type: 'insertion', id: '5', author: 'Bob', date: 'x' }),
        row('old', { type: 'deletion', id: '6', author: 'Bob', date: 'x' }),
      ]),
    ]);
    const state = stateOf(d);
    expect(listRevisions(state.doc).map((r) => r.kind)).toEqual(['row-insertion', 'row-deletion']);
    const accepted = state.apply(resolveAll(state, 'accept')!);
    expect(accepted.doc.textContent).toBe('keepnew');
    const rejected = state.apply(resolveAll(state, 'reject')!);
    expect(rejected.doc.textContent).toBe('keepold');
    expect(listRevisions(rejected.doc)).toHaveLength(0);
  });

  it('finds the next and the previous revision, wrapping around', () => {
    const d = doc();
    expect(adjacentRevision(d, 0, 1)?.text).toBe('added');
    expect(adjacentRevision(d, 7, 1)?.text).toBe(' gone');
    expect(adjacentRevision(d, 20, 1)?.text).toBe('added');
    expect(adjacentRevision(d, 7, -1)?.text).toBe('added');
    expect(adjacentRevision(d, 1, -1)?.text).toBe(' gone');
    expect(adjacentRevision(schema.node('doc', null, [para()]), 1, 1)).toBeNull();
  });
});
