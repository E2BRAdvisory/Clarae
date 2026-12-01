import { describe, expect, it } from 'vitest';
import { hiddenByRules, matchesName, parseRules } from './hiddenRules';

describe('parseRules', () => {
  it('reads exact names, prefixes and suffixes, and skips blank lines', () => {
    const { rules, invalid } = parseRules([
      '_Library',
      '  Excalidraw ',
      '',
      'startsWith::_',
      'endsWith::.assets',
    ]);
    expect(rules).toEqual([
      { kind: 'exact', value: '_Library' },
      { kind: 'exact', value: 'Excalidraw' },
      { kind: 'prefix', value: '_' },
      { kind: 'suffix', value: '.assets' },
    ]);
    expect(invalid).toEqual([]);
  });

  it('reports unknown kinds, empty prefixes and paths', () => {
    const { rules, invalid } = parseRules(['contains::x', 'startsWith::', 'endsWith::', 'a/b']);
    expect(rules).toEqual([]);
    expect(invalid).toEqual(['contains::x', 'startsWith::', 'endsWith::', 'a/b']);
  });
});

describe('hiddenByRules', () => {
  const { rules } = parseRules(['CLAUDE', 'startsWith::_', 'endsWith::Excalidraw']);

  it('compares names case-sensitively', () => {
    expect(matchesName('CLAUDE', rules)).toBe(true);
    expect(matchesName('Claude', rules)).toBe(false);
    expect(matchesName('_Library', rules)).toBe(true);
    expect(matchesName('My Excalidraw', rules)).toBe(true);
    expect(matchesName('Excalidraw drawings', rules)).toBe(false);
  });

  it('hides a matching folder at any depth, with everything under it', () => {
    expect(hiddenByRules('CLAUDE', true, rules)).toBe(true);
    expect(hiddenByRules('Projects/CLAUDE', true, rules)).toBe(true);
    expect(hiddenByRules('Projects/_Library/a/b.md', false, rules)).toBe(true);
    expect(hiddenByRules('Projects/Notes/b.md', false, rules)).toBe(false);
  });

  it('does not hide a file named like a rule', () => {
    expect(hiddenByRules('Notes/CLAUDE', false, rules)).toBe(false);
    expect(hiddenByRules('_draft.md', false, rules)).toBe(false);
  });

  it('hides nothing without rules', () => {
    expect(hiddenByRules('_Library', true, [])).toBe(false);
  });
});
