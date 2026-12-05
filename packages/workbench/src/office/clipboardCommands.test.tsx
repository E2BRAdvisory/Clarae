import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commandById } from '../commands/registry';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { registerOffice, type OfficeController } from './controller';

const view = (over: Partial<OfficeController> = {}): OfficeController => ({
  kind: 'deck',
  path: 'D.pptx',
  readOnly: () => false,
  canUndo: () => false,
  canRedo: () => false,
  undo: vi.fn(),
  redo: vi.fn(),
  clipboard: { copy: vi.fn(), cut: vi.fn(), paste: vi.fn() },
  ...over,
});

let off = (): void => undefined;
beforeEach(() => {
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('D.pptx');
});
afterEach(() => off());

describe('office:copy, office:cut and office:paste', () => {
  it('are generic commands of the office.clipboard feature with no hotkey of their own', () => {
    for (const id of ['office:copy', 'office:cut', 'office:paste']) {
      expect(commandById.get(id)?.feature).toBe('office.clipboard');
      expect(commandById.get(id)?.defaults).toEqual([]);
    }
  });

  it('use the clipboard of the view in front', () => {
    const clipboard = { copy: vi.fn(), cut: vi.fn(), paste: vi.fn() };
    off = registerOffice(view({ clipboard }));
    void commandById.get('office:copy')!.run();
    void commandById.get('office:cut')!.run();
    void commandById.get('office:paste')!.run();
    expect(
      [clipboard.copy, clipboard.cut, clipboard.paste].map((f) => f.mock.calls.length),
    ).toEqual([1, 1, 1]);
  });

  it('are off for a view without a clipboard, and cut and paste in a read-only one', () => {
    const none = view();
    delete none.clipboard;
    off = registerOffice(none);
    expect(commandById.get('office:copy')!.enabled!()).toBe(false);
    off();
    let ro = false;
    off = registerOffice(view({ readOnly: () => ro }));
    expect(commandById.get('office:copy')!.enabled!()).toBe(true);
    ro = true;
    expect(commandById.get('office:copy')!.enabled!()).toBe(true);
    expect(commandById.get('office:cut')!.enabled!()).toBe(false);
    expect(commandById.get('office:paste')!.enabled!()).toBe(false);
    useManaged.setState({ features: { decks: false } });
    expect(commandById.get('office:copy')!.enabled!()).toBe(false);
  });
});
