// The cuts of the pages in the editor (ADR-0083, decision 4): the editor stays one continuous ProseMirror document and
// shows where the pages end with decorations. A cut is a widget that cannot be edited, placed where the PageMap says the
// next page starts: between two blocks, between two rows of a table or two items of a list, or inside a paragraph (a block
// element in the middle of the line flow, which pushes the text after it down). The widget draws the end of the page (what
// the notes take, the footer), the gap and the start of the next page (the header), read only.
//
// A WebView that does not lay a block out in the middle of a paragraph as a browser should would show the cut in the wrong
// place: probeInlineCut() tells, and the editor then cuts between blocks only (the declared fallback, with the paragraphs
// whole as before).
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { Plugin, PluginKey } from '@milkdown/kit/prose/state';
import { Decoration, DecorationSet, type EditorView } from '@milkdown/kit/prose/view';
import { blockKind } from './measure';
import { notesDom, partDom, type PagesContext } from './pages';
import { textWidth } from './sections';
import type { Page, PageMap } from './types';

/** The space between two sheets of paper in the editor, in pixels. */
export const PAGE_GAP = 16;

export interface Cut {
  /** The pages that start here: the blank ones the layout added, and the one the text goes on in. */
  pages: number[];
  block: number;
  /** Position relative to the start of the block (0: the cut is before the block). */
  rel: number;
  /** The cut is inside a block (a paragraph, the rows of a table, the items of a list). */
  mid: boolean;
}

/** The cuts of a map, in document order (the endnotes the layout adds after the body have none: they are not in the editor). */
export function cutsOf(map: PageMap, childCount: number): Cut[] {
  const cuts: Cut[] = [];
  let blanks: number[] = [];
  for (const p of map.pages) {
    const first = p.bands.flatMap((b) => b.frames.flat())[0];
    if (!first) {
      if (p.blank) blanks.push(p.index);
      continue;
    }
    const pages = [...blanks, p.index];
    blanks = [];
    if (p.index === 0 || pages[0] === 0) continue;
    if (first.block >= childCount) continue;
    const mid = first.continued;
    cuts.push({ pages, block: first.block, rel: mid ? first.fromRel : 0, mid });
  }
  return cuts;
}

export interface CutsLabels {
  /** The text of a gap: "Page 3". */
  page: (label: string) => string;
  sectionEnd: (type: string) => string;
  columns: (n: number) => string;
}

export interface CutsBuild {
  doc: PMNode;
  ctx: PagesContext;
  labels: CutsLabels;
  /** Cut inside paragraphs too (false: only between blocks, see probeInlineCut). */
  inline: boolean;
  /** The paragraphs that end a section, with how the next section starts (for the marker of the break). */
  sectionEnds: { block: number; type: string }[];
  /** The first block of each section that has columns: the editor shows one column and says so. */
  columnNotices: { block: number; n: number }[];
}

export const cutsKey = new PluginKey<DecorationSet>('td-cuts');

export function cutsPlugin(): Plugin {
  return new Plugin<DecorationSet>({
    key: cutsKey,
    state: {
      init: () => DecorationSet.empty,
      apply(tr, value) {
        const meta = tr.getMeta(cutsKey) as DecorationSet | undefined;
        if (meta) return meta;
        return tr.docChanged ? value.map(tr.mapping, tr.doc) : value;
      },
    },
    props: {
      decorations: (state) => cutsKey.getState(state) ?? DecorationSet.empty,
    },
  });
}

/** Puts the decorations in the view if it still shows the document they were built for. */
export function applyCuts(view: EditorView, doc: PMNode, set: DecorationSet): boolean {
  if (view.isDestroyed || view.state.doc !== doc) return false;
  view.dispatch(view.state.tr.setMeta(cutsKey, set).setMeta('addToHistory', false));
  return true;
}

const px = (v: number): string => Math.round(v * 100) / 100 + 'px';

function region(cls: string, height: number): HTMLElement {
  const el = document.createElement('div');
  el.className = cls;
  el.style.height = px(Math.max(0, height));
  return el;
}

/** The end of a page, a gap and the start of the next one (every blank page between them too). */
function cutDom(cut: Cut, b: CutsBuild, tag: 'div' | 'span' | 'tr' | 'li'): HTMLElement {
  const map = b.ctx.map;
  const root = document.createElement(tag);
  root.className = 'td-cut';
  root.setAttribute('contenteditable', 'false');
  root.setAttribute('role', 'separator');
  root.setAttribute(
    'aria-label',
    b.labels.page(map.pages[cut.pages[cut.pages.length - 1]!]?.label ?? ''),
  );
  root.setAttribute('data-cut', String(cut.pages[cut.pages.length - 1]! + 1));
  let host: HTMLElement = root;
  if (tag === 'tr') {
    host = document.createElement('td');
    host.setAttribute('colspan', '99');
    host.className = 'td-cut-cell';
    root.append(host);
  }
  let before: Page | undefined = map.pages[cut.pages[0]! - 1];
  for (const i of cut.pages) {
    const p = map.pages[i];
    if (!p) continue;
    if (before) {
      host.append(endRegion(before, b));
      const gap = document.createElement('div');
      gap.className = 'td-cut-gap';
      gap.style.height = px(PAGE_GAP);
      gap.setAttribute('data-label', b.labels.page(p.label));
      host.append(gap);
    }
    host.append(startRegion(p, b));
    before = p;
  }
  return root;
}

function sectionOf(
  p: Page,
  b: CutsBuild,
): { left: number; tw: number; footer: number; header: number } {
  const sec = b.ctx.map.sections[p.section] ?? b.ctx.map.sections[0]!;
  return { left: sec.left, tw: textWidth(sec), footer: sec.footer, header: sec.header };
}

/** The top of a page: its margin, with the header in it. */
function startRegion(p: Page, b: CutsBuild): HTMLElement {
  const start = region('td-cut-start', p.topInset);
  const s = sectionOf(p, b);
  const hf = p.header ? b.ctx.part(p.header) : null;
  if (hf) {
    const el = partDom(hf, p, b.ctx, 'td-cut-header');
    el.style.marginLeft = px(s.left);
    el.style.width = px(s.tw);
    el.style.paddingTop = px(s.header);
    start.append(el);
  }
  return start;
}

/** What is left of a page after its last block: the notes at the bottom, and the footer in the margin. */
function endRegion(p: Page, b: CutsBuild): HTMLElement {
  const end = region('td-cut-end', p.bodyHeight - p.used + p.bottomInset);
  const s = sectionOf(p, b);
  if (p.notes.length > 0) {
    const n = notesDom(p, b.ctx);
    n.style.marginLeft = px(s.left);
    n.style.width = px(s.tw);
    end.append(n);
  }
  const f = p.footer ? b.ctx.part(p.footer) : null;
  if (f) {
    const el = partDom(f, p, b.ctx, 'td-cut-footer');
    el.style.marginLeft = px(s.left);
    el.style.width = px(s.tw);
    el.style.paddingBottom = px(s.footer);
    end.append(el);
  }
  return end;
}

function badge(cls: string, text: string): HTMLElement {
  const el = document.createElement('span');
  el.className = cls;
  el.setAttribute('contenteditable', 'false');
  el.textContent = text;
  return el;
}

/** The decorations of a layout for the document it was made for. */
export function buildCuts(b: CutsBuild): DecorationSet {
  const { doc, ctx } = b;
  const pos: number[] = [];
  doc.forEach((_n, off) => pos.push(off));
  const out: Decoration[] = [];
  for (const cut of cutsOf(ctx.map, doc.childCount)) {
    const node = doc.child(cut.block);
    const kind = blockKind(node);
    if (!cut.mid) {
      out.push(
        Decoration.widget(pos[cut.block]!, () => cutDom(cut, b, 'div'), {
          side: -1,
          key: 'cut-' + cut.block + '-0-' + cut.pages.join(','),
          ignoreSelection: true,
        }),
      );
      continue;
    }
    if (kind === 'flow') {
      if (!b.inline) continue;
      out.push(
        Decoration.widget(pos[cut.block]! + cut.rel, () => cutDom(cut, b, 'span'), {
          side: -1,
          ignoreSelection: true,
        }),
      );
    } else if (kind === 'rows') {
      const tag = node.type.name === 'table' ? 'tr' : 'li';
      out.push(
        Decoration.widget(pos[cut.block]! + cut.rel, () => cutDom(cut, b, tag), {
          side: -1,
          ignoreSelection: true,
        }),
      );
    }
  }
  // the end of the last page: the rest of it, so the sheet is as tall as the pages are
  const lastPage = [...ctx.map.pages]
    .reverse()
    .find((p) =>
      p.bands.some((bd) => bd.frames.some((f) => f.some((s) => s.block < doc.childCount))),
    );
  if (lastPage) {
    out.push(
      Decoration.widget(
        doc.content.size,
        () => region('td-cut-tail', lastPage.bodyHeight - lastPage.used),
        {
          side: 1,
          ignoreSelection: true,
        },
      ),
    );
  }
  // where a section ends: a mark at the end of the paragraph that carries it (out of the flow: it moves nothing)
  for (const e of b.sectionEnds) {
    const node = doc.child(e.block);
    out.push(
      Decoration.node(pos[e.block]!, pos[e.block]! + node.nodeSize, { class: 'td-sect-end' }),
      Decoration.widget(
        pos[e.block]! + node.nodeSize - 1,
        () => badge('td-sect-mark', b.labels.sectionEnd(e.type)),
        { side: 1, ignoreSelection: true },
      ),
    );
  }
  for (const c of b.columnNotices) {
    const node = doc.child(c.block);
    out.push(
      Decoration.node(pos[c.block]!, pos[c.block]! + node.nodeSize, { class: 'td-col-first' }),
      Decoration.widget(pos[c.block]! + 1, () => badge('td-col-notice', b.labels.columns(c.n)), {
        side: -1,
        ignoreSelection: true,
      }),
    );
  }
  return DecorationSet.create(doc, out);
}

/**
 * Whether this WebView lays a block element out in the middle of a paragraph as the editor needs: the text after it on a
 * line of its own, below the block. A WebView that does not gets the cut between blocks only.
 */
export function probeInlineCut(): boolean {
  try {
    const host = document.createElement('div');
    host.contentEditable = 'true';
    host.style.position = 'absolute';
    host.style.left = '-9999px';
    host.style.width = '300px';
    const p = document.createElement('p');
    p.style.margin = '0';
    const a = document.createTextNode('aaa');
    const gap = document.createElement('span');
    gap.setAttribute('contenteditable', 'false');
    gap.style.display = 'block';
    gap.style.height = '40px';
    const c = document.createTextNode('ccc');
    p.append(a, gap, c);
    host.append(p);
    document.body.append(host);
    const range = document.createRange();
    range.selectNodeContents(a);
    const top1 = range.getBoundingClientRect().top;
    range.selectNodeContents(c);
    const r2 = range.getBoundingClientRect();
    host.remove();
    return r2.height > 0 && r2.top - top1 >= 40;
  } catch {
    return false;
  }
}

let supported: boolean | undefined;
/** The probe once per page: its answer does not change while the application runs. */
export const inlineCutSupported = (): boolean => (supported ??= probeInlineCut());
