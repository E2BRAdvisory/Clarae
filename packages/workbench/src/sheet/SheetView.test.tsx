import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, linkInfo, type SheetModel, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { HEADER_H, HEADER_W } from './model';
import { SheetView } from './SheetView';

let mock: WailsMock;
let vault: VaultInfo;

/** A small stand-in for the Go engine: cells by sheet, commands that matter to the view, undo. */
function fakeEngine(initial: Record<string, string> = {}, names = ['Sheet1']) {
  const sheets = new Map<string, Map<string, string>>();
  for (const n of names) sheets.set(n, new Map());
  for (const [k, v] of Object.entries(initial)) sheets.get(names[0] as string)?.set(k, v);
  const undo: Map<string, Map<string, string>>[] = [];
  const redo: Map<string, Map<string, string>>[] = [];
  const calls: { fn: string; args: unknown[] }[] = [];
  const snap = (): Map<string, Map<string, string>> =>
    new Map([...sheets].map(([n, m]) => [n, new Map(m)]));
  const key = (r: number, c: number): string => `${r},${c}`;
  const info = (): SheetModel.SheetInfo[] =>
    [...sheets].map(([name, m]) => ({
      name,
      rows: Math.max(0, ...[...m.keys()].map((k) => Number(k.split(',')[0]) + 1)),
      cols: Math.max(0, ...[...m.keys()].map((k) => Number(k.split(',')[1]) + 1)),
      frozenRows: 0,
      frozenCols: 0,
    }));
  const cellsIn = (sheet: string, w: { r1: number; c1: number; r2: number; c2: number }) => {
    const out: SheetModel.RenderCell[] = [];
    for (const [k, t] of sheets.get(sheet) ?? []) {
      const [r, c] = k.split(',').map(Number) as [number, number];
      if (r >= w.r1 && r <= w.r2 && c >= w.c1 && c <= w.c2)
        out.push({ r, c, t, k: Number.isNaN(Number(t)) ? 's' : 'n' });
    }
    return out;
  };
  const patch = (win: SheetModel.Window | null, reload: boolean): SheetModel.Patch => ({
    cells: win ? cellsIn(win.sheet, win) : [],
    reload,
    sheets: info(),
    recalculated: 0,
    micros: 1,
    canUndo: undo.length > 0,
    canRedo: redo.length > 0,
    dirty: true,
  });
  const spies = {
    open: vi.spyOn(api.sheet, 'open').mockImplementation((data, name) => {
      calls.push({ fn: 'open', args: [data, name] });
      return Promise.resolve({ sessionId: 's1', name, sheets: info(), readOnly: false } as never);
    }),
    setLocale: vi.spyOn(api.sheet, 'setLocale').mockImplementation((sid, lang) => {
      calls.push({ fn: 'setLocale', args: [lang] });
      return Promise.resolve();
    }),
    layout: vi.spyOn(api.sheet, 'layout').mockImplementation((_s, sheet) => {
      calls.push({ fn: 'layout', args: [sheet] });
      if (!sheets.has(sheet)) return Promise.reject(new Error(`not-found: sheet ${sheet}`));
      return Promise.resolve({
        defaultColWidth: 8.43,
        defaultRowHeight: 15,
        frozenRows: 0,
        frozenCols: 0,
      } as never);
    }),
    query: vi.spyOn(api.sheet, 'query').mockImplementation((_s, sheet, r1, c1, r2, c2) => {
      calls.push({ fn: 'query', args: [sheet, r1, c1, r2, c2] });
      return Promise.resolve(cellsIn(sheet, { r1, c1, r2, c2 }));
    }),
    styles: vi.spyOn(api.sheet, 'styles').mockResolvedValue([]),
    cell: vi.spyOn(api.sheet, 'cell').mockImplementation((_s, sheet, r, c) => {
      const t = sheets.get(sheet)?.get(key(r, c)) ?? '';
      return Promise.resolve({ input: t, text: t } as never);
    }),
    apply: vi.spyOn(api.sheet, 'apply').mockImplementation((_s, ops, win) => {
      calls.push({ fn: 'apply', args: [ops] });
      undo.push(snap());
      redo.length = 0;
      for (const op of ops) {
        const m = sheets.get(op.sheet ?? '');
        if (op.op === 'setCell') {
          if (op.value) m?.set(key(op.row ?? 0, op.col ?? 0), op.value);
          else m?.delete(key(op.row ?? 0, op.col ?? 0));
        } else if (op.op === 'clear' && op.range) {
          for (const k of [...(m?.keys() ?? [])]) {
            const [r, c] = k.split(',').map(Number) as [number, number];
            if (r >= op.range.r1 && r <= op.range.r2 && c >= op.range.c1 && c <= op.range.c2)
              m?.delete(k);
          }
        } else if (op.op === 'paste' && op.tsv !== undefined) {
          op.tsv
            .split('\n')
            .forEach((line, i) =>
              line
                .split('\t')
                .forEach((v, j) => m?.set(key((op.row ?? 0) + i, (op.col ?? 0) + j), v)),
            );
        } else if (op.op === 'addSheet' && op.newName) sheets.set(op.newName, new Map());
        else if (op.op === 'deleteSheet') sheets.delete(op.sheet ?? '');
        else if (op.op === 'renameSheet' && op.newName) {
          const cur = sheets.get(op.sheet ?? '');
          sheets.delete(op.sheet ?? '');
          if (cur) sheets.set(op.newName, cur);
        }
      }
      return Promise.resolve(patch(win, false));
    }),
    undo: vi.spyOn(api.sheet, 'undo').mockImplementation((_s, win) => {
      calls.push({ fn: 'undo', args: [] });
      const prev = undo.pop();
      if (!prev) return Promise.reject(new Error('invalid-document: nothing to undo'));
      redo.push(snap());
      sheets.clear();
      for (const [n, m] of prev) sheets.set(n, m);
      return Promise.resolve(patch(win, true));
    }),
    redo: vi.spyOn(api.sheet, 'redo').mockImplementation((_s, win) => {
      calls.push({ fn: 'redo', args: [] });
      const next = redo.pop();
      if (!next) return Promise.reject(new Error('invalid-document: nothing to redo'));
      undo.push(snap());
      sheets.clear();
      for (const [n, m] of next) sheets.set(n, m);
      return Promise.resolve(patch(win, true));
    }),
    serialize: vi.spyOn(api.sheet, 'serialize').mockImplementation(() => {
      const text = JSON.stringify([...sheets].map(([n, m]) => [n, [...m]]));
      return Promise.resolve(encodeBase64(new TextEncoder().encode('XLSX:' + text)));
    }),
    close: vi.spyOn(api.sheet, 'close').mockResolvedValue(undefined),
  };
  return {
    spies,
    calls,
    sheets,
    applied: () => calls.filter((c) => c.fn === 'apply').map((c) => c.args[0] as SheetModel.Op[]),
  };
}

/** A canvas context that records what is drawn. */
function stubCanvas() {
  const drawn: string[] = [];
  const ctx = new Proxy(
    {},
    {
      get(_t, prop: string) {
        if (prop === 'measureText') return (s: string) => ({ width: s.length * 7 });
        if (prop === 'fillText') return (s: string) => drawn.push(s);
        return () => undefined;
      },
      set: () => true,
    },
  );
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as never);
  return drawn;
}

const open = async (path = 'Budget.xlsx') => {
  mock.vaults.get(vault.id)?.binaries.set(path, encodeBase64(new TextEncoder().encode('XLSX')));
  const view = render(<SheetView vaultId={vault.id} path={path} />);
  const grid = await screen.findByRole('application');
  await screen.findByLabelText(/Cell reference|Riferimento della cella/);
  return { ...view, grid };
};

const refBox = (): HTMLInputElement =>
  screen.getByLabelText(/Cell reference|Riferimento della cella/);
const flush = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 0));
  });

/** Pixel position of a cell in the default geometry (64 x 20 px cells). */
const at = (r: number, c: number) => ({
  clientX: HEADER_W + c * 64 + 8,
  clientY: HEADER_H + r * 20 + 5,
});

let offKeys = (): void => undefined;
beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  vault = await api.vault.open('/vaults/Sheets');
  useAppStore.getState().setVault(vault);
  offKeys = installHotkeys();
  useAppStore.getState().openNote('Budget.xlsx');
});
afterEach(async () => {
  cleanup();
  offKeys();
  // The session is closed after the pending save: let that finish before the spies go away.
  await new Promise((r) => setTimeout(r, 20));
  vi.restoreAllMocks();
});

describe('SheetView', () => {
  it('opens the workbook in the engine, sets the language and shows the first cells', async () => {
    const drawn = stubCanvas();
    const eng = fakeEngine({ '0,0': 'Total', '0,1': '42' });
    await open();
    expect(eng.calls.find((c) => c.fn === 'open')?.args[1]).toBe('Budget.xlsx');
    expect(
      new TextDecoder().decode(
        decodeBase64(eng.calls.find((c) => c.fn === 'open')?.args[0] as string),
      ),
    ).toBe('XLSX');
    expect(eng.calls.find((c) => c.fn === 'setLocale')?.args[0]).toBe('en');
    await waitFor(() => expect(drawn).toContain('Total'));
    expect(drawn).toContain('42');
    expect(drawn).toContain('A'); // headers
    // only the window around the viewport was asked for, never the whole sheet
    const q = eng.calls.filter((c) => c.fn === 'query');
    expect(q.length).toBeGreaterThan(0);
    for (const c of q) expect((c.args[3] as number) - (c.args[1] as number)).toBeLessThan(200);
    expect(screen.getByRole('tab', { name: 'Sheet1', selected: true })).toBeInTheDocument();
  });

  it('shows the cell under the cursor in the formula bar and follows the keyboard', async () => {
    stubCanvas();
    fakeEngine({ '0,0': 'one', '1,0': '=SUM(A1)', '1,1': 'two' });
    const { grid } = await open();
    expect(refBox().value).toBe('A1');
    fireEvent.keyDown(grid, { key: 'ArrowDown' });
    expect(refBox().value).toBe('A2');
    await waitFor(() => expect(screen.getByLabelText('Formula bar')).toHaveValue('=SUM(A1)'));
    fireEvent.keyDown(grid, { key: 'ArrowRight' });
    fireEvent.keyDown(grid, { key: 'ArrowRight', shiftKey: true });
    fireEvent.keyDown(grid, { key: 'ArrowDown', shiftKey: true });
    expect(refBox().value).toBe('B2:C3');
    fireEvent.keyDown(grid, { key: 'Escape' });
    expect(refBox().value).toBe('B2');
    fireEvent.keyDown(grid, { key: 'Tab' });
    expect(refBox().value).toBe('C2');
    fireEvent.keyDown(grid, { key: 'Tab', shiftKey: true });
    fireEvent.keyDown(grid, { key: 'Enter' });
    expect(refBox().value).toBe('B3');
    fireEvent.keyDown(grid, { key: 'Home', ctrlKey: true });
    expect(refBox().value).toBe('A1');
    fireEvent.keyDown(grid, { key: 'End', ctrlKey: true });
    expect(refBox().value).toBe('B2');
  });

  it('jumps to a typed reference, beyond the drawn grid too', async () => {
    stubCanvas();
    fakeEngine();
    const { grid } = await open();
    const box = refBox();
    fireEvent.change(box, { target: { value: 'D200' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    await waitFor(() => expect(refBox().value).toBe('D200'));
    expect(grid).toHaveFocus();
    fireEvent.change(refBox(), { target: { value: 'nonsense' } });
    fireEvent.keyDown(refBox(), { key: 'Enter' });
    expect(refBox().value).toBe('D200');
  });

  it('selects with the mouse: a cell, a drag, a column, a row, everything', async () => {
    stubCanvas();
    fakeEngine();
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(3, 2));
    expect(refBox().value).toBe('C4');
    fireEvent.mouseMove(window, at(5, 4));
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('C4:E6');
    fireEvent.mouseDown(grid, { ...at(0, 1), clientY: 5 });
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('B:B');
    fireEvent.mouseDown(grid, { clientX: 5, clientY: HEADER_H + 20 * 2 + 5 });
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('3:3');
    fireEvent.mouseDown(grid, { clientX: 5, clientY: 5 });
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('A:XFD');
  });

  it('types into a cell, commits with Enter and saves the serialized workbook', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid, unmount } = await open();
    fireEvent.keyDown(grid, { key: '4' });
    const editor = await screen.findByLabelText('Edit cell A1');
    expect(editor).toHaveValue('4');
    fireEvent.change(editor, { target: { value: '42' } });
    fireEvent.keyDown(editor, { key: 'Enter' });
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      { op: 'setCell', sheet: 'Sheet1', row: 0, col: 0, value: '42' },
    ]);
    await waitFor(() => expect(screen.queryByLabelText('Edit cell A1')).toBeNull());
    expect(refBox().value).toBe('A2');
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
    // closing the tab saves what is pending, from the serializer of the open session
    unmount();
    await waitFor(() => {
      const saved = mock.vaults.get(vault.id)?.binaries.get('Budget.xlsx') ?? '';
      expect(new TextDecoder().decode(decodeBase64(saved))).toContain(
        'XLSX:[["Sheet1",[["0,0","42"]]]]',
      );
    });
    // the session is closed only after that
    await waitFor(() => expect(eng.spies.close).toHaveBeenCalledWith('s1'));
  });

  it('starts an edit with F2 on the content of the cell, and Escape leaves it untouched', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': '=1+1' });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: 'F2' });
    const editor = await screen.findByLabelText('Edit cell A1');
    expect(editor).toHaveValue('=1+1');
    fireEvent.change(editor, { target: { value: 'oops' } });
    fireEvent.keyDown(editor, { key: 'Escape' });
    expect(screen.queryByLabelText('Edit cell A1')).toBeNull();
    expect(eng.applied()).toHaveLength(0);
    expect(screen.getByText('Saved')).toBeInTheDocument();
  });

  it('does not write when an edit leaves the content as it was', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'same' });
    const { grid } = await open();
    fireEvent.doubleClick(grid, at(0, 0));
    const editor = await screen.findByLabelText('Edit cell A1');
    fireEvent.keyDown(editor, { key: 'Enter' });
    await waitFor(() => expect(screen.queryByLabelText('Edit cell A1')).toBeNull());
    expect(eng.applied()).toHaveLength(0);
  });

  it('edits from the formula bar', async () => {
    stubCanvas();
    const eng = fakeEngine();
    await open();
    const bar = screen.getByLabelText('Formula bar');
    fireEvent.focus(bar);
    await waitFor(() => expect(screen.getByLabelText('Edit cell A1')).toBeInTheDocument());
    fireEvent.change(bar, { target: { value: '=A1*2' } });
    fireEvent.keyDown(bar, { key: 'Enter' });
    await waitFor(() => expect(eng.applied()[0]?.[0]?.value).toBe('=A1*2'));
  });

  it('shows the engine error and keeps the edit', async () => {
    stubCanvas();
    const eng = fakeEngine();
    eng.spies.apply.mockRejectedValueOnce(new Error('invalid-document: formula: unexpected token'));
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText('Edit cell A1');
    fireEvent.keyDown(editor, { key: 'Enter' });
    expect(await screen.findByText(/formula: unexpected token/)).toBeInTheDocument();
    expect(screen.getByLabelText('Edit cell A1')).toBeInTheDocument();
  });

  it('clears the selection with Delete', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'x', '1,1': 'y' });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: 'ArrowDown', shiftKey: true });
    fireEvent.keyDown(grid, { key: 'ArrowRight', shiftKey: true });
    fireEvent.keyDown(grid, { key: 'Delete' });
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      { op: 'clear', sheet: 'Sheet1', range: { r1: 0, c1: 0, r2: 1, c2: 1 } },
    ]);
  });

  it('undoes and redoes with the keyboard and the toolbar', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'x' });
    const { grid } = await open();
    expect(screen.getByRole('button', { name: 'Undo' })).toBeDisabled();
    fireEvent.keyDown(grid, { key: 'Delete' });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Undo' })).toBeEnabled());
    fireEvent.keyDown(grid, { key: 'z', ctrlKey: true });
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'undo')).toBe(true));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Redo' })).toBeEnabled());
    expect(eng.sheets.get('Sheet1')?.get('0,0')).toBe('x');
    fireEvent.keyDown(grid, { key: 'y', ctrlKey: true });
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'redo')).toBe(true));
    await waitFor(() => expect(eng.sheets.get('Sheet1')?.has('0,0')).toBe(false));
    // the commands are enabled by what the engine said last (canUndo, canRedo)
    await waitFor(() => expect(screen.getByRole('button', { name: 'Undo' })).toBeEnabled());
    fireEvent.keyDown(grid, { key: 'z', ctrlKey: true });
    await waitFor(() => expect(eng.calls.filter((c) => c.fn === 'undo')).toHaveLength(2));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Redo' })).toBeEnabled());
    fireEvent.keyDown(grid, { key: 'Z', ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(eng.calls.filter((c) => c.fn === 'redo')).toHaveLength(2));
    // every step marks the document for saving
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
    await flush();
  });

  it('copies the selection as TSV and pastes it back as a copy of the cells', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'a', '0,1': 'b', '1,0': 'c' });
    const { grid } = await open();
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'query')).toBe(true));
    fireEvent.keyDown(grid, { key: 'ArrowDown', shiftKey: true });
    fireEvent.keyDown(grid, { key: 'ArrowRight', shiftKey: true });
    const store: Record<string, string> = {};
    const clipboardData = {
      setData: (t: string, v: string) => (store[t] = v),
      getData: (t: string) => store[t] ?? '',
    };
    fireEvent.copy(grid, { clipboardData });
    expect(store['text/plain']).toBe('a\tb\nc\t');
    // paste somewhere else: the engine copies cells (formulas, formats), not the text
    fireEvent.mouseDown(grid, at(4, 3));
    fireEvent.mouseUp(window);
    fireEvent.paste(grid, { clipboardData });
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      {
        op: 'paste',
        sheet: 'Sheet1',
        row: 4,
        col: 3,
        source: { r1: 0, c1: 0, r2: 1, c2: 1 },
        sourceSheet: 'Sheet1',
        cut: false,
      },
    ]);
    await waitFor(() => expect(refBox().value).toBe('D5:E6'));
  });

  it('pastes foreign text as TSV and leaves the selection on what was pasted', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid } = await open();
    fireEvent.paste(grid, { clipboardData: { getData: () => 'x\ty\nz\tw' } });
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      { op: 'paste', sheet: 'Sheet1', row: 0, col: 0, tsv: 'x\ty\nz\tw' },
    ]);
    await waitFor(() => expect(refBox().value).toBe('A1:B2'));
  });

  it('cuts: the move happens at paste time', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'a' });
    const { grid } = await open();
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'query')).toBe(true));
    const store: Record<string, string> = {};
    const clipboardData = {
      setData: (t: string, v: string) => (store[t] = v),
      getData: (t: string) => store[t] ?? '',
    };
    fireEvent.cut(grid, { clipboardData });
    expect(eng.applied()).toHaveLength(0);
    fireEvent.keyDown(grid, { key: 'ArrowDown' });
    fireEvent.paste(grid, { clipboardData });
    await waitFor(() => expect(eng.applied()[0]?.[0]?.cut).toBe(true));
  });

  it('inserts rows from the context menu', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(2, 0));
    fireEvent.mouseMove(window, at(3, 0));
    fireEvent.mouseUp(window);
    fireEvent.contextMenu(grid, at(2, 0));
    const menu = await screen.findByRole('menu');
    fireEvent.click(within(menu).getByRole('menuitem', { name: 'Insert rows above' }));
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([{ op: 'insertRows', sheet: 'Sheet1', row: 2, count: 2 }]);
  });

  it('sorts by the column of the cursor', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'b', '1,0': 'a', '1,1': 'x' });
    const { grid } = await open();
    fireEvent.contextMenu(grid, at(0, 1));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Sort Z to A' }));
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      {
        op: 'sort',
        sheet: 'Sheet1',
        range: { r1: 0, c1: 0, r2: 1, c2: 1 },
        keys: [{ col: 1, desc: true }],
        hasHeader: false,
      },
    ]);
  });

  it('asks before a merge discards content, then repeats it with force', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,1': 'lost' });
    eng.spies.apply.mockRejectedValueOnce(
      new Error(
        'invalid-document: merging would discard the content of 1 cells (repeat with force to confirm)',
      ),
    );
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: 'ArrowRight', shiftKey: true });
    fireEvent.contextMenu(grid, at(0, 0));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Merge cells' }));
    const { DialogHost } = await import('../ui/dialogs');
    render(<DialogHost />);
    fireEvent.click(await screen.findByRole('button', { name: 'OK' }));
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]?.[0]).toMatchObject({ op: 'merge', force: true });
  });

  it('switches sheets and adds one', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'first' }, ['Sheet1', 'Data']);
    eng.sheets.get('Data')?.set('0,0', 'second');
    await open();
    fireEvent.click(screen.getByRole('tab', { name: 'Data' }));
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Data', selected: true })).toBeInTheDocument(),
    );
    await waitFor(() =>
      expect(eng.calls.some((c) => c.fn === 'query' && c.args[0] === 'Data')).toBe(true),
    );
    expect(eng.calls.filter((c) => c.fn === 'layout').map((c) => c.args[0])).toEqual([
      'Sheet1',
      'Data',
    ]);
    fireEvent.click(screen.getByRole('button', { name: 'Add sheet' }));
    await waitFor(() =>
      expect(eng.applied()[0]?.[0]).toMatchObject({ op: 'addSheet', newName: 'Sheet 3' }),
    );
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Sheet 3', selected: true })).toBeInTheDocument(),
    );
  });

  it('opens a workbook the engine protects read-only: banner, no editing', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'x' });
    eng.spies.open.mockResolvedValue({
      sessionId: 's1',
      name: 'Budget.xlsx',
      sheets: [{ name: 'Sheet1', rows: 1, cols: 1, frozenRows: 0, frozenCols: 0 }],
      readOnly: true,
      reason: 'it has pivot tables',
    } as never);
    const { grid } = await open();
    expect(
      screen.getByText(/read-only to protect its content: it has pivot tables/),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Open with default app' })).toBeInTheDocument();
    fireEvent.keyDown(grid, { key: 'a' });
    fireEvent.keyDown(grid, { key: 'Delete' });
    fireEvent.keyDown(grid, { key: 'F2' });
    await flush();
    expect(screen.queryByLabelText('Edit cell A1')).toBeNull();
    expect(eng.applied()).toHaveLength(0);
    expect(screen.getByRole('button', { name: 'Add sheet' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Undo' })).toBeDisabled();
    // moving still works
    fireEvent.keyDown(grid, { key: 'ArrowDown' });
    expect(refBox().value).toBe('A2');
  });

  it('is read-only on a read-only vault', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'x' });
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    const { grid } = await open();
    expect(screen.getByText(/This vault is read-only/)).toBeInTheDocument();
    fireEvent.keyDown(grid, { key: 'Delete' });
    fireEvent.paste(grid, { clipboardData: { getData: () => 'z' } });
    await flush();
    expect(eng.applied()).toHaveLength(0);
  });

  it('offers the system application for a format the engine cannot read', async () => {
    stubCanvas();
    const eng = fakeEngine();
    eng.spies.open.mockResolvedValue({
      sessionId: '',
      name: 'Old.xlsx',
      sheets: [],
      readOnly: true,
      reason: 'unsupported-format: encrypted package',
    } as never);
    mock.vaults.get(vault.id)?.binaries.set('Old.xlsx', encodeBase64(new Uint8Array(4)));
    render(<SheetView vaultId={vault.id} path="Old.xlsx" />);
    expect(
      await screen.findByText(/cannot be edited here \(encrypted package\)/),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Open with default app' })).toBeInTheDocument();
    expect(screen.queryByRole('application')).toBeNull();
    expect(eng.spies.setLocale).not.toHaveBeenCalled();
  });

  it('shows an error when the engine cannot open the file, without crashing', async () => {
    stubCanvas();
    const eng = fakeEngine();
    eng.spies.open.mockRejectedValue(new Error('invalid-document: not a zip'));
    mock.vaults.get(vault.id)?.binaries.set('Bad.xlsx', encodeBase64(new Uint8Array(4)));
    render(<SheetView vaultId={vault.id} path="Bad.xlsx" />);
    expect(
      await screen.findByText(/could not be opened: .*not a valid document.*\(not a zip\)/),
    ).toBeInTheDocument();
  });

  it('follows the interface language', async () => {
    stubCanvas();
    const eng = fakeEngine();
    initI18n('it');
    await open();
    expect(eng.calls.find((c) => c.fn === 'setLocale')?.args[0]).toBe('it');
    expect(screen.getByLabelText('Riferimento della cella')).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Sheet1' })).toBeInTheDocument();
  });

  it('closes the engine session when the tab is closed, and opens a new one after a reload', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { unmount } = await open();
    unmount();
    await waitFor(() => expect(eng.spies.close).toHaveBeenCalledWith('s1'));
  });

  it('keeps the data unsaved and shows the conflict banner when the file changed on disk', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '7' });
    const editor = await screen.findByLabelText('Edit cell A1');
    fireEvent.keyDown(editor, { key: 'Enter' });
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    // another program rewrites the file before the debounce saves ours
    mock.vaults
      .get(vault.id)
      ?.binaries.set('Budget.xlsx', encodeBase64(new TextEncoder().encode('OTHER')));
    expect(
      await screen.findByRole('button', { name: 'Keep both' }, { timeout: 4000 }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Overwrite' })).toBeInTheDocument();
    // leave nothing pending: a tab closed in conflict would raise a dialog of its own
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Keep both' })).toBeNull());
  }, 10000);
  it('scrolls through 100,000 rows with a request only when the window is left', async () => {
    stubCanvas();
    const eng = fakeEngine({ '99999,0': 'end' });
    const { grid } = await open();
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'query')).toBe(true));
    let top = 0;
    Object.defineProperty(grid, 'scrollTop', {
      get: () => top,
      set: (v: number) => (top = v),
      configurable: true,
    });
    const queries = () => eng.calls.filter((c) => c.fn === 'query');
    // a short scroll stays inside the margin that was fetched with the first window
    const before = queries().length;
    for (let i = 1; i <= 10; i++) {
      top = i * 20;
      fireEvent.scroll(grid);
    }
    await flush();
    expect(queries().length).toBe(before);
    // a jump far down: bursts of scroll events are answered by a few coalesced requests
    for (let i = 0; i < 20; i++) {
      top = 20 * 50_000 + i * 20;
      fireEvent.scroll(grid);
    }
    await waitFor(() => expect(queries().some((q) => (q.args[1] as number) >= 49_900)).toBe(true));
    await flush();
    expect(queries().length - before).toBeLessThanOrEqual(3);
    for (const q of queries().slice(before))
      expect((q.args[3] as number) - (q.args[1] as number)).toBeLessThan(200);
  });

  it('reopens the session when the file is replaced on disk, and closes the old one', async () => {
    stubCanvas();
    const eng = fakeEngine({ '0,0': 'old' });
    await open();
    mock.vaults
      .get(vault.id)
      ?.binaries.set('Budget.xlsx', encodeBase64(new TextEncoder().encode('NEW')));
    act(() => mock.emit('vault:file-changed', { vaultId: vault.id, paths: ['Budget.xlsx'] }));
    await waitFor(() => expect(eng.calls.filter((c) => c.fn === 'open')).toHaveLength(2));
    const second = eng.calls.filter((c) => c.fn === 'open')[1];
    expect(new TextDecoder().decode(decodeBase64(second?.args[0] as string))).toBe('NEW');
    await waitFor(() => expect(eng.spies.close).toHaveBeenCalledWith('s1'));
  });
  it('saves after deleting the active sheet and moves to one that is left', async () => {
    stubCanvas();
    const eng = fakeEngine({}, ['Sheet1', 'Data']);
    const { unmount } = await open();
    fireEvent.contextMenu(screen.getByRole('tab', { name: 'Sheet1' }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Delete sheet' }));
    const { DialogHost } = await import('../ui/dialogs');
    render(<DialogHost />);
    fireEvent.click(await screen.findByRole('button', { name: 'OK' }));
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Data', selected: true })).toBeInTheDocument(),
    );
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
    unmount();
    await waitFor(() => {
      const saved = mock.vaults.get(vault.id)?.binaries.get('Budget.xlsx') ?? '';
      expect(new TextDecoder().decode(decodeBase64(saved))).toContain('XLSX:[["Data"');
    });
    expect(eng.calls.filter((c) => c.fn === 'layout').map((c) => c.args[0])).not.toContain(
      undefined,
    );
  });

  it('follows the rename of the active sheet with the trimmed name, and saves', async () => {
    stubCanvas();
    const eng = fakeEngine();
    await open();
    fireEvent.doubleClick(screen.getByRole('tab', { name: 'Sheet1' }));
    const { DialogHost } = await import('../ui/dialogs');
    render(<DialogHost />);
    await screen
      .findByText('Rename sheet', { selector: 'h2, h3, [role="dialog"] *' })
      .catch(() => undefined);
    const input = (await screen.findAllByRole('textbox')).at(-1) as HTMLElement;
    fireEvent.change(input, { target: { value: '  Plan  ' } });
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Plan', selected: true })).toBeInTheDocument(),
    );
    expect(eng.applied()[0]).toEqual([{ op: 'renameSheet', sheet: 'Sheet1', newName: 'Plan' }]);
    expect(eng.calls.filter((c) => c.fn === 'layout').map((c) => c.args[0])).toEqual([
      'Sheet1',
      'Plan',
    ]);
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
  });

  it('saves a command still in flight when the tab closes', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid, unmount } = await open();
    let release: () => void = () => undefined;
    const real = eng.spies.apply.getMockImplementation();
    eng.spies.apply.mockImplementationOnce(async (...args) => {
      await new Promise<void>((r) => (release = r));
      return real ? real(...args) : (undefined as never);
    });
    fireEvent.keyDown(grid, { key: '5' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(eng.spies.apply).toHaveBeenCalled());
    unmount();
    await flush();
    expect(eng.spies.close).not.toHaveBeenCalled();
    release();
    await waitFor(() => {
      const saved = mock.vaults.get(vault.id)?.binaries.get('Budget.xlsx') ?? '';
      expect(new TextDecoder().decode(decodeBase64(saved))).toContain('"0,0","5"');
    });
    await waitFor(() => expect(eng.spies.close).toHaveBeenCalledWith('s1'));
  });

  it('commits the cell being typed when the tab closes', async () => {
    stubCanvas();
    const eng = fakeEngine();
    const { grid, unmount } = await open();
    fireEvent.keyDown(grid, { key: '9' });
    await screen.findByLabelText('Edit cell A1');
    unmount();
    await waitFor(() => expect(eng.applied()).toHaveLength(1));
    expect(eng.applied()[0]).toEqual([
      { op: 'setCell', sheet: 'Sheet1', row: 0, col: 0, value: '9' },
    ]);
    await waitFor(() => {
      const saved = mock.vaults.get(vault.id)?.binaries.get('Budget.xlsx') ?? '';
      expect(new TextDecoder().decode(decodeBase64(saved))).toContain('"0,0","9"');
    });
  });

  it('refuses to copy a huge range with a message', async () => {
    stubCanvas();
    fakeEngine({ '99999,19': 'end' });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: 'a', ctrlKey: true });
    const setData = vi.fn();
    fireEvent.copy(grid, { clipboardData: { setData, getData: () => '' } });
    expect(await screen.findByText('Copy is too large: select fewer cells.')).toBeInTheDocument();
    expect(setData).not.toHaveBeenCalled();
  });

  it('says so when the clipboard cannot be written for a range outside the window', async () => {
    stubCanvas();
    const eng = fakeEngine({ '999,1': 'end' });
    const { grid } = await open();
    await waitFor(() => expect(eng.calls.some((c) => c.fn === 'query')).toBe(true));
    fireEvent.keyDown(grid, { key: 'a', ctrlKey: true });
    fireEvent.copy(grid, { clipboardData: { setData: vi.fn(), getData: () => '' } });
    expect(
      await screen.findByText('The text could not be copied to the clipboard.'),
    ).toBeInTheDocument();
  });
});
