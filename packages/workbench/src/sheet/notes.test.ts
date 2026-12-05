import { describe, expect, it } from 'vitest';
import { cellKey } from './model';
import { deleteNoteOp, noteMap, saveNoteOp, showNoteOp, type NoteInfo } from './notes';

describe('the notes of a sheet', () => {
  const list: NoteInfo[] = [
    { r: 2, c: 1, note: { author: 'Ann', text: 'check' } },
    { r: 0, c: 0, thread: { comments: [{ text: 'hi' }] } },
  ];

  it('are found by cell', () => {
    const m = noteMap(list);
    expect(m.get(cellKey(2, 1))?.note?.text).toBe('check');
    expect(m.get(cellKey(0, 0))?.thread?.comments).toHaveLength(1);
    expect(m.get(cellKey(1, 1))).toBeUndefined();
  });

  it('are added or edited with the author, deleted and shown by cell', () => {
    expect(saveNoteOp('S', 2, 1, 'text', 'Ann', false)).toEqual({
      op: 'addNote',
      sheet: 'S',
      row: 2,
      col: 1,
      value: 'text',
      author: 'Ann',
    });
    expect(saveNoteOp('S', 2, 1, 'text', '', true)).toEqual({
      op: 'editNote',
      sheet: 'S',
      row: 2,
      col: 1,
      value: 'text',
    });
    expect(deleteNoteOp('S', 2, 1)).toEqual({ op: 'deleteNote', sheet: 'S', row: 2, col: 1 });
    expect(showNoteOp('S', 2, 1, true)).toEqual({
      op: 'showNote',
      sheet: 'S',
      row: 2,
      col: 1,
      visible: true,
    });
  });
});
