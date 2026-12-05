import { describe, expect, it } from 'vitest';
import { paginate } from './paginate';
import { para, section, table } from './testBlocks';
import type { BreakType, MeasuredBlock, PaginateInput } from './types';

/** A small seeded generator (mulberry32), so a failure can be replayed. */
function rng(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const TYPES: BreakType[] = ['nextPage', 'continuous', 'evenPage', 'oddPage', 'nextColumn'];

function randomInput(seed: number): PaginateInput {
  const r = rng(seed);
  const int = (n: number): number => Math.floor(r() * n);
  const sections = Array.from({ length: 1 + int(4) }, (_, i) =>
    section({
      id: 's' + i,
      type: TYPES[int(TYPES.length)]!,
      columns: 1 + int(3),
      titlePg: r() < 0.3,
      pageH: r() < 0.2 ? 300 : 500,
      pageW: r() < 0.2 ? 800 : 600,
      headerParts: r() < 0.5 ? { default: 'h', first: 'hf' } : {},
      footerParts: r() < 0.5 ? { default: 'f' } : {},
    }),
  );
  const blocks: MeasuredBlock[] = [];
  let sec = 0;
  const count = 1 + int(60);
  for (let i = 0; i < count; i++) {
    if (sec < sections.length - 1 && r() < 0.08) sec++;
    const b =
      r() < 0.15
        ? table(i, 1 + int(40), int(3))
        : para(i, 1 + int(r() < 0.1 ? 120 : 12), {
            keepNext: r() < 0.25,
            keepLines: r() < 0.15,
            pageBreakBefore: r() < 0.05,
            ...(r() < 0.1 ? { notesAt: { 0: 10 + int(150) } } : {}),
            ...(r() < 0.05 ? { breakAt: 0 } : {}),
          });
    blocks.push({ ...b, section: sec });
  }
  return {
    blocks,
    sections,
    partHeights: { h: int(120), hf: int(40), f: int(30) },
    noteSeparator: 8,
    columns: r() < 0.5,
    evenAndOdd: r() < 0.5,
  };
}

describe('paginate: properties of random documents', () => {
  it('always ends, takes every block once, leaves no page empty and never loses a unit', () => {
    for (let seed = 1; seed <= 300; seed++) {
      const input = randomInput(seed);
      const map = paginate(input);
      const ctx = 'seed ' + seed;
      expect(map.pages.length, ctx).toBeGreaterThan(0);
      for (const p of map.pages) {
        if (p.blank) continue;
        const slices = p.bands.flatMap((b) => b.frames.flat());
        expect(slices.length, ctx + ' page ' + p.index).toBeGreaterThan(0);
        // what a page holds fits, unless the layout said it overflows
        if (!p.overflow)
          expect(p.used + p.notesHeight, ctx + ' page ' + p.index).toBeLessThanOrEqual(
            p.bodyHeight + 1,
          );
      }
      // each block: its slices follow one another with no hole and no repeat
      const bySlice = new Map<number, { fromUnit: number; toUnit: number; continues: boolean }[]>();
      for (const p of map.pages)
        for (const band of p.bands)
          for (const frame of band.frames)
            for (const s of frame) {
              const l = bySlice.get(s.block) ?? [];
              l.push(s);
              bySlice.set(s.block, l);
            }
      for (const b of input.blocks) {
        const l = bySlice.get(b.index);
        expect(l, ctx + ' block ' + b.index).toBeDefined();
        const n = b.needsUnits || l!.length > 1 || l![0]!.toUnit >= 0 ? b.units().length : 1;
        let next = 0;
        l!.forEach((s, k) => {
          if (s.toUnit < 0) {
            expect(l!.length, ctx).toBe(1);
            return;
          }
          expect(s.fromUnit, ctx + ' block ' + b.index).toBe(next);
          expect(s.toUnit, ctx).toBeGreaterThan(s.fromUnit);
          next = s.toUnit;
          expect(s.continues, ctx).toBe(k < l!.length - 1);
        });
        if (l![0]!.toUnit >= 0) expect(next, ctx + ' block ' + b.index).toBe(n);
      }
    }
  });

  it('numbers the pages in order', () => {
    for (let seed = 400; seed < 460; seed++) {
      const map = paginate(randomInput(seed));
      map.pages.forEach((p, i) => expect(p.index).toBe(i));
      expect(map.sectionPages.reduce((a, b) => a + b, 0)).toBe(map.pages.length);
    }
  });
});
