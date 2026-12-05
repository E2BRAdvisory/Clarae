import { describe, expect, it } from 'vitest';
import { formatPageNumber, paginate, pageAt } from './paginate';
import { LINE, para, section, table } from './testBlocks';
import type { LayoutSection, MeasuredBlock, PaginateInput, PageMap } from './types';

const run = (blocks: MeasuredBlock[], o: Partial<PaginateInput> = {}): PageMap =>
  paginate({
    blocks,
    sections: [section()],
    partHeights: {},
    noteSeparator: 8,
    columns: false,
    evenAndOdd: false,
    ...o,
  });

/** The lines of each page for one block of a paragraph. */
const linesOn = (m: PageMap, block: number): number[] =>
  m.pages.map((p) =>
    p.bands
      .flatMap((b) => b.frames.flat())
      .filter((s) => s.block === block)
      .reduce((a, s) => a + (s.toUnit < 0 ? -1 : s.toUnit - s.fromUnit), 0),
  );

describe('paginate: paragraphs', () => {
  it('puts what fits on one page', () => {
    const m = run([para(0, 5), para(1, 5)]);
    expect(m.pages).toHaveLength(1);
    expect(m.pages[0]!.used).toBe(5 * LINE + 10 + 5 * LINE);
  });

  it('breaks a paragraph between lines', () => {
    const m = run([para(0, 30)]);
    expect(linesOn(m, 0)).toEqual([20, 10]);
    const s = m.pages[1]!.bands[0]!.frames[0]![0]!;
    expect(s.continued).toBe(true);
    expect(s.fromRel).toBe(1 + 20 * 10);
  });

  it('keeps two lines at the end of a page (orphans) and at the start of the next (widows)', () => {
    // 19 lines, then a paragraph of 4: room for one line only (orphan): it moves whole
    let m = run([para(0, 19), para(1, 4)]);
    expect(linesOn(m, 1)).toEqual([0, 4]);
    // 18 lines + gap leaves room for 1 line (400-360-10 = 30): a paragraph of 4 goes whole
    // room for 3 of 4 lines would leave a widow: two go on the first page
    m = run([para(0, 16), para(1, 4)]);
    // 16*20=320, gap 10, room 70 = 3 lines; 4 lines: leave 2 on the next page => 2 here
    expect(linesOn(m, 1)).toEqual([2, 2]);
  });

  it('does not break a paragraph that keeps its lines together', () => {
    const m = run([para(0, 15), para(1, 10, { keepLines: true })]);
    expect(linesOn(m, 1)).toEqual([0, 10]);
  });

  it('breaks a paragraph taller than a page across three pages', () => {
    const m = run([para(0, 50)]);
    expect(m.pages).toHaveLength(3);
    expect(linesOn(m, 0)).toEqual([20, 20, 10]);
  });

  it('starts a page at "page break before" unless the page is empty', () => {
    let m = run([para(0, 2), para(1, 2, { pageBreakBefore: true })]);
    expect(m.pages).toHaveLength(2);
    m = run([para(0, 2, { pageBreakBefore: true })]);
    expect(m.pages).toHaveLength(1);
  });

  it('starts a page after an explicit page break, with the rest of the paragraph', () => {
    const m = run([para(0, 4, { breakAt: 1 })]);
    expect(linesOn(m, 0)).toEqual([2, 2]);
    const next = run([para(0, 2, { breakAt: 1 }), para(1, 2)]);
    expect(next.pages).toHaveLength(2);
    expect(next.pages[1]!.bands[0]!.frames[0]![0]!.block).toBe(1);
  });

  it('keeps a block with the first lines of the next one', () => {
    // 17 lines + a heading (1 line) fit, but the next paragraph needs two lines more
    const m = run([para(0, 17), para(1, 1, { keepNext: true }), para(2, 10)]);
    // 340 + 10 + 20 = 370: 30 left, the head of the paragraph needs 10 + 40: the heading goes to the next page
    expect(m.pages[0]!.bands[0]!.frames[0]!.map((s) => s.block)).toEqual([0]);
    expect(m.pages[1]!.bands[0]!.frames[0]!.map((s) => s.block)).toEqual([1, 2]);
  });

  it('interrupts a chain of keep with next that is longer than a page', () => {
    const chain = Array.from({ length: 30 }, (_, i) => para(i, 1, { keepNext: true }));
    const m = run(chain);
    const placed = m.pages.flatMap((p) => p.bands.flatMap((b) => b.frames.flat())).length;
    expect(placed).toBe(30);
    expect(m.pages.length).toBeGreaterThan(1);
  });

  it('takes a unit taller than the page and flags the overflow (the progress)', () => {
    const huge = para(0, 1);
    huge.height = 900;
    huge.units = () => [{ h: 900, offset: 1 }];
    const m = run([huge, para(1, 1)]);
    expect(m.pages).toHaveLength(2);
    expect(m.pages[0]!.overflow).toBe(true);
  });
});

describe('paginate: tables', () => {
  it('breaks between rows and repeats the header rows', () => {
    const m = run([table(0, 25, 1)]);
    // 400 / 30 = 13 rows per page
    expect(m.pages).toHaveLength(2);
    const second = m.pages[1]!.bands[0]!.frames[0]![0]!;
    expect(second.repeat).toBe(1);
    expect(second.fromUnit).toBe(13);
    expect(m.pages[0]!.bands[0]!.frames[0]![0]!.repeat).toBe(0);
    // the repeated row takes room on the second page
    expect(second.h).toBe((25 - 13 + 1) * 30);
  });

  it('does not repeat anything without a header row', () => {
    const m = run([table(0, 25, 0)]);
    expect(m.pages[1]!.bands[0]!.frames[0]![0]!.repeat).toBe(0);
  });
});

describe('paginate: footnotes', () => {
  it('reserves the room of a note at the bottom, and moves the line that has no room for it', () => {
    // the line 19 (the last that fits) refers to a note of 60: it does not fit with it
    const m = run([para(0, 25, { notesAt: { 18: 60 } })]);
    // the page holds 400: 18 lines (360) and the line 18 needs 20 + 8 + 60 = 88 more: 360 + 88 > 400
    expect(linesOn(m, 0)[0]).toBeLessThan(19);
    expect(m.pages.some((p) => p.notes.length === 1)).toBe(true);
    const withNote = m.pages.find((p) => p.notes.length === 1)!;
    expect(withNote.notesHeight).toBe(68);
  });

  it('takes a note taller than the page and flags it', () => {
    const m = run([para(0, 2, { notesAt: { 0: 900 } })]);
    expect(m.pages[0]!.overflow).toBe(true);
  });
});

describe('paginate: sections', () => {
  const twoSections = (second: Partial<LayoutSection>): PaginateInput => ({
    blocks: [para(0, 3), { ...para(1, 3), section: 1 }],
    sections: [section(), section({ id: 's2', ...second })],
    partHeights: {},
    noteSeparator: 8,
    columns: false,
    evenAndOdd: false,
  });

  it('starts a page for a next-page section, with its own size', () => {
    const m = paginate(twoSections({ pageW: 800, pageH: 400, landscape: true }));
    expect(m.pages).toHaveLength(2);
    expect(m.pages[1]!.section).toBe(1);
    expect(m.pages[1]!.bodyHeight).toBe(300);
    expect(m.sectionPages).toEqual([1, 1]);
  });

  it('goes on in the same page for a continuous section of the same size', () => {
    const m = paginate(twoSections({ type: 'continuous' }));
    expect(m.pages).toHaveLength(1);
    expect(m.pages[0]!.bands).toHaveLength(2);
    expect(m.pages[0]!.bands[1]!.top).toBe(3 * LINE);
  });

  it('opens a page when a continuous section finds the page full (nothing is written below the margin)', () => {
    const m = paginate({
      blocks: [para(0, 20), { ...para(1, 5), section: 1 }],
      sections: [section(), section({ id: 's2', type: 'continuous' })],
      partHeights: {},
      noteSeparator: 8,
      columns: false,
      evenAndOdd: false,
    });
    expect(m.pages).toHaveLength(2);
    expect(m.pages.every((p) => !p.overflow && p.used <= p.bodyHeight + 0.5)).toBe(true);
    expect(m.pages[1]!.bands[0]!.top).toBe(0);
    // with room for two lines only, the first two lines stay and the rest follows (widows: two each side)
    const part = paginate({
      blocks: [para(0, 18), { ...para(1, 5), section: 1 }],
      sections: [section(), section({ id: 's2', type: 'continuous' })],
      partHeights: {},
      noteSeparator: 8,
      columns: false,
      evenAndOdd: false,
    });
    expect(part.pages.every((p) => !p.overflow && p.used <= p.bodyHeight + 0.5)).toBe(true);
  });

  it('starts a page for a continuous section of another size', () => {
    const m = paginate(twoSections({ type: 'continuous', pageW: 800 }));
    expect(m.pages).toHaveLength(2);
  });

  it('adds a blank page so that a section starts on an odd page', () => {
    const m = paginate(twoSections({ type: 'oddPage' }));
    // page 1, then page 2 is blank, the section starts on page 3
    expect(m.pages.map((p) => [p.number, p.blank])).toEqual([
      [1, false],
      [2, true],
      [3, false],
    ]);
  });

  it('starts an even section on page 2 with no blank page', () => {
    const m = paginate(twoSections({ type: 'evenPage' }));
    expect(m.pages.map((p) => [p.number, p.blank])).toEqual([
      [1, false],
      [2, false],
    ]);
  });

  it('restarts the numbering with the format of the section', () => {
    const m = paginate(twoSections({ pageNumStart: 5, pageNumFmt: 'lowerRoman' }));
    expect(m.pages.map((p) => p.label)).toEqual(['1', 'v']);
    expect(m.pages[1]!.number).toBe(5);
  });

  it('fills the columns in order when the layout is the preview', () => {
    const blocks = [para(0, 30)];
    const m = paginate({
      blocks,
      sections: [section({ columns: 2 })],
      partHeights: {},
      noteSeparator: 8,
      columns: true,
      evenAndOdd: false,
    });
    // two columns of 20 lines: 30 lines are on one page, 20 in the first column
    expect(m.pages).toHaveLength(1);
    expect(m.pages[0]!.bands[0]!.frames.map((f) => f.length)).toEqual([1, 1]);
    const one = paginate({
      blocks,
      sections: [section({ columns: 2 })],
      partHeights: {},
      noteSeparator: 8,
      columns: false,
      evenAndOdd: false,
    });
    expect(one.pages).toHaveLength(2);
  });
});

describe('paginate: headers and footers', () => {
  const parts = {
    headerParts: { default: 'h', first: 'hf', even: 'he' },
    footerParts: { default: 'f' },
  };

  it('picks the first-page and the even header, and the height of the part pushes the body', () => {
    const m = paginate({
      blocks: [para(0, 70)],
      sections: [section({ ...parts, titlePg: true, header: 10 })],
      partHeights: { h: 60, hf: 0, he: 10, f: 5 },
      noteSeparator: 8,
      columns: false,
      evenAndOdd: true,
    });
    expect(m.pages.map((p) => p.header)).toEqual(['hf', 'he', 'h', 'he'].slice(0, m.pages.length));
    // header 10 + 60 = 70 > margin 50: the body of the default page is 500 - 70 - 50
    expect(m.pages[2]!.topInset).toBe(70);
    expect(m.pages[2]!.bodyHeight).toBe(500 - 70 - 50);
    expect(m.pages[2]!.footer).toBe('f');
    // no first-page footer in the section: none is drawn (as in Word)
    expect(m.pages[0]!.footer).toBeNull();
  });
});

describe('paginate: limits', () => {
  it('stops at the page limit and says so', () => {
    const m = run(
      Array.from({ length: 40 }, (_, i) => para(i, 20, { pageBreakBefore: true })),
      { maxPages: 10 },
    );
    expect(m.truncated).toBe(true);
    expect(m.pages).toHaveLength(10);
  });

  it('gives a page to an empty list of blocks', () => {
    expect(run([]).pages).toHaveLength(1);
  });

  it('finds the page of a position', () => {
    const m = run([para(0, 30), para(1, 3)]);
    expect(pageAt(m, 0, 5)).toBe(0);
    expect(pageAt(m, 0, 1 + 25 * 10)).toBe(1);
    expect(pageAt(m, 1, 0)).toBe(1);
  });
});

describe('formatPageNumber', () => {
  it('formats like w:pgNumType', () => {
    expect(formatPageNumber(4, 'lowerRoman')).toBe('iv');
    expect(formatPageNumber(14, 'upperRoman')).toBe('XIV');
    expect(formatPageNumber(2, 'upperLetter')).toBe('B');
    expect(formatPageNumber(27, 'lowerLetter')).toBe('aa');
    expect(formatPageNumber(7, 'something')).toBe('7');
  });
});
