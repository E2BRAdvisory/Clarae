import { describe, expect, it } from 'vitest';
import { formOf, paperOf, patchOf, type PageSetupForm } from './pageSetup';
import type { SectionInfo } from './sections';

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
    final: true,
    anchored: false,
    ...o,
  }) as SectionInfo;

const patch = (i: SectionInfo, f: Partial<PageSetupForm>) => {
  const r = patchOf(i, { ...formOf(i), ...f });
  if ('problem' in r) throw new Error(r.problem);
  return r.patch;
};

describe('page setup', () => {
  it('knows the paper in either orientation', () => {
    expect(paperOf(11906, 16838)).toBe('a4');
    expect(paperOf(16838, 11906)).toBe('a4');
    expect(paperOf(12240, 15840)).toBe('letter');
    expect(paperOf(10000, 10000)).toBe('custom');
  });

  it('writes nothing for a form that was not changed', () => {
    expect(patch(info(), {})).toEqual({});
  });

  it('turns the page: the sides swap and the section says it is landscape', () => {
    expect(patch(info(), { landscape: true })).toEqual({
      pageW: 16838,
      pageH: 11906,
      landscape: true,
    });
    expect(
      patch(info({ pageW: 16838, pageH: 11906, landscape: true }), { landscape: false }),
    ).toEqual({
      pageW: 11906,
      pageH: 16838,
      landscape: false,
    });
  });

  it('changes the paper keeping the orientation', () => {
    expect(patch(info(), { paper: 'letter' })).toEqual({
      pageW: 12240,
      pageH: 15840,
      landscape: false,
    });
  });

  it('changes only the margins that differ, in twips', () => {
    expect(patch(info(), { top: '2', left: '3' })).toEqual({ marginTop: 1134, marginLeft: 1701 });
  });

  it('writes the columns when their number, space or line change', () => {
    expect(patch(info(), { columns: '3', colSpace: '1', colSep: true })).toEqual({
      columns: { num: 3, space: 567, sep: true },
    });
    // a section of unequal columns that is left as it is keeps its widths
    expect(patch(info({ columns: 2, equalWidth: false }), {})).toEqual({});
  });

  it('writes how the section starts and the numbering, and takes the restart away', () => {
    expect(patch(info(), { type: 'oddPage' })).toEqual({ type: 'oddPage' });
    expect(patch(info(), { restart: true, startAt: '5', format: 'upperRoman' })).toEqual({
      pageNum: { start: 5, fmt: 'upperRoman' },
    });
    expect(patch(info({ pageNumStart: 5 }), { restart: false })).toEqual({
      pageNum: { fmt: 'decimal' },
    });
  });

  it('refuses what the engine would refuse', () => {
    const bad = (f: Partial<PageSetupForm>) => {
      const r = patchOf(info(), { ...formOf(info()), ...f });
      return 'problem' in r ? r.problem : 'ok';
    };
    expect(bad({ paper: 'custom', width: '0.1', height: '10' })).toBe('size');
    expect(bad({ paper: 'custom', width: 'x', height: '10' })).toBe('size');
    expect(bad({ top: '-1' })).toBe('margin');
    expect(bad({ top: '20' })).toBe('margin');
    expect(bad({ columns: '13' })).toBe('columns');
    expect(bad({ columns: '1.5' })).toBe('columns');
    expect(bad({ colSpace: '' })).toBe('columnSpace');
    expect(bad({ restart: true, startAt: '-2' })).toBe('startAt');
  });
});
