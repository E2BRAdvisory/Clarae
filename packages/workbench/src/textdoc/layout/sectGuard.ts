// Keeps the ids of the sections right while the document is edited (ADR-0083): a paragraph that ends a section carries
// `sect`, and an id belongs to one paragraph of the body. Enter in the middle of such a paragraph and a paste copy the
// attribute; the last paragraph in document order keeps it (it ends the section), and a paragraph that is not a child of the
// document (in a list or a cell) cannot end a section.
import { Plugin } from '@milkdown/kit/prose/state';

export function sectGuard(): Plugin {
  return new Plugin({
    appendTransaction(trs, _old, state) {
      if (!trs.some((t) => t.docChanged)) return null;
      const holders: { pos: number; id: string; top: boolean; attrs: Record<string, unknown> }[] =
        [];
      state.doc.descendants((node, pos, parent) => {
        const id: unknown = node.attrs.sect;
        if (typeof id === 'string' && id !== '')
          holders.push({
            pos,
            id,
            top: parent === state.doc,
            attrs: node.attrs,
          });
        return !node.isTextblock;
      });
      if (holders.length === 0) return null;
      const lastOf = new Map<string, number>();
      holders.forEach((h, i) => {
        if (h.top) lastOf.set(h.id, i);
      });
      const tr = state.tr;
      holders.forEach((h, i) => {
        if (h.top && lastOf.get(h.id) === i) return;
        tr.setNodeMarkup(h.pos, undefined, { ...h.attrs, sect: null });
      });
      return tr.steps.length > 0 ? tr : null;
    },
  });
}
