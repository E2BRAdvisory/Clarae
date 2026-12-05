// The generic undo and redo (office:undo, office:redo) of the document in front, whatever its kind
// (ADR-0074): they reach the controller its view registered (office/controller.ts), so the sheet, the
// document, the deck and the drawing share one command, one hotkey and one palette entry.
// deck:undo and deck:redo stay as aliases, so the hotkeys a user bound to them keep working.
//
// The hotkeys are global (App), so they must leave alone any text field that has the focus: the editor
// of a cell, the notes of a slide, the prompt of a dialog a view opened ("Rename sheet", the link of a
// document), the input of the palette or of the sidebar search, the terminal's textarea. They undo
// their own text (the browser does it), and the document editor (ProseMirror) has its own history
// keymap. The command line of the drawing is the exception: it opts in with data-office-undo, because
// Ctrl+Z there has always undone the drawing. Only the keyboard is blocked (hotkeyBlocked): from the
// palette (a click or Enter on the entry) the command runs on the document in front.
import type { Command } from '../commands/registry';
import { activeOffice, type OfficeController } from './controller';
import { OFFICE_PARITY, officeFlagOn } from './flags';
import type { OfficeKind } from './types';

/** Whether the keyboard focus is in a text field that keeps its own undo. */
export function textFieldHasFocus(): boolean {
  const el = document.activeElement;
  if (!(el instanceof HTMLElement)) return false;
  const editable =
    el instanceof HTMLInputElement ||
    el instanceof HTMLTextAreaElement ||
    el instanceof HTMLSelectElement ||
    el.isContentEditable;
  return editable && el.closest('[data-office-undo]') === null;
}

const usable = (c: OfficeController | null, can: (c: OfficeController) => boolean): boolean =>
  !!c && !c.readOnly() && officeFlagOn(c.kind) && can(c);

/** The command of `which` for a kind of document: only deck:* ones are kept per kind (aliases). */
const history = (
  id: string,
  which: 'undo' | 'redo',
  kind: OfficeKind | undefined,
  defaults: readonly string[],
): Command => {
  const target = (): OfficeController | null => activeOffice(kind);
  return {
    id,
    group: 'editor',
    feature: kind ? OFFICE_PARITY[kind] : 'office.history',
    defaults,
    hotkeyBlocked: textFieldHasFocus,
    enabled: () => usable(target(), (c) => (which === 'undo' ? c.canUndo() : c.canRedo())),
    run: () => {
      const c = target();
      if (c) c[which]();
    },
  };
};

export const officeHistoryCommands: Command[] = [
  history('office:undo', 'undo', undefined, ['Mod-z']),
  history('office:redo', 'redo', undefined, ['Mod-Shift-z', 'Mod-y']),
];

/** deck:undo / deck:redo, kept for the hotkeys users bound to them; no default key of their own. */
export const deckHistoryAliases: Command[] = [
  history('deck:undo', 'undo', 'deck', []),
  history('deck:redo', 'redo', 'deck', []),
];
