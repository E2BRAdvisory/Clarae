// The pages of a PageMap as DOM (ADR-0083, decision 4): the preview and the print are built here, from the same map the
// editor draws its cuts from. A page is an element of the size of the paper; its header, body, notes and footer are placed
// where the map says (through the CSSOM: the CSP forbids a style attribute). A paragraph that goes on in the next page is
// cut out of its node (Fragment.cut), so what is drawn is the schema's own serialization, never parsed markup.
import { DOMSerializer, Fragment, type Node as PMNode } from '@milkdown/kit/prose/model';
import { noteLabel } from '../notes';
import { schema } from '../schema';
import type { ImageStore } from '../session';
import { blockKind } from './measure';
import { columnWidths, textWidth } from './sections';
import type { LayoutSection, Page, PageMap, Slice } from './types';

const serializer = DOMSerializer.fromSchema(schema);

/** The node a slice shows: the lines of a paragraph, or the rows of a table (with its header rows again) or the items of a list. */
export function sliceNode(node: PMNode, s: Slice): PMNode {
  if (!s.continued && !s.continues && s.repeat === 0) return node;
  if (blockKind(node) === 'flow') {
    const from = Math.max(0, s.fromRel - 1);
    const to = s.continues
      ? Math.min(node.content.size, Math.max(from, s.toRel - 1))
      : node.content.size;
    return node.copy(node.content.cut(from, to));
  }
  if (blockKind(node) === 'rows') {
    const kids: PMNode[] = [];
    for (let i = 0; i < s.repeat && i < node.childCount; i++) kids.push(node.child(i));
    const end = s.toUnit < 0 ? node.childCount : Math.min(s.toUnit, node.childCount);
    for (let i = Math.max(0, s.fromUnit); i < end; i++) kids.push(node.child(i));
    if (kids.length === 0) return node;
    let attrs = node.attrs;
    // a numbered list goes on counting where the previous page left off
    if (node.type === schema.nodes.ordered_list && s.fromUnit > 0)
      attrs = { ...attrs, start: (Number(attrs.start) || 1) + s.fromUnit };
    return node.type.create(attrs, Fragment.from(kids), node.marks);
  }
  return node;
}

export interface PagesContext {
  doc: PMNode;
  map: PageMap;
  /** The document of a header or footer part by key (null: nothing to draw). */
  part: (key: string) => PMNode | null;
  /** The document of a footnote or an endnote by id (null: not known or locked). */
  footnote: (id: string) => PMNode | null;
  endnote: (id: string) => PMNode | null;
  /** The notes the body refers to, in order: footnotes and endnotes. */
  footnoteIds: readonly string[];
  /** The endnotes the body refers to, in order (they give the numbers), and the ones the layout drew as blocks. */
  endnoteIds: readonly string[];
  endnoteBlocks: readonly string[];
  /** The class of the document's stylesheet (the looks of its styles). */
  scope: string;
}

const px = (v: number): string => Math.round(v * 100) / 100 + 'px';

function boxAt(
  el: HTMLElement,
  o: {
    left?: number;
    top?: number;
    right?: number;
    bottom?: number;
    width?: number;
    height?: number;
  },
): void {
  el.style.position = 'absolute';
  if (o.left !== undefined) el.style.left = px(o.left);
  if (o.top !== undefined) el.style.top = px(o.top);
  if (o.right !== undefined) el.style.right = px(o.right);
  if (o.bottom !== undefined) el.style.bottom = px(o.bottom);
  if (o.width !== undefined) el.style.width = px(o.width);
  if (o.height !== undefined) el.style.height = px(o.height);
}

/** The field nodes of a drawn part show the numbers of the page they are on. */
export function fillFields(root: HTMLElement, page: Page, map: PageMap): void {
  for (const el of Array.from(root.querySelectorAll<HTMLElement>('.td-field'))) {
    const instr = (el.getAttribute('data-instr') ?? '').trim().split(/\s+/)[0]?.toUpperCase();
    if (instr === 'PAGE') el.textContent = page.label;
    else if (instr === 'NUMPAGES') el.textContent = String(map.pages.length);
    else if (instr === 'SECTIONPAGES') el.textContent = String(map.sectionPages[page.section] ?? 1);
  }
}

/** The number of a reference is not a CSS counter in a page (it would restart in each): it is written. */
function numberRefs(root: HTMLElement, ctx: PagesContext): void {
  for (const [cls, ids, kind] of [
    ['td-footnote-ref', ctx.footnoteIds, 'footnote'],
    ['td-endnote-ref', ctx.endnoteIds, 'endnote'],
  ] as const) {
    for (const el of Array.from(root.querySelectorAll<HTMLElement>('.' + cls))) {
      const n = ids.indexOf(el.getAttribute('data-note') ?? '') + 1;
      if (n > 0) {
        el.setAttribute('data-n', noteLabel(kind, n));
        el.classList.add('td-nref-fixed');
      }
    }
  }
}

/** Pictures are wrapped like the editor's node view does, so a page measures what the editor does. */
function wrapImages(el: HTMLElement): void {
  for (const img of Array.from(el.querySelectorAll('img'))) {
    const wrap = document.createElement('span');
    wrap.className = 'td-image-wrap';
    img.className = 'td-image';
    img.replaceWith(wrap);
    wrap.append(img);
  }
}

function blockDom(node: PMNode, s: Slice, ctx: PagesContext): HTMLElement {
  const el = serializer.serializeNode(sliceNode(node, s)) as HTMLElement;
  wrapImages(el);
  numberRefs(el, ctx);
  // the position comes from the layout: the margins the block collapsed are the gap the map has
  el.style.marginTop = px(s.gap);
  el.style.marginBottom = '0px';
  if (s.continued && blockKind(node) === 'flow') el.style.textIndent = '0px';
  return el;
}

export function partDom(doc: PMNode, page: Page, ctx: PagesContext, cls: string): HTMLElement {
  const el = document.createElement('div');
  el.className = `td-pg-hf ${cls} ${ctx.scope} td-sheet-part`;
  el.append(serializer.serializeFragment(doc.content));
  wrapImages(el);
  fillFields(el, page, ctx.map);
  return el;
}

export function notesDom(page: Page, ctx: PagesContext): HTMLElement {
  const box = document.createElement('div');
  box.className = `td-notes td-pg-notes ${ctx.scope}`;
  for (const n of page.notes) {
    const doc = ctx.footnote(n.id);
    const note = document.createElement('div');
    note.className = 'td-note';
    const num = document.createElement('span');
    num.className = 'td-note-num';
    num.textContent = noteLabel('footnote', ctx.footnoteIds.indexOf(n.id) + 1);
    const body = document.createElement('div');
    body.className = 'td-note-body';
    if (doc) {
      body.append(serializer.serializeFragment(doc.content));
      wrapImages(body);
    }
    note.append(num, body);
    box.append(note);
  }
  return box;
}

function endnoteDom(id: string, first: boolean, ctx: PagesContext, gap: number): HTMLElement {
  const box = document.createElement('div');
  box.className = `td-notes td-pg-endnote${first ? ' td-pg-endnote-first' : ''} ${ctx.scope}`;
  const note = document.createElement('div');
  note.className = 'td-note';
  const num = document.createElement('span');
  num.className = 'td-note-num';
  num.textContent = noteLabel('endnote', ctx.endnoteIds.indexOf(id) + 1);
  const body = document.createElement('div');
  body.className = 'td-note-body';
  const doc = ctx.endnote(id);
  if (doc) body.append(serializer.serializeFragment(doc.content));
  note.append(num, body);
  box.append(note);
  box.style.marginTop = px(gap);
  return box;
}

/** Draws one page of the map. */
export function pageDom(page: Page, ctx: PagesContext): HTMLElement {
  const sec: LayoutSection = ctx.map.sections[page.section] ?? ctx.map.sections[0]!;
  const el = document.createElement('section');
  el.className = 'td-pg';
  el.setAttribute('data-page', String(page.index + 1));
  el.setAttribute('data-label', page.label);
  el.setAttribute('data-size', `${Math.round(sec.pageW)}x${Math.round(sec.pageH)}`);
  if (page.blank) el.classList.add('td-pg-blank');
  el.style.width = px(sec.pageW);
  el.style.height = px(sec.pageH);
  const tw = textWidth(sec);
  if (page.header) {
    const d = ctx.part(page.header);
    if (d) {
      const h = partDom(d, page, ctx, 'td-pg-header');
      boxAt(h, { left: sec.left, top: sec.header, width: tw });
      el.append(h);
    }
  }
  const body = document.createElement('div');
  body.className = `td-pg-body td-sheet ${ctx.scope}`;
  boxAt(body, { left: sec.left, top: page.topInset, width: tw, height: page.bodyHeight });
  let firstEndnote = true;
  for (const band of page.bands) {
    const widths = columnWidths(ctx.map.sections[band.section] ?? sec);
    const bandEl = document.createElement('div');
    bandEl.className = 'td-pg-band';
    boxAt(bandEl, { left: 0, top: band.top, width: tw });
    bandEl.style.display = 'flex';
    bandEl.style.columnGap = px(
      band.cols > 1 ? (ctx.map.sections[band.section] ?? sec).colSpace : 0,
    );
    band.frames.forEach((slices, f) => {
      const col = document.createElement('div');
      col.className = 'td-pg-col td-paper';
      col.style.width = px(widths[f] ?? tw);
      col.style.flex = '0 0 auto';
      for (const s of slices) {
        if (s.block >= ctx.doc.childCount) {
          const id = ctx.endnoteBlocks[s.block - ctx.doc.childCount];
          if (id !== undefined) col.append(endnoteDom(id, firstEndnote, ctx, s.gap));
          firstEndnote = false;
          continue;
        }
        col.append(blockDom(ctx.doc.child(s.block), s, ctx));
      }
      fillFields(col, page, ctx.map);
      bandEl.append(col);
    });
    body.append(bandEl);
  }
  el.append(body);
  if (page.notes.length > 0) {
    const n = notesDom(page, ctx);
    boxAt(n, { left: sec.left, bottom: page.bottomInset, width: tw });
    el.append(n);
  }
  if (page.footer) {
    const d = ctx.part(page.footer);
    if (d) {
      const f = partDom(d, page, ctx, 'td-pg-footer');
      boxAt(f, { left: sec.left, bottom: sec.footer, width: tw });
      el.append(f);
    }
  }
  return el;
}

/** Every page of the map, in a container. */
export function buildPages(ctx: PagesContext, cls = ''): HTMLElement {
  const root = document.createElement('div');
  root.className = ('td-pages ' + cls).trim();
  for (const p of ctx.map.pages) root.append(pageDom(p, ctx));
  return root;
}

/** The distinct paper sizes of a map, in pixels: the print names a page for each one. */
export function pageSizes(map: PageMap): { w: number; h: number; key: string }[] {
  const seen = new Map<string, { w: number; h: number; key: string }>();
  for (const p of map.pages) {
    const s = map.sections[p.section] ?? map.sections[0]!;
    const key = `${Math.round(s.pageW)}x${Math.round(s.pageH)}`;
    if (!seen.has(key)) seen.set(key, { w: Math.round(s.pageW), h: Math.round(s.pageH), key });
  }
  return [...seen.values()];
}

/** The print stylesheet of the pages: the paper size by named page (one name per size), no margin, a page per element. */
export function pagesPrintCss(map: PageMap): string {
  const sizes = pageSizes(map);
  const first = sizes[0];
  const rules = sizes
    .map(
      (s, i) =>
        `@page pg${i} { size: ${s.w}px ${s.h}px; margin: 0; }\n.td-pg[data-size="${s.key}"] { page: pg${i}; }`,
    )
    .join('\n');
  return `@media print {
  @page { margin: 0;${first ? ` size: ${first.w}px ${first.h}px;` : ''} }
${rules}
  #clarae-print .export-doc.td-print-doc { padding: 0; max-width: none; font-size: 11pt; }
  .td-print-doc .td-pg { break-after: page; break-inside: avoid; overflow: hidden; }
  .td-print-doc .td-pg:last-child { break-after: auto; }
}`;
}

/** Gives the pictures of a drawn page their blob: URL (the editor's image store reads them through the session). */
export async function resolveImages(
  root: ParentNode,
  images: ImageStore,
  alive: () => boolean,
): Promise<void> {
  await Promise.all(
    Array.from(root.querySelectorAll<HTMLImageElement>('img[data-pm]')).map(async (img) => {
      try {
        const rId = (JSON.parse(img.getAttribute('data-pm') ?? '{}') as { rId?: unknown }).rId;
        if (typeof rId !== 'string') return;
        const src = await images.get(rId);
        if (alive()) img.src = src;
      } catch {
        // a picture that cannot be read stays as its alternative text
      }
    }),
  );
}
