// Where a position of the document is in the blocks the layout works on.
import type { Node as PMNode } from '@milkdown/kit/prose/model';

/** The top-level block a position is in and the position relative to the start of that block. */
export function locate(doc: PMNode, pos: number): { block: number; rel: number } {
  if (doc.childCount === 0) return { block: 0, rel: 0 };
  const p = Math.min(Math.max(pos, 0), doc.content.size);
  const $p = doc.resolve(p);
  if ($p.depth >= 1) return { block: $p.index(0), rel: p - $p.before(1) };
  // between blocks: the position is the start of the next one, or the end of the last
  if ($p.index(0) >= doc.childCount) {
    const last = doc.lastChild!;
    return { block: doc.childCount - 1, rel: last.nodeSize };
  }
  return { block: $p.index(0), rel: 0 };
}
