import { describe, expect, it } from 'vitest';
import { findMatches, replaceInParagraph, replaceMatches } from './find';
import type { Deck, Shape } from './model';
import { plainText } from './model';

const q = (text: string, extra = {}) => ({
  text,
  matchCase: false,
  wholeWord: false,
  regex: false,
  ...extra,
});
const box = (id: number, ...paras: string[][]): Shape => ({
  id,
  kind: 'textbox',
  text: { paragraphs: paras.map((runs) => ({ runs: runs.map((text) => ({ text })) })) },
});
const deck = (): Deck => ({
  slideW: 1,
  slideH: 1,
  theme: {},
  masters: [],
  slides: [
    {
      id: 's1',
      layoutId: 'l',
      notes: ['say Hello', 'bye'],
      shapes: [
        box(1, ['Hello world, ', 'hello again'], ['nothing']),
        { id: 2, kind: 'group', children: [box(3, ['HELLO'])] },
        {
          id: 4,
          kind: 'table',
          table: {
            cols: [1],
            rows: [{ h: 1, cells: [{ text: { paragraphs: [{ runs: [{ text: 'a hello' }] }] } }] }],
          },
        },
      ],
    },
    { id: 's2', layoutId: 'l', notes: [], shapes: [box(5, ['hello'])] },
  ],
});

describe('findMatches', () => {
  it('walks slides, shapes, groups, cells and notes in order', () => {
    const m = findMatches(deck(), q('hello'));
    expect(m.map((x) => [x.slideId, x.target.t === 'para' ? x.target.shapeId : 'note'])).toEqual([
      ['s1', 1],
      ['s1', 1],
      ['s1', 3],
      ['s1', 4],
      ['s1', 'note'],
      ['s2', 5],
    ]);
  });
  it('matches across the runs of a paragraph', () => {
    expect(findMatches(deck(), q('world, hello'))).toHaveLength(1);
  });
  it('honours case, whole word and regex, and says nothing for an empty query', () => {
    expect(findMatches(deck(), q('hello', { matchCase: true }))).toHaveLength(3);
    expect(findMatches(deck(), q('hell', { wholeWord: true }))).toHaveLength(0);
    expect(findMatches(deck(), q('h.llo', { regex: true }))).toHaveLength(6);
    expect(findMatches(deck(), q(''))).toEqual([]);
    expect(() => findMatches(deck(), q('(', { regex: true }))).toThrow();
  });
});

describe('replaceMatches', () => {
  it('replaces all in one pass, in text, cells and notes', () => {
    const r = replaceMatches(deck(), q('hello'), 'hi');
    expect(r.count).toBe(6);
    const s1 = r.deck.slides[0]!;
    expect(plainText(s1.shapes[0]!.text)).toBe('hi world, hi again\nnothing');
    expect(plainText(s1.shapes[1]!.children![0]!.text)).toBe('hi');
    expect(s1.shapes[2]!.table!.rows[0]!.cells[0]!.text.paragraphs[0]!.runs[0]!.text).toBe('a hi');
    expect(s1.notes).toEqual(['say hi', 'bye']);
    expect(plainText(r.deck.slides[1]!.shapes[0]!.text)).toBe('hi');
  });
  it('keeps what it did not touch', () => {
    const d = deck();
    const r = replaceMatches(d, q('hello'), 'hi');
    expect(r.deck.slides[0]!.shapes[0]!.text!.paragraphs[1]).toBe(
      d.slides[0]!.shapes[0]!.text!.paragraphs[1],
    );
    expect(replaceMatches(d, q('zzz'), 'x')).toEqual({ deck: d, count: 0 });
  });
  it('replaces only the current match', () => {
    const d = deck();
    const ms = findMatches(d, q('hello'));
    const r = replaceMatches(d, q('hello'), 'hi', ms[1]);
    expect(r.count).toBe(1);
    expect(plainText(r.deck.slides[0]!.shapes[0]!.text)).toBe('Hello world, hi again\nnothing');
  });
  it('expands the groups of a regular expression', () => {
    const r = replaceMatches(deck(), q('(w)orld', { regex: true }), '[$1]');
    expect(plainText(r.deck.slides[0]!.shapes[0]!.text)).toMatch(/^Hello \[w\], hello again/);
  });
});

describe('regular expressions', () => {
  it('see the whole text: a lookbehind or an anchor matches, and the replacement is made', () => {
    const d = deck();
    const r = replaceMatches(d, q('(?<=Hello )(w)orld', { regex: true }), '<$1$&>');
    expect(plainText(r.deck.slides[0]!.shapes[0]!.text)).toMatch(/^Hello <wworld>, hello again/);
    const anchored = replaceMatches(d, q('^Hello', { regex: true }), 'Bye');
    expect(anchored.count).toBe(3); // the start of each paragraph that begins with it
    expect(plainText(anchored.deck.slides[0]!.shapes[0]!.text)).toMatch(/^Bye world/);
  });
  it('do not reach into a field, and leave it where it is', () => {
    const d = deck();
    d.slides[0]!.shapes[0] = {
      id: 1,
      kind: 'textbox',
      text: {
        paragraphs: [{ runs: [{ text: 'ab' }, { field: 'slidenum', text: '7' }, { text: 'cd' }] }],
      },
    };
    const found = findMatches(d, q('.+', { regex: true })).filter(
      (m) => m.target.t === 'para' && m.target.shapeId === 1,
    );
    expect(found.map((m) => [m.start, m.end])).toEqual([
      [0, 2],
      [3, 5],
    ]);
    const r = replaceMatches(d, q('.+', { regex: true }), 'X');
    const runs = r.deck.slides[0]!.shapes[0]!.text!.paragraphs[0]!.runs;
    expect(runs.map((x) => x.field ?? x.text)).toEqual(['X', 'slidenum', 'X']);
  });
});

describe('replaceInParagraph', () => {
  it('puts the replacement in the first run and takes the rest of the match from the others', () => {
    const p = { runs: [{ text: 'ab', bold: true }, { text: 'cd' }, { text: 'ef' }] };
    const out = replaceInParagraph(p, [{ start: 1, end: 5, text: 'X' }]);
    expect(out.runs).toEqual([{ text: 'aX', bold: true }, { text: 'f' }]);
  });
  it('drops runs that end up empty', () => {
    const out = replaceInParagraph({ runs: [{ text: 'abc' }] }, [{ start: 0, end: 3, text: '' }]);
    expect(out.runs).toEqual([]);
  });
});
