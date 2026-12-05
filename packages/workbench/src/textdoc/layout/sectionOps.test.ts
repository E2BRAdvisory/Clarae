import { describe, expect, it } from 'vitest';
import { TextSelection, type EditorState } from '@milkdown/kit/prose/state';
import type { OfficeModel } from '../../app/api';
import { createState, setParagraphStyle } from '../editing';
import { schema } from '../schema';
import { canBreak, removeBreak, sectionAtSelection, sectionBreak } from './sectionOps';
import {
  editSection,
  parseSections,
  sectionLayout,
  sectionsOutgoing,
  type SectionInfo,
} from './sections';
import { undo } from '@milkdown/kit/prose/history';

const info = (id: string, o: Partial<SectionInfo> = {}): SectionInfo =>
  ({
    id,
    type: 'nextPage',
    pageW: 11906,
    pageH: 16838,
    marginTop: 1440,
    marginRight: 1440,
    marginBottom: 1440,
    marginLeft: 1440,
    header: 708,
    footer: 708,
    gutter: 0,
    landscape: false,
    columns: 1,
    colSpace: 720,
    colSep: false,
    equalWidth: true,
    titlePg: false,
    headerRefs: {},
    footerRefs: {},
    final: false,
    anchored: false,
    ...o,
  }) as SectionInfo;

const model = () =>
  parseSections({
    sections: [info('s1', { anchored: true }), info('s2', { final: true })],
  } as unknown as OfficeModel.DocxOpenResult);

const p = (text: string, sect?: string) =>
  schema.node('paragraph', sect ? { sect } : null, text ? [schema.text(text)] : []);

/** A state with the cursor at `at` (a position of the document). */
function stateAt(at: number, ...kids: ReturnType<typeof p>[]): EditorState {
  const s = createState(schema.node('doc', null, kids));
  return s.apply(s.tr.setSelection(TextSelection.near(s.doc.resolve(at))));
}

describe('section breaks', () => {
  it('splits the paragraph at the cursor: the text before ends the new section', () => {
    // "ab|cd": position 3 is between b and c
    const s = stateAt(3, p('abcd'), p('last', 's1'));
    const r = sectionBreak(s, model(), 'nextPage')!;
    const next = s.apply(r.tr);
    expect(next.doc.childCount).toBe(3);
    expect(next.doc.child(0).textContent).toBe('ab');
    expect(next.doc.child(0).attrs.sect).toBe(r.id);
    expect(next.doc.child(1).textContent).toBe('cd');
    expect(next.doc.child(1).attrs.sect).toBeNull();
    // the cursor goes to the start of the text of the next section
    expect(next.selection.$from.parent.textContent).toBe('cd');
    expect(next.selection.$from.parentOffset).toBe(0);
    expect(r.model.infos.get(r.id)).toBeDefined();
  });

  it('says how the following section starts', () => {
    const s = stateAt(2, p('abc'));
    const r = sectionBreak(s, model(), 'continuous')!;
    // the section that follows the break is the one that was split: the last one
    expect(r.model.infos.get('s2')!.type).toBe('continuous');
    expect(r.model.edits.get('s2')).toMatchObject({ type: 'continuous' });
    const out = sectionsOutgoing(r.model, s.apply(r.tr).doc)!;
    expect(out.map((e) => e.id)).toEqual(expect.arrayContaining([r.id, 's2']));
  });

  it('puts an empty paragraph after a table or a list', () => {
    const list = schema.node('bullet_list', null, [schema.node('list_item', null, [p('x')])]);
    const s0 = createState(schema.node('doc', null, [list, p('after')]));
    const s = s0.apply(s0.tr.setSelection(TextSelection.near(s0.doc.resolve(3))));
    const r = sectionBreak(s, model(), 'nextPage')!;
    const doc = s.apply(r.tr).doc;
    expect(doc.childCount).toBe(3);
    expect(doc.child(1).type.name).toBe('paragraph');
    expect(doc.child(1).attrs.sect).toBe(r.id);
    expect(doc.child(1).content.size).toBe(0);
  });

  it('is not offered where the paragraph already ends a section', () => {
    const s = stateAt(2, p('abc', 's1'), p('d'));
    expect(canBreak(s)).toBe(false);
    expect(sectionBreak(s, model(), 'nextPage')).toBeNull();
  });

  it('finds the section the cursor is in', () => {
    const s = stateAt(7, p('abc', 's1'), p('def'));
    expect(sectionAtSelection(s, model())).toEqual({ id: 's2', index: 1 });
    expect(sectionAtSelection(stateAt(2, p('abc', 's1'), p('def')), model())).toEqual({
      id: 's1',
      index: 0,
    });
  });

  it('takes a break away: the paragraph stops ending the section and the engine is told', () => {
    const s = stateAt(2, p('abc', 's1'), p('def'));
    const r = removeBreak(s, model(), 's1')!;
    const doc = s.apply(r.tr).doc;
    expect(sectionLayout(doc, r.model).ids).toEqual(['s2']);
    expect(sectionsOutgoing(r.model, doc)).toEqual([{ id: 's1', remove: true }]);
    expect(removeBreak(s, model(), 's2')).toBeNull();
  });

  it('is undone with the document: the break comes back whole, before and after a save', () => {
    const s0 = stateAt(2, p('abc', 's1'), p('def'));
    const m0 = editSection(model(), 's1', { marginTop: 720 });
    const r = removeBreak(s0, m0, 's1')!;
    const removed = s0.apply(r.tr);
    // save with the break gone: the engine is told to remove it
    expect(sectionsOutgoing(r.model, removed.doc)!.some((e) => e.remove && e.id === 's1')).toBe(
      true,
    );
    // undo: the paragraph carries the id again, the section keeps its page setup, and no removal is sent
    let undone = removed;
    undo(removed, (tr) => (undone = removed.apply(tr)));
    expect(undone.doc.child(0).attrs.sect).toBe('s1');
    const l = sectionLayout(undone.doc, r.model);
    expect(l.ids).toEqual(['s1', 's2']);
    expect(l.infos[0]!.marginTop).toBe(720);
    const out = sectionsOutgoing(r.model, undone.doc)!;
    expect(out.some((e) => e.remove)).toBe(false);
    expect(out.find((e) => e.id === 's1')).toMatchObject({ marginTop: 720 });
  });
});

describe('the section ids stay right while editing (sectGuard)', () => {
  it('keeps an id on the last paragraph when Enter copies it', () => {
    const s = stateAt(3, p('abcd', 's1'), p('x'));
    // Enter in the middle of the paragraph that ends the section: both halves carry the id, the second one keeps it
    const tr = s.tr.split(3);
    const doc = s.apply(tr).doc;
    expect(doc.child(0).attrs.sect).toBeNull();
    expect(doc.child(1).attrs.sect).toBe('s1');
  });

  it('drops an id from a paragraph that is not a child of the document', () => {
    const cell = schema.node('table_cell', null, [p('c', 's1')]);
    const table = schema.node('table', null, [schema.node('table_row', null, [cell])]);
    const s = createState(schema.node('doc', null, [p('a'), table]));
    // any change of the document runs the guard
    const doc = s.apply(s.tr.insertText('z', 1)).doc;
    let found = '';
    doc.descendants((n) => {
      if (typeof n.attrs.sect === 'string') found = n.attrs.sect;
    });
    expect(found).toBe('');
  });
});

describe('the attribute of a section in the document', () => {
  it('goes to the engine as part of the paragraph and comes back as it was', () => {
    const doc = schema.node('doc', null, [p('end', 's1'), p('after')]);
    const json = doc.toJSON() as { content: { attrs?: { sect?: string | null } }[] };
    expect(json.content[0]!.attrs!.sect).toBe('s1');
    const back = schema.nodeFromJSON(json);
    back.check();
    expect(back.eq(doc)).toBe(true);
    // a paragraph the engine sends without it has none
    expect(schema.nodeFromJSON({ type: 'paragraph' }).attrs.sect).toBeNull();
  });

  it('is kept when a paragraph gets a style', () => {
    const s = stateAt(2, p('abc', 's1'), p('d'));
    const style = setParagraphStyle('Quote', 0, false);
    let next = s;
    style(s, (tr) => (next = s.apply(tr)));
    expect(next.doc.child(0).attrs.sect).toBe('s1');
    expect(next.doc.child(0).attrs.style).toBe('Quote');
  });
});
