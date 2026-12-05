// The outline (headings) and the table of contents of the document (ADR-0080).
//
// The engine cannot create a bookmark or a TOC field (a table of contents that comes from Word is an
// opaque block, kept as it is), so the table of contents the editor inserts is made of ordinary
// paragraphs the engine models without loss: one per heading, in the style TOC1…TOC6 (added to the file
// when it has none), the text of the heading, a tab and the page number, with a right tab stop with a dot
// leader at the width of the text. Updating finds those paragraphs again by their style. The page numbers
// are an estimate of the layout (the real pagination is the office suite's, ADR-0076).
import { Fragment, type Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState, Transaction } from '@milkdown/kit/prose/state';
import { schema } from './schema';
import { defaultParagraphStyle, type StyleDef } from './styles';

export interface OutlineItem {
  level: number;
  text: string;
  /** Position of the heading in the document. */
  pos: number;
}

/** The headings of the document in reading order (those of lists and cells too). */
export function outlineOf(doc: PMNode): OutlineItem[] {
  const out: OutlineItem[] = [];
  doc.descendants((node, pos) => {
    if (node.type === schema.nodes.heading) {
      out.push({
        level: Math.min(6, Math.max(1, Number(node.attrs.level) || 1)),
        text: node.textContent.trim(),
        pos,
      });
      return false;
    }
    return !node.isTextblock;
  });
  return out;
}

const TOC_STYLE = /^TOC([1-6])$/i;
export const tocStyleId = (level: number): string => `TOC${level}`;

/** A paragraph the editor made for a table of contents. */
export const isTocEntry = (node: PMNode): boolean =>
  node.type === schema.nodes.paragraph &&
  typeof node.attrs.style === 'string' &&
  TOC_STYLE.test(node.attrs.style);

/** The first run of consecutive table-of-contents paragraphs at the top level, or null. */
export function findToc(doc: PMNode): { from: number; to: number } | null {
  let from = -1;
  let to = -1;
  let pos = 0;
  for (let i = 0; i < doc.childCount; i++) {
    const child = doc.child(i);
    if (isTocEntry(child)) {
      if (from < 0) from = pos;
      to = pos + child.nodeSize;
    } else if (from >= 0) break;
    pos += child.nodeSize;
  }
  return from < 0 ? null : { from, to };
}

/** Whether the document has a table of contents of the file (a TOC field of Word) the editor cannot rewrite. */
export function hasForeignToc(doc: PMNode): boolean {
  let found = false;
  doc.forEach((n) => {
    if (n.type === schema.nodes.opaque_block && n.attrs.kind === 'field') found = true;
  });
  return found;
}

/** The TOC1…TOC6 styles the file lacks, in the style of the default paragraph. */
export function missingTocStyles(
  styles: readonly StyleDef[],
  levels: readonly number[],
): StyleDef[] {
  const have = new Set(styles.map((s) => s.id.toLowerCase()));
  const base = defaultParagraphStyle(styles);
  return levels
    .filter((l) => !have.has(tocStyleId(l).toLowerCase()))
    .map((l) => ({
      id: tocStyleId(l),
      name: `toc ${l}`,
      kind: 'paragraph',
      ...(base ? { basedOn: base.id } : {}),
      pPr: { indent: { left: (l - 1) * 220 }, spacing: { after: 100 } },
    }));
}

export interface TocOptions {
  /** The deepest heading level listed (1 to 6). */
  maxLevel?: number;
  /** The page of a heading at a position of the document (its number as the section shows it). */
  pageOf: (pos: number) => number | string;
  /** Width of the text area in twips: where the right tab stop sits. */
  textWidth: number;
}

/** The levels a table of contents of `doc` uses. */
export function tocLevels(doc: PMNode, maxLevel = 3): number[] {
  return [
    ...new Set(
      outlineOf(doc)
        .filter((i) => i.text !== '' && i.level <= maxLevel)
        .map((i) => i.level),
    ),
  ].sort();
}

/** The paragraphs of a table of contents for the headings of `doc`. */
export function tocEntries(doc: PMNode, o: TocOptions): PMNode[] {
  const max = o.maxLevel ?? 3;
  return outlineOf(doc)
    .filter((i) => i.text !== '' && i.level <= max)
    .map((item) =>
      schema.node(
        'paragraph',
        {
          style: tocStyleId(item.level),
          tabs: [{ pos: Math.max(720, Math.round(o.textWidth)), align: 'right', leader: 'dot' }],
        },
        [schema.text(item.text), schema.node('tab'), schema.text(String(o.pageOf(item.pos)))],
      ),
    );
}

/**
 * Inserts a table of contents at the cursor (after the block it is in), or replaces the one there is.
 * Returns null when the document has no headings, or has a table of contents of its own the editor
 * cannot rewrite (the caller says so).
 */
export function tocTransaction(
  state: EditorState,
  o: TocOptions,
): { tr: Transaction; updated: boolean } | { problem: 'none' | 'foreign' } {
  const entries = tocEntries(state.doc, o);
  if (entries.length === 0) return { problem: 'none' };
  const existing = findToc(state.doc);
  if (!existing && hasForeignToc(state.doc)) return { problem: 'foreign' };
  const tr = state.tr;
  if (existing) {
    tr.replaceWith(existing.from, existing.to, Fragment.from(entries));
    return { tr, updated: true };
  }
  const { $from } = state.selection;
  const at = $from.depth >= 1 ? $from.after(1) : 0;
  tr.insert(at, Fragment.from(entries));
  return { tr, updated: false };
}
