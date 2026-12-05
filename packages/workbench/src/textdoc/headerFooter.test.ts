import { describe, expect, it } from 'vitest';
import { Fragment, Slice } from '@milkdown/kit/prose/model';
import type { OfficeModel } from '../app/api';
import { schema } from './schema';
import {
  displaySlot,
  emptyPartDoc,
  hasImage,
  hfChanged,
  hfInput,
  pageField,
  parseHeaderFooter,
  partChanged,
  withFlags,
  withoutImages,
  withPartDoc,
} from './headerFooter';

const docJson = (text: string): string =>
  JSON.stringify({
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  });

const hf = (over: Record<string, unknown> = {}): OfficeModel.DocxHeaderFooter =>
  ({
    titlePg: false,
    evenAndOddHeaders: false,
    header: { default: { doc: docJson('Head') } },
    footer: { default: { doc: docJson('Foot'), inherited: true }, first: { locked: true } },
    ...over,
  }) as unknown as OfficeModel.DocxHeaderFooter;

describe('header and footer model', () => {
  it('parses the parts the file has, the locked ones and the missing ones', () => {
    const m = parseHeaderFooter(hf());
    expect(m.header.default.doc?.textContent).toBe('Head');
    expect(m.footer.default.inherited).toBe(true);
    expect(m.footer.first).toMatchObject({ locked: true, present: true, doc: null });
    expect(m.header.even).toMatchObject({ present: false, locked: false, doc: null });
    expect(parseHeaderFooter(undefined).header.default.present).toBe(false);
  });

  it('a part that does not fit the schema is locked, not an error', () => {
    const m = parseHeaderFooter(hf({ header: { default: { doc: '{"type":"nope"}' } } }));
    expect(m.header.default.locked).toBe(true);
  });

  it('carries nothing when nothing changed', () => {
    const m = parseHeaderFooter(hf());
    expect(hfChanged(m)).toBe(false);
    expect(hfInput(m)).toBeNull();
  });

  it('carries only the part that changed, with both flags', () => {
    let m = parseHeaderFooter(hf());
    const edited = schema.node('doc', null, [
      schema.node('paragraph', null, [schema.text('Page '), pageField('PAGE')]),
    ]);
    m = withPartDoc(m, 'footer', 'default', edited);
    const input = hfInput(m)!;
    expect(input.header).toEqual({});
    expect(Object.keys(input.footer)).toEqual(['default']);
    expect(
      (JSON.parse(input.footer.default!) as { content: { content: unknown[] }[] }).content[0]!
        .content[1],
    ).toMatchObject({
      type: 'field',
      attrs: { instr: 'PAGE' },
    });
    expect(input.titlePg).toBe(false);
  });

  it('a part the file lacks is sent once touched, and "changed" means more than an empty paragraph', () => {
    let m = parseHeaderFooter(hf());
    m = withPartDoc(m, 'header', 'even', emptyPartDoc());
    expect(partChanged(m.header.even)).toBe(false);
    expect(Object.keys(hfInput(m)!.header)).toEqual(['even']);
    m = parseHeaderFooter(hf());
    m = withPartDoc(
      m,
      'header',
      'even',
      schema.node('doc', null, [schema.node('paragraph', null, [schema.text('Even')])]),
    );
    expect(Object.keys(hfInput(m)!.header)).toEqual(['even']);
  });

  it('never rewrites a locked part', () => {
    const m = parseHeaderFooter(hf());
    expect(withPartDoc(m, 'footer', 'first', emptyPartDoc())).toBe(m);
  });

  it('the flags alone are a change, and the first page header is shown with titlePg', () => {
    let m = parseHeaderFooter(hf());
    expect(displaySlot(m, 'header')).toBe('default');
    m = withFlags(m, { titlePg: true });
    expect(hfInput(m)).toMatchObject({ titlePg: true, header: {}, footer: {} });
    expect(displaySlot(m, 'header')).toBe('first');
    expect(displaySlot(m, 'footer')).toBe('default');
    // back to the value the file had: still sent, the engine's baseline is its last write
    m = withFlags(m, { titlePg: false });
    expect(hfChanged(m)).toBe(true);
    expect(hfInput(m)).toMatchObject({ titlePg: false });
  });
});

describe('touched parts reach the file after a save', () => {
  it('a part edited and put back, or emptied, is still sent', () => {
    let m = parseHeaderFooter(hf());
    const first = m.header.default.doc!;
    const other = schema.node('doc', null, [
      schema.node('paragraph', null, [schema.text('Changed')]),
    ]);
    m = withPartDoc(m, 'header', 'default', other);
    m = withPartDoc(m, 'header', 'default', first);
    // equals the file as opened, but the engine may have written "Changed" meanwhile
    expect(Object.keys(hfInput(m)!.header)).toEqual(['default']);
    m = withPartDoc(m, 'footer', 'even', emptyPartDoc());
    expect(JSON.parse(hfInput(m)!.footer.even!)).toMatchObject({ type: 'doc' });
  });
});

describe('pictures in a header or footer', () => {
  const img = schema.node('image', { rId: 'rId1', width: 10, height: 10 });
  it('finds them', () => {
    expect(hasImage(schema.node('doc', null, [schema.node('paragraph', null, [img])]))).toBe(true);
    expect(hasImage(emptyPartDoc())).toBe(false);
  });
  it('strips them from a pasted slice, keeping the text and the marks', () => {
    const para = schema.node('paragraph', null, [
      schema.text('a', [schema.marks.bold!.create()]),
      img,
      schema.text('b'),
    ]);
    const slice = withoutImages(new Slice(Fragment.from(para), 0, 0));
    expect(slice.content.firstChild!.childCount).toBe(2);
    expect(slice.content.textBetween(0, slice.content.size)).toBe('ab');
    expect(hasImage(schema.node('doc', null, [slice.content.firstChild!]))).toBe(false);
  });
});
