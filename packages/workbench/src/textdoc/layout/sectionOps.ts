// The edits of the sections that are transactions of the document (ADR-0083): a section break at the cursor, and the removal of
// one. The model of the sections (sections.ts) says what travels with the save; the paragraph that carries `sect` is what the
// engine writes the break from.
import { TextSelection, type EditorState, type Transaction } from '@milkdown/kit/prose/state';
import { schema } from '../schema';
import { TRACK_SKIP } from '../track';
import {
  addSection,
  newSectionId,
  removeSection,
  sectOf,
  sectionLayout,
  type SectionsModel,
} from './sections';
import type { BreakType } from './types';

/** The section the selection is in: its id and its place in the list. */
export function sectionAtSelection(
  state: EditorState,
  model: SectionsModel,
): { id: string; index: number } {
  const sl = sectionLayout(state.doc, model);
  const at = Math.min(
    Math.max(state.selection.$from.index(0), 0),
    Math.max(0, state.doc.childCount - 1),
  );
  const index = sl.blockSection[at] ?? sl.ids.length - 1;
  return { id: sl.ids[index] ?? model.finalId, index };
}

/** Whether a section break can be put at the selection (not where the paragraph already ends a section). */
export function canBreak(state: EditorState): boolean {
  const { $from } = state.selection;
  if (state.doc.childCount === 0) return false;
  const top = state.doc.child(Math.min($from.index(0), state.doc.childCount - 1));
  return sectOf(top) === null;
}

/**
 * A section break at the cursor: the text before it stays in the section that ends here, the text after it starts the
 * next one with the way `type` says. In a paragraph the paragraph is split; anywhere else (a list, a table) an empty
 * paragraph that ends the section goes after the block.
 */
export function sectionBreak(
  state: EditorState,
  model: SectionsModel,
  type: BreakType,
): { tr: Transaction; model: SectionsModel; id: string } | null {
  if (!canBreak(state)) return null;
  const { $from } = state.selection;
  const idx = Math.min($from.index(0), state.doc.childCount - 1);
  const node = state.doc.child(idx);
  const sl = sectionLayout(state.doc, model);
  const splits = sl.ids[sl.blockSection[idx] ?? sl.ids.length - 1] ?? model.finalId;
  const id = newSectionId(model);
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  const textblock = $from.depth === 1 && node.isTextblock;
  if (textblock) {
    const start = $from.before(1);
    const pos = $from.pos;
    tr.split(pos);
    const first = tr.doc.nodeAt(start);
    if (!first) return null;
    tr.setNodeMarkup(start, undefined, { ...first.attrs, sect: id });
    tr.setSelection(TextSelection.near(tr.doc.resolve(pos + 2)));
  } else {
    let start = 0;
    for (let i = 0; i < idx; i++) start += state.doc.child(i).nodeSize;
    tr.insert(start + node.nodeSize, schema.nodes.paragraph!.create({ sect: id }));
  }
  return { tr: tr.scrollIntoView(), model: addSection(model, id, splits, splits, type), id };
}

/** The paragraph that ends the section `id` stops ending it: the text joins the next section. */
export function removeBreak(
  state: EditorState,
  model: SectionsModel,
  id: string,
): { tr: Transaction; model: SectionsModel } | null {
  if (id === model.finalId) return null;
  let at = -1;
  let attrs: Record<string, unknown> = {};
  state.doc.forEach((n, off) => {
    if (at < 0 && sectOf(n) === id) {
      at = off;
      attrs = n.attrs;
    }
  });
  if (at < 0) return null;
  const tr = state.tr
    .setMeta(TRACK_SKIP, true)
    .setNodeMarkup(at, undefined, { ...attrs, sect: null });
  return { tr, model: removeSection(model, id) };
}
