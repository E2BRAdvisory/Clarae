import { describe, expect, it } from 'vitest';
import { targetDir } from './targetFolder';

describe('targetDir', () => {
  it('is the vault root without an active file or a chosen folder', () => {
    expect(targetDir(null, null)).toBe('');
  });

  it("is the active document's folder", () => {
    expect(targetDir(null, 'Projects/Tasks/Plan.md')).toBe('Projects/Tasks');
    expect(targetDir(null, 'Root.md')).toBe('');
  });

  it('is the folder chosen in the explorer while the same file is active', () => {
    const focus = { path: 'Clarae notanda/Tasks', isDir: true, activePath: 'Notes/A.md' };
    expect(targetDir(focus, 'Notes/A.md')).toBe('Clarae notanda/Tasks');
  });

  it('follows the active document again once another file is opened', () => {
    const focus = { path: 'Clarae notanda/Tasks', isDir: true, activePath: 'Notes/A.md' };
    expect(targetDir(focus, 'Notes/B/C.md')).toBe('Notes/B');
  });

  it('is the folder of a chosen file', () => {
    const focus = { path: 'Areas/Doc.md', isDir: false, activePath: null };
    expect(targetDir(focus, null)).toBe('Areas');
  });

  it('never targets the configuration folder', () => {
    expect(targetDir(null, '.clarae/templates/Note.md')).toBe('');
  });
});
