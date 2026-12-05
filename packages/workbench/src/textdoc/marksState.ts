// Reading and setting marks in the state of the document editor (split from editing.ts so the format
// commands can use them without a cycle).
import type { Mark, MarkType } from '@milkdown/kit/prose/model';
import type { Command, EditorState, Transaction } from '@milkdown/kit/prose/state';

/** The marks the next typed character would get, or those of the first text of the selection. */
export function activeMarks(state: EditorState): readonly Mark[] {
  const { empty, $from, from, to } = state.selection;
  if (empty) return state.storedMarks ?? $from.marks();
  let found: readonly Mark[] | null = null;
  state.doc.nodesBetween(from, to, (node) => {
    if (found) return false;
    if (node.isText) found = node.marks;
    return true;
  });
  return found ?? [];
}

export const markOf = (state: EditorState, type: MarkType): Mark | undefined =>
  activeMarks(state).find((m) => m.type === type);

/** Puts a mark with attributes over the selection of `state` (or for the next typing) in `tr`; null removes it. */
export function applyMark(
  tr: Transaction,
  state: EditorState,
  type: MarkType,
  attrs: Record<string, unknown> | null,
): void {
  const { empty, ranges, $from } = state.selection;
  if (empty) {
    const kept = type.removeFromSet(state.storedMarks ?? $from.marks());
    tr.setStoredMarks(attrs ? type.create(attrs).addToSet(kept) : kept);
  } else {
    for (const r of ranges) {
      tr.removeMark(r.$from.pos, r.$to.pos, type);
      if (attrs) tr.addMark(r.$from.pos, r.$to.pos, type.create(attrs));
    }
  }
}

/** Sets a mark with attributes over the selection (or for the next typing); null removes it. */
export const setMark =
  (type: MarkType, attrs: Record<string, unknown> | null): Command =>
  (state, dispatch) => {
    if (dispatch) {
      const tr = state.tr;
      applyMark(tr, state, type, attrs);
      dispatch(tr.scrollIntoView());
    }
    return true;
  };
