// The measure of the body on the DOM (ADR-0083, decision 1): each top-level block of the document is serialized with the schema's
// own serializer (DOM calls, no markup parsed) into a container out of sight that has the width of the text area and the
// stylesheet of the editor, and its height is read. The lines of a paragraph, which a page break may fall between, are read
// only when a block needs them (Range.getClientRects), so a document of a hundred pages costs a pass over the heights and a
// pass over the lines of the paragraphs that cross a boundary.
//
// What is measured is kept by the identity of the node and the width: a block that did not change is not measured again, and
// its DOM stays in the container so its lines can still be read. The container is pruned at the end of every pass.
import { DOMSerializer, type Node as PMNode } from '@milkdown/kit/prose/model';
import { schema } from '../schema';
import type { BlockKind, MeasuredBlock, NoteHeight, Unit } from './types';

/** A footnote reference of a block: the note and its position relative to the start of the block. */
export interface NoteRefPos {
  id: string;
  rel: number;
}

interface Geom {
  h: number;
  offset: number;
  breakAfter?: boolean;
}

interface Entry {
  el: HTMLElement;
  kind: BlockKind;
  height: number;
  mt: number;
  mb: number;
  refs: NoteRefPos[];
  /** Positions of the explicit page breaks, relative to the start of the block. */
  breaks: number[];
  geom?: Geom[];
}

const serializer = DOMSerializer.fromSchema(schema);
const px = (v: string): number => {
  const n = parseFloat(v);
  return Number.isFinite(n) ? n : 0;
};
const rounded = (w: number): number => Math.round(w * 10) / 10;

export const blockKind = (node: PMNode): BlockKind => {
  const n = node.type.name;
  if (n === 'paragraph' || n === 'heading') return 'flow';
  if (n === 'table' || n === 'bullet_list' || n === 'ordered_list') return 'rows';
  return 'solid';
};

/** The footnote references of a block and the explicit page breaks, by position relative to its start. */
export function scanBlock(node: PMNode): { refs: NoteRefPos[]; breaks: number[] } {
  const refs: NoteRefPos[] = [];
  const breaks: number[] = [];
  node.descendants((n, pos) => {
    if (n.type === schema.nodes.footnote_ref) refs.push({ id: String(n.attrs.id), rel: pos + 1 });
    else if (n.type === schema.nodes.page_break) breaks.push(pos + 1);
    return !n.isLeaf;
  });
  return { refs, breaks };
}

/** What a DOM node is worth in positions of the document (a text node: its length; an atom: one). */
const isAtom = (el: Element): boolean =>
  el.getAttribute('contenteditable') === 'false' || el.tagName === 'IMG' || el.tagName === 'BR';

interface Leaf {
  node: Node;
  pm: number;
  len: number;
  atom: boolean;
}

function leavesOf(root: Element): { list: Leaf[]; total: number } {
  const list: Leaf[] = [];
  let pm = 0;
  const walk = (n: Node): void => {
    n.childNodes.forEach((c) => {
      if (c.nodeType === 3) {
        const len = (c as Text).data.length;
        if (len > 0) {
          list.push({ node: c, pm, len, atom: false });
          pm += len;
        }
      } else if (c.nodeType === 1) {
        const el = c as Element;
        if (isAtom(el)) {
          list.push({ node: el, pm, len: 1, atom: true });
          pm += 1;
        } else walk(el);
      }
    });
  };
  walk(root);
  return { list, total: pm };
}

interface Ev {
  top: number;
  bottom: number;
  pm: number;
  /** The event starts a line whatever the overlap says (the next rect of a text that wraps). */
  forced: boolean;
}

/** The lines of a paragraph: where each starts (an offset of the inline content) and the top of it, relative to the block. */
export function readLines(el: HTMLElement, node: PMNode): { top: number; start: number }[] | null {
  if (typeof document.createRange !== 'function') return null;
  const range = document.createRange();
  if (typeof range.getClientRects !== 'function') return null;
  const { list, total } = leavesOf(el);
  if (total !== node.content.size || list.length === 0) return null;
  const top0 = el.getBoundingClientRect().top;
  const events: Ev[] = [];
  for (const leaf of list) {
    if (leaf.atom) {
      const r = (leaf.node as Element).getBoundingClientRect();
      if (r.height > 0) events.push({ top: r.top, bottom: r.bottom, pm: leaf.pm, forced: false });
      continue;
    }
    const text = leaf.node as Text;
    range.selectNodeContents(text);
    const rects = Array.from(range.getClientRects()).filter((r) => r.height > 0);
    if (rects.length === 0) continue;
    const topAt = (o: number): number => {
      // the first character from o on that has a box (collapsed white space has none)
      for (let k = o; k < Math.min(leaf.len, o + 6); k++) {
        range.setStart(text, k);
        range.setEnd(text, k + 1);
        const r = range.getClientRects()[0];
        if (r && r.height > 0) return r.top;
      }
      return Infinity;
    };
    rects.forEach((r, j) => {
      let pm = leaf.pm;
      if (j > 0) {
        // the first character whose top is the top of this rect: the lines go down as the text goes on
        let lo = 1;
        let hi = leaf.len - 1;
        while (lo < hi) {
          const mid = (lo + hi) >> 1;
          if (topAt(mid) >= r.top - 0.5) hi = mid;
          else lo = mid + 1;
        }
        pm = leaf.pm + lo;
      }
      events.push({ top: r.top, bottom: r.bottom, pm, forced: j > 0 });
    });
  }
  const lines: { top: number; bottom: number; start: number }[] = [];
  for (const e of events) {
    const cur = lines[lines.length - 1];
    const overlaps = cur !== undefined && e.top < cur.bottom - 1 && e.bottom > cur.top + 1;
    if (cur && overlaps && !e.forced) {
      cur.top = Math.min(cur.top, e.top);
      cur.bottom = Math.max(cur.bottom, e.bottom);
    } else if (!cur || e.pm > cur.start) lines.push({ top: e.top, bottom: e.bottom, start: e.pm });
  }
  return lines.map((l) => ({ top: l.top - top0, start: l.start }));
}

/** The units of a paragraph (its lines, cut at the explicit page breaks). */
export function flowGeometry(entry: Pick<Entry, 'el' | 'height' | 'breaks'>, node: PMNode): Geom[] {
  const lines = readLines(entry.el, node);
  let units: { start: number; at: number }[];
  if (!lines || lines.length <= 1) units = [{ start: 0, at: 0 }];
  else units = lines.map((l, i) => ({ start: l.start, at: i === 0 ? 0 : Math.max(0, l.top) }));
  // heights: the distance to the start of the next unit
  const geom: Geom[] = units.map((u, i) => ({
    h: Math.max(0, (units[i + 1]?.at ?? entry.height) - u.at),
    offset: 1 + u.start,
  }));
  // an explicit page break ends a unit: the next one starts right after it
  for (const q of entry.breaks) {
    const inline = q - 1;
    let li = 0;
    geom.forEach((g, i) => {
      if (g.offset - 1 <= inline) li = i;
    });
    const next = geom[li + 1];
    if (next && next.offset === q + 1) geom[li]!.breakAfter = true;
    else if (inline + 1 < node.content.size) {
      // the break is in the middle of a line (the text after it follows on the same line): split it
      const g = geom[li]!;
      const half = g.h / 2;
      geom.splice(
        li,
        1,
        { h: half, offset: g.offset, breakAfter: true },
        { h: g.h - half, offset: q + 1 },
      );
    } else geom[li]!.breakAfter = true;
  }
  return geom;
}

/** The units of a table or a list: its rows or items. */
export function rowsGeometry(el: HTMLElement, node: PMNode, height: number): Geom[] | null {
  const rows =
    node.type === schema.nodes.table
      ? Array.from(el.querySelectorAll(':scope > tbody > tr, :scope > tr'))
      : Array.from(el.querySelectorAll(':scope > li'));
  if (rows.length !== node.childCount || rows.length === 0) return null;
  const top0 = el.getBoundingClientRect().top;
  const tops = rows.map((r, i) =>
    i === 0 ? 0 : Math.max(0, r.getBoundingClientRect().top - top0),
  );
  const out: Geom[] = [];
  let rel = 1;
  node.forEach((child, _off, i) => {
    out.push({ h: Math.max(0, (tops[i + 1] ?? height) - tops[i]!), offset: rel });
    rel += child.nodeSize;
  });
  return out;
}

export interface MeasureRun {
  /** Returns true to stop (a newer edit made the pass useless). */
  cancelled?: () => boolean;
  /** Work this long (ms) before giving the thread back. */
  budgetMs?: number;
}

const idle = (): Promise<void> =>
  new Promise((resolve) => {
    if (typeof requestIdleCallback === 'function')
      requestIdleCallback(() => resolve(), { timeout: 40 });
    else setTimeout(resolve, 0);
  });

export class Measurer {
  private readonly hosts = new Map<number, { root: HTMLElement; inner: HTMLElement }>();
  private cache = new WeakMap<PMNode, Map<number, Entry>>();

  constructor(private readonly scope: string) {}

  /** Forgets what was measured (the styles or the fonts changed). */
  reset(): void {
    this.cache = new WeakMap();
    for (const h of this.hosts.values()) h.inner.replaceChildren();
  }

  dispose(): void {
    for (const h of this.hosts.values()) h.root.remove();
    this.hosts.clear();
    this.cache = new WeakMap();
  }

  private host(width: number): { root: HTMLElement; inner: HTMLElement } {
    const w = rounded(width);
    let h = this.hosts.get(w);
    if (!h) {
      const root = document.createElement('div');
      root.className = `td-sheet td-measure ${this.scope}`;
      root.setAttribute('aria-hidden', 'true');
      root.style.width = w + 'px';
      const inner = document.createElement('div');
      inner.className = 'td-paper ProseMirror';
      root.append(inner);
      document.body.append(root);
      h = { root, inner };
      this.hosts.set(w, h);
    }
    return h;
  }

  /** The DOM of a block as the editor draws it (a picture is wrapped like its node view does). */
  private build(node: PMNode): HTMLElement {
    const el = serializer.serializeNode(node) as HTMLElement;
    for (const img of Array.from(el.querySelectorAll('img'))) {
      const wrap = document.createElement('span');
      wrap.className = 'td-image-wrap';
      img.className = 'td-image';
      img.replaceWith(wrap);
      wrap.append(img);
    }
    return el;
  }

  /**
   * The blocks of the body, measured. `widthOf(section)` is the width of the text area (or of a column) of a section; the
   * result has the section of each block filled in. Null when the run was cancelled.
   */
  async measureBlocks(
    doc: PMNode,
    sectionOfBlock: readonly number[],
    widthOf: (section: number) => number,
    noteHeights: ReadonlyMap<string, number>,
    run: MeasureRun = {},
  ): Promise<MeasuredBlock[] | null> {
    const budget = run.budgetMs ?? 10;
    let t0 = performance.now();
    const entries: Entry[] = [];
    const widths: number[] = [];
    const fresh: { entry: Entry; node: PMNode }[] = [];
    const children: PMNode[] = [];
    doc.forEach((c) => children.push(c));
    for (let i = 0; i < children.length; i++) {
      const node = children[i]!;
      const w = rounded(widthOf(sectionOfBlock[i] ?? 0));
      widths.push(w);
      let perWidth = this.cache.get(node);
      if (!perWidth) this.cache.set(node, (perWidth = new Map<number, Entry>()));
      let entry = perWidth.get(w);
      if (!entry) {
        const el = this.build(node);
        this.host(w).inner.append(el);
        const scan = scanBlock(node);
        entry = {
          el,
          kind: blockKind(node),
          height: 0,
          mt: 0,
          mb: 0,
          refs: scan.refs,
          breaks: scan.breaks,
        };
        perWidth.set(w, entry);
        fresh.push({ entry, node });
      }
      entries.push(entry);
      if (fresh.length >= 40 && performance.now() - t0 > budget) {
        this.read(fresh.splice(0));
        await idle();
        if (run.cancelled?.()) return null;
        t0 = performance.now();
      }
    }
    this.read(fresh);
    // what is no longer in the document leaves the containers
    const used = new Map<number, HTMLElement[]>();
    entries.forEach((e, i) => {
      const l = used.get(widths[i]!) ?? [];
      l.push(e.el);
      used.set(widths[i]!, l);
    });
    for (const [w, h] of this.hosts) h.inner.replaceChildren(...(used.get(w) ?? []));

    const blocks: MeasuredBlock[] = [];
    entries.forEach((e, i) => {
      const node = children[i]!;
      const prev = entries[i - 1];
      const attrs = node.attrs as Record<string, unknown>;
      const refs = e.refs.filter((r) => noteHeights.has(r.id));
      let memo: Unit[] | null = null;
      const units = (): Unit[] => {
        if (memo) return memo;
        memo = this.unitsOf(e, node, refs, noteHeights);
        return memo;
      };
      blocks.push({
        index: i,
        section: sectionOfBlock[i] ?? 0,
        kind: e.kind,
        height: e.height,
        gap: i === 0 ? 0 : Math.max(0, prev!.mb, e.mt),
        keepNext: attrs.keepNext === true,
        keepLines: attrs.keepLines === true,
        pageBreakBefore: attrs.pageBreakBefore === true,
        needsUnits: refs.length > 0 || (e.kind === 'flow' && e.breaks.length > 0),
        units,
        headerRows: node.type === schema.nodes.table ? leadingHeaderRows(node) : 0,
        size: node.nodeSize,
      });
    });
    return blocks;
  }

  private read(items: { entry: Entry; node: PMNode }[]): void {
    for (const { entry } of items) {
      const r = entry.el.getBoundingClientRect();
      const cs = getComputedStyle(entry.el);
      entry.height = r.height;
      entry.mt = px(cs.marginTop);
      entry.mb = px(cs.marginBottom);
    }
  }

  private unitsOf(
    e: Entry,
    node: PMNode,
    refs: NoteRefPos[],
    noteHeights: ReadonlyMap<string, number>,
  ): Unit[] {
    e.geom ??=
      e.kind === 'flow'
        ? flowGeometry(e, node)
        : e.kind === 'rows'
          ? (rowsGeometry(e.el, node, e.height) ?? [{ h: e.height, offset: 0 }])
          : [{ h: e.height, offset: 0 }];
    const geom = e.geom;
    return geom.map((g, i) => {
      const from = g.offset;
      const to = geom[i + 1]?.offset ?? Infinity;
      const notes: NoteHeight[] = [];
      for (const r of refs)
        if (r.rel >= from && r.rel < to) notes.push({ id: r.id, h: noteHeights.get(r.id) ?? 0 });
      // a unit that starts at 0 takes what comes before the first offset too
      if (i === 0)
        for (const r of refs)
          if (r.rel < from) notes.push({ id: r.id, h: noteHeights.get(r.id) ?? 0 });
      return {
        h: g.h,
        offset: g.offset,
        ...(notes.length > 0 ? { notes } : {}),
        ...(g.breakAfter ? { breakAfter: true } : {}),
      };
    });
  }

  /** The height of a document (a header, a footer) laid out in a text area of `width`. */
  measureDoc(doc: PMNode, width: number): number {
    const { inner } = this.host(width);
    const box = document.createElement('div');
    box.className = 'td-hf-measure';
    box.append(serializer.serializeFragment(doc.content));
    inner.append(box);
    const h = box.getBoundingClientRect().height;
    box.remove();
    return h;
  }

  /** The height one footnote takes at the bottom of a page (its paragraphs and the space after it). */
  measureNote(doc: PMNode, width: number): number {
    const { inner } = this.host(width);
    const notes = document.createElement('div');
    notes.className = 'td-notes td-pg-notes-measure';
    const note = document.createElement('div');
    note.className = 'td-note';
    const num = document.createElement('span');
    num.className = 'td-note-num';
    num.textContent = '1';
    const body = document.createElement('div');
    body.className = 'td-note-body ProseMirror';
    body.append(serializer.serializeFragment(doc.content));
    note.append(num, body);
    notes.append(note);
    inner.append(notes);
    const r = note.getBoundingClientRect();
    const h = r.height + px(getComputedStyle(note).marginBottom);
    notes.remove();
    return h;
  }

  /** The space the separator above the notes of a page takes. */
  measureSeparator(width: number): number {
    const { inner } = this.host(width);
    const sep = document.createElement('div');
    sep.className = 'td-notes td-pg-notes td-pg-notes-measure';
    inner.append(sep);
    const cs = getComputedStyle(sep);
    const h = sep.getBoundingClientRect().height + px(cs.marginTop);
    sep.remove();
    return h;
  }
}

/** The leading rows of a table that are header rows. */
export function leadingHeaderRows(table: PMNode): number {
  let n = 0;
  for (let i = 0; i < table.childCount; i++) {
    if (table.child(i).attrs.header === true) n++;
    else break;
  }
  return n;
}
