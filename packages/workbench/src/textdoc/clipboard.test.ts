import { describe, expect, it } from 'vitest';
import { DOMParser as PMDOMParser } from '@milkdown/kit/prose/model';
import { initI18n } from '../i18n';
import { sessionSerializer, transformPastedHtml, withoutReview } from './clipboard';
import { docJSON, parseDoc } from './editing';
import { schema } from './schema';

initI18n('en');

const DOC = {
  type: 'doc',
  content: [
    {
      type: 'paragraph',
      attrs: { align: 'center', opaque: 'o1' },
      content: [
        { type: 'opaque_inline', attrs: { kind: 'field', label: '7', opaque: 'o2' } },
        {
          type: 'text',
          text: 'bold',
          marks: [{ type: 'bold' }, { type: 'color', attrs: { value: 'C00000', opaque: 'o3' } }],
        },
        { type: 'image', attrs: { rId: 'rId7', width: 10, height: 10, alt: 'x' } },
      ],
    },
    {
      type: 'ordered_list',
      attrs: { numId: '4', level: 0, format: 'decimal', start: 1 },
      content: [
        {
          type: 'list_item',
          content: [{ type: 'paragraph', content: [{ type: 'text', text: 'one' }] }],
        },
      ],
    },
    { type: 'opaque_block', attrs: { kind: 'field', label: 'Contents', opaque: 'o4' } },
  ],
};

/** The HTML a copy of the whole document puts on the clipboard of the session. */
function copied(token: string): string {
  const host = document.createElement('div');
  host.append(sessionSerializer(token).serializeFragment(parseDoc(JSON.stringify(DOC)).content));
  return host.innerHTML;
}

const paste = (html: string): string =>
  docJSON(
    PMDOMParser.fromSchema(schema).parse(
      new window.DOMParser().parseFromString(html, 'text/html').body,
    ),
  );

describe('paste between sessions', () => {
  it('keeps tokens, numbering and pictures inside the same session', () => {
    const out = paste(transformPastedHtml(copied('A'), 'A'));
    for (const k of ['o1', 'o2', 'o3', 'o4', 'rId7', '"numId":"4"']) expect(out).toContain(k);
  });

  it('strips everything another session owns', () => {
    const out = paste(transformPastedHtml(copied('A'), 'B'));
    expect(out).not.toMatch(/"o\d"/);
    expect(out).not.toContain('rId7');
    expect(out).not.toContain('"numId":"4"');
    // what the user sees is kept: text, marks, alignment, the label of fields and of the opaque block
    expect(out).toContain('"align":"center"');
    expect(out).toContain('"bold"');
    expect(out).toContain('C00000');
    expect(out).toContain('"7"');
    expect(out).toContain('Contents');
    expect(out).toContain('one');
  });

  it('treats data-pm without our stamp (other HTML that looks like ours) as foreign', () => {
    const html = '<p data-pm="{&quot;opaque&quot;:&quot;o9&quot;}">hi</p>';
    expect(paste(transformPastedHtml(html, 'A'))).not.toContain('o9');
  });

  it('leaves ordinary HTML alone', () => {
    const html = '<p>plain <b>bold</b></p>';
    expect(transformPastedHtml(html, 'A')).toBe(html);
  });
});

describe('pasted links', () => {
  const links = (html: string): string =>
    JSON.stringify(
      PMDOMParser.fromSchema(schema)
        .parse(new window.DOMParser().parseFromString(html, 'text/html').body)
        .toJSON(),
    );

  it('are dropped when the engine would refuse to write them', () => {
    for (const href of [
      'javascript:alert(1)',
      'JaVaScRiPt:1',
      'vbscript:x',
      'data:text/html,x',
      '',
      ' ',
    ]) {
      const out = links('<p><a href="' + href + '">text</a></p>');
      expect(out, href).not.toContain('"link"');
      expect(out).toContain('text');
    }
  });

  it('stay for http, https and mailto', () => {
    expect(links('<p><a href="https://example.org/a">t</a></p>')).toContain(
      'https://example.org/a',
    );
    expect(links('<p><a href="mailto:a@b.co">t</a></p>')).toContain('mailto:a@b.co');
  });
});

describe('withoutReview', () => {
  it('takes the comments and the revisions of the source out of a pasted slice', async () => {
    const { Fragment, Slice } = await import('@milkdown/kit/prose/model');
    const { schema } = await import('./schema');
    const marks = [
      schema.mark('insertion', { author: 'Bob', date: 'd' }),
      schema.mark('comment', { id: '7' }),
      schema.mark('bold'),
    ];
    const para = schema.node('paragraph', { formatChange: { id: '1', author: 'Bob' } }, [
      schema.text('hi', marks),
      schema.nodes.comment_anchor!.create({ id: '8' }),
      schema.nodes.image!.create({ rId: 'r' }, null, [schema.mark('deletion', { author: 'Bob' })]),
    ]);
    const out = withoutReview(new Slice(Fragment.from(para), 0, 0));
    const p = out.content.child(0);
    expect(p.attrs.formatChange).toBeNull();
    expect(p.childCount).toBe(2);
    expect(p.child(0).marks.map((m) => m.type.name)).toEqual(['bold']);
    expect(p.child(1).marks).toHaveLength(0);
  });
});

describe('a pasted slice and the sections of its document (ADR-0083)', () => {
  it('does not carry the id of the section a paragraph ended: the paragraph does not end one here', () => {
    const doc = schema.node('doc', null, [
      schema.node('paragraph', { sect: 's1' }, [schema.text('end of a section')]),
    ]);
    const slice = doc.slice(0, doc.content.size);
    const clean = withoutReview(slice);
    expect(clean.content.firstChild!.attrs.sect).toBeNull();
    expect(clean.content.firstChild!.textContent).toBe('end of a section');
    // the id travels in the copy (data-pm), so the paste has to drop it
    const html = (() => {
      const host = document.createElement('div');
      host.append(sessionSerializer('t').serializeFragment(doc.content));
      return host.innerHTML;
    })();
    expect(html).toContain('s1');
  });
});
