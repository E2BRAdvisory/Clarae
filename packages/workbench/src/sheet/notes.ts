// Notes of the spreadsheet (ADR-0080, second wave): the legacy comments of a cell, with the red corner,
// the tooltip and the commands (addNote, editNote, deleteNote, showNote). A threaded comment is shown
// and kept, not edited (the engine refuses to change a cell that has one). Nothing here touches React.
import type { SheetModel } from '../app/api';
import { cellKey } from './model';

type Op = SheetModel.Op;
export type NoteInfo = SheetModel.NoteInfo;

const mkOp = (o: Partial<Op> & { op: string }): Op => o;

/** The notes of a sheet by cell. */
export function noteMap(list: readonly NoteInfo[]): Map<number, NoteInfo> {
  return new Map(list.map((n) => [cellKey(n.r, n.c), n]));
}

export const saveNoteOp = (
  sheet: string,
  r: number,
  c: number,
  text: string,
  author: string,
  exists: boolean,
): Op =>
  mkOp({
    op: exists ? 'editNote' : 'addNote',
    sheet,
    row: r,
    col: c,
    value: text,
    ...(author !== '' ? { author } : {}),
  });

export const deleteNoteOp = (sheet: string, r: number, c: number): Op =>
  mkOp({ op: 'deleteNote', sheet, row: r, col: c });

export const showNoteOp = (sheet: string, r: number, c: number, visible: boolean): Op =>
  mkOp({ op: 'showNote', sheet, row: r, col: c, visible });
