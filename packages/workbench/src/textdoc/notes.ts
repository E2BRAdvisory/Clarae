// Footnotes and endnotes (ADR-0080, wave 2). The body holds the references (the nodes footnote_ref and
// endnote_ref); the text of each note is a document of the same schema, kept here and edited in the notes area
// under the page. A note is written back whole (SaveDocxFull.notes) whenever any was touched; deleting a note is
// deleting its reference (the engine drops a note nothing refers to). Numbers are not stored: they are the order
// of the references in the body, drawn with CSS counters.
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState, Transaction } from '@milkdown/kit/prose/state';
import type { OfficeModel } from '../app/api';
import { docJSON, parseDoc } from './editing';
import { schema } from './schema';
import { TRACK_SKIP } from './track';

export type NoteKind = 'footnote' | 'endnote';
export const NOTE_KINDS: readonly NoteKind[] = ['footnote', 'endnote'];

export interface NoteModel {
  id: string;
  /** The text of the note; null for a locked one (content the editor cannot rewrite). */
  doc: PMNode | null;
  locked: boolean;
}

export interface NotesModel {
  footnote: NoteModel[];
  endnote: NoteModel[];
  /** A note was added or edited: the notes travel with the save from then on. */
  touched: boolean;
}

export const emptyNoteDoc = (): PMNode => schema.node('doc', null, [schema.node('paragraph')]);

const noteOf = (n: OfficeModel.DocxNote): NoteModel => {
  if (n.locked === true || n.doc === undefined || n.doc === '')
    return { id: n.id, doc: null, locked: true };
  try {
    return { id: n.id, doc: parseDoc(n.doc), locked: false };
  } catch {
    // a note that does not fit the schema is one the editor cannot rewrite
    return { id: n.id, doc: null, locked: true };
  }
};

export function parseNotes(notes: OfficeModel.DocxNotes | undefined): NotesModel {
  return {
    footnote: (notes?.footnotes ?? []).map(noteOf),
    endnote: (notes?.endnotes ?? []).map(noteOf),
    touched: false,
  };
}

export interface NoteRef {
  kind: NoteKind;
  id: string;
  pos: number;
}

/** The references of the body, in document order. */
export function noteRefs(doc: PMNode): NoteRef[] {
  const out: NoteRef[] = [];
  doc.descendants((node, pos) => {
    if (!node.isInline) return true;
    if (node.type === schema.nodes.footnote_ref)
      out.push({ kind: 'footnote', id: String(node.attrs.id), pos });
    else if (node.type === schema.nodes.endnote_ref)
      out.push({ kind: 'endnote', id: String(node.attrs.id), pos });
    return false;
  });
  return out;
}

/** The notes the body refers to, in the order of their references, each once. */
export function referencedNotes(
  doc: PMNode,
  model: NotesModel,
  kind: NoteKind,
): { note: NoteModel; number: number }[] {
  const seen = new Set<string>();
  const out: { note: NoteModel; number: number }[] = [];
  for (const r of noteRefs(doc)) {
    if (r.kind !== kind || seen.has(r.id)) continue;
    seen.add(r.id);
    const note = model[kind].find((n) => n.id === r.id);
    if (note) out.push({ note, number: out.length + 1 });
  }
  return out;
}

const ROMAN: [number, string][] = [
  [1000, 'm'],
  [900, 'cm'],
  [500, 'd'],
  [400, 'cd'],
  [100, 'c'],
  [90, 'xc'],
  [50, 'l'],
  [40, 'xl'],
  [10, 'x'],
  [9, 'ix'],
  [5, 'v'],
  [4, 'iv'],
  [1, 'i'],
];

/** The number a note shows: 1, 2, 3 for footnotes and i, ii, iii for endnotes (as the CSS counters draw). */
export function noteLabel(kind: NoteKind, n: number): string {
  if (kind === 'footnote') return String(n);
  let rest = Math.max(1, Math.floor(n));
  let out = '';
  for (const [v, s] of ROMAN)
    while (rest >= v) {
      out += s;
      rest -= v;
    }
  return out;
}

let counter = 0;
/** A fresh id for a note (the engine gives it the next free number and keeps the string for the session). */
export const newNoteId = (kind: NoteKind): string =>
  `${kind[0]}${Date.now().toString(36)}${(counter++).toString(36)}`;

/** Inserts the reference of a new note at the end of the selection, with an empty note in the model. */
export function insertNote(
  state: EditorState,
  model: NotesModel,
  kind: NoteKind,
): { tr: Transaction; model: NotesModel; id: string } | null {
  const pos = state.selection.to;
  if (!state.doc.resolve(pos).parent.inlineContent) return null;
  const id = newNoteId(kind);
  const node = schema.nodes[kind + '_ref']!.create({ id });
  const tr = state.tr.insert(pos, node).setMeta(TRACK_SKIP, true);
  return {
    tr,
    id,
    model: {
      ...model,
      [kind]: [...model[kind], { id, doc: emptyNoteDoc(), locked: false }],
      touched: true,
    },
  };
}

/** The model with the text of a note replaced. */
export function setNoteDoc(model: NotesModel, kind: NoteKind, id: string, doc: PMNode): NotesModel {
  return {
    ...model,
    [kind]: model[kind].map((n) => (n.id === id && !n.locked ? { ...n, doc } : n)),
    touched: true,
  };
}

/**
 * A reference pasted or dragged inside the document repeats an id; each note has one reference, so the copy
 * gets a note of its own (a copy of the text), or is dropped when the note cannot be copied (locked).
 */
export function dedupeRefs(
  state: EditorState,
  model: NotesModel,
): { tr: Transaction; model: NotesModel } | null {
  const seen = new Set<string>();
  const repeats: NoteRef[] = [];
  for (const r of noteRefs(state.doc)) {
    const key = r.kind + ':' + r.id;
    if (seen.has(key)) repeats.push(r);
    else seen.add(key);
  }
  if (repeats.length === 0) return null;
  const tr = state.tr.setMeta(TRACK_SKIP, true).setMeta('addToHistory', false);
  let next = model;
  for (const r of [...repeats].reverse()) {
    const source = next[r.kind].find((n) => n.id === r.id);
    if (!source || source.locked || !source.doc) {
      tr.delete(r.pos, r.pos + 1);
      continue;
    }
    const id = newNoteId(r.kind);
    tr.setNodeMarkup(r.pos, undefined, { id });
    next = {
      ...next,
      [r.kind]: [...next[r.kind], { id, doc: source.doc, locked: false }],
      touched: true,
    };
  }
  return { tr, model: next };
}

/** What SaveDocxFull.notes takes: every note that can be rewritten, or null when none was touched. */
export function notesInput(
  model: NotesModel,
  doc: PMNode,
): { footnotes: { id: string; doc: string }[]; endnotes: { id: string; doc: string }[] } | null {
  if (!model.touched) return null;
  const refs = noteRefs(doc);
  const list = (kind: NoteKind): { id: string; doc: string }[] =>
    model[kind]
      .filter(
        (n) => !n.locked && n.doc !== null && refs.some((r) => r.kind === kind && r.id === n.id),
      )
      .map((n) => ({ id: n.id, doc: docJSON(n.doc as PMNode) }));
  return { footnotes: list('footnote'), endnotes: list('endnote') };
}
