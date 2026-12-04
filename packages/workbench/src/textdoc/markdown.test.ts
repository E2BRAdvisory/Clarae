import { describe, expect, it } from 'vitest';
import { parseDoc } from './editing';
import { docToMarkdown } from './markdown';

const t = (text: string, ...marks: object[]) => ({
  type: 'text',
  text,
  ...(marks.length ? { marks } : {}),
});
const p = (...content: object[]) => ({ type: 'paragraph', content });
const li = (...content: object[]) => ({ type: 'list_item', content });
const md = (...content: object[]): string =>
  docToMarkdown(parseDoc(JSON.stringify({ type: 'doc', content })));

describe('docToMarkdown', () => {
  it('writes headings and paragraphs separated by a blank line', () => {
    expect(
      md({ type: 'heading', attrs: { level: 2 }, content: [t('Title')] }, p(t('Body text'))),
    ).toBe('## Title\n\nBody text\n');
  });

  it('writes emphasis, merging adjacent runs and keeping spaces outside the markers', () => {
    expect(md(p(t('a ', { type: 'bold' }), t('b ', { type: 'bold' }), t('c')))).toBe('**a b** c\n');
    expect(md(p(t('x', { type: 'italic' }), t('y', { type: 'strike' })))).toBe('_x_~~y~~\n');
  });

  it('writes links and drops the ones without an address', () => {
    expect(
      md(p(t('site', { type: 'link', attrs: { href: 'https://e.com/a b(1)' } }), t(' and '))),
    ).toBe('[site](https://e.com/a%20b%281%29) and \n');
  });

  it('escapes what would be read as Markdown', () => {
    expect(md(p(t('1 * 2 [x] _y_')))).toBe('1 \\* 2 \\[x\\] \\_y\\_\n');
    expect(md(p(t('# not a heading')))).toBe('\\# not a heading\n');
    expect(md(p(t('- not a list')))).toBe('\\- not a list\n');
  });

  it('escapes the start of every line after a hard break', () => {
    const br = { type: 'hard_break' };
    expect(md(p(t('a'), br, t('- b'), br, t('# c'), br, t('1. d'), br, t('> e')))).toBe(
      'a  \n\\- b  \n\\# c  \n1\\. d  \n\\> e\n',
    );
    expect(md({ type: 'bullet_list', content: [li(p(t('a'), br, t('- b')))] })).toBe(
      '- a  \n  \\- b\n',
    );
  });

  it('keeps a heading on one line and escapes tilde and ampersand', () => {
    expect(
      md({
        type: 'heading',
        attrs: { level: 1 },
        content: [t('a'), { type: 'hard_break' }, t('b')],
      }),
    ).toBe('# a b\n');
    expect(md(p(t('~~x~~ &copy; a&b')))).toBe('\\~\\~x\\~\\~ \\&copy; a\\&b\n');
    const cell = { type: 'table_cell', content: [p(t('~x~ &amp;'))] };
    expect(md({ type: 'table', content: [{ type: 'table_row', content: [cell] }] })).toBe(
      '| \\~x\\~ \\&amp; |\n| --- |\n',
    );
  });

  it('writes nested bullet and numbered lists', () => {
    const out = md({
      type: 'ordered_list',
      attrs: { start: 3 },
      content: [
        li(p(t('first')), { type: 'bullet_list', content: [li(p(t('inner')))] }),
        li(p(t('second'))),
      ],
    });
    expect(out).toBe('3. first\n   - inner\n4. second\n');
  });

  it('writes a GFM table, with the first row as header and pipes escaped', () => {
    const cell = (s: string) => ({ type: 'table_cell', content: [p(t(s))] });
    const out = md({
      type: 'table',
      content: [
        { type: 'table_row', content: [cell('A'), cell('B')] },
        { type: 'table_row', content: [cell('1|2'), cell('3')] },
      ],
    });
    expect(out).toBe('| A | B |\n| --- | --- |\n| 1\\|2 | 3 |\n');
  });

  it('keeps the alt text of a picture, skips tracked deletions and empty paragraphs', () => {
    expect(
      md(
        p(t('see '), { type: 'image', attrs: { alt: 'a chart' } }),
        p(),
        p(t('gone', { type: 'deletion' }), t('kept', { type: 'insertion' })),
      ),
    ).toBe('see a chart\n\nkept\n');
  });

  it('is empty for an empty document', () => {
    expect(md(p())).toBe('');
  });
});
