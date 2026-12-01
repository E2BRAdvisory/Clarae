import { describe, expect, it } from 'vitest';
import { dirOfRow, edgeScrollSpeed, movedPath, parentOf, resolveDrop } from './dropTarget';

const vault = new Set(['A', 'A/B', 'A/B/n.md', 'C', 'C/n.md', 'top.md', 'C/x.md']);

describe('dirOfRow', () => {
  it('drops into a folder, next to a file, or into the root', () => {
    expect(dirOfRow({ path: 'A/B', isDir: true })).toBe('A/B');
    expect(dirOfRow({ path: 'A/B/n.md', isDir: false })).toBe('A/B');
    expect(dirOfRow({ path: 'top.md', isDir: false })).toBe('');
    expect(dirOfRow(null)).toBe('');
  });
});

describe('resolveDrop', () => {
  it('accepts a move into another folder', () => {
    expect(resolveDrop('top.md', 'A', vault, false)).toEqual({ dir: 'A', ok: true });
    expect(resolveDrop('A/B', '', vault, false)).toEqual({ dir: '', ok: true });
  });

  it('refuses a folder into itself or one of its descendants', () => {
    expect(resolveDrop('A', 'A', vault, false).reason).toBe('self');
    expect(resolveDrop('A', 'A/B', vault, false).reason).toBe('descendant');
    // A sibling whose name starts the same is not a descendant.
    expect(resolveDrop('A', 'AB', new Set(['A', 'AB']), false).ok).toBe(true);
  });

  it('treats the folder it is already in as a no-op', () => {
    expect(resolveDrop('A/B/n.md', 'A/B', vault, false).reason).toBe('same-parent');
    expect(resolveDrop('top.md', '', vault, false).reason).toBe('same-parent');
  });

  it('refuses a name the destination already has, and any move in a read-only vault', () => {
    expect(resolveDrop('C/n.md', 'A/B', vault, false).reason).toBe('exists');
    expect(resolveDrop('top.md', 'A', vault, true).reason).toBe('read-only');
  });

  it('checks only the vault while the dragged path is unknown', () => {
    expect(resolveDrop(null, 'A', vault, false)).toEqual({ dir: 'A', ok: true });
    expect(resolveDrop(null, 'A', vault, true).ok).toBe(false);
  });
});

describe('helpers', () => {
  it('computes parents and destinations', () => {
    expect(parentOf('a/b/c.md')).toBe('a/b');
    expect(parentOf('c.md')).toBe('');
    expect(movedPath('a/b/c.md', '')).toBe('c.md');
    expect(movedPath('c.md', 'x/y')).toBe('x/y/c.md');
  });

  it('scrolls faster the closer the pointer is to an edge', () => {
    expect(edgeScrollSpeed(300, 0, 600)).toBe(0);
    expect(edgeScrollSpeed(0, 0, 600)).toBe(-12);
    expect(edgeScrollSpeed(20, 0, 600)).toBeLessThan(0);
    expect(edgeScrollSpeed(600, 0, 600)).toBe(12);
    expect(edgeScrollSpeed(590, 0, 600)).toBeGreaterThan(0);
  });
});
