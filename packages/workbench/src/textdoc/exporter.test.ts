import { describe, expect, it } from 'vitest';
import { docExporter, docToHtmlBody, docToPagesNode } from './exporter';
import { paginate } from './layout/paginate';
import { section } from './layout/testBlocks';
import { schema } from './schema';

const doc = schema.nodeFromJSON({
  type: 'doc',
  content: [
    {
      type: 'heading',
      attrs: {
        level: 1,
        align: 'center',
        opaque: 'o1',
        spacing: { before: 120 },
        borders: { top: { style: 'single', color: 'FF0000' } },
      },
      content: [{ type: 'text', text: 'Title' }],
    },
    {
      type: 'paragraph',
      attrs: { shading: { pattern: 'clear', fill: 'FFFF00' } },
      content: [
        {
          type: 'text',
          text: 'red ',
          marks: [
            { type: 'color', attrs: { value: 'FF0000' } },
            { type: 'fontFamily', attrs: { value: 'Georgia' } },
            { type: 'fontSize', attrs: { value: 18 } },
            { type: 'highlight', attrs: { value: 'yellow' } },
            { type: 'lang', attrs: { value: 'fr-FR' } },
          ],
        },
        { type: 'field', attrs: { instr: 'PAGE', result: '3' } },
        { type: 'page_break' },
        { type: 'opaque_inline', attrs: { kind: 'bookmark', label: 'hidden' } },
        {
          type: 'image',
          attrs: { rId: 'rId1', width: 90, height: 45, alt: 'a dot', opaque: 'o2' },
        },
      ],
    },
    {
      type: 'table',
      content: [
        {
          type: 'table_row',
          attrs: { header: true },
          content: [
            {
              type: 'table_cell',
              attrs: { colspan: 2, colwidth: [1500, 1500] },
              content: [{ type: 'paragraph', content: [{ type: 'text', text: 'wide' }] }],
            },
          ],
        },
      ],
    },
  ],
});

describe('docToHtmlBody', () => {
  it('has no style attribute and no bookkeeping of the editor, and keeps the looks as attributes', async () => {
    const html = await docToHtmlBody(doc, {
      dataUri: () => Promise.resolve('data:image/png;base64,AAAA'),
    });
    expect(html).not.toMatch(/\sstyle=/);
    expect(html).not.toMatch(/data-pm|data-style|contenteditable|class="td-/);
    expect(html).toContain('<h1 align="center">Title</h1>');
    expect(html).toMatch(
      /<font color="#ff0000" face="Georgia" size="5">|<font [^>]*color="#ff0000"/,
    );
    expect(html).toContain('<mark>');
    expect(html).toContain('lang="fr-FR"');
    expect(html).toContain('<hr>');
    expect(html).toContain('3'); // the field is its text
    expect(html).not.toContain('hidden'); // an opaque atom is left out
    expect(html).toContain('colspan="2"');
    expect(html).toContain('width="200"'); // 1500 + 1500 twips
  });

  it('embeds the pictures as data URLs, at their size', async () => {
    const html = await docToHtmlBody(doc, {
      dataUri: () => Promise.resolve('data:image/png;base64,AAAA'),
    });
    expect(html).toContain('src="data:image/png;base64,AAAA"');
    expect(html).toContain('alt="a dot"');
    expect(html).toContain('width="120"');
    expect(html).toContain('height="60"');
  });

  it('keeps the alternative text of a picture that cannot be read, and drops the remote ones', async () => {
    const html = await docToHtmlBody(doc, { dataUri: () => Promise.reject(new Error('gone')) });
    expect(html).toContain('alt="a dot"');
    expect(html).not.toContain('src=');
  });

  it('works without pictures at all', async () => {
    expect(await docToHtmlBody(doc, null)).toContain('<h1');
  });
});

describe('the PDF of a document (ADR-0083)', () => {
  const ctx = () => {
    const d = schema.node('doc', null, [
      schema.node('paragraph', null, [schema.text('one')]),
      schema.node('paragraph', { pageBreakBefore: true }, [schema.text('two')]),
    ]);
    const blocks = [0, 1].map((i) => ({
      index: i,
      section: 0,
      kind: 'flow' as const,
      height: 20,
      gap: 0,
      keepNext: false,
      keepLines: false,
      pageBreakBefore: i === 1,
      needsUnits: false,
      units: () => [{ h: 20, offset: 1 }],
      headerRows: 0,
      size: d.child(i).nodeSize,
    }));
    const map = paginate({
      blocks,
      sections: [section()],
      partHeights: {},
      noteSeparator: 8,
      columns: false,
      evenAndOdd: false,
    });
    return {
      doc: d,
      map,
      part: () => null,
      footnote: () => null,
      endnote: () => null,
      footnoteIds: [],
      endnoteIds: [],
      endnoteBlocks: [],
      scope: 's',
    };
  };

  it('is the pages of the layout, each of the size of its paper, with the stylesheet that names it', async () => {
    const { node, css } = await docToPagesNode(ctx(), null);
    expect(node.querySelectorAll('.td-pg')).toHaveLength(2);
    expect(node.querySelector('.td-pg')!.textContent).toBe('one');
    expect(css).toContain('@page pg0 { size: 600px 500px; margin: 0; }');
    // the positions are set through the CSSOM: no <style> element comes with the pages (the print adds its one stylesheet)
    expect(node.querySelector('style')).toBeNull();
  });

  it('is only offered the pages when there is a layout (else the estimate prints)', () => {
    const e = docExporter({
      vaultId: 'v',
      path: 'a.docx',
      doc: () => null,
      images: () => null,
      pages: () => Promise.resolve(null),
    });
    expect(e.actions).toContain('pdf');
  });
});
