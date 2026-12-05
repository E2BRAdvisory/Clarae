import { describe, expect, it, vi } from 'vitest';
import { initI18n } from '../i18n';
import type { EditorState, Transaction } from '@milkdown/kit/prose/state';
import { TextSelection } from '@milkdown/kit/prose/state';
import { redo, undo } from '@milkdown/kit/prose/history';
import {
  DOMParser as PMDOMParser,
  DOMSerializer,
  type Node as PMNode,
} from '@milkdown/kit/prose/model';
import {
  addColumnAfter,
  addRowAfter,
  deleteColumn,
  deleteRow,
  deleteTable,
} from '@milkdown/kit/prose/tables';
import {
  createState,
  decreaseIndent,
  docJSON,
  increaseIndent,
  insertImage,
  insertPageBreak,
  insertTable,
  normalizeUrl,
  parseDoc,
  setAlign,
  setColor,
  setFontSize,
  setLink,
  setParagraphStyle,
  toggleBold,
  toggleList,
  toolbarState,
} from './editing';
import { schema } from './schema';

initI18n('en');

const EXAMPLE = {
  type: 'doc',
  content: [
    {
      type: 'heading',
      attrs: {
        level: 1,
        style: 'Heading1',
        opaque: 'o1',
      },
      content: [
        {
          type: 'opaque_inline',
          attrs: {
            kind: 'bookmark',
            opaque: 'o2',
          },
        },
        {
          type: 'text',
          text: 'Introduction',
        },
      ],
    },
    {
      type: 'paragraph',
      attrs: {
        align: 'justify',
        indent: {
          left: 720,
          firstLine: 360,
        },
      },
      content: [
        {
          type: 'text',
          text: 'Bold and red ',
          marks: [
            {
              type: 'bold',
            },
            {
              type: 'color',
              attrs: {
                value: 'C00000',
              },
            },
            {
              type: 'fontSize',
              attrs: {
                value: 14,
              },
            },
          ],
        },
        {
          type: 'text',
          text: 'a link',
          marks: [
            {
              type: 'link',
              attrs: {
                href: 'https://example.com/a?b=1&c=2',
              },
            },
          ],
        },
        {
          type: 'tab',
        },
        {
          type: 'opaque_inline',
          attrs: {
            kind: 'field',
            label: '1',
            opaque: 'o3',
          },
        },
      ],
    },
    {
      type: 'ordered_list',
      attrs: {
        numId: '1',
        level: 0,
        format: 'decimal',
        start: 1,
      },
      content: [
        {
          type: 'list_item',
          content: [
            {
              type: 'paragraph',
              content: [
                {
                  type: 'text',
                  text: 'First',
                },
              ],
            },
            {
              type: 'ordered_list',
              attrs: {
                numId: '1',
                level: 1,
                format: 'lowerLetter',
                start: 1,
              },
              content: [
                {
                  type: 'list_item',
                  content: [
                    {
                      type: 'paragraph',
                      content: [
                        {
                          type: 'text',
                          text: 'Nested',
                        },
                      ],
                    },
                  ],
                },
              ],
            },
          ],
        },
        {
          type: 'list_item',
          content: [
            {
              type: 'paragraph',
              content: [
                {
                  type: 'text',
                  text: 'Second',
                },
              ],
            },
          ],
        },
      ],
    },
    {
      type: 'table',
      attrs: {
        opaque: 'o4',
      },
      content: [
        {
          type: 'table_row',
          content: [
            {
              type: 'table_cell',
              attrs: {
                colspan: 2,
              },
              content: [
                {
                  type: 'paragraph',
                  content: [
                    {
                      type: 'text',
                      text: 'Spans two',
                    },
                  ],
                },
              ],
            },
            {
              type: 'table_cell',
              attrs: {
                rowspan: 2,
              },
              content: [
                {
                  type: 'paragraph',
                  content: [
                    {
                      type: 'text',
                      text: 'Tall',
                    },
                  ],
                },
              ],
            },
          ],
        },
        {
          type: 'table_row',
          content: [
            {
              type: 'table_cell',
              content: [
                {
                  type: 'paragraph',
                  content: [
                    {
                      type: 'text',
                      text: 'A',
                    },
                  ],
                },
              ],
            },
            {
              type: 'table_cell',
              content: [
                {
                  type: 'paragraph',
                  content: [
                    {
                      type: 'text',
                      text: 'B',
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    },
    {
      type: 'opaque_block',
      attrs: {
        kind: 'field',
        label: 'Contents',
        opaque: 'o5',
      },
    },
    {
      type: 'paragraph',
      content: [
        {
          type: 'image',
          attrs: {
            rId: 'rId11',
            width: 100,
            height: 50,
            alt: 'A red dot',
          },
        },
      ],
    },
  ],
};

/** What the engine compares: null attributes and colspan/rowspan 1 do not count (schema.go canonicalize). */
function canon(n: unknown): unknown {
  if (Array.isArray(n)) return n.map(canon);
  if (n && typeof n === 'object') {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(n)) {
      if (k === 'attrs') {
        const a: Record<string, unknown> = {};
        for (const [ak, av] of Object.entries(v as Record<string, unknown>)) {
          if (av === null || ((ak === 'colspan' || ak === 'rowspan') && av === 1)) continue;
          a[ak] = av;
        }
        if (Object.keys(a).length > 0) out.attrs = a;
      } else out[k] = canon(v);
    }
    return out;
  }
  return n;
}

function stateOf(json: object = EXAMPLE): EditorState {
  return createState(parseDoc(JSON.stringify(json)));
}

/** A paragraph document: cursor offsets are positions inside the text. */
function para(text: string): EditorState {
  return stateOf({
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  });
}

function select(state: EditorState, from: number, to = from): EditorState {
  return state.apply(state.tr.setSelection(TextSelection.create(state.doc, from, to)));
}

function run(
  state: EditorState,
  cmd: (s: EditorState, d?: (tr: Transaction) => void) => boolean,
): EditorState {
  let next = state;
  cmd(state, (tr) => {
    next = state.apply(tr);
  });
  return next;
}

describe('schema', () => {
  it('round-trips the document of schema.md as the engine compares it', () => {
    const doc = parseDoc(JSON.stringify(EXAMPLE));
    expect(canon(JSON.parse(docJSON(doc)))).toEqual(canon(EXAMPLE));
  });

  it('keeps every opaque token on nodes and marks', () => {
    const json = docJSON(parseDoc(JSON.stringify(EXAMPLE)));
    for (const token of ['o1', 'o2', 'o3', 'o4', 'o5']) expect(json).toContain('"' + token + '"');
    const marked = {
      type: 'doc',
      content: [
        {
          type: 'paragraph',
          attrs: { opaque: 'o9' },
          content: [
            {
              type: 'text',
              text: 'x',
              marks: [
                { type: 'underline', attrs: { style: 'double', opaque: 'o7' } },
                { type: 'opaque', attrs: { opaque: 'o8' } },
              ],
            },
          ],
        },
      ],
    };
    const back = docJSON(parseDoc(JSON.stringify(marked)));
    expect(back).toContain('o7');
    expect(back).toContain('o8');
    expect(back).toContain('o9');
  });

  it('writes the marks in canonical order whatever the order they were added in', () => {
    let s = para('hello');
    s = select(s, 1, 6);
    s = run(s, setFontSize(12));
    s = run(s, setColor('#ff0000'));
    s = run(s, toggleBold);
    const marks = (
      JSON.parse(docJSON(s.doc)) as { content: { content: { marks: { type: string }[] }[] }[] }
    ).content[0]!.content[0]!.marks.map((m) => m.type);
    expect(marks).toEqual(['bold', 'color', 'fontSize']);
  });

  it('draws the looks of the file without setting a style attribute (CSP)', () => {
    const host = document.createElement('div');
    const setAttribute = vi.spyOn(Element.prototype, 'setAttribute');
    host.append(
      DOMSerializer.fromSchema(schema).serializeFragment(parseDoc(JSON.stringify(EXAMPLE)).content),
    );
    expect(host.innerHTML).toContain('td-align-justify');
    // (the CSSOM reflects into the attribute of the DOM; what the CSP forbids is setting it as markup)
    expect(setAttribute.mock.calls.filter((c) => String(c[0]).toLowerCase() === 'style')).toEqual(
      [],
    );
    setAttribute.mockRestore();
    // the looks are there, through the CSSOM
    expect(host.querySelector<HTMLElement>('.td-size')?.style.fontSize).toBe('14pt');
    expect(host.querySelector<HTMLElement>('img')?.style.width).not.toBe('');
  });

  it('keeps tokens and attributes in a copy pasted inside the document', () => {
    const doc = parseDoc(JSON.stringify(EXAMPLE));
    const host = document.createElement('div');
    host.append(DOMSerializer.fromSchema(schema).serializeFragment(doc.content));
    const back = PMDOMParser.fromSchema(schema).parse(host);
    expect(canon(JSON.parse(docJSON(back)))).toEqual(canon(EXAMPLE));
  });
});

describe('commands', () => {
  it('does not put the formatting of the user on a picture, but keeps the marks the engine wrote', () => {
    const doc = schema.node('doc', null, [
      schema.node('paragraph', null, [
        schema.text('ab'),
        schema.nodes.image!.create({ rId: 'rId1', width: 10, height: 10 }, null, [
          schema.mark('comment', { id: 'c1' }),
        ]),
      ]),
    ]);
    let s = createState(doc);
    s = s.apply(s.tr.setSelection(TextSelection.create(s.doc, 1, 4)));
    toggleBold(s, (tr) => (s = s.apply(tr)));
    const para = s.doc.child(0);
    expect(para.child(0).marks.map((m) => m.type.name)).toEqual(['bold']);
    const image = para.child(para.childCount - 1);
    expect(image.type.name).toBe('image');
    expect(image.marks.map((m) => m.type.name)).toEqual(['comment']);
  });

  it('toggles bold over a selection and reports it to the toolbar', () => {
    let s = select(para('hello world'), 1, 6);
    expect(toolbarState(s).bold).toBe(false);
    s = run(s, toggleBold);
    expect(toolbarState(s).bold).toBe(true);
    expect(JSON.stringify(s.doc.toJSON())).toContain('"bold"');
    s = run(s, toggleBold);
    expect(toolbarState(s).bold).toBe(false);
  });

  it('sets and removes colour and size, for the next typing when nothing is selected', () => {
    let s = select(para('hello'), 3);
    s = run(s, setColor('c00000'));
    s = run(s, setFontSize(18));
    expect(toolbarState(s)).toMatchObject({ color: 'C00000', fontSize: 18 });
    s = run(s, setColor(null));
    expect(toolbarState(s).color).toBe('');
  });

  it('applies a heading style, then the default style, keeping the other attributes', () => {
    let s = select(
      stateOf({
        type: 'doc',
        content: [
          {
            type: 'paragraph',
            attrs: { align: 'center', opaque: 'o1' },
            content: [{ type: 'text', text: 'Title' }],
          },
        ],
      }),
      2,
    );
    s = run(s, setParagraphStyle('Heading2', 2, false));
    const h = s.doc.firstChild!;
    expect(h.type.name).toBe('heading');
    expect(h.attrs).toMatchObject({ level: 2, style: 'Heading2', align: 'center', opaque: 'o1' });
    expect(toolbarState(s).headingLevel).toBe(2);
    s = run(s, setParagraphStyle('Normal', 0, true));
    expect(s.doc.firstChild!.type.name).toBe('paragraph');
    expect(s.doc.firstChild!.attrs).toMatchObject({ style: null, align: 'center', opaque: 'o1' });
  });

  it('aligns the paragraphs of the selection', () => {
    let s = select(para('a'), 1);
    s = run(s, setAlign('right'));
    expect(toolbarState(s).align).toBe('right');
    s = run(s, setAlign('left'));
    expect(s.doc.firstChild!.attrs.align).toBeNull();
  });

  it('makes a bulleted list, switches it to numbered, and takes it out', () => {
    let s = select(para('item'), 2);
    s = run(s, toggleList('bullet'));
    expect(s.doc.firstChild!.type.name).toBe('bullet_list');
    expect(toolbarState(s).list).toBe('bullet');
    s = run(s, toggleList('ordered'));
    expect(s.doc.firstChild!.type.name).toBe('ordered_list');
    expect(s.doc.firstChild!.attrs).toMatchObject({
      numId: null,
      level: 0,
      format: 'decimal',
      start: 1,
    });
    s = run(s, toggleList('ordered'));
    expect(s.doc.firstChild!.type.name).toBe('paragraph');
  });

  it('nests a list item and keeps level equal to the depth', () => {
    let s = stateOf({
      type: 'doc',
      content: [
        {
          type: 'bullet_list',
          attrs: { level: 0 },
          content: [
            {
              type: 'list_item',
              content: [{ type: 'paragraph', content: [{ type: 'text', text: 'one' }] }],
            },
            {
              type: 'list_item',
              content: [{ type: 'paragraph', content: [{ type: 'text', text: 'two' }] }],
            },
          ],
        },
      ],
    });
    s = select(s, s.doc.content.size - 3);
    s = run(s, increaseIndent);
    const outer = s.doc.firstChild!;
    expect(outer.childCount).toBe(1);
    const nested = outer.firstChild!.lastChild!;
    expect(nested.type.name).toBe('bullet_list');
    expect(nested.attrs.level).toBe(1);
    // back out: the item returns to the outer list, still level 0
    s = select(s, s.doc.content.size - 5);
    s = run(s, decreaseIndent);
    expect(s.doc.firstChild!.childCount).toBe(2);
    expect(s.doc.firstChild!.attrs.level).toBe(0);
  });

  it('indents a plain paragraph in steps of half an inch, and back to none', () => {
    let s = select(para('a'), 1);
    s = run(s, increaseIndent);
    s = run(s, increaseIndent);
    expect(s.doc.firstChild!.attrs.indent).toEqual({ left: 1440 });
    s = run(s, decreaseIndent);
    s = run(s, decreaseIndent);
    s = run(s, decreaseIndent);
    expect(s.doc.firstChild!.attrs.indent).toBeNull();
  });

  it('inserts a table with a paragraph after it, and a page break and an image', () => {
    let s = select(para('text'), 5);
    s = run(s, insertTable(2, 3));
    const table = s.doc.child(1);
    expect(table.type.name).toBe('table');
    expect(table.childCount).toBe(2);
    expect(table.firstChild!.childCount).toBe(3);
    expect(s.doc.lastChild!.type.name).toBe('paragraph');
    expect(toolbarState(s).inTable).toBe(true);
    s = run(s, insertTable());
    expect(s.doc.childCount).toBe(3); // not inside a cell
    s = select(s, 2);
    s = run(s, insertPageBreak);
    s = run(s, insertImage({ rId: 'rId5', width: 10, height: 20, alt: 'x' }));
    const json = docJSON(s.doc);
    expect(json).toContain('page_break');
    expect(json).toContain('rId5');
  });

  it('puts a link on the selection, removes it, and inserts the address when nothing is selected', () => {
    let s = select(para('see here'), 5, 9);
    s = run(s, setLink('https://example.org'));
    expect(JSON.stringify(s.doc.toJSON())).toContain('https://example.org');
    s = select(s, 6);
    expect(toolbarState(s).link).toBe('https://example.org');
    s = run(s, setLink(null));
    expect(JSON.stringify(s.doc.toJSON())).not.toContain('https://example.org');
    let t = select(para('x'), 2);
    t = run(t, setLink('mailto:a@b.co'));
    expect(t.doc.textContent).toBe('xmailto:a@b.co');
  });

  it('only lets http, https and mailto through as links', () => {
    expect(normalizeUrl('https://a.b/c')).toBe('https://a.b/c');
    expect(normalizeUrl(' HTTP://a.b ')).toBe('HTTP://a.b');
    expect(normalizeUrl('mailto:a@b.co')).toBe('mailto:a@b.co');
    expect(normalizeUrl('a@b.co')).toBe('mailto:a@b.co');
    expect(normalizeUrl('example.org/x')).toBe('https://example.org/x');
    expect(normalizeUrl('localhost:8080/x')).toBe('https://localhost:8080/x');
    expect(normalizeUrl('javascript:alert(1)')).toBeNull();
    expect(normalizeUrl('data:text/html,x')).toBeNull();
    expect(normalizeUrl('vbscript:x')).toBeNull();
    expect(normalizeUrl('two words')).toBeNull();
    expect(normalizeUrl('')).toBeNull();
  });
});

describe('list levels', () => {
  const list = (level: number): object => ({
    type: 'doc',
    content: [
      {
        type: 'ordered_list',
        attrs: { numId: '1', level, format: 'decimal', start: 1 },
        content: [
          {
            type: 'list_item',
            content: [{ type: 'paragraph', content: [{ type: 'text', text: 'a' }] }],
          },
        ],
      },
      { type: 'paragraph', content: [{ type: 'text', text: 'tail' }] },
    ],
  });

  it('leaves a list that starts above level 0 as the file had it', () => {
    let s = stateOf(list(1));
    s = select(s, s.doc.content.size - 2);
    s = s.apply(s.tr.insertText('x'));
    expect(s.doc.firstChild!.attrs.level).toBe(1);
  });

  it('still raises a nested list to one more than the list around it', () => {
    let s = stateOf({
      type: 'doc',
      content: [
        {
          type: 'bullet_list',
          attrs: { level: 1 },
          content: [
            {
              type: 'list_item',
              content: [{ type: 'paragraph', content: [{ type: 'text', text: 'one' }] }],
            },
            {
              type: 'list_item',
              content: [{ type: 'paragraph', content: [{ type: 'text', text: 'two' }] }],
            },
          ],
        },
      ],
    });
    s = select(s, s.doc.content.size - 3);
    s = run(s, increaseIndent);
    expect(s.doc.firstChild!.attrs.level).toBe(1);
    expect(s.doc.firstChild!.firstChild!.lastChild!.attrs.level).toBe(2);
  });
});

describe('tables', () => {
  it('adds and removes rows and columns with the nodes of the schema', () => {
    let s = select(para('t'), 2);
    s = run(s, insertTable(2, 2));
    const tableAt = (): PMNode => s.doc.child(1);
    expect(tableAt().childCount).toBe(2);
    s = run(s, addRowAfter);
    expect(tableAt().childCount).toBe(3);
    s = run(s, addColumnAfter);
    expect(tableAt().firstChild!.childCount).toBe(3);
    s = run(s, deleteRow);
    s = run(s, deleteColumn);
    expect(tableAt().childCount).toBe(2);
    expect(tableAt().firstChild!.childCount).toBe(2);
    s = run(s, deleteTable);
    expect(s.doc.child(1)?.type.name).not.toBe('table');
    // the paragraph that stays is still a valid document
    s.doc.check();
  });
});

describe('history', () => {
  it('undoes and redoes an edit, and the toolbar knows whether it can', () => {
    let s = select(para('hello'), 1, 6);
    expect(toolbarState(s).canUndo).toBe(false);
    s = run(s, toggleBold);
    expect(toolbarState(s)).toMatchObject({ canUndo: true, canRedo: false });
    s = run(s, undo);
    expect(JSON.stringify(s.doc.toJSON())).not.toContain('"bold"');
    expect(toolbarState(s)).toMatchObject({ canUndo: false, canRedo: true });
    s = run(s, redo);
    expect(JSON.stringify(s.doc.toJSON())).toContain('"bold"');
  });

  it('undoes a list change together with the level fix', () => {
    let s = select(para('x'), 1);
    s = run(s, toggleList('bullet'));
    s = run(s, undo);
    expect(s.doc.firstChild!.type.name).toBe('paragraph');
  });
});

describe('a long document', () => {
  it('applies an edit without walking more than a few milliseconds per transaction', () => {
    const content = Array.from({ length: 3000 }, (_, i) => ({
      type: 'paragraph',
      content: [{ type: 'text', text: 'Paragraph number ' + i + ' with some words in it.' }],
    }));
    let s = stateOf({ type: 'doc', content });
    s = select(s, 5);
    const t0 = performance.now();
    for (let i = 0; i < 20; i++) s = s.apply(s.tr.insertText('x'));
    const per = (performance.now() - t0) / 20;
    expect(s.doc.firstChild!.textContent.startsWith('Para' + 'x'.repeat(20))).toBe(true);
    expect(per).toBeLessThan(25);
  });
});
