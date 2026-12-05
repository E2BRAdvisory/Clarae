import { describe, expect, it } from 'vitest';
import { schema } from '../schema';
import {
  buildPages,
  fillFields,
  pageDom,
  pageSizes,
  pagesPrintCss,
  sliceNode,
  type PagesContext,
} from './pages';
import { paginate } from './paginate';
import { section } from './testBlocks';
import type { MeasuredBlock, PageMap, Slice } from './types';

const text = (n: number, c = 'x') => schema.text(c.repeat(n));
const para = (n: number) => schema.node('paragraph', null, [text(n)]);

const slice = (o: Partial<Slice>): Slice => ({
  block: 0,
  fromUnit: 0,
  toUnit: -1,
  fromRel: 0,
  toRel: 0,
  continued: false,
  continues: false,
  repeat: 0,
  gap: 0,
  h: 0,
  ...o,
});

describe('sliceNode', () => {
  it('gives the node whole when the slice is the block', () => {
    const n = para(10);
    expect(sliceNode(n, slice({ toRel: n.nodeSize }))).toBe(n);
  });

  it('cuts a paragraph at the offsets of the map', () => {
    const n = para(30);
    // the lines start at 1, 11 and 21 (1 + the offset in the text)
    expect(sliceNode(n, slice({ fromRel: 0, toRel: 11, continues: true })).textContent).toBe(
      'x'.repeat(10),
    );
    expect(
      sliceNode(n, slice({ fromRel: 11, toRel: 21, continued: true, continues: true })).textContent,
    ).toHaveLength(10);
    expect(
      sliceNode(n, slice({ fromRel: 21, toRel: n.nodeSize, continued: true })).textContent,
    ).toHaveLength(10);
  });

  it('takes the rows of a table and puts its header rows above them again', () => {
    const row = (header: boolean, t: string) =>
      schema.node('table_row', header ? { header: true } : null, [
        schema.node('table_cell', null, [schema.node('paragraph', null, [schema.text(t)])]),
      ]);
    const table = schema.node('table', null, [
      row(true, 'H'),
      row(false, 'a'),
      row(false, 'b'),
      row(false, 'c'),
    ]);
    const s = sliceNode(table, slice({ fromUnit: 2, toUnit: 4, continued: true, repeat: 1 }));
    expect(s.childCount).toBe(3);
    expect(s.textContent).toBe('Hbc');
    const first = sliceNode(table, slice({ fromUnit: 0, toUnit: 2, continues: true }));
    expect(first.textContent).toBe('Ha');
  });

  it('goes on counting a numbered list on the page that continues it', () => {
    const item = (t: string) => schema.node('list_item', null, [para(t.length)]);
    const list = schema.node('ordered_list', { start: 3 }, [item('a'), item('bb'), item('ccc')]);
    const s = sliceNode(list, slice({ fromUnit: 1, toUnit: 3, continued: true }));
    expect(s.childCount).toBe(2);
    expect(s.attrs.start).toBe(4);
  });
});

/** A map of a document of three blocks, with a header and a footnote. */
function fixture(): PagesContext {
  const doc = schema.node('doc', null, [
    para(5),
    schema.node('paragraph', null, [text(5), schema.node('footnote_ref', { id: 'f1' })]),
    para(7),
  ]);
  const blocks: MeasuredBlock[] = Array.from({ length: 3 }, (_, i) => ({
    index: i,
    section: 0,
    kind: 'flow',
    height: 100,
    gap: 10,
    keepNext: false,
    keepLines: false,
    pageBreakBefore: i === 2,
    needsUnits: i === 1,
    units: () => [{ h: 100, offset: 1, ...(i === 1 ? { notes: [{ id: 'f1', h: 30 }] } : {}) }],
    headerRows: 0,
    size: doc.child(i).nodeSize,
  }));
  const map: PageMap = paginate({
    blocks,
    sections: [section({ headerParts: { default: 'h' }, footerParts: { default: 'f' } })],
    partHeights: { h: 20, f: 20 },
    noteSeparator: 8,
    columns: false,
    evenAndOdd: false,
  });
  const field = (instr: string) =>
    schema.node('doc', null, [
      schema.node('paragraph', null, [schema.node('field', { instr, result: '?' })]),
    ]);
  return {
    doc,
    map,
    part: (k) => (k === 'h' ? field('PAGE') : k === 'f' ? field('NUMPAGES') : null),
    footnote: (id) => (id === 'f1' ? schema.node('doc', null, [para(4)]) : null),
    endnote: () => null,
    footnoteIds: ['f1'],
    endnoteIds: [],
    endnoteBlocks: [],
    scope: 'scope',
  };
}

describe('pages: the DOM of a page', () => {
  it('draws every page at the size of the paper, with the blocks the map gave it', () => {
    const ctx = fixture();
    const root = buildPages(ctx);
    const pages = root.querySelectorAll<HTMLElement>('.td-pg');
    expect(ctx.map.pages).toHaveLength(2);
    expect(pages).toHaveLength(2);
    expect(pages[0]!.style.width).toBe('600px');
    expect(pages[0]!.style.height).toBe('500px');
    expect(pages[0]!.querySelectorAll('.td-pg-body p')).toHaveLength(2);
    expect(pages[1]!.querySelectorAll('.td-pg-body p')).toHaveLength(1);
    expect(pages[0]!.getAttribute('data-size')).toBe('600x500');
    // the body of a page is placed by the map, through the CSSOM (no style attribute is written by markup)
    const body = pages[0]!.querySelector<HTMLElement>('.td-pg-body')!;
    expect(body.style.left).toBe('50px');
    expect(body.style.top).toBe(ctx.map.pages[0]!.topInset + 'px');
    expect(root.innerHTML).not.toMatch(/<style/);
  });

  it('writes the page number of the page into the fields of its header and footer', () => {
    const root = buildPages(fixture());
    const pages = root.querySelectorAll('.td-pg');
    expect(pages[0]!.querySelector('.td-pg-header .td-field')!.textContent).toBe('1');
    expect(pages[1]!.querySelector('.td-pg-header .td-field')!.textContent).toBe('2');
    expect(pages[1]!.querySelector('.td-pg-footer .td-field')!.textContent).toBe('2');
  });

  it('draws the notes at the bottom of the page whose lines refer to them, and numbers the reference by its order', () => {
    const root = buildPages(fixture());
    const pages = root.querySelectorAll('.td-pg');
    const notes = pages[0]!.querySelector('.td-pg-notes')!;
    expect(notes.querySelector('.td-note-num')!.textContent).toBe('1');
    expect(notes.textContent).toContain('xxxx');
    expect(pages[1]!.querySelector('.td-pg-notes')).toBeNull();
    const ref = pages[0]!.querySelector('.td-footnote-ref')!;
    expect(ref.getAttribute('data-n')).toBe('1');
    expect(ref.classList.contains('td-nref-fixed')).toBe(true);
  });

  it('puts the margin the map collapsed above a block, and no indent on the rest of a paragraph', () => {
    const ctx = fixture();
    const el = pageDom(ctx.map.pages[0]!, ctx);
    const second = el.querySelectorAll<HTMLElement>('.td-pg-body p')[1]!;
    expect(second.style.marginTop).toBe('10px');
    expect(second.style.marginBottom).toBe('0px');
  });

  it('fills the page fields of a part (PAGE, NUMPAGES, SECTIONPAGES)', () => {
    const ctx = fixture();
    const host = document.createElement('div');
    for (const [instr, shown] of [
      ['PAGE', '?'],
      [' NUMPAGES ', '?'],
      ['SECTIONPAGES', '?'],
      ['DATE', 'd'],
    ] as const) {
      const f = document.createElement('span');
      f.className = 'td-field';
      f.setAttribute('data-instr', instr);
      f.textContent = shown;
      host.append(f);
    }
    fillFields(host, ctx.map.pages[1]!, ctx.map);
    expect([...host.children].map((e) => e.textContent)).toEqual(['2', '2', '2', 'd']);
  });
});

describe('pages: the print stylesheet', () => {
  it('names a page for each paper size and gives the pages no margin', () => {
    const blocks = (s: number): MeasuredBlock => ({
      index: s,
      section: s,
      kind: 'solid',
      height: 10,
      gap: 0,
      keepNext: false,
      keepLines: false,
      pageBreakBefore: false,
      needsUnits: false,
      units: () => [{ h: 10, offset: 0 }],
      headerRows: 0,
      size: 2,
    });
    const map = paginate({
      blocks: [blocks(0), blocks(1)],
      sections: [section(), section({ id: 's2', pageW: 800, pageH: 400, landscape: true })],
      partHeights: {},
      noteSeparator: 8,
      columns: false,
      evenAndOdd: false,
    });
    expect(pageSizes(map).map((s) => s.key)).toEqual(['600x500', '800x400']);
    const css = pagesPrintCss(map);
    expect(css).toContain('@page pg0 { size: 600px 500px; margin: 0; }');
    expect(css).toContain('@page pg1 { size: 800px 400px; margin: 0; }');
    expect(css).toContain('.td-pg[data-size="800x400"] { page: pg1; }');
    expect(css).toContain('break-after: page');
  });
});
