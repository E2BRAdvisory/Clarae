import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, cleanup } from '@testing-library/react';
import { commandById, commandForEvent, runCommand } from '../commands/registry';
import { DialogHost, dialog } from '../ui/dialogs';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { registerOffice, type OfficeController } from './controller';
import { textFieldHasFocus } from './historyCommands';

const view = (over: Partial<OfficeController> = {}): OfficeController => ({
  kind: 'deck',
  path: 'D.pptx',
  readOnly: () => false,
  canUndo: () => true,
  canRedo: () => true,
  undo: vi.fn(),
  redo: vi.fn(),
  ...over,
});

let off = (): void => undefined;
beforeEach(() => {
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('D.pptx');
});
afterEach(() => {
  off();
  cleanup();
});

const ev = (init: KeyboardEventInit): KeyboardEvent => new KeyboardEvent('keydown', init);

describe('office:undo and office:redo', () => {
  it('are registered under the generic feature, with the hotkeys of the editors', () => {
    expect(commandById.get('office:undo')?.feature).toBe('office.history');
    expect(commandById.get('office:undo')?.defaults).toEqual(['Mod-z']);
    expect(commandById.get('office:redo')?.defaults).toEqual(['Mod-Shift-z', 'Mod-y']);
    // the deck ones stay, bindable but without a key of their own
    expect(commandById.get('deck:undo')?.defaults).toEqual([]);
    expect(commandById.get('deck:redo')?.feature).toBe('decks.edit');
  });

  it('route to the view of the active tab and follow canUndo, canRedo and readOnly', () => {
    let ro = false;
    let can = false;
    const undoSpy = vi.fn();
    const redoSpy = vi.fn();
    const c = view({ readOnly: () => ro, canUndo: () => can, undo: undoSpy, redo: redoSpy });
    off = registerOffice(c);
    const undo = commandById.get('office:undo')!;
    expect(undo.enabled?.()).toBe(false);
    can = true;
    expect(undo.enabled?.()).toBe(true);
    void undo.run();
    expect(undoSpy).toHaveBeenCalledTimes(1);
    void commandById.get('office:redo')!.run();
    expect(redoSpy).toHaveBeenCalledTimes(1);
    ro = true;
    expect(undo.enabled?.()).toBe(false);
    expect(commandById.get('office:redo')?.enabled?.()).toBe(false);
  });

  it('are off without a document in front, with its flag off, and for another tab', () => {
    off = registerOffice(view());
    const undo = commandById.get('office:undo')!;
    expect(undo.enabled?.()).toBe(true);
    useManaged.setState({ features: { decks: false } });
    expect(undo.enabled?.()).toBe(false);
    useManaged.setState({ features: { decks: true } });
    useAppStore.getState().openNote('Other.md', { newTab: true });
    expect(undo.enabled?.()).toBe(false);
  });

  it('the deck aliases act on a deck only', () => {
    const sheet = view({ kind: 'sheet', path: 'S.xlsx' });
    off = registerOffice(sheet);
    useAppStore.getState().openNote('S.xlsx', { newTab: true });
    expect(commandById.get('office:undo')?.enabled?.()).toBe(true);
    expect(commandById.get('deck:undo')?.enabled?.()).toBe(false);
  });

  it('are found by Ctrl+Z, Ctrl+Shift+Z and Ctrl+Y', () => {
    off = registerOffice(view());
    const find = (init: KeyboardEventInit) =>
      commandForEvent(ev({ ctrlKey: true, ...init }), {})?.id;
    expect(find({ key: 'z' })).toBe('office:undo');
    expect(find({ key: 'Z', shiftKey: true })).toBe('office:redo');
    expect(find({ key: 'y' })).toBe('office:redo');
  });

  it('leave the keys to the text fields of a view, except the command line of the drawing', () => {
    off = registerOffice(view());
    const undoKey = (): string | undefined =>
      commandForEvent(ev({ ctrlKey: true, key: 'z' }), {})?.id;
    render(
      <div className="note-view">
        <input aria-label="cell" />
        <textarea aria-label="notes" />
        <input aria-label="line" data-office-undo="" />
        <button>b</button>
      </div>,
    );
    expect(undoKey()).toBe('office:undo');
    screen.getByLabelText('cell').focus();
    expect(textFieldHasFocus()).toBe(true);
    expect(undoKey()).toBeUndefined();
    screen.getByLabelText('notes').focus();
    expect(undoKey()).toBeUndefined();
    screen.getByLabelText('line').focus();
    expect(textFieldHasFocus()).toBe(false);
    expect(undoKey()).toBe('office:undo');
    screen.getByRole('button').focus();
    expect(undoKey()).toBe('office:undo');
  });

  it('leave the keys to any text field outside the views too, but run from the palette', async () => {
    const undoSpy = vi.fn();
    off = registerOffice(view({ undo: undoSpy }));
    const undoKey = (): string | undefined =>
      commandForEvent(ev({ ctrlKey: true, key: 'z' }), {})?.id;
    // the prompt of a dialog a view opened ("Rename sheet"), the palette, the terminal's textarea
    render(
      <>
        <DialogHost />
        <input aria-label="palette" />
        <textarea aria-label="xterm" />
        <div aria-label="rich" contentEditable suppressContentEditableWarning tabIndex={0} />
      </>,
    );
    void dialog.prompt('Rename sheet', 'Sheet1', 'Name');
    const prompt = await screen.findByDisplayValue('Sheet1');
    prompt.focus();
    expect(textFieldHasFocus()).toBe(true);
    expect(undoKey()).toBeUndefined();
    for (const name of ['palette', 'xterm']) {
      screen.getByLabelText(name).focus();
      expect(undoKey()).toBeUndefined();
    }
    // the palette runs the command on the document in front, whatever has the focus
    screen.getByLabelText('palette').focus();
    expect(commandById.get('office:undo')?.enabled?.()).toBe(true);
    await runCommand('office:undo');
    expect(undoSpy).toHaveBeenCalledTimes(1);
  });
});
