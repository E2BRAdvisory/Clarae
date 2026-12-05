import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commandById, commandForEvent } from '../commands/registry';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { registerOffice, type OfficeController } from './controller';

const view = (over: Partial<OfficeController> = {}): OfficeController => ({
  kind: 'sheet',
  path: 'S.xlsx',
  readOnly: () => false,
  canUndo: () => false,
  canRedo: () => false,
  undo: vi.fn(),
  redo: vi.fn(),
  openFind: vi.fn(),
  ...over,
});

let off = (): void => undefined;
beforeEach(() => {
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('S.xlsx');
});
afterEach(() => off());

describe('office:find and office:replace', () => {
  it('are generic commands of the office.find feature, Mod-Alt-f for the replace', () => {
    expect(commandById.get('office:find')?.feature).toBe('office.find');
    expect(commandById.get('office:find')?.defaults).toEqual([]);
    expect(commandById.get('office:replace')?.defaults).toEqual(['Mod-Alt-f']);
  });

  it('ask the view in front to show the bar', () => {
    const openFind = vi.fn();
    off = registerOffice(view({ openFind }));
    void commandById.get('office:find')!.run();
    expect(openFind).toHaveBeenLastCalledWith(false);
    void commandById.get('office:replace')!.run();
    expect(openFind).toHaveBeenLastCalledWith(true);
    const ev = new KeyboardEvent('keydown', {
      key: 'f',
      code: 'KeyF',
      ctrlKey: true,
      altKey: true,
    });
    expect(commandForEvent(ev, {})?.id).toBe('office:replace');
  });

  it('are off for a view that has no search, with the flag off, for another tab, and the replace in a read-only one', () => {
    const noFind = view();
    delete noFind.openFind;
    off = registerOffice(noFind);
    expect(commandById.get('office:find')?.enabled?.()).toBe(false);
    off();
    let ro = false;
    off = registerOffice(view({ readOnly: () => ro }));
    expect(commandById.get('office:find')?.enabled?.()).toBe(true);
    expect(commandById.get('office:replace')?.enabled?.()).toBe(true);
    ro = true;
    expect(commandById.get('office:find')?.enabled?.()).toBe(true);
    expect(commandById.get('office:replace')?.enabled?.()).toBe(false);
    useManaged.setState({ features: { sheets: false } });
    expect(commandById.get('office:find')?.enabled?.()).toBe(false);
    useManaged.setState({ features: { sheets: true } });
    useAppStore.getState().openNote('Other.md', { newTab: true });
    expect(commandById.get('office:find')?.enabled?.()).toBe(false);
  });
});
