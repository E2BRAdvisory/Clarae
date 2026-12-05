// jsdom has no layout: these tests give it a fake one (a paragraph is as high as its lines, 20 characters to a line, 20 pixels
// to a line; a row of a table is 30 pixels) to check what the measure does with it.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { schema } from '../schema';
import { Measurer, blockKind, flowGeometry, readLines, scanBlock } from './measure';

const CH = 20;
const LINE = 20;
const ROW = 30;

const textLen = (el: Element): number => (el.textContent ?? '').length;
function heightOf(el: Element): number {
  if (el.tagName === 'TABLE') return el.querySelectorAll('tr').length * ROW;
  if (el.tagName === 'UL' || el.tagName === 'OL')
    return el.querySelectorAll(':scope > li').length * LINE;
  if (el.classList.contains('td-pagebreak')) return LINE;
  return Math.max(1, Math.ceil(textLen(el) / CH)) * LINE;
}
/** The top of an element: the sum of the heights of what comes before it in its parent, and its parent's top. */
function topOf(el: Element): number {
  if (el.classList.contains('ProseMirror') && el.parentElement?.classList.contains('td-measure'))
    return 0;
  const parent = el.parentElement;
  if (!parent) return 0;
  let top = topOf(parent);
  if (el.tagName === 'TR') {
    top += Array.from(parent.children).indexOf(el) * ROW;
    return top;
  }
  if (el.tagName === 'TBODY') return top;
  for (const sib of Array.from(parent.children)) {
    if (sib === el) break;
    top += heightOf(sib);
  }
  return top;
}

function fakeRect(top: number, height: number): DOMRect {
  return {
    top,
    bottom: top + height,
    left: 0,
    right: 100,
    width: 100,
    height,
    x: 0,
    y: top,
  } as DOMRect;
}

let restore: (() => void)[] = [];
beforeEach(() => {
  const protoEl = Element.prototype as unknown as { getBoundingClientRect: () => DOMRect };
  const protoRange = Range.prototype as unknown as { getClientRects: () => DOMRect[] };
  const origEl = protoEl.getBoundingClientRect;
  protoEl.getBoundingClientRect = function (this: Element) {
    // an atom inside a paragraph is on the line its position in the text falls on
    const para = this.parentElement?.closest('p,h1,h2,h3');
    if (para && this !== para && !this.classList.contains('td-pagebreak')) {
      let before = 0;
      const walker = document.createTreeWalker(para, NodeFilter.SHOW_TEXT);
      for (let n = walker.nextNode(); n; n = walker.nextNode()) {
        if (this.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING) break;
        before += (n as Text).data.length;
      }
      return fakeRect(topOf(para) + Math.floor(before / CH) * LINE, LINE);
    }
    return fakeRect(topOf(this), heightOf(this));
  };
  // the rects of a range inside a text: one per line it touches
  protoRange.getClientRects = function (this: Range) {
    const node = this.startContainer;
    if (node.nodeType !== 3) return [fakeRect(topOf(node as Element), heightOf(node as Element))];
    const para = (node.parentElement as Element).closest('p,h1,h2,h3,li')!;
    let before = 0;
    const walker = document.createTreeWalker(para, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n && n !== node; n = walker.nextNode())
      before += (n as Text).data.length;
    const g0 = before + this.startOffset;
    const g1 = before + (this.endOffset > this.startOffset ? this.endOffset : this.startOffset + 1);
    const top = topOf(para);
    const out: DOMRect[] = [];
    for (let line = Math.floor(g0 / CH); line <= Math.floor((g1 - 1) / CH); line++)
      out.push(fakeRect(top + line * LINE, LINE));
    return out;
  };
  restore = [
    () => (protoEl.getBoundingClientRect = origEl),
    () => delete (protoRange as unknown as Record<string, unknown>).getClientRects,
  ];
});
afterEach(() => {
  restore.forEach((f) => f());
  document.querySelectorAll('.td-measure').forEach((e) => e.remove());
  vi.restoreAllMocks();
});

const p = (n: number, extra: Record<string, unknown> = {}) =>
  schema.node('paragraph', extra, n > 0 ? [schema.text('x'.repeat(n))] : []);

const run = async (doc: ReturnType<typeof schema.node>, notes = new Map<string, number>()) => {
  const m = new Measurer('scope');
  const blocks = await m.measureBlocks(doc, [0, 0, 0, 0, 0, 0], () => 400, notes);
  return { m, blocks: blocks! };
};

describe('measure: blocks', () => {
  it('reads the height of each block and the gap between them', async () => {
    const doc = schema.node('doc', null, [p(10), p(50)]);
    const { blocks } = await run(doc);
    expect(blocks.map((b) => b.height)).toEqual([20, 60]);
    expect(blocks[0]!.gap).toBe(0);
    expect(blocks[1]!.gap).toBe(0);
    expect(blocks.map((b) => b.kind)).toEqual(['flow', 'flow']);
    expect(blocks[1]!.size).toBe(doc.child(1).nodeSize);
  });

  it('carries the paging attributes of the paragraph', async () => {
    const { blocks } = await run(
      schema.node('doc', null, [p(5, { keepNext: true, keepLines: true, pageBreakBefore: true })]),
    );
    expect(blocks[0]).toMatchObject({ keepNext: true, keepLines: true, pageBreakBefore: true });
  });

  it('measures a block once: the same node at the same width is read from the cache', async () => {
    const doc = schema.node('doc', null, [p(30), p(30)]);
    const m = new Measurer('scope');
    const spy = vi.spyOn(Element.prototype, 'getBoundingClientRect');
    await m.measureBlocks(doc, [0, 0], () => 400, new Map());
    const first = spy.mock.calls.length;
    await m.measureBlocks(doc, [0, 0], () => 400, new Map());
    expect(spy.mock.calls.length).toBe(first);
    // a new node is measured, the old one is not
    const next = schema.node('doc', null, [doc.child(0), p(70)]);
    await m.measureBlocks(next, [0, 0], () => 400, new Map());
    expect(spy.mock.calls.length).toBeGreaterThan(first);
    expect(spy.mock.calls.length).toBeLessThan(first * 2);
    // and another width measures again
    const before = spy.mock.calls.length;
    await m.measureBlocks(next, [0, 0], () => 300, new Map());
    expect(spy.mock.calls.length).toBeGreaterThan(before);
  });

  it('leaves nothing in the document but the container, and takes what is no longer used out of it', async () => {
    const m = new Measurer('scope');
    await m.measureBlocks(
      schema.node('doc', null, [p(5), p(5), p(5)]),
      [0, 0, 0],
      () => 400,
      new Map(),
    );
    const inner = document.querySelector('.td-measure .td-paper')!;
    expect(inner.children).toHaveLength(3);
    await m.measureBlocks(schema.node('doc', null, [p(5)]), [0], () => 400, new Map());
    expect(inner.children).toHaveLength(1);
    m.dispose();
    expect(document.querySelector('.td-measure')).toBeNull();
  });

  it('stops when the run is cancelled', async () => {
    const kids = Array.from({ length: 200 }, () => p(5));
    const m = new Measurer('scope');
    const r = await m.measureBlocks(
      schema.node('doc', null, kids),
      kids.map(() => 0),
      () => 400,
      new Map(),
      {
        budgetMs: -1,
        cancelled: () => true,
      },
    );
    expect(r).toBeNull();
  });
});

describe('measure: lines', () => {
  it('splits a paragraph into its lines, with the offset each one starts at', async () => {
    const { blocks } = await run(schema.node('doc', null, [p(50)]));
    const us = blocks[0]!.units();
    expect(us.map((u) => u.h)).toEqual([20, 20, 20]);
    expect(us.map((u) => u.offset)).toEqual([1, 21, 41]);
    // the heights of the units add up to the height of the block
    expect(us.reduce((a, u) => a + u.h, 0)).toBe(blocks[0]!.height);
  });

  it('reads the lines of the DOM it is given', () => {
    const node = p(45);
    const el = document.createElement('p');
    el.textContent = 'x'.repeat(45);
    document.body.append(el);
    expect(readLines(el, node)?.map((l) => l.start)).toEqual([0, 20, 40]);
    el.remove();
  });

  it('gives up on the lines when the DOM does not match the node (one unit)', () => {
    const el = document.createElement('p');
    el.textContent = 'xx';
    document.body.append(el);
    expect(readLines(el, p(5))).toBeNull();
    el.remove();
  });

  it('ends a unit at an explicit page break', async () => {
    const doc = schema.node('doc', null, [
      schema.node('paragraph', null, [
        schema.text('x'.repeat(10)),
        schema.node('page_break'),
        schema.text('y'.repeat(10)),
      ]),
    ]);
    const { blocks } = await run(doc);
    expect(blocks[0]!.needsUnits).toBe(true);
    const us = blocks[0]!.units();
    const at = us.findIndex((u) => u.breakAfter);
    expect(at).toBeGreaterThanOrEqual(0);
    // the next unit starts right after the break (inline position 11, plus the opening token)
    expect(us[at + 1]!.offset).toBe(1 + 11);
  });

  it('puts a footnote on the line that holds its reference, when the note is known', async () => {
    const doc = schema.node('doc', null, [
      schema.node('paragraph', null, [
        schema.text('x'.repeat(30)),
        schema.node('footnote_ref', { id: 'f1' }),
        schema.text('y'.repeat(10)),
      ]),
    ]);
    const { blocks } = await run(doc, new Map([['f1', 44]]));
    expect(blocks[0]!.needsUnits).toBe(true);
    const us = blocks[0]!.units();
    const withNote = us.filter((u) => u.notes);
    expect(withNote).toHaveLength(1);
    expect(withNote[0]!.notes).toEqual([{ id: 'f1', h: 44 }]);
    expect(us.indexOf(withNote[0]!)).toBe(1);
    // a note the model does not know takes no room
    const unknown = await run(doc);
    expect(unknown.blocks[0]!.needsUnits).toBe(false);
  });
});

describe('measure: tables and lists', () => {
  it('makes the rows of a table and the items of a list the units, and counts the header rows', async () => {
    const cell = (t: string) => schema.node('table_cell', null, [p(t.length, {})]);
    const row = (header: boolean) =>
      schema.node('table_row', header ? { header: true } : null, [cell('abc')]);
    const table = schema.node('table', null, [row(true), row(false), row(false)]);
    const list = schema.node('bullet_list', null, [
      schema.node('list_item', null, [p(3)]),
      schema.node('list_item', null, [p(3)]),
    ]);
    const { blocks } = await run(schema.node('doc', null, [table, list]));
    expect(blocks[0]).toMatchObject({ kind: 'rows', headerRows: 1, height: 90 });
    expect(blocks[0]!.units().map((u) => u.h)).toEqual([30, 30, 30]);
    expect(blocks[1]!.kind).toBe('rows');
    expect(blocks[1]!.units()).toHaveLength(2);
    // the offsets are the starts of the rows inside the table
    const u = blocks[0]!.units();
    expect(u[1]!.offset - u[0]!.offset).toBe(table.child(0).nodeSize);
  });
});

describe('measure: helpers', () => {
  it('tells the kind of a block', () => {
    expect(blockKind(p(1))).toBe('flow');
    expect(blockKind(schema.node('opaque_block', { kind: 'x' }))).toBe('solid');
  });

  it('finds the notes and the page breaks of a block by position relative to its start', () => {
    const node = schema.node('paragraph', null, [
      schema.text('ab'),
      schema.node('footnote_ref', { id: 'n' }),
      schema.node('page_break'),
    ]);
    const s = scanBlock(node);
    expect(s.refs).toEqual([{ id: 'n', rel: 3 }]);
    expect(s.breaks).toEqual([4]);
  });

  it('gives one unit to a paragraph the DOM cannot read', () => {
    const el = document.createElement('p');
    const g = flowGeometry({ el, height: 33, breaks: [] }, p(0));
    expect(g).toEqual([{ h: 33, offset: 1 }]);
  });

  it('measures a header, a note and the separator in the container', () => {
    const m = new Measurer('scope');
    expect(m.measureDoc(schema.node('doc', null, [p(100)]), 400)).toBe(100);
    expect(m.measureNote(schema.node('doc', null, [p(20)]), 400)).toBeGreaterThan(0);
    expect(m.measureSeparator(400)).toBeGreaterThanOrEqual(0);
    m.dispose();
  });
});
