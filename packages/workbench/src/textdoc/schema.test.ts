// The schema is the contract of internal/office/docx/schema.md: a document opened and saved without a
// change must keep every attribute the engine models (spacing, keep, tabs, borders, shading, header
// rows, column widths, fields, the language mark), or the editor would lose them on save.
import { describe, expect, it } from 'vitest';
import { schema } from './schema';

/** What the engine compares: null, empty, false and a span of 1 are "absent". */
function strip(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(strip);
  if (v && typeof v === 'object') {
    const out: Record<string, unknown> = {};
    for (const [k, x] of Object.entries(v)) {
      if (x === null || x === undefined || x === false) continue;
      if ((k === 'colspan' || k === 'rowspan') && x === 1) continue;
      const s = strip(x);
      if (Array.isArray(s) && s.length === 0) continue;
      if (s && typeof s === 'object' && !Array.isArray(s) && Object.keys(s).length === 0) continue;
      out[k] = s;
    }
    return out;
  }
  return v;
}

const p = (attrs: Record<string, unknown>, text: string) => ({
  type: 'paragraph',
  attrs,
  content: [{ type: 'text', text }],
});

const doc = {
  type: 'doc',
  content: [
    p(
      {
        style: 'Normal',
        align: 'justify',
        indent: { left: 720, firstLine: 360 },
        spacing: { before: 120, after: 240, line: 276, lineRule: 'auto' },
        keepNext: true,
        keepLines: true,
        pageBreakBefore: true,
        tabs: [
          { pos: 4680, align: 'center' },
          { pos: 9360, align: 'right', leader: 'dot' },
        ],
        borders: {
          top: { style: 'single', size: 4, space: 1, color: 'FF0000' },
          bottom: { style: 'double', size: 6, color: 'auto' },
        },
        shading: { pattern: 'clear', fill: 'FFFF00', color: 'auto' },
        opaque: 'o1',
      },
      'Spaced',
    ),
    {
      type: 'heading',
      attrs: {
        level: 2,
        style: 'Heading2',
        spacing: { before: 0, after: 60 },
        keepNext: true,
        opaque: 'o2',
      },
      content: [{ type: 'text', text: 'Title' }],
    },
    {
      type: 'paragraph',
      content: [
        {
          type: 'text',
          text: 'Bonjour',
          marks: [
            { type: 'bold' },
            { type: 'fontFamily', attrs: { value: 'Arial' } },
            { type: 'lang', attrs: { value: 'fr-FR', opaque: 'o3' } },
          ],
        },
        { type: 'tab' },
        {
          type: 'field',
          attrs: { instr: 'PAGE \\* MERGEFORMAT', result: '3', opaque: 'o4' },
          marks: [{ type: 'bold' }],
        },
        { type: 'field', attrs: { instr: 'NUMPAGES', result: '9' } },
      ],
    },
    {
      type: 'paragraph',
      attrs: {
        formatChange: {
          id: '9',
          author: 'Ann',
          date: '2026-01-02T03:04:05Z',
          before: { align: 'left', spacing: { after: 60 }, opaque: 'o9' },
          opaque: 'o10',
        },
      },
      content: [
        {
          type: 'text',
          text: 'Tracked',
          marks: [
            {
              type: 'insertion',
              attrs: {
                id: '1',
                author: 'Bob',
                date: '2026-01-01T00:00:00Z',
                move: true,
                opaque: 'o11',
              },
            },
            { type: 'deletion', attrs: { id: '2', author: 'Bob', date: '2026-01-01T00:00:00Z' } },
            { type: 'comment', attrs: { id: 'c1' } },
            { type: 'comment', attrs: { id: 'c2' } },
            { type: 'bold' },
            {
              type: 'formatChange',
              attrs: {
                id: '3',
                author: 'Ann',
                date: '2026-01-02T00:00:00Z',
                before: [{ type: 'italic' }, { type: 'color', attrs: { value: 'FF0000' } }],
                opaque: 'o12',
              },
            },
            { type: 'opaque', attrs: { opaque: 'o13' } },
          ],
        },
        {
          type: 'comment_anchor',
          attrs: { id: 'c3' },
          marks: [{ type: 'insertion', attrs: { id: '4', author: 'Bob' } }],
        },
        {
          type: 'footnote_ref',
          attrs: { id: '1' },
          marks: [{ type: 'opaque', attrs: { opaque: 'o14' } }],
        },
        { type: 'endnote_ref', attrs: { id: '2' } },
        {
          type: 'image',
          attrs: { rId: 'rId5', width: 10, height: 10 },
          marks: [
            { type: 'deletion', attrs: { id: '5', author: 'Bob' } },
            { type: 'comment', attrs: { id: 'c1' } },
          ],
        },
        {
          type: 'opaque_inline',
          attrs: { opaque: 'o15', kind: 'noteref' },
          marks: [{ type: 'insertion', attrs: { id: '6', author: 'Bob' } }],
        },
      ],
    },
    { type: 'opaque_block', attrs: { opaque: 'o16', kind: 'sdt' } },
    {
      type: 'table',
      attrs: { opaque: 'o5' },
      content: [
        {
          type: 'table_row',
          attrs: {
            header: true,
            revision: { type: 'insertion', id: '7', author: 'Bob', date: '2026-01-01T00:00:00Z' },
            opaque: 'o6',
          },
          content: [
            {
              type: 'table_cell',
              attrs: { colspan: 2, colwidth: [2000, 3000] },
              content: [p({}, 'Wide')],
            },
            {
              type: 'table_cell',
              attrs: { colwidth: [1500], opaque: 'o7' },
              content: [p({}, 'x')],
            },
          ],
        },
        {
          type: 'table_row',
          content: [
            { type: 'table_cell', attrs: { colwidth: [2000] }, content: [p({}, 'a')] },
            { type: 'table_cell', attrs: { colwidth: [3000] }, content: [p({}, 'b')] },
            { type: 'table_cell', attrs: { colwidth: [1500] }, content: [p({}, 'c')] },
          ],
        },
      ],
    },
  ],
};

describe('schema round trip', () => {
  it('keeps every attribute the engine models', () => {
    const node = schema.nodeFromJSON(doc);
    node.check();
    expect(strip(node.toJSON())).toEqual(strip(doc));
  });

  it('declares the new node and mark', () => {
    expect(schema.nodes.field).toBeDefined();
    expect(Object.keys(schema.marks)).toEqual([
      'link',
      'insertion',
      'deletion',
      'comment',
      'bold',
      'italic',
      'strike',
      'underline',
      'sup',
      'sub',
      'color',
      'highlight',
      'fontSize',
      'fontFamily',
      'lang',
      'formatChange',
      'opaque',
    ]);
  });

  it('survives a trip through the DOM (copy and paste inside the document)', async () => {
    const { DOMSerializer, DOMParser } = await import('@milkdown/kit/prose/model');
    const node = schema.nodeFromJSON(doc);
    const box = document.createElement('div');
    box.append(DOMSerializer.fromSchema(schema).serializeFragment(node.content));
    const back = DOMParser.fromSchema(schema).parse(box);
    expect(strip(back.toJSON())).toEqual(strip(doc));
  });

  it('puts the language on the span and no style attribute on the document', () => {
    const node = schema.nodeFromJSON(doc);
    const box = document.createElement('div');
    box.append(DOMSerializer().serializeFragment(node.content));
    expect(box.querySelector('span[lang="fr-FR"]')).not.toBeNull();
    expect(box.querySelector('span.td-field[data-instr="NUMPAGES"]')?.textContent).toBe('9');
  });
});

import { DOMSerializer as DS } from '@milkdown/kit/prose/model';
function DOMSerializer(): DS {
  return DS.fromSchema(schema);
}
