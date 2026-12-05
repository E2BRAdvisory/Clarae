import { describe, expect, it } from 'vitest';
import { parseCommand, parseCoord, parseInput, parseNumber } from './commandParser';
import { begin } from './tools';

describe('parseCommand', () => {
  it('knows the commands and their aliases, in any case', () => {
    const tools: [string, string][] = [
      ['L', 'line'],
      ['line', 'line'],
      ['PL', 'pline'],
      ['C', 'circle'],
      ['A', 'arc'],
      ['REC', 'rect'],
      ['T', 'text'],
      ['M', 'move'],
      ['CO', 'copy'],
      ['RO', 'rotate'],
      ['SC', 'scale'],
      ['E', 'erase'],
      ['O', 'offset'],
      ['Z', 'zoom'],
    ];
    for (const [text, tool] of tools) expect(parseCommand(text)).toEqual({ kind: 'tool', tool });
    expect(parseCommand(' Line ')).toEqual({ kind: 'tool', tool: 'line' });
  });

  it('runs UNDO, REDO and ZOOM E at once', () => {
    expect(parseCommand('u')).toEqual({ kind: 'action', action: 'undo' });
    expect(parseCommand('REDO')).toEqual({ kind: 'action', action: 'redo' });
    expect(parseCommand('zoom e')).toEqual({ kind: 'action', action: 'zoomExtents' });
    expect(parseCommand('ze')).toEqual({ kind: 'action', action: 'zoomExtents' });
  });

  it('reports an unknown word and ignores an empty line', () => {
    expect(parseCommand('frobnicate')).toEqual({ kind: 'unknown', word: 'frobnicate' });
    expect(parseCommand('   ')).toBeNull();
  });
});

describe('parseNumber and parseCoord', () => {
  it('reads plain numbers only', () => {
    expect(parseNumber('2.5')).toBe(2.5);
    expect(parseNumber('-.5')).toBe(-0.5);
    expect(parseNumber('1e3')).toBe(1000);
    expect(parseNumber('abc')).toBeNull();
    expect(parseNumber('1,5')).toBeNull();
    expect(parseNumber('')).toBeNull();
  });

  it('reads absolute, relative and polar coordinates', () => {
    expect(parseCoord('10,20', null)).toEqual({ x: 10, y: 20 });
    expect(parseCoord('-1.5, 2', null)).toEqual({ x: -1.5, y: 2 });
    expect(parseCoord('@5,-5', { x: 10, y: 10 })).toEqual({ x: 15, y: 5 });
    expect(parseCoord('@5,5', null)).toEqual({ x: 5, y: 5 });
    const p = parseCoord('@10<90', { x: 1, y: 1 });
    expect(p?.x).toBeCloseTo(1);
    expect(p?.y).toBeCloseTo(11);
    const q = parseCoord('2<0', null);
    expect(q?.x).toBeCloseTo(2);
  });

  it('refuses what is not a coordinate', () => {
    for (const bad of ['1', 'a,b', '1,2,3', '@', '1,', '<5', '5<x'])
      expect(parseCoord(bad, null)).toBeNull();
  });
});

describe('parseInput', () => {
  const state = (tool: Parameters<typeof begin>[0]) => {
    const s = begin(tool, []).state;
    if (!s) throw new Error('no state');
    return s;
  };

  it('reads Enter, points, numbers and text by what the step asks', () => {
    expect(parseInput(state('line'), '', null)).toEqual({ kind: 'enter' });
    expect(parseInput(state('line'), '1,2', null)).toEqual({ kind: 'point', p: { x: 1, y: 2 } });
    expect(parseInput(state('line'), 'x', null)).toBeNull();
    const circle = feedCenter();
    expect(parseInput(circle, '5', null)).toEqual({ kind: 'number', n: 5 });
    expect(parseInput(circle, '1,1', null)).toEqual({ kind: 'point', p: { x: 1, y: 1 } });
    expect(parseInput(state('pline'), 'c', null)).toEqual({ kind: 'text', text: 'c' });
    expect(parseInput(state('zoom'), 'e', null)).toEqual({ kind: 'option', key: 'extents' });
  });

  function feedCenter() {
    return { tool: 'circle' as const, center: { x: 0, y: 0 } };
  }
});
