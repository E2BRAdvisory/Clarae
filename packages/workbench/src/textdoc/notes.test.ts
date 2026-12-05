// Footnotes and endnotes: references in the body, the text of each note beside it, written whole.
import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { EditorState, TextSelection } from '@milkdown/kit/prose/state';
import {
  dedupeRefs,
  emptyNoteDoc,
  insertNote,
  noteLabel,
  noteRefs,
  notesInput,
  parseNotes,
  referencedNotes,
  setNoteDoc,
  type NotesModel,
} from './notes';
import { schema } from './schema';

const para = (...c: PMNode[]) => schema.node('paragraph', null, c);
const noteDoc = (t: string) => schema.node('doc', null, [para(schema.text(t))]);
const stateOf = (p: PMNode, at = 1): EditorState => {
  const s = EditorState.create({ doc: schema.node('doc', null, [p]) });
  return s.apply(s.tr.setSelection(TextSelection.create(s.doc, at)));
};

describe('notes', () => {
  it('reads the notes of the engine, a locked one without a document', () => {
    const m = parseNotes({
      footnotes: [
        { id: '1', doc: JSON.stringify(noteDoc('a').toJSON()) },
        { id: '2', locked: true },
      ],
      endnotes: [],
    } as never);
    expect(m.footnote.map((n) => [n.id, n.locked, n.doc?.textContent ?? null])).toEqual([
      ['1', false, 'a'],
      ['2', true, null],
    ]);
    expect(m.touched).toBe(false);
  });

  it('inserts a reference at the end of the selection with an empty note', () => {
    const state = stateOf(para(schema.text('Text')), 3);
    const r = insertNote(state, parseNotes(undefined), 'footnote')!;
    const next = state.apply(r.tr);
    expect(noteRefs(next.doc)).toEqual([{ kind: 'footnote', id: r.id, pos: 3 }]);
    expect(r.model.footnote[0]?.doc?.textContent).toBe('');
    expect(r.model.touched).toBe(true);
  });

  it('numbers notes by their references, not by when they were added', () => {
    const doc = schema.node('doc', null, [
      para(
        schema.nodes.footnote_ref!.create({ id: 'b' }),
        schema.nodes.footnote_ref!.create({ id: 'a' }),
        schema.nodes.endnote_ref!.create({ id: 'e' }),
      ),
    ]);
    const model = {
      footnote: [
        { id: 'a', doc: noteDoc('A'), locked: false },
        { id: 'b', doc: noteDoc('B'), locked: false },
      ],
      endnote: [{ id: 'e', doc: noteDoc('E'), locked: false }],
      touched: false,
    };
    expect(referencedNotes(doc, model, 'footnote').map((x) => [x.number, x.note.id])).toEqual([
      [1, 'b'],
      [2, 'a'],
    ]);
    expect(referencedNotes(doc, model, 'endnote').map((x) => x.note.id)).toEqual(['e']);
  });

  it('labels footnotes in decimal and endnotes in lower roman', () => {
    expect([1, 2, 12].map((n) => noteLabel('footnote', n))).toEqual(['1', '2', '12']);
    expect([1, 4, 9, 14, 2026].map((n) => noteLabel('endnote', n))).toEqual([
      'i',
      'iv',
      'ix',
      'xiv',
      'mmxxvi',
    ]);
  });

  it('writes nothing until a note is touched, then every note that is referenced', () => {
    const doc = schema.node('doc', null, [para(schema.nodes.footnote_ref!.create({ id: 'a' }))]);
    let model: NotesModel = {
      footnote: [
        { id: 'a', doc: noteDoc('A'), locked: false },
        { id: 'gone', doc: noteDoc('X'), locked: false },
        { id: 'l', doc: null, locked: true },
      ],
      endnote: [],
      touched: false,
    };
    expect(notesInput(model, doc)).toBeNull();
    model = setNoteDoc(model, 'footnote', 'a', noteDoc('A2'));
    const input = notesInput(model, doc)!;
    expect(input.footnotes.map((n) => n.id)).toEqual(['a']);
    expect(JSON.parse(input.footnotes[0]!.doc)).toEqual(noteDoc('A2').toJSON());
    expect(input.endnotes).toEqual([]);
  });

  it('gives a pasted reference a note of its own', () => {
    const doc = schema.node('doc', null, [
      para(
        schema.nodes.footnote_ref!.create({ id: 'a' }),
        schema.nodes.footnote_ref!.create({ id: 'a' }),
      ),
    ]);
    const state = EditorState.create({ doc });
    const model = {
      footnote: [{ id: 'a', doc: noteDoc('A'), locked: false }],
      endnote: [],
      touched: false,
    };
    const fixed = dedupeRefs(state, model)!;
    const next = state.apply(fixed.tr);
    const ids = noteRefs(next.doc).map((r) => r.id);
    expect(new Set(ids).size).toBe(2);
    expect(fixed.model.footnote.map((n) => n.doc?.textContent)).toEqual(['A', 'A']);
    expect(dedupeRefs(next, fixed.model)).toBeNull();
  });

  it('drops a repeated reference to a note it cannot copy', () => {
    const doc = schema.node('doc', null, [
      para(
        schema.nodes.footnote_ref!.create({ id: 'l' }),
        schema.nodes.footnote_ref!.create({ id: 'l' }),
      ),
    ]);
    const state = EditorState.create({ doc });
    const model = { footnote: [{ id: 'l', doc: null, locked: true }], endnote: [], touched: false };
    const fixed = dedupeRefs(state, model)!;
    expect(noteRefs(state.apply(fixed.tr).doc)).toHaveLength(1);
  });

  it('starts a note as one empty paragraph', () => {
    expect(emptyNoteDoc().textContent).toBe('');
    expect(emptyNoteDoc().childCount).toBe(1);
  });
});
