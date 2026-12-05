import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { commandById, commandForEvent, commandTitle } from '../commands/registry';
import { initI18n } from '../i18n';
import en from '../i18n/en.json';
import it_ from '../i18n/it.json';
import { useManaged } from '../state/managed';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { SHEET_ACTIONS, activeSheet, registerSheet, type SheetController } from './controller';
import { GRID_KEYS, gridKeyCommand } from './gridKeys';

const view = (over: Partial<SheetController> = {}): SheetController => ({
  path: 'S.xlsx',
  readOnly: () => false,
  can: () => true,
  run: vi.fn(),
  ...over,
});

let off = (): void => undefined;
beforeEach(() => {
  initI18n('en');
  useManaged.setState({ features: { sheets: true, documents: true, decks: true, cad: true } });
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote('S.xlsx');
});
afterEach(() => off());

const key = (init: KeyboardEventInit & { key: string }): KeyboardEvent =>
  new KeyboardEvent('keydown', init);

describe('the sheet commands', () => {
  it('are one per action, with a title in both languages and a feature of the registry', () => {
    for (const a of SHEET_ACTIONS) {
      const c = commandById.get('sheet:' + a);
      expect(c, a).toBeDefined();
      expect(c?.feature).toMatch(
        /^sheets\.(format|layout|data|functions|names|validation|cf|notes|charts|pivot)$/,
      );
      const id = 'sheet_' + a.replace(/-/g, '_');
      for (const lang of [en, it_]) {
        expect(
          (lang as unknown as { commands: Record<string, string> }).commands[id],
          a,
        ).toBeTruthy();
      }
    }
    expect(commandTitle('sheet:format-cells')).toBe('Format cells…');
  });

  it('reach the sheet of the active tab, and follow what it can do', () => {
    const run = vi.fn();
    let can = false;
    off = registerSheet(view({ can: () => can, run }));
    const bold = commandById.get('sheet:bold')!;
    expect(bold.enabled?.()).toBe(false);
    can = true;
    expect(bold.enabled?.()).toBe(true);
    void bold.run();
    expect(run).toHaveBeenCalledWith('bold');
  });

  it('are off with no sheet in front, for another tab, and with the flag off', () => {
    off = registerSheet(view());
    const c = commandById.get('sheet:filter')!;
    expect(c.enabled?.()).toBe(true);
    useManaged.setState({ features: { sheets: false } });
    expect(c.enabled?.()).toBe(false);
    useManaged.setState({ features: { sheets: true } });
    useAppStore.getState().openNote('Other.md', { newTab: true });
    expect(c.enabled?.()).toBe(false);
    expect(activeSheet()).toBeNull();
  });

  it('give the number formats their keys, free in the registry', () => {
    off = registerSheet(view());
    const hit = (code: string, k: string) =>
      commandForEvent(key({ key: k, code, ctrlKey: true, shiftKey: true }), {})?.id;
    expect(hit('Digit1', '!')).toBe('sheet:number-number');
    expect(hit('Digit2', '@')).toBe('sheet:number-time');
    expect(hit('Digit3', '#')).toBe('sheet:number-date');
    expect(hit('Digit4', '$')).toBe('sheet:number-currency');
    expect(hit('Digit5', '%')).toBe('sheet:number-percent');
    expect(hit('Digit6', '^')).toBe('sheet:number-scientific');
    expect(commandForEvent(key({ key: 'F3', code: 'F3', shiftKey: true }), {})?.id).toBe(
      'sheet:insert-function',
    );
  });

  it('give the chart commands a key and the pivot ones the features of the registry', () => {
    off = registerSheet(view());
    expect(commandForEvent(key({ key: 'F1', code: 'F1', altKey: true }), {})?.id).toBe(
      'sheet:chart-insert',
    );
    expect(commandTitle('sheet:chart-insert')).toBe('Insert chart…');
    expect(commandTitle('sheet:pivot-refresh-all')).toBe('Refresh all pivot tables');
    for (const a of ['chart-insert', 'chart-edit', 'chart-delete'])
      expect(commandById.get('sheet:' + a)?.feature, a).toBe('sheets.charts');
    for (const a of [
      'pivot-insert',
      'pivot-fields',
      'pivot-refresh',
      'pivot-refresh-all',
      'pivot-delete',
    ])
      expect(commandById.get('sheet:' + a)?.feature, a).toBe('sheets.pivot');
  });

  it('follow what the view can do: a chart in front, a pivot table under the cell', () => {
    let can = false;
    const run = vi.fn();
    off = registerSheet(view({ can: () => can, run }));
    const del = commandById.get('sheet:chart-delete')!;
    expect(del.enabled?.()).toBe(false);
    can = true;
    expect(del.enabled?.()).toBe(true);
    void del.run();
    expect(run).toHaveBeenCalledWith('chart-delete');
    useManaged.setState({ features: { sheets: false } });
    expect(del.enabled?.()).toBe(false);
  });

  it('leave a text field its own keys', () => {
    off = registerSheet(view());
    const input = document.createElement('input');
    document.body.append(input);
    input.focus();
    expect(
      commandForEvent(key({ key: '$', code: 'Digit4', ctrlKey: true, shiftKey: true }), {}),
    ).toBeNull();
    input.remove();
  });

  it('every key the grid takes belongs to an existing command', () => {
    for (const id of Object.values(GRID_KEYS)) expect(commandById.has(id), id).toBe(true);
  });

  it('take the keys the notes use for their editor, only for the grid', () => {
    off = registerSheet(view());
    // not bound as defaults: the registry keeps one owner for every combination
    expect(commandForEvent(key({ key: 'b', code: 'KeyB', ctrlKey: true }), {})).toBeNull();
    expect(gridKeyCommand(key({ key: 'b', code: 'KeyB', ctrlKey: true }))?.id).toBe('sheet:bold');
    expect(gridKeyCommand(key({ key: 'u', code: 'KeyU', ctrlKey: true }))?.id).toBe(
      'sheet:underline',
    );
    expect(gridKeyCommand(key({ key: '5', code: 'Digit5', ctrlKey: true }))?.id).toBe(
      'sheet:strike',
    );
    expect(gridKeyCommand(key({ key: '1', code: 'Digit1', ctrlKey: true }))?.id).toBe(
      'sheet:format-cells',
    );
    expect(gridKeyCommand(key({ key: 'l', code: 'KeyL', ctrlKey: true, shiftKey: true }))?.id).toBe(
      'sheet:filter',
    );
    expect(
      gridKeyCommand(key({ key: '~', code: 'Backquote', ctrlKey: true, shiftKey: true }))?.id,
    ).toBe('sheet:number-general');
    expect(gridKeyCommand(key({ key: '0', code: 'Digit0', ctrlKey: true }))?.id).toBe(
      'sheet:zoom-reset',
    );
    expect(gridKeyCommand(key({ key: '-', code: 'Minus', ctrlKey: true }))?.id).toBe(
      'sheet:zoom-out',
    );
    expect(gridKeyCommand(key({ key: 'x', code: 'KeyX', ctrlKey: true }))).toBeNull();
  });

  it('give nothing to the grid when no sheet is in front or the action cannot run', () => {
    expect(gridKeyCommand(key({ key: 'b', code: 'KeyB', ctrlKey: true }))).toBeNull();
    off = registerSheet(view({ can: () => false }));
    expect(gridKeyCommand(key({ key: 'b', code: 'KeyB', ctrlKey: true }))).toBeNull();
  });
});
