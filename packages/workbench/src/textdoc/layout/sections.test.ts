import { describe, expect, it } from 'vitest';
import type { OfficeModel } from '../../app/api';
import { schema } from '../schema';
import {
  addSection,
  checkedInfo,
  columnWidths,
  editSection,
  newSectionId,
  parseSections,
  removeSection,
  sectionLayout,
  sectionsOutgoing,
  textWidth,
  toLayoutSection,
  type SectionInfo,
} from './sections';

const info = (o: Partial<SectionInfo> = {}): SectionInfo =>
  ({
    id: 's1',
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

const open = (sections: SectionInfo[]): OfficeModel.DocxOpenResult =>
  ({ sections, section: sections.at(-1) }) as unknown as OfficeModel.DocxOpenResult;

const p = (text: string, sect?: string) =>
  schema.node('paragraph', sect ? { sect } : null, text ? [schema.text(text)] : []);
const doc = (...kids: ReturnType<typeof p>[]) => schema.node('doc', null, kids);

describe('sections: the model of the engine', () => {
  it('reads the sections and the last one', () => {
    const m = parseSections(open([info({ id: 's1' }), info({ id: 's2', final: true })]));
    expect([...m.infos.keys()]).toEqual(['s1', 's2']);
    expect(m.finalId).toBe('s2');
    expect(m.touched).toBe(false);
  });

  it('makes one section of `section` for an engine that lists none', () => {
    const m = parseSections({
      sections: [],
      section: { pageW: 15840, pageH: 12240, landscape: true, columns: 2, marginTop: 1000 },
      headerFooter: { titlePg: true },
    } as unknown as OfficeModel.DocxOpenResult);
    const s = m.infos.get(m.finalId)!;
    expect(s.pageW).toBe(15840);
    expect(s.columns).toBe(2);
    expect(s.titlePg).toBe(true);
  });

  it('holds values outside the limits to the default (the input is not trusted)', () => {
    const s = checkedInfo(
      info({ pageW: 5, pageH: 9e9, marginTop: -4, marginLeft: 99999, columns: 40, type: 'weird' }),
    );
    expect(s.pageW).toBe(11906);
    expect(s.pageH).toBe(16838);
    expect(s.marginTop).toBe(1440);
    expect(s.marginLeft).toBe(1440);
    expect(s.columns).toBe(1);
    expect(s.type).toBe('nextPage');
  });
});

describe('sections: the list a document has', () => {
  const model = parseSections(
    open([
      info({ id: 's1' }),
      info({ id: 's2', landscape: true }),
      info({ id: 's3', final: true }),
    ]),
  );

  it('ends a section at the paragraph that carries its id', () => {
    const l = sectionLayout(doc(p('a'), p('b', 's1'), p('c'), p('d', 's2'), p('e')), model);
    expect(l.ids).toEqual(['s1', 's2', 's3']);
    expect(l.blockSection).toEqual([0, 0, 1, 1, 2]);
    expect(l.endBlock).toEqual([1, 3, -1]);
  });

  it('has the last section only when no paragraph carries an id', () => {
    const l = sectionLayout(doc(p('a'), p('b')), model);
    expect(l.ids).toEqual(['s3']);
    expect(l.blockSection).toEqual([0, 0]);
  });

  it('reads an id twice as ending the section at its first paragraph and an unknown id as the following section', () => {
    const l = sectionLayout(doc(p('a', 's1'), p('b', 's1'), p('c', 'zz'), p('d')), model);
    expect(l.ids).toEqual(['s1', 'zz', 's3']);
    // the id the model does not know is like the section that follows it
    expect(l.infos[1]!.id).toBe('s3');
  });
});

describe('sections: edits', () => {
  const base = parseSections(
    open([info({ id: 's1', anchored: true }), info({ id: 's2', final: true })]),
  );

  it('applies an edit to the description and keeps it for the save', () => {
    const m = editSection(base, 's1', {
      pageW: 16838,
      pageH: 11906,
      landscape: true,
      columns: { num: 2, space: 400, sep: true },
      pageNum: { start: 3, fmt: 'lowerRoman' },
    });
    const s = m.infos.get('s1')!;
    expect([s.pageW, s.pageH, s.landscape, s.columns, s.colSpace, s.colSep]).toEqual([
      16838,
      11906,
      true,
      2,
      400,
      true,
    ]);
    expect([s.pageNumStart, s.pageNumFmt]).toEqual([3, 'lowerRoman']);
    expect(m.touched).toBe(true);
    // a second edit adds to the first
    const again = editSection(m, 's1', { marginTop: 720 });
    expect(again.edits.get('s1')).toMatchObject({ id: 's1', pageW: 16838, marginTop: 720 });
    // the base is not touched
    expect(base.infos.get('s1')!.pageW).toBe(11906);
  });

  it('takes the numbering restart away when the edit has no start', () => {
    const m = editSection(editSection(base, 's1', { pageNum: { start: 4 } }), 's1', {
      pageNum: { fmt: 'decimal' },
    });
    expect(m.infos.get('s1')!.pageNumStart).toBeUndefined();
  });

  it('adds a section as a copy of the one it splits, and says how the next one starts', () => {
    const id = newSectionId(base);
    expect(id).toBe('n1');
    const m = addSection(base, id, 's2', 's2', 'continuous');
    expect(m.infos.get('n1')).toMatchObject({ id: 'n1', pageW: 11906 });
    expect(m.infos.get('s2')!.type).toBe('continuous');
    expect(m.edits.get('s2')).toMatchObject({ id: 's2', type: 'continuous' });
    expect(newSectionId(m)).toBe('n2');
  });

  it('keeps the description of a removed break (the removal is read from the document), never removes the last section', () => {
    const m = removeSection(base, 's1');
    expect(m.infos.has('s1')).toBe(true);
    expect(m.edits.has('s1')).toBe(false);
    expect(removeSection(base, 's2')).toBe(base);
    const gone = doc(p('a'), p('b'));
    expect(sectionsOutgoing(m, gone)).toEqual([{ id: 's1', remove: true }]);
    // the paragraph is back (an undo): nothing is removed
    expect(sectionsOutgoing(m, doc(p('a', 's1'), p('b')))).toEqual([]);
  });

  it('sends the edits of the sections the document still has and the removal of the ones it lost', () => {
    let m = editSection(base, 's1', { marginTop: 720 });
    m = addSection(m, 'n1', 's2', 's2', 'nextPage');
    const d = doc(p('a', 'n1'), p('b'));
    const out = sectionsOutgoing(m, d)!;
    expect(out.map((e) => e.id).sort()).toEqual(['n1', 's1', 's2']);
    expect(out.find((e) => e.id === 's1')).toEqual({ id: 's1', remove: true });
    expect(sectionsOutgoing(base, d)).toBeNull();
  });
});

describe('sections: what the layout reads', () => {
  it('turns twips into pixels and takes the gutter into the left margin', () => {
    const s = toLayoutSection(info({ marginLeft: 1500, gutter: 300 }), { header: {}, footer: {} });
    expect(s.pageW).toBeCloseTo(11906 / 15);
    expect(s.left).toBeCloseTo(1800 / 15);
    expect(textWidth(s)).toBeCloseTo((11906 - 1800 - 1440) / 15);
  });

  it('splits the text area into equal columns, or takes the widths of the file', () => {
    const eq = toLayoutSection(info({ columns: 2, colSpace: 600 }), { header: {}, footer: {} });
    const w = columnWidths(eq);
    expect(w).toHaveLength(2);
    expect(w[0]! * 2 + 600 / 15).toBeCloseTo(textWidth(eq));
    const un = toLayoutSection(
      info({
        columns: 2,
        equalWidth: false,
        cols: [
          { w: 3000, space: 300 },
          { w: 6000, space: 0 },
        ],
      }),
      { header: {}, footer: {} },
    );
    expect(columnWidths(un)).toEqual([200, 400]);
  });
});
