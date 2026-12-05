// The rules of the paragraph styles: inherited through basedOn, scoped to one editor, built from values the
// engine models (never from free text), and without a style attribute anywhere.
import { describe, expect, it } from 'vitest';
import type { OfficeModel } from '../app/api';
import { DocStyleSheet, declarations, newScope, styleCss } from './styleSheet';

const style = (s: Record<string, unknown>) => s as unknown as OfficeModel.DocxStyle;
const styles = [
  style({
    id: 'Normal',
    name: 'Normal',
    kind: 'paragraph',
    default: true,
    rPr: { fontFamily: 'Georgia' },
  }),
  style({
    id: 'Quote',
    name: 'Quote',
    kind: 'paragraph',
    basedOn: 'Normal',
    pPr: {
      align: 'center',
      indent: { left: 720 },
      spacing: { before: 120, after: 240, line: 276, lineRule: 'auto' },
    },
    rPr: { italic: true, color: 'AA0000', fontSize: 12 },
  }),
  style({ id: 'Emph', name: 'Emph', kind: 'character', rPr: { bold: true } }),
];

describe('styleCss', () => {
  it('gives a style its own properties and those it is based on, under the scope of the editor', () => {
    const css = styleCss(styles, '.td-doc-1', new Set(['Quote']));
    expect(css).toContain('.td-doc-1 [data-style="Quote"]{');
    expect(css).toContain('font-family:"Georgia"');
    expect(css).toContain('font-style:italic');
    expect(css).toContain('color:#AA0000');
    expect(css).toContain('text-align:center');
    expect(css).toContain('margin-left:48px');
    expect(css).toContain('font-size:16px');
  });

  it('writes a rule only for the styles that are used, and for paragraph styles', () => {
    expect(styleCss(styles, '.s', new Set())).toBe('');
    expect(styleCss(styles, '.s', new Set(['Emph', 'Missing']))).toBe('');
    expect(styleCss(styles, '.s', new Set(['Normal'])).split('\n')).toHaveLength(2);
  });

  it('survives a cycle of basedOn and an id with quotes', () => {
    const odd = [
      style({ id: 'A', name: 'A', kind: 'paragraph', basedOn: 'B', rPr: { bold: true } }),
      style({ id: 'B', name: 'B', kind: 'paragraph', basedOn: 'A', rPr: { italic: true } }),
      style({ id: 'a"b', name: 'q', kind: 'paragraph', rPr: { bold: true } }),
    ];
    expect(styleCss(odd, '.s', new Set(['A']))).toContain('font-weight:bold');
    const css = styleCss(odd, '.s', new Set(['a"b']));
    expect(css).toContain('[data-style="a\\22 b"]');
  });

  it('never puts free text in a declaration', () => {
    const d = declarations(
      { shading: { fill: 'red;}body{display:none' }, align: 'x;}' },
      { color: 'url(javascript:1)', fontFamily: 'Arial";}body{x:' },
    );
    expect(d.join(';')).not.toMatch(/url|javascript|body\{|;\}/);
  });

  it('draws a paragraph without a style as the default style, and styles by default when none is asked', () => {
    const css = styleCss(styles, '.s');
    expect(css).toContain('.s p:not([data-style]){font-family:"Georgia"}');
    expect(css.split('\n').length).toBe(3);
  });

  it('does not fail where the browser has no constructable stylesheets', () => {
    const sheet = new DocStyleSheet();
    expect(newScope()).toMatch(/^td-doc-\d+$/);
    sheet.set('.x{color:red}');
    sheet.dispose();
  });
});
