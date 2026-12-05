import { describe, expect, it } from 'vitest';
import { TextSelection } from '@milkdown/kit/prose/state';
import { createState } from './editing';
import { schema } from './schema';
import {
  applyCharacterStyle,
  changedIds,
  formOf,
  listedStyles,
  nameTaken,
  newStyleId,
  rPrOf,
  sampleLooks,
  styleFromSelection,
  styleOf,
  touchedStyles,
  updateFromSelection,
  upsert,
  type StyleDef,
} from './styles';

const S = (o: Record<string, unknown>): StyleDef => o as unknown as StyleDef;
const STYLES: StyleDef[] = [
  S({ id: 'Normal', name: 'Normal', kind: 'paragraph', default: true }),
  S({ id: 'Heading1', name: 'heading 1', kind: 'paragraph', heading: 1, basedOn: 'Normal' }),
  S({ id: 'Strong', name: 'Strong', kind: 'character', rPr: { bold: true, color: 'C00000' } }),
  S({ id: 'TableNormal', name: 'Normal Table', kind: 'table' }),
];

function stateWith() {
  const p = schema.node(
    'paragraph',
    {
      align: 'center',
      spacing: { before: 120, after: 60, line: 276, lineRule: 'auto' },
      keepNext: true,
      indent: { left: 720 },
    },
    [
      schema.text('Hello', [
        schema.marks.bold!.create(),
        schema.marks.fontSize!.create({ value: 14 }),
        schema.marks.fontFamily!.create({ value: 'Georgia' }),
        schema.marks.color!.create({ value: '336699' }),
        schema.marks.underline!.create({ style: 'double' }),
      ]),
    ],
  );
  const s = createState(schema.node('doc', null, [p]));
  return s.apply(s.tr.setSelection(TextSelection.create(s.doc, 2)));
}

describe('styles', () => {
  it('makes unique ids from names', () => {
    expect(newStyleId('My Style!', ['Normal'])).toBe('MyStyle');
    expect(newStyleId('My Style', ['mystyle', 'MyStyle1'])).toBe('MyStyle2');
    expect(newStyleId('???', [])).toBe('Style');
    expect(nameTaken(STYLES, ' STRONG ')).toBe(true);
    expect(nameTaken(STYLES, 'Strong', 'Strong')).toBe(false);
  });

  it('a style from the selection takes the paragraph and the text formatting', () => {
    const def = styleFromSelection(stateWith(), 'Callout', STYLES);
    expect(def).toMatchObject({
      id: 'Callout',
      name: 'Callout',
      kind: 'paragraph',
      basedOn: 'Normal',
    });
    expect(def.pPr).toEqual({
      align: 'center',
      indent: { left: 720 },
      spacing: { before: 120, after: 60, line: 276, lineRule: 'auto' },
      keepNext: true,
    });
    expect(def.rPr).toEqual({
      bold: true,
      fontSize: 14,
      fontFamily: 'Georgia',
      color: '336699',
      underline: 'double',
    });
  });

  it('updates a style from the selection, replacing its own formatting', () => {
    const old = S({
      id: 'Quote',
      name: 'Quote',
      kind: 'paragraph',
      pPr: { align: 'right' },
      rPr: { italic: true },
    });
    const next = updateFromSelection(stateWith(), old);
    expect(next.pPr).toMatchObject({ align: 'center' });
    expect(next.rPr).toMatchObject({ bold: true });
    expect((next.rPr as Record<string, unknown>).italic).toBeUndefined();
    expect(next.name).toBe('Quote');
  });

  it('upserts by id and reports what differs from the file', () => {
    const changed = S({ ...STYLES[1], name: 'Title' });
    const list = upsert(STYLES, changed);
    expect(list).toHaveLength(STYLES.length);
    const added = upsert(list, S({ id: 'New', name: 'New', kind: 'paragraph' }));
    expect(changedIds(STYLES, added)).toEqual(['Heading1', 'New']);
    expect(changedIds(STYLES, STYLES)).toEqual([]);
  });

  it('sends the styles touched in the session, even when they are back to their first values', () => {
    const touched = new Set(['Heading1']);
    expect(touchedStyles(STYLES, touched).map((x) => x.id)).toEqual(['Heading1']);
    expect(touchedStyles(STYLES, new Set())).toEqual([]);
  });

  it('round-trips the dialog and keeps what it does not show', () => {
    const style = S({
      id: 'Body',
      name: 'Body',
      kind: 'paragraph',
      pPr: {
        spacing: { before: 200, line: 360, lineRule: 'auto' },
        indent: { left: 360, hanging: 180 },
        tabs: [{ pos: 720, align: 'left' }],
      },
      rPr: { fontFamily: 'Arial', fontSize: 11, bold: true, underline: 'dotted' },
    });
    const form = formOf(style);
    expect(form).toMatchObject({
      before: '10',
      lines: '1.5',
      left: '18',
      fontSize: '11',
      underline: true,
    });
    expect(styleOf(style, form)).toEqual(style);
    const edited = styleOf(style, {
      ...form,
      name: 'Body text',
      after: '6',
      bold: false,
      align: 'justify',
      firstLine: '',
      color: '112233',
    });
    expect(edited.name).toBe('Body text');
    expect(edited.pPr).toMatchObject({
      align: 'justify',
      tabs: [{ pos: 720, align: 'left' }],
      indent: { left: 360, hanging: 180 },
    });
    expect((edited.pPr as Record<string, unknown>).spacing).toMatchObject({
      before: 200,
      after: 120,
      line: 360,
    });
    expect(edited.rPr).toMatchObject({ color: '112233', underline: 'dotted' });
    expect((edited.rPr as Record<string, unknown>).bold).toBeUndefined();
  });

  it('empty fields remove their property; a bad colour is dropped', () => {
    const style = S({
      id: 'A',
      name: 'A',
      kind: 'paragraph',
      pPr: { align: 'center', keepNext: true },
      rPr: { color: 'FF0000', fontSize: 12 },
    });
    const f = { ...formOf(style), align: '', keepNext: false, color: 'nope', fontSize: '' };
    const next = styleOf(style, f);
    expect(next.pPr).toBeUndefined();
    expect(next.rPr).toBeUndefined();
  });

  it('applies a character style as direct formatting', () => {
    const s = stateWith();
    const plain = s.apply(s.tr.removeMark(1, 6));
    const sel = plain.apply(plain.tr.setSelection(TextSelection.create(plain.doc, 1, 6)));
    let out = sel;
    applyCharacterStyle(STYLES[2]!)(sel, (tr) => (out = sel.apply(tr)));
    expect(rPrOf(out.doc.firstChild!.firstChild!.marks)).toEqual({ bold: true, color: 'C00000' });
  });

  it('lists paragraph and character styles only, and makes a sample look', () => {
    expect(listedStyles(STYLES).map((s) => s.id)).toEqual(['Normal', 'Heading1', 'Strong']);
    expect(
      sampleLooks(S({ rPr: { bold: true, fontSize: 40, underline: 'single', color: '00FF00' } })),
    ).toEqual({
      fontWeight: 'bold',
      fontSize: '18pt',
      textDecoration: 'underline',
      color: '#00FF00',
    });
  });
});
