// The budget of ADR-0083 (decision 8) for the part of the layout that is not the DOM: the pagination of a document of 100
// pages, from blocks that are already measured, and of one of 2,000 (the limit). The measure on the DOM is timed in the
// browser by the e2e spec (office.spec.ts), which reads the performance entries the editor leaves.
import { describe, expect, it } from 'vitest';
import { paginate } from './paginate';
import { para, section, table } from './testBlocks';
import type { MeasuredBlock } from './types';

/** About `pages` pages of paragraphs of 1 to 8 lines, with a table and a footnote now and then. */
function document(pages: number): MeasuredBlock[] {
  const blocks: MeasuredBlock[] = [];
  let lines = 0;
  let i = 0;
  while (lines < pages * 20) {
    const n = 1 + (i % 8);
    blocks.push(
      i % 25 === 24
        ? table(i, 6, 1)
        : para(i, n, {
            keepNext: i % 11 === 0,
            ...(i % 30 === 7 ? { notesAt: { 0: 30 } } : {}),
          }),
    );
    lines += i % 25 === 24 ? 9 : n;
    i++;
  }
  return blocks;
}

const run = (blocks: MeasuredBlock[]) =>
  paginate({
    blocks,
    sections: [section()],
    partHeights: {},
    noteSeparator: 8,
    columns: false,
    evenAndOdd: false,
  });

describe('the pagination of a long document', () => {
  it('lays out 100 pages in well under the 1.5 s of the budget', () => {
    const blocks = document(100);
    run(blocks); // warm up
    const t0 = performance.now();
    const map = run(blocks);
    const ms = performance.now() - t0;
    expect(map.pages.length).toBeGreaterThanOrEqual(90);
    expect(map.pages.length).toBeLessThanOrEqual(130);
    expect(ms).toBeLessThan(250);
  });

  it('stops at 2,000 pages and says so', () => {
    const map = run(document(2600));
    expect(map.truncated).toBe(true);
    expect(map.pages).toHaveLength(2000);
  });
});
