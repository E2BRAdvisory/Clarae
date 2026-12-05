import { describe, expect, it } from 'vitest';
import { EditorState } from '@milkdown/kit/prose/state';
import { EditorView } from '@milkdown/kit/prose/view';
import { createState } from '../editing';
import { schema } from '../schema';
import { applyCuts, buildCuts, cutsOf, cutsPlugin, probeInlineCut, type CutsBuild } from './cuts';
import { paginate } from './paginate';
import { para, section, table } from './testBlocks';
import type { MeasuredBlock } from './types';

const labels = {
  page: (l: string) => 'Page ' + l,
  sectionEnd: (t: string) => 'End ' + t,
  columns: (n: number) => n + ' columns',
};

const text = (n: number) => schema.text('x'.repeat(n));
const p = (n: number, a: Record<string, unknown> = {}) => schema.node('paragraph', a, [text(n)]);

function build(
  doc: ReturnType<typeof schema.node>,
  blocks: MeasuredBlock[],
  o: Partial<CutsBuild> = {},
  sections = [section({ headerParts: { default: 'h' }, footerParts: { default: 'f' } })],
) {
  const map = paginate({
    blocks,
    sections,
    partHeights: { h: 10, f: 10 },
    noteSeparator: 8,
    columns: false,
    evenAndOdd: false,
  });
  const part = (k: string) =>
    schema.node('doc', null, [
      schema.node('paragraph', null, [schema.text(k === 'h' ? 'HEAD' : 'FOOT')]),
    ]);
  const b: CutsBuild = {
    doc,
    ctx: {
      doc,
      map,
      part,
      footnote: () => null,
      endnote: () => null,
      footnoteIds: [],
      endnoteIds: [],
      endnoteBlocks: [],
      scope: 's',
    },
    labels,
    inline: true,
    sectionEnds: [],
    columnNotices: [],
    ...o,
  };
  return { map, b };
}

describe('cutsOf', () => {
  it('puts a cut before the block that starts a page', () => {
    const doc = schema.node('doc', null, [p(250), p(20)]);
    const { map } = build(doc, [para(0, 20), para(1, 2, { pageBreakBefore: true })]);
    expect(cutsOf(map, 2)).toEqual([{ pages: [1], block: 1, rel: 0, mid: false }]);
  });

  it('puts a cut inside the paragraph that goes on in the next page', () => {
    const doc = schema.node('doc', null, [p(250)]);
    const { map } = build(doc, [para(0, 25)]);
    // 20 lines on the first page: the next one starts at the line 20 (offset 1 + 200)
    expect(cutsOf(map, 1)).toEqual([{ pages: [1], block: 0, rel: 201, mid: true }]);
  });

  it('has no cut for a document of one page, nor for the pages after the body (endnotes)', () => {
    const doc = schema.node('doc', null, [p(20)]);
    expect(cutsOf(build(doc, [para(0, 2)]).map, 1)).toEqual([]);
    const withEnd = [para(0, 2), { ...para(1, 1, { pageBreakBefore: true }), endnote: 'e1' }];
    expect(cutsOf(build(doc, withEnd).map, 1)).toEqual([]);
  });

  it('groups the blank pages of a section on an odd page with the page that follows', () => {
    const doc = schema.node('doc', null, [p(20), p(20)]);
    const blocks = [para(0, 2), { ...para(1, 2), section: 1 }];
    const { map } = build(doc, blocks, {}, [section(), section({ id: 's2', type: 'oddPage' })]);
    expect(map.pages.map((x) => x.blank)).toEqual([false, true, false]);
    expect(cutsOf(map, 2)).toEqual([{ pages: [1, 2], block: 1, rel: 0, mid: false }]);
  });
});

describe('buildCuts', () => {
  it('draws a cut between blocks, inside a paragraph, and the end of the last page', () => {
    const doc = schema.node('doc', null, [p(250), p(20, { pageBreakBefore: true })]);
    const { b } = build(doc, [para(0, 25), para(1, 2, { pageBreakBefore: true })]);
    const set = buildCuts(b);
    const found = set.find();
    // two cuts and the tail
    expect(found).toHaveLength(3);
    expect(found.map((d) => d.from)).toContain(201);
    expect(found.map((d) => d.from)).toContain(doc.child(0).nodeSize);
  });

  it('cuts only between blocks when the WebView cannot show a cut inside a paragraph', () => {
    const doc = schema.node('doc', null, [p(250)]);
    const { b } = build(doc, [para(0, 25)], { inline: false });
    // no cut inside the paragraph: only the tail
    expect(buildCuts(b).find()).toHaveLength(1);
  });

  it('puts the footer of the page that ends, a gap and the header of the next one in the cut', () => {
    const doc = schema.node('doc', null, [p(20), p(20, { pageBreakBefore: true })]);
    const { b } = build(doc, [para(0, 2), para(1, 2, { pageBreakBefore: true })]);
    const view = new EditorView(document.createElement('div'), {
      state: createState(doc).reconfigure({ plugins: [cutsPlugin()] }),
    });
    expect(applyCuts(view, doc, buildCuts(b))).toBe(true);
    const cut = view.dom.querySelector<HTMLElement>('.td-cut')!;
    expect(cut).not.toBeNull();
    expect(cut.getAttribute('role')).toBe('separator');
    expect(cut.querySelector('.td-cut-footer')!.textContent).toBe('FOOT');
    expect(cut.querySelector('.td-cut-header')!.textContent).toBe('HEAD');
    expect(cut.querySelector('.td-cut-gap')!.getAttribute('data-label')).toBe('Page 2');
    // the three regions add up to what is left of the page, the gap and the top of the next one
    const px = (sel: string) => parseFloat(cut.querySelector<HTMLElement>(sel)!.style.height);
    const page = b.ctx.map.pages[0]!;
    expect(px('.td-cut-end')).toBeCloseTo(page.bodyHeight - page.used + page.bottomInset);
    expect(px('.td-cut-start')).toBeCloseTo(b.ctx.map.pages[1]!.topInset);
    expect(cut.getAttribute('contenteditable')).toBe('false');
    view.destroy();
  });

  it('draws a cut between two rows of a table as a row', () => {
    const row = (t: string) =>
      schema.node('table_row', null, [schema.node('table_cell', null, [p(t.length)])]);
    const tbl = schema.node(
      'table',
      null,
      Array.from({ length: 20 }, (_, i) => row('r' + i)),
    );
    const doc = schema.node('doc', null, [tbl]);
    const blk = { ...table(0, 20, 0, 30), size: tbl.nodeSize };
    blk.units = () => {
      let rel = 1;
      return Array.from({ length: 20 }, (_, i) => {
        const u = { h: 30, offset: rel };
        rel += tbl.child(i).nodeSize;
        return u;
      });
    };
    const { b } = build(doc, [blk]);
    const view = new EditorView(document.createElement('div'), {
      state: createState(doc).reconfigure({ plugins: [cutsPlugin()] }),
    });
    applyCuts(view, doc, buildCuts(b));
    const cut = view.dom.querySelector('tr.td-cut');
    expect(cut).not.toBeNull();
    expect(cut!.querySelector('td')!.getAttribute('colspan')).toBe('99');
    view.destroy();
  });

  it('marks the end of a section and says a section has columns, out of the flow', () => {
    const doc = schema.node('doc', null, [p(20, { sect: 's1' }), p(20)]);
    const { b } = build(doc, [para(0, 2), para(1, 2)], {
      sectionEnds: [{ block: 0, type: 'continuous' }],
      columnNotices: [{ block: 1, n: 2 }],
    });
    const view = new EditorView(document.createElement('div'), {
      state: createState(doc).reconfigure({ plugins: [cutsPlugin()] }),
    });
    applyCuts(view, doc, buildCuts(b));
    expect(view.dom.querySelector('.td-sect-mark')!.textContent).toBe('End continuous');
    expect(view.dom.querySelector('.td-col-notice')!.textContent).toBe('2 columns');
    expect(view.dom.querySelector('p.td-sect-end')).not.toBeNull();
    view.destroy();
  });

  it('does not put the decorations in a view whose document changed since', () => {
    const doc = schema.node('doc', null, [p(20)]);
    const { b } = build(doc, [para(0, 2)]);
    const view = new EditorView(document.createElement('div'), {
      state: createState(doc).reconfigure({ plugins: [cutsPlugin()] }),
    });
    view.dispatch(view.state.tr.insertText('z', 1));
    expect(applyCuts(view, doc, buildCuts(b))).toBe(false);
    view.destroy();
  });

  it('keeps the cuts where they were, mapped, while the text changes before the next layout', () => {
    const doc = schema.node('doc', null, [p(20), p(20, { pageBreakBefore: true })]);
    const { b } = build(doc, [para(0, 2), para(1, 2, { pageBreakBefore: true })]);
    const view = new EditorView(document.createElement('div'), {
      state: createState(doc).reconfigure({ plugins: [cutsPlugin()] }),
    });
    applyCuts(view, doc, buildCuts(b));
    view.dispatch(view.state.tr.insertText('ab', 1));
    expect(view.dom.querySelectorAll('.td-cut').length).toBeGreaterThan(0);
    view.destroy();
    void EditorState;
  });
});

describe('probeInlineCut', () => {
  it('says no where the page has no layout (so the editor cuts between blocks) and cleans up after itself', () => {
    expect(probeInlineCut()).toBe(false);
    expect(document.body.querySelectorAll('[contenteditable="true"]')).toHaveLength(0);
  });
});
