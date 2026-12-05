import { describe, expect, it } from 'vitest';
import type { Deck, Paragraph, Shape, TextBody } from './model';
import {
  BULLET_CHAR,
  hasBullet,
  patchParagraph,
  patchParagraphs,
  patchRuns,
  shiftLevel,
  snapshot,
  withBullet,
  LEVEL_STEP,
} from './text';

const body = (...paras: string[][]): TextBody => ({
  paragraphs: paras.map((runs) => ({ runs: runs.map((text) => ({ text })) })),
});
const texts = (b: TextBody, p = 0): string[] => b.paragraphs[p]!.runs.map((r) => r.text ?? '');

describe('patchRuns', () => {
  it('patches every run when there is no range', () => {
    const b = patchRuns(body(['ab', 'cd'], ['ef']), null, { bold: true });
    expect(b.paragraphs.flatMap((p) => p.runs).every((r) => r.bold)).toBe(true);
  });

  it('cuts a run at the ends of the range and merges what ends up alike', () => {
    const b = patchRuns(body(['hello world']), { from: 6, to: 11 }, { italic: true });
    expect(texts(b)).toEqual(['hello ', 'world']);
    expect(b.paragraphs[0]!.runs[1]!.italic).toBe(true);
    expect(b.paragraphs[0]!.runs[0]!.italic).toBeUndefined();
    const back = patchRuns(b, { from: 6, to: 11 }, { italic: null });
    expect(texts(back)).toEqual(['hello world']);
  });

  it('reaches the second paragraph with offsets counting the newline', () => {
    const b = patchRuns(body(['abc'], ['def']), { from: 4, to: 6 }, { bold: true });
    expect(b.paragraphs[0]!.runs[0]!.bold).toBeUndefined();
    expect(texts(b, 1)).toEqual(['de', 'f']);
    expect(b.paragraphs[1]!.runs[0]!.bold).toBe(true);
  });

  it('takes the whole paragraph for a caret and keeps identity when nothing changes', () => {
    const src = body(['abc'], ['def']);
    const b = patchRuns(src, { from: 5, to: 5 }, { size: 2400 });
    expect(b.paragraphs[0]).toBe(src.paragraphs[0]);
    expect(b.paragraphs[1]!.runs[0]!.size).toBe(2400);
    const again = patchRuns(b, { from: 5, to: 5 }, { size: 2400 });
    expect(again).toBe(b);
  });

  it('removes a mark with null', () => {
    const src: TextBody = { paragraphs: [{ runs: [{ text: 'a', color: { hex: '#FF0000' } }] }] };
    const b = patchRuns(src, null, { color: null });
    expect(b.paragraphs[0]!.runs[0]!.color).toBeUndefined();
  });
});

describe('paragraphs', () => {
  it('patches only the paragraphs the range touches', () => {
    const b = patchParagraphs(body(['a'], ['b'], ['c']), { from: 2, to: 3 }, (p) =>
      patchParagraph(p, { align: 'ctr' }),
    );
    expect(b.paragraphs.map((p) => p.align)).toEqual([undefined, 'ctr', undefined]);
  });

  it('adds a hanging indent to a bullet of a text box and moves the margin with the level', () => {
    const p: Paragraph = { runs: [{ text: 'x' }] };
    const b = withBullet(p, BULLET_CHAR, false);
    expect(b.marL).toBe(LEVEL_STEP);
    expect(b.indent).toBe(-LEVEL_STEP);
    const deeper = shiftLevel(b, 1);
    expect(deeper.level).toBe(1);
    expect(deeper.marL).toBe(2 * LEVEL_STEP);
    expect(shiftLevel(deeper, -1).level).toBeUndefined();
    expect(shiftLevel(p, -1)).toBe(p);
  });

  it('switches a bullet off with "none"', () => {
    const b = withBullet({ runs: [] }, null, true);
    expect(b.bullet).toEqual({ type: 'none' });
  });
});

describe('snapshot', () => {
  const deck = { theme: { colors: { dk1: '#112233' } } } as unknown as Deck;
  const shape: Shape = {
    id: 1,
    kind: 'textbox',
    text: {
      paragraphs: [
        { runs: [{ text: 'a', bold: true, size: 2000, font: 'Arial' }], align: 'ctr', level: 1 },
      ],
    },
  };
  it('reads the first run and the paragraph', () => {
    const s = snapshot(deck, shape, null);
    expect(s).toMatchObject({ bold: true, size: 2000, font: 'Arial', align: 'center', level: 1 });
    expect(s.color).toBe('112233');
    expect(hasBullet(shape, shape.text!.paragraphs[0]!)).toBe(false);
  });
});
