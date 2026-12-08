// The formatting, layout and data tools of the sheet view (ADR-0080) against a small stand-in for the
// engine: what the toolbar, the dialogs, the headers, the filter, the find bar and the tabs send to it,
// and what they show of what it answers.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, linkInfo, type SheetModel, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { DialogHost, dialog } from '../ui/dialogs';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { encodeBase64 } from '../util/base64';
import { resetFunctions } from './functions';
import { HEADER_H, HEADER_W } from './model';
import { SheetView } from './SheetView';

type Op = SheetModel.Op;
type Style = SheetModel.StyleDTO;

let mock: WailsMock;
let vault: VaultInfo;

interface Fake {
  cells: Map<string, { t: string; s?: number; f?: boolean; k?: string }>;
  styles: Style[];
  layout: Record<string, unknown>;
  sheets: Record<string, unknown>[];
  ops: Op[][];
  count?: number;
  skipped?: number;
}

const key = (r: number, c: number): string => r + ',' + c;

function engine(init: Partial<Fake> = {}) {
  const st: Fake = {
    cells: new Map(),
    styles: [{}],
    layout: { defaultColWidth: 8.43, defaultRowHeight: 15, frozenRows: 0, frozenCols: 0 },
    sheets: [{ name: 'Sheet1', rows: 10, cols: 5, frozenRows: 0, frozenCols: 0 }],
    ops: [],
    ...init,
  };
  const cellsIn = (w: { r1: number; c1: number; r2: number; c2: number }) => {
    const out: SheetModel.RenderCell[] = [];
    for (const [k, v] of st.cells) {
      const [r, c] = k.split(',').map(Number) as [number, number];
      if (r >= w.r1 && r <= w.r2 && c >= w.c1 && c <= w.c2) out.push({ r, c, ...v });
    }
    return out;
  };
  const spies = {
    open: vi
      .spyOn(api.sheet, 'open')
      .mockImplementation((_d, name) =>
        Promise.resolve({ sessionId: 's1', name, sheets: st.sheets, readOnly: false } as never),
      ),
    setLocale: vi.spyOn(api.sheet, 'setLocale').mockResolvedValue(undefined),
    layout: vi
      .spyOn(api.sheet, 'layout')
      .mockImplementation(() => Promise.resolve(st.layout as never)),
    query: vi
      .spyOn(api.sheet, 'query')
      .mockImplementation((_s, _sh, r1, c1, r2, c2) =>
        Promise.resolve(cellsIn({ r1, c1, r2, c2 })),
      ),
    styles: vi
      .spyOn(api.sheet, 'styles')
      .mockImplementation((_s, from) => Promise.resolve(st.styles.slice(from) as never)),
    cell: vi.spyOn(api.sheet, 'cell').mockImplementation((_s, _sh, r, c) => {
      const v = st.cells.get(key(r, c));
      return Promise.resolve({ input: v?.t ?? '', text: v?.t ?? '' } as never);
    }),
    apply: vi.spyOn(api.sheet, 'apply').mockImplementation((_s, ops, win) => {
      st.ops.push(ops);
      return Promise.resolve({
        cells: win ? cellsIn(win) : [],
        reload: true,
        sheets: st.sheets,
        recalculated: 0,
        micros: 1,
        canUndo: true,
        canRedo: false,
        dirty: true,
        ...(st.count !== undefined ? { count: st.count } : {}),
        ...(st.skipped !== undefined ? { skipped: st.skipped } : {}),
      } as never);
    }),
    find: vi.spyOn(api.sheet, 'find').mockResolvedValue([]),
    filterValues: vi.spyOn(api.sheet, 'filterValues').mockResolvedValue({ values: [] }),
    functions: vi.spyOn(api.sheet, 'functions').mockResolvedValue([]),
    serialize: vi.spyOn(api.sheet, 'serialize').mockResolvedValue(encodeBase64(new Uint8Array(4))),
    close: vi.spyOn(api.sheet, 'close').mockResolvedValue(undefined),
  };
  return { st, spies, applied: () => st.ops };
}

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

const open = async () => {
  mock.vaults.get(vault.id)?.binaries.set('Budget.xlsx', encodeBase64(new Uint8Array(4)));
  const view = render(
    <>
      <SheetView vaultId={vault.id} path="Budget.xlsx" />
      <DialogHost />
    </>,
  );
  const grid = await screen.findByRole('application');
  await screen.findByLabelText('Cell reference');
  return { ...view, grid };
};

const refBox = (): HTMLInputElement => screen.getByLabelText('Cell reference');
const flush = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 0));
  });
/** The position of a cell in the default geometry (64 x 20 px cells). */
const at = (r: number, c: number) => ({
  clientX: HEADER_W + c * 64 + 8,
  clientY: HEADER_H + r * 20 + 5,
});
const select = (grid: HTMLElement, r: number, c: number) => {
  fireEvent.mouseDown(grid, at(r, c));
  fireEvent.mouseUp(window);
};
const range = (r1: number, c1: number, r2: number, c2: number) => ({ r1, c1, r2, c2 });
const lastOps = (e: ReturnType<typeof engine>): Op[] => e.st.ops[e.st.ops.length - 1] ?? [];

/** Runs a command of the registry by its title (the dialogs have no button in the bar). */
async function runTitled(title: string): Promise<void> {
  const { runCommand, commands, commandTitle } = await import('../commands/registry');
  const c = commands.find((x) => commandTitle(x.id) === title);
  if (!c) throw new Error('no command titled ' + title);
  await act(async () => {
    await runCommand(c.id);
  });
}

let offKeys = (): void => undefined;
beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  resetFunctions();
  vault = await api.vault.open('/vaults/Sheets');
  useAppStore.getState().setVault(vault);
  offKeys = installHotkeys();
  useAppStore.getState().openNote('Budget.xlsx');
});
afterEach(async () => {
  cleanup();
  offKeys();
  await new Promise((r) => setTimeout(r, 20));
  vi.restoreAllMocks();
});

describe('the format bar', () => {
  it('sends setStyle for the selection and shows the style of the active cell', async () => {
    stubCanvas();
    const e = engine({
      styles: [{}, { bold: true, fontName: 'Arial', fontSize: 14 }],
      cells: new Map([[key(1, 1), { t: 'x', s: 1 }]]),
    });
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(1, 1));
    fireEvent.mouseMove(window, at(2, 2));
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('B2:C3');
    // the style of B2 (the active cell) is what the bar shows
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true'),
    );
    expect(screen.getByLabelText('Font')).toHaveValue('Arial');
    expect(screen.getByLabelText('Font size')).toHaveValue('14');
    expect(screen.getByRole('button', { name: 'Italic' })).toHaveAttribute('aria-pressed', 'false');
    // pressing it again takes the bold away from the whole selection
    fireEvent.click(screen.getByRole('button', { name: 'Bold' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      { op: 'setStyle', sheet: 'Sheet1', range: range(1, 1, 2, 2), style: { Bold: false } },
    ]);
    fireEvent.click(screen.getByRole('button', { name: 'Italic' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(lastOps(e)[0]?.style).toEqual({ Italic: true });
  });

  it('sends the font, the size, the colours and the alignment', async () => {
    stubCanvas();
    const e = engine();
    await open();
    fireEvent.change(screen.getByLabelText('Font'), { target: { value: 'Verdana' } });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    fireEvent.change(screen.getByLabelText('Font size'), { target: { value: '18' } });
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    const color = screen.getByLabelText<HTMLInputElement>('Text color');
    color.value = '#ff0000';
    fireEvent(color, new Event('change', { bubbles: true }));
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    const fill = screen.getByLabelText<HTMLInputElement>('Fill color');
    fill.value = '#00ff00';
    fireEvent(fill, new Event('change', { bubbles: true }));
    await waitFor(() => expect(e.applied()).toHaveLength(4));
    fireEvent.click(screen.getByRole('button', { name: 'Center' }));
    await waitFor(() => expect(e.applied()).toHaveLength(5));
    fireEvent.change(screen.getByLabelText('Vertical alignment'), { target: { value: 'top' } });
    await waitFor(() => expect(e.applied()).toHaveLength(6));
    expect(e.applied().map((o) => o[0]?.style)).toEqual([
      { FontName: 'Verdana' },
      { FontSize: 18 },
      { FontColor: '#ff0000' },
      { Fill: '#00ff00' },
      { HAlign: 'center' },
      { VAlign: 'top' },
    ]);
  });

  it('wraps the text and then fits the rows, indents, and merges and centers in one step', async () => {
    stubCanvas();
    const e = engine({ cells: new Map([[key(0, 0), { t: 'a long text' }]]) });
    const { grid } = await open();
    fireEvent.click(screen.getByRole('button', { name: 'Wrap text' }));
    await waitFor(() => expect(e.applied().length).toBeGreaterThanOrEqual(1));
    expect(e.applied()[0]?.[0]?.style).toEqual({ Wrap: true });
    // the rows were fitted to the wrapped text (a resize of the row, size 0 resets it)
    await waitFor(() =>
      expect(e.applied().some((o) => o[0]?.op === 'resize' && o[0].axis === 'row')).toBe(true),
    );
    const before = e.applied().length;
    fireEvent.click(screen.getByRole('button', { name: 'Increase indent' }));
    await waitFor(() => expect(e.applied()).toHaveLength(before + 1));
    expect(lastOps(e)[0]?.style).toEqual({ Indent: 1, HAlign: 'left' });
    // merge and center: the merge and the alignment of the merged cell, one batch
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(0, 2));
    fireEvent.mouseUp(window);
    fireEvent.click(screen.getByRole('button', { name: 'Merge and center' }));
    await waitFor(() => expect(e.applied()).toHaveLength(before + 2));
    expect(lastOps(e)).toEqual([
      { op: 'merge', sheet: 'Sheet1', range: range(0, 0, 0, 2) },
      { op: 'setStyle', sheet: 'Sheet1', range: range(0, 0, 0, 2), style: { HAlign: 'center' } },
    ]);
  });

  it('draws a border preset with its style and colour', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(1, 1));
    fireEvent.mouseMove(window, at(3, 2));
    fireEvent.mouseUp(window);
    fireEvent.click(screen.getByRole('button', { name: 'Borders' }));
    const panel = screen.getByRole('group', { name: 'Borders' });
    fireEvent.change(within(panel).getByLabelText('Line style'), { target: { value: 'thick' } });
    fireEvent.click(within(panel).getByRole('button', { name: 'Outside borders' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    const edges = lastOps(e).map(
      (o) => (o.style as unknown as { Border: { Edges: string[]; Style: string } }).Border,
    );
    expect(edges.map((b) => b.Edges[0])).toEqual(['top', 'bottom', 'left', 'right']);
    expect(edges.every((b) => b.Style === 'thick')).toBe(true);
    // the panel closed itself
    expect(screen.queryByRole('group', { name: 'Borders' })).toBeNull();
  });

  it('sets a number format from the selector, the decimals and the hotkeys', async () => {
    stubCanvas();
    const e = engine({
      styles: [{}, { numFmt: '0.00' }],
      cells: new Map([[key(0, 0), { t: '1.00', s: 1 }]]),
    });
    const { grid } = await open();
    await waitFor(() => expect(screen.getByLabelText('Number format')).toHaveValue('number'));
    fireEvent.change(screen.getByLabelText('Number format'), { target: { value: 'percent' } });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)[0]?.style).toEqual({ NumFmt: '0.00%' });
    fireEvent.click(screen.getByRole('button', { name: 'Increase decimals' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(lastOps(e)[0]?.style).toEqual({ NumFmt: '0.000' });
    fireEvent.click(screen.getByRole('button', { name: 'Decrease decimals' }));
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(lastOps(e)[0]?.style).toEqual({ NumFmt: '0.0' });
    // Ctrl+Shift+4 (currency) is a command of the registry, Ctrl+Shift+~ (general) the grid's own key
    grid.focus();
    fireEvent.keyDown(grid, { key: '$', code: 'Digit4', ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(e.applied()).toHaveLength(4));
    expect(lastOps(e)[0]?.style).toEqual({ NumFmt: '"$"#,##0.00' });
    fireEvent.keyDown(grid, { key: '~', code: 'Backquote', ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(e.applied()).toHaveLength(5));
    expect(lastOps(e)[0]?.style).toEqual({ NumFmt: 'General' });
  });

  it('takes Ctrl+B, Ctrl+I and Ctrl+U for the grid', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'b', code: 'KeyB', ctrlKey: true });
    fireEvent.keyDown(grid, { key: 'i', code: 'KeyI', ctrlKey: true });
    fireEvent.keyDown(grid, { key: 'u', code: 'KeyU', ctrlKey: true });
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(e.applied().map((o) => o[0]?.style)).toEqual([
      { Bold: true },
      { Italic: true },
      { Underline: true },
    ]);
  });

  it('opens Format Cells with Ctrl+1 and sends only what changed, with a border, in one step', async () => {
    stubCanvas();
    const e = engine({
      styles: [{}, { fontSize: 12, numFmt: '0.00' }],
      cells: new Map([[key(0, 0), { t: '1', s: 1 }]]),
    });
    const { grid } = await open();
    await waitFor(() => expect(screen.getByLabelText('Number format')).toHaveValue('number'));
    grid.focus();
    fireEvent.keyDown(grid, { key: '1', code: 'Digit1', ctrlKey: true });
    const dlg = await screen.findByTestId('sheet-format-dialog');
    // the category follows the code, and the decimals edit the code
    expect(within(dlg).getByLabelText('Category')).toHaveValue('number');
    fireEvent.change(within(dlg).getByLabelText('Decimal places'), { target: { value: '3' } });
    expect(within(dlg).getByLabelText('Format code')).toHaveValue('0.000');
    fireEvent.click(within(dlg).getByRole('tab', { name: 'Alignment' }));
    fireEvent.change(within(dlg).getByLabelText('Horizontal'), { target: { value: 'right' } });
    fireEvent.click(within(dlg).getByRole('tab', { name: 'Font' }));
    fireEvent.click(within(dlg).getByLabelText('Bold'));
    fireEvent.click(within(dlg).getByRole('tab', { name: 'Border' }));
    fireEvent.click(within(dlg).getByRole('radio', { name: 'All borders' }));
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    const ops = lastOps(e);
    expect(ops).toHaveLength(2);
    // the font size and the other fields it did not touch are not in the patch
    expect(ops[0]?.style).toEqual({ NumFmt: '0.000', HAlign: 'right', Bold: true });
    expect((ops[1]?.style as unknown as { Border: { Edges: string[] } }).Border.Edges).toEqual([
      'all',
    ]);
    expect(screen.queryByTestId('sheet-format-dialog')).toBeNull();
  });

  it('keeps the format commands out of a read-only vault', async () => {
    stubCanvas();
    const e = engine();
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    const { grid } = await open();
    expect(screen.getByRole('button', { name: 'Bold' })).toBeDisabled();
    expect(screen.getByLabelText('Font')).toBeDisabled();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'b', code: 'KeyB', ctrlKey: true });
    await flush();
    expect(e.applied()).toHaveLength(0);
    // the zoom is the view, not the document: it still works
    expect(screen.getByLabelText('Zoom')).not.toBeDisabled();
  });
});

describe('the sizes of rows and columns', () => {
  // the edge between column A and B is at HEADER_W + 64; the one under row 1 at HEADER_H + 20
  const colEdge = { clientX: HEADER_W + 64, clientY: 5 };
  const rowEdge = { clientX: 5, clientY: HEADER_H + 20 };

  it('resizes a column by dragging the edge of its header', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    fireEvent.mouseMove(grid, colEdge);
    expect(grid.dataset.cursor).toBe('col');
    fireEvent.mouseDown(grid, colEdge);
    fireEvent.mouseMove(window, { clientX: HEADER_W + 64 + 36, clientY: 5 });
    expect(document.querySelector('.sheet-guide.col')).not.toBeNull();
    fireEvent.mouseUp(window, { clientX: HEADER_W + 64 + 36, clientY: 5 });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    // 64 + 36 = 100 px = (100 - 5) / 7 characters
    expect(lastOps(e)).toEqual([
      { op: 'resize', sheet: 'Sheet1', axis: 'col', index: 0, count: 1, size: 13.57 },
    ]);
    expect(document.querySelector('.sheet-guide')).toBeNull();
    // the drag did not select the column
    expect(refBox().value).toBe('A1');
  });

  it('resizes every selected column when the edge is one of them, and a row in points', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    fireEvent.mouseDown(grid, { clientX: HEADER_W + 8, clientY: 5 });
    fireEvent.mouseMove(window, { clientX: HEADER_W + 64 + 8, clientY: 5 });
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('A:B');
    fireEvent.mouseDown(grid, { clientX: HEADER_W + 128, clientY: 5 });
    fireEvent.mouseUp(window, { clientX: HEADER_W + 128 + 20, clientY: 5 });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)[0]).toMatchObject({ axis: 'col', index: 0, count: 2 });
    fireEvent.mouseDown(grid, rowEdge);
    fireEvent.mouseUp(window, { clientX: 5, clientY: HEADER_H + 20 + 20 });
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    // 40 px = 30 points
    expect(lastOps(e)).toEqual([
      { op: 'resize', sheet: 'Sheet1', axis: 'row', index: 0, count: 1, size: 30 },
    ]);
  });

  it('fits a column to its text with a double click on the edge', async () => {
    stubCanvas();
    const e = engine({
      cells: new Map([
        [key(0, 0), { t: 'abcdefghij' }],
        [key(1, 0), { t: 'abc' }],
      ]),
    });
    const { grid } = await open();
    fireEvent.doubleClick(grid, colEdge);
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    const op = lastOps(e)[0] as Op;
    expect(op).toMatchObject({ op: 'resize', axis: 'col', index: 0 });
    // the canvas measures 7 px a character: 70 + 8 px of padding
    expect(op.size).toBeGreaterThan(10);
    expect(op.size).toBeLessThan(11);
    // it did not start an edit of the cell
    expect(screen.queryByLabelText('Edit cell A1')).toBeNull();
  });

  it('hides and shows rows and columns from the menu of the headers', async () => {
    stubCanvas();
    const e = engine({
      layout: {
        defaultColWidth: 8.43,
        defaultRowHeight: 15,
        frozenRows: 0,
        frozenCols: 0,
        rows: [{ i: 1, size: 15, hidden: true }],
      },
    });
    const { grid } = await open();
    await flush();
    // the row 1 header: hide
    fireEvent.mouseDown(grid, { clientX: 5, clientY: HEADER_H + 5 });
    fireEvent.mouseUp(window);
    fireEvent.contextMenu(grid, { clientX: 5, clientY: HEADER_H + 5 });
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Hide rows' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([{ op: 'hide', sheet: 'Sheet1', axis: 'row', index: 0, count: 1 }]);
    // the hidden row 2 is right beside the selection of the row 1: it can be shown
    fireEvent.contextMenu(grid, { clientX: 5, clientY: HEADER_H + 5 });
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Show hidden rows' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(lastOps(e)).toEqual([
      { op: 'unhide', sheet: 'Sheet1', axis: 'row', index: 0, count: 2 },
    ]);
  });
});

describe('the auto filter', () => {
  const filterLayout = (columns: Record<string, unknown>[] = []) => ({
    defaultColWidth: 8.43,
    defaultRowHeight: 15,
    frozenRows: 0,
    frozenCols: 0,
    filter: { range: range(0, 0, 9, 2), columns },
  });
  // the button of the first column: at the right edge of the cell A1
  const button = { clientX: HEADER_W + 64 - 9, clientY: HEADER_H + 20 - 9 };

  it('turns the filter on over the selection and off again', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    select(grid, 0, 0);
    fireEvent.click(screen.getByRole('button', { name: /^Filter/ }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([{ op: 'filter', sheet: 'Sheet1', range: range(0, 0, 0, 0) }]);
    // with the filter in the layout the same command removes it
    e.st.layout = filterLayout();
    fireEvent.click(screen.getByRole('button', { name: /^Filter/ }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    // (the bar learns of the filter from the layout it is given after each command)
    fireEvent.mouseDown(grid, at(3, 3));
    fireEvent.mouseUp(window);
    grid.focus();
    fireEvent.keyDown(grid, { key: 'L', code: 'KeyL', ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(lastOps(e)).toEqual([{ op: 'clearFilter', sheet: 'Sheet1', mode: 'remove' }]);
  });

  it('opens the list of a column, searches it and sends the checked values', async () => {
    stubCanvas();
    const e = engine({ layout: filterLayout() });
    e.spies.filterValues.mockResolvedValue({
      values: [
        { text: 'Milan', count: 2, checked: true },
        { text: 'Rome', count: 1, checked: true },
        { text: '', count: 3, blank: true, checked: true },
      ],
    });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, button);
    const menu = await screen.findByTestId('sheet-filter-menu');
    await within(menu).findByText('Milan');
    expect(e.spies.filterValues).toHaveBeenCalledWith('s1', 'Sheet1', 0);
    expect(within(menu).getByText('(Blanks)')).toBeInTheDocument();
    // search narrows the list
    fireEvent.change(within(menu).getByLabelText('Search'), { target: { value: 'ro' } });
    expect(within(menu).queryByText('Milan')).toBeNull();
    fireEvent.change(within(menu).getByLabelText('Search'), { target: { value: '' } });
    fireEvent.click(within(menu).getByRole('checkbox', { name: /Milan/ }));
    fireEvent.click(within(menu).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'filter',
        sheet: 'Sheet1',
        criteria: [{ col: 0, values: ['Rome'], blank: true }],
      },
    ]);
    await waitFor(() => expect(screen.queryByTestId('sheet-filter-menu')).toBeNull());
  });

  it('filters by condition, with two conditions joined by and', async () => {
    stubCanvas();
    const e = engine({ layout: filterLayout() });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, button);
    const menu = await screen.findByTestId('sheet-filter-menu');
    fireEvent.click(within(menu).getByRole('button', { name: 'Filter by condition…' }));
    const dlg = await screen.findByTestId('sheet-conditions-dialog');
    fireEvent.change(within(dlg).getByLabelText('Condition 1'), {
      target: { value: 'greaterOrEqual' },
    });
    fireEvent.change(within(dlg).getByLabelText('Value of condition 1'), {
      target: { value: '5' },
    });
    fireEvent.change(within(dlg).getByLabelText('Condition 2'), { target: { value: 'less' } });
    fireEvent.change(within(dlg).getByLabelText('Value of condition 2'), {
      target: { value: '9' },
    });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'filter',
        sheet: 'Sheet1',
        criteria: [
          {
            col: 0,
            conds: [
              { op: 'greaterOrEqual', val: '5' },
              { op: 'less', val: '9' },
            ],
            and: true,
          },
        ],
      },
    ]);
  });

  it('sorts the range of the filter by the column, and clears one column', async () => {
    stubCanvas();
    const e = engine({ layout: filterLayout([{ col: 0, values: ['Rome'], active: true }]) });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, button);
    let menu = await screen.findByTestId('sheet-filter-menu');
    fireEvent.click(within(menu).getByRole('button', { name: 'Sort Z to A' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'sort',
        sheet: 'Sheet1',
        range: range(0, 0, 9, 2),
        hasHeader: true,
        keys: [{ col: 0, desc: true }],
      },
    ]);
    await waitFor(() => expect(screen.queryByTestId('sheet-filter-menu')).toBeNull());
    fireEvent.mouseDown(grid, button);
    menu = await screen.findByTestId('sheet-filter-menu');
    fireEvent.click(within(menu).getByRole('button', { name: 'Clear the filter of this column' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(lastOps(e)).toEqual([{ op: 'clearFilter', sheet: 'Sheet1', cols: [0] }]);
  });

  it('shows a criterion it cannot evaluate as such and does not offer to edit it', async () => {
    stubCanvas();
    const e = engine({ layout: filterLayout([{ col: 0, unsupported: true, active: true }]) });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, button);
    const menu = await screen.findByTestId('sheet-filter-menu');
    expect(within(menu).getByText(/cannot show or change/)).toBeInTheDocument();
    expect(within(menu).queryByLabelText('Search')).toBeNull();
    expect(within(menu).queryByRole('button', { name: 'Filter by condition…' })).toBeNull();
    expect(within(menu).queryByRole('button', { name: 'OK' })).toBeNull();
    expect(e.spies.filterValues).not.toHaveBeenCalled();
    expect(
      within(menu).getByRole('button', { name: 'Clear the filter of this column' }),
    ).toBeEnabled();
  });

  it('opens the list with Alt+Down on the header of a column, and closes it with Escape', async () => {
    stubCanvas();
    engine({ layout: filterLayout() });
    const { grid } = await open();
    await flush();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'ArrowDown', altKey: true });
    const menu = await screen.findByTestId('sheet-filter-menu');
    fireEvent.keyDown(menu, { key: 'Escape' });
    expect(screen.queryByTestId('sheet-filter-menu')).toBeNull();
  });
});

describe('sort and duplicates', () => {
  it('sorts on several keys from the dialog', async () => {
    stubCanvas();
    const e = engine({
      cells: new Map([
        [key(0, 0), { t: 'City' }],
        [key(0, 1), { t: 'Qty' }],
        [key(1, 0), { t: 'Rome' }],
      ]),
      layout: { defaultColWidth: 8.43, defaultRowHeight: 15, frozenRows: 1, frozenCols: 0 },
      sheets: [{ name: 'Sheet1', rows: 4, cols: 2, frozenRows: 1, frozenCols: 0 }],
    });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(3, 1));
    fireEvent.mouseUp(window);
    await runTitled('Sort…');
    const dlg = await screen.findByTestId('sheet-sort-dialog');
    // the frozen first row is taken for the header, and names the keys
    expect(within(dlg).getByLabelText('The first row is a header')).toBeChecked();
    expect(within(dlg).getAllByRole('option', { name: 'City' }).length).toBeGreaterThan(0);
    fireEvent.click(within(dlg).getByRole('button', { name: 'Add a key' }));
    fireEvent.change(within(dlg).getByLabelText('Order of key 2'), { target: { value: 'desc' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'sort',
        sheet: 'Sheet1',
        range: range(0, 0, 3, 1),
        hasHeader: true,
        keys: [
          { col: 0, desc: false },
          { col: 1, desc: true },
        ],
      },
    ]);
  });

  it('removes duplicates by the chosen columns and tells how many rows went', async () => {
    stubCanvas();
    const alert = vi.spyOn(dialog, 'alert').mockResolvedValue(undefined);
    const e = engine({
      count: 2,
      sheets: [{ name: 'Sheet1', rows: 5, cols: 3, frozenRows: 0, frozenCols: 0 }],
    });
    await open();
    await runTitled('Remove duplicates…');
    const dlg = await screen.findByTestId('sheet-duplicates-dialog');
    fireEvent.click(within(dlg).getByRole('checkbox', { name: 'Column C' }));
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'removeDuplicates',
        sheet: 'Sheet1',
        range: range(0, 0, 4, 2),
        hasHeader: false,
        cols: [0, 1],
      },
    ]);
    await waitFor(() => expect(alert).toHaveBeenCalled());
    expect(alert.mock.calls[0]?.[1]).toBe('2 duplicate rows were removed.');
  });
});

describe('find and replace', () => {
  it('opens with Ctrl+F, counts the matches, walks them and selects the cell', async () => {
    stubCanvas();
    const e = engine({
      cells: new Map([
        [key(2, 1), { t: 'rome' }],
        [key(4, 0), { t: 'Rome' }],
      ]),
    });
    e.spies.find.mockResolvedValue([
      { sheet: 'Sheet1', row: 2, col: 1, text: 'rome' },
      { sheet: 'Sheet1', row: 4, col: 0, text: 'Rome' },
    ] as never);
    const { grid } = await open();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'f', code: 'KeyF', ctrlKey: true });
    const bar = await screen.findByRole('search');
    fireEvent.change(within(bar).getByLabelText('Find'), { target: { value: 'rome' } });
    await within(bar).findByText('2 matches');
    expect(e.spies.find).toHaveBeenCalledWith(
      's1',
      expect.objectContaining({ text: 'rome', sheet: 'Sheet1' }),
    );
    fireEvent.keyDown(within(bar).getByLabelText('Find'), { key: 'Enter' });
    await waitFor(() => expect(refBox().value).toBe('B3'));
    fireEvent.keyDown(within(bar).getByLabelText('Find'), { key: 'Enter' });
    await waitFor(() => expect(refBox().value).toBe('A5'));
    fireEvent.keyDown(within(bar).getByLabelText('Find'), { key: 'Enter', shiftKey: true });
    await waitFor(() => expect(refBox().value).toBe('B3'));
    // "whole word" is the entire cell here
    expect(within(bar).getByRole('button', { name: 'Match the entire cell' })).toBeInTheDocument();
    fireEvent.keyDown(bar, { key: 'Escape' });
    expect(screen.queryByRole('search')).toBeNull();
    expect(grid).toHaveFocus();
  });

  it('replaces all with one command and reports what changed and what was left alone', async () => {
    stubCanvas();
    const alert = vi.spyOn(dialog, 'alert').mockResolvedValue(undefined);
    const e = engine({ count: 3, skipped: 1 });
    e.spies.find.mockResolvedValue([{ sheet: 'Sheet1', row: 0, col: 0, text: 'rome' }] as never);
    const { grid } = await open();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'f', code: 'KeyF', ctrlKey: true, altKey: true });
    const bar = await screen.findByRole('search');
    // Ctrl+Alt+F puts the focus in the replace field
    await waitFor(() => expect(within(bar).getByLabelText('Replace with')).toHaveFocus());
    fireEvent.change(within(bar).getByLabelText('Find'), { target: { value: 'rome' } });
    await within(bar).findByText('1 match');
    fireEvent.change(within(bar).getByLabelText('Replace with'), { target: { value: 'Roma' } });
    fireEvent.click(within(bar).getByRole('button', { name: 'Replace all' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([
      {
        op: 'replace',
        sheet: 'Sheet1',
        with: 'Roma',
        find: { text: 'rome', matchCase: false, wholeWord: false, regex: false, sheet: 'Sheet1' },
      },
    ]);
    await waitFor(() => expect(alert).toHaveBeenCalled());
    expect(alert.mock.calls[0]?.[1]).toBe(
      '3 cells replaced; 1 left as they are (part of an array, a spill range or not valid).',
    );
  });

  it('replaces one match: the one the selection is on, else the next', async () => {
    stubCanvas();
    const e = engine({ count: 1 });
    e.spies.find.mockResolvedValue([
      { sheet: 'Sheet1', row: 1, col: 0, text: 'rome' },
      { sheet: 'Sheet1', row: 3, col: 0, text: 'rome' },
    ] as never);
    const { grid } = await open();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'f', code: 'KeyF', ctrlKey: true, altKey: true });
    const bar = await screen.findByRole('search');
    fireEvent.change(within(bar).getByLabelText('Find'), { target: { value: 'rome' } });
    await within(bar).findByText('2 matches');
    fireEvent.change(within(bar).getByLabelText('Replace with'), { target: { value: 'Roma' } });
    fireEvent.click(within(bar).getByRole('button', { name: 'Replace' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    // the first match after the active cell (A1) is A2
    expect(lastOps(e)[0]).toMatchObject({ op: 'replace', range: range(1, 0, 1, 0), with: 'Roma' });
    await waitFor(() => expect(refBox().value).toBe('A2'));
  });

  it('offers no replace in a read-only vault', async () => {
    stubCanvas();
    engine();
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    const { grid } = await open();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'f', code: 'KeyF', ctrlKey: true });
    const bar = await screen.findByRole('search');
    expect(within(bar).queryByLabelText('Replace with')).toBeNull();
  });
});

describe('Insert Function and the help on the arguments', () => {
  const catalog = [
    {
      name: 'IF',
      category: 'logical',
      signature: 'IF(logical_test, value_if_true, [value_if_false])',
      minArgs: 2,
      maxArgs: 3,
    },
    {
      name: 'SUM',
      category: 'math',
      signature: 'SUM(number1, [number2], ...)',
      minArgs: 1,
      maxArgs: -1,
    },
    {
      name: 'LEFT',
      category: 'text',
      signature: 'LEFT(text, [num_chars])',
      minArgs: 1,
      maxArgs: 2,
    },
  ];

  it('lists the catalog, filters it and starts a formula with the chosen function', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue(catalog);
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Insert function…' }));
    const dlg = await screen.findByTestId('sheet-function-dialog');
    await within(dlg).findByRole('option', { name: 'SUM' });
    const listed = () =>
      within(within(dlg).getByRole('listbox'))
        .queryAllByRole('option')
        .map((o) => o.textContent);
    expect(listed()).toEqual(['IF', 'SUM', 'LEFT']); // the engine's order
    fireEvent.change(within(dlg).getByLabelText('Category'), { target: { value: 'text' } });
    expect(listed()).toEqual(['LEFT']);
    fireEvent.change(within(dlg).getByLabelText('Category'), { target: { value: 'all' } });
    fireEvent.change(within(dlg).getByLabelText('Search a function'), { target: { value: 'su' } });
    expect(listed()).toEqual(['SUM']);
    // the signature and the short description of the selected one
    expect(within(dlg).getByText('SUM(number1, [number2], …)')).toBeInTheDocument();
    expect(within(dlg).getByText('Adds the numbers.')).toBeInTheDocument();
    fireEvent.keyDown(within(dlg).getByLabelText('Search a function'), { key: 'Enter' });
    const editor = await screen.findByLabelText('Edit cell A1');
    expect(editor).toHaveValue('=SUM(');
    await waitFor(() => expect(screen.queryByTestId('sheet-function-dialog')).toBeNull());
    // and the help follows at once, on the first argument
    await waitFor(() => expect(screen.getByTestId('sheet-formula-help')).toBeInTheDocument());
    expect(screen.getByTestId('sheet-formula-help').querySelector('.active')?.textContent).toBe(
      'number1',
    );
  });

  it('opens the list of the functions from the fx button, keeping the formula being typed', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue(catalog);
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText<HTMLInputElement>('Edit cell A1');
    fireEvent.change(editor, { target: { value: '=1+' } });
    const fx = screen.getByRole('button', { name: 'Function list' });
    // pressing it does not take the focus from the cell (the edit goes on)
    expect(fireEvent.mouseDown(fx)).toBe(false);
    fireEvent.click(fx);
    const dlg = await screen.findByTestId('sheet-function-dialog');
    await within(dlg).findByRole('option', { name: 'SUM' });
    fireEvent.doubleClick(within(dlg).getByRole('option', { name: 'SUM' }));
    await waitFor(() => expect(screen.getByLabelText('Edit cell A1')).toHaveValue('=1+SUM('));
    expect(e.applied()).toHaveLength(0);
  });

  it('points at cells while a formula is typed: arrows, Shift for a range, a click and a drag', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText<HTMLInputElement>('Edit cell A1');
    await waitFor(() => expect(editor).toHaveFocus());
    fireEvent.keyDown(editor, { key: 'ArrowDown' });
    expect(editor).toHaveValue('=A2');
    fireEvent.keyDown(editor, { key: 'ArrowDown' });
    expect(editor).toHaveValue('=A3');
    fireEvent.keyDown(editor, { key: 'ArrowRight', shiftKey: true });
    expect(editor).toHaveValue('=A3:B3');
    // typing ends the pointing; after an operator a click points again
    fireEvent.change(editor, { target: { value: '=A3:B3+' } });
    fireEvent.mouseDown(grid, at(0, 2));
    expect(editor).toHaveValue('=A3:B3+C1');
    fireEvent.mouseMove(window, at(1, 3));
    fireEvent.mouseUp(window);
    expect(editor).toHaveValue('=A3:B3+C1:D2');
    // the selection stayed on the cell being edited
    expect(refBox().value).toBe('A1');
    // after a value an arrow is not a reference: it ends nothing, and Enter commits the formula
    fireEvent.change(editor, { target: { value: '=A3:B3+C1:D2*2' } });
    fireEvent.keyDown(editor, { key: 'ArrowLeft' });
    expect(editor).toHaveValue('=A3:B3+C1:D2*2');
    fireEvent.keyDown(editor, { key: 'Enter' });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.applied()[0]).toEqual([
      { op: 'setCell', sheet: 'Sheet1', row: 0, col: 0, value: '=A3:B3+C1:D2*2' },
    ]);
  });

  it('puts the function into the formula being typed, where the caret is', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue(catalog);
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText<HTMLInputElement>('Edit cell A1');
    fireEvent.change(editor, { target: { value: '=1+LE' } });
    editor.setSelectionRange(5, 5);
    fireEvent.select(editor);
    fireEvent.click(screen.getByRole('button', { name: 'Insert function…' }));
    const dlg = await screen.findByTestId('sheet-function-dialog');
    await within(dlg).findByRole('option', { name: 'LEFT' });
    fireEvent.doubleClick(within(dlg).getByRole('option', { name: 'LEFT' }));
    await waitFor(() => expect(screen.getByLabelText('Edit cell A1')).toHaveValue('=1+LEFT('));
    // the edit was not committed by the dialog taking the focus
    expect(e.applied()).toHaveLength(0);
  });

  it('shows the signature with the argument being typed in bold, and no help out of a call', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue(catalog);
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText<HTMLInputElement>('Edit cell A1');
    const type = (v: string) => {
      fireEvent.change(editor, { target: { value: v } });
      editor.setSelectionRange(v.length, v.length);
      fireEvent.select(editor);
    };
    type('=IF(A1>1,');
    const help = await screen.findByTestId('sheet-formula-help');
    expect(help.textContent).toContain('IF(logical_test, value_if_true, [value_if_false])');
    expect(help.querySelector('.active')?.textContent).toBe('value_if_true');
    expect(editor).toHaveAttribute('aria-describedby', 'sheet-formula-help');
    type('=IF(A1>1,2,');
    expect(screen.getByTestId('sheet-formula-help').querySelector('.active')?.textContent).toBe(
      '[value_if_false]',
    );
    // out of the call: no help
    type('=IF(A1>1,2,3)');
    await waitFor(() => expect(screen.queryByTestId('sheet-formula-help')).toBeNull());
    expect(editor).not.toHaveAttribute('aria-describedby');
    // an unknown function has none either
    type('=NOPE(');
    expect(screen.queryByTestId('sheet-formula-help')).toBeNull();
  });
});

describe('zoom and formulas', () => {
  const reset = 'Reset the zoom of the spreadsheet to 100%';

  it('zooms with the slider, the buttons and the keys, and shows the percentage', async () => {
    stubCanvas();
    engine();
    const { grid } = await open();
    expect(screen.getByTitle(reset)).toHaveTextContent('100%');
    fireEvent.change(screen.getByLabelText('Zoom'), { target: { value: '50' } });
    await waitFor(() => expect(screen.getByTitle(reset)).toHaveTextContent('50%'));
    expect(screen.getByRole('button', { name: 'Zoom out the spreadsheet' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in the spreadsheet' }));
    await waitFor(() => expect(screen.getByTitle(reset)).toHaveTextContent('60%'));
    // at 60 % a cell is narrower: the second column is where 64 * 0.6 px puts it
    await flush();
    const mid = { clientX: HEADER_W + Math.round(64 * 0.6) + 8, clientY: HEADER_H + 5 };
    fireEvent.mouseDown(grid, mid);
    fireEvent.mouseUp(window);
    expect(refBox().value).toBe('B1');
    grid.focus();
    fireEvent.keyDown(grid, { key: '0', code: 'Digit0', ctrlKey: true });
    await waitFor(() => expect(screen.getByTitle(reset)).toHaveTextContent('100%'));
    fireEvent.keyDown(grid, { key: '=', code: 'Equal', ctrlKey: true });
    await waitFor(() => expect(screen.getByTitle(reset)).toHaveTextContent('110%'));
  });

  it('shows the formulas instead of their results', async () => {
    const drawn = stubCanvas();
    const e = engine({
      cells: new Map([
        [key(0, 0), { t: '3', f: true, k: 'n' }],
        [key(0, 1), { t: 'x', k: 's' }],
      ]),
    });
    // the engine's own view: QueryFormulas gives the text of the formulas, in one request per window
    const formulas = vi.spyOn(api.sheet, 'queryFormulas').mockResolvedValue([
      { r: 0, c: 0, t: '=1+2', k: 's', f: true },
      { r: 0, c: 1, t: 'x', k: 's' },
    ]);
    const { grid } = await open();
    await waitFor(() => expect(drawn).toContain('3'));
    expect(drawn).not.toContain('=1+2');
    expect(formulas).not.toHaveBeenCalled();
    const cellReads = (): number =>
      e.spies.cell.mock.calls.filter((c) => c[2] === 0 && c[3] === 0).length;
    const before = cellReads();
    grid.focus();
    fireEvent.keyDown(grid, { key: 'l', code: 'KeyL', ctrlKey: true, altKey: true });
    await waitFor(() => expect(drawn).toContain('=1+2'));
    expect(
      screen.getByRole('button', { name: 'Show formulas in the spreadsheet' }),
    ).toHaveAttribute('aria-pressed', 'true');
    expect(formulas.mock.calls[0]?.[6]).toBe(true);
    // no scan of the cells one by one: the sheet is read in a request per window, not per cell
    expect(cellReads()).toBeLessThanOrEqual(before + 1);
    // showing the values again asks for the values
    const asked = formulas.mock.calls.length;
    fireEvent.keyDown(grid, { key: 'l', code: 'KeyL', ctrlKey: true, altKey: true });
    await waitFor(() => expect(drawn.at(-1)).toBeDefined());
    await flush();
    expect(formulas.mock.calls.length).toBe(asked);
  });
});

describe('the tabs of the sheets', () => {
  const sheet = (name: string, extra: Record<string, unknown> = {}) => ({
    name,
    rows: 1,
    cols: 1,
    frozenRows: 0,
    frozenCols: 0,
    ...extra,
  });
  const three = [sheet('One'), sheet('Two'), sheet('Three', { hidden: true })];
  const dataTransfer = () => {
    const store: Record<string, string> = {};
    return {
      setData: (k: string, v: string) => (store[k] = v),
      getData: (k: string) => store[k] ?? '',
      effectAllowed: 'move',
    };
  };

  it('moves a sheet by dragging its tab onto another', async () => {
    stubCanvas();
    const e = engine({ sheets: three });
    await open();
    const dt = dataTransfer();
    const one = screen.getByRole('tab', { name: 'One' });
    const two = screen.getByRole('tab', { name: 'Two' });
    fireEvent.dragStart(one, { dataTransfer: dt });
    fireEvent.dragOver(two, { dataTransfer: dt });
    expect(two.className).toContain('drop-target');
    fireEvent.drop(two, { dataTransfer: dt });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([{ op: 'moveSheet', sheet: 'One', index: 1 }]);
  });

  it('colours a tab from the menu, hides a sheet and shows a hidden one', async () => {
    stubCanvas();
    const e = engine({ sheets: three });
    await open();
    expect(screen.queryByRole('tab', { name: 'Three' })).toBeNull();
    expect(screen.getByRole('button', { name: '1 hidden sheet' })).toBeInTheDocument();
    fireEvent.contextMenu(screen.getByRole('tab', { name: 'One' }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Color of the sheet tab…' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Blue' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([{ op: 'tabColor', sheet: 'One', color: '#1e88e5' }]);
    fireEvent.contextMenu(screen.getByRole('tab', { name: 'One' }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Hide the sheet' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(lastOps(e)).toEqual([{ op: 'hideSheet', sheet: 'One' }]);
    // the one hidden sheet is shown without asking which
    fireEvent.click(screen.getByRole('button', { name: '1 hidden sheet' }));
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(lastOps(e)).toEqual([{ op: 'unhideSheet', sheet: 'Three' }]);
  });

  it('paints the colour of the tab and moves a sheet with the menu', async () => {
    stubCanvas();
    const e = engine({ sheets: [sheet('One', { tabColor: '#e53935' }), sheet('Two')] });
    await open();
    expect(screen.getByRole('tab', { name: 'One' })).toHaveClass('colored');
    fireEvent.contextMenu(screen.getByRole('tab', { name: 'Two' }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Move the sheet to the left' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(lastOps(e)).toEqual([{ op: 'moveSheet', sheet: 'Two', index: 0 }]);
  });
});

describe('lower-risk corrections', () => {
  it('does not offer to choose values from a list the engine cut', async () => {
    stubCanvas();
    const e = engine({
      layout: {
        defaultColWidth: 8.43,
        defaultRowHeight: 15,
        frozenRows: 0,
        frozenCols: 0,
        filter: { range: range(0, 0, 9, 2), columns: [] },
      },
    });
    e.spies.filterValues.mockResolvedValue({
      values: [{ text: 'Milan', count: 2, checked: true }],
      truncated: true,
    });
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, { clientX: HEADER_W + 64 - 9, clientY: HEADER_H + 20 - 9 });
    const menu = await screen.findByTestId('sheet-filter-menu');
    await within(menu).findByText('Milan');
    // unchecking would hide every value beyond the limit: the list is read-only, only a condition is left
    expect(within(menu).getByRole('checkbox', { name: /Milan/ })).toBeDisabled();
    expect(within(menu).getByRole('checkbox', { name: '(Select all)' })).toBeDisabled();
    expect(within(menu).getByRole('button', { name: 'OK' })).toBeDisabled();
    expect(within(menu).getByRole('button', { name: 'Filter by condition…' })).toBeEnabled();
  });

  it('leaves a sheet that became hidden (the undo of Show) for the first visible one', async () => {
    stubCanvas();
    const sh = (name: string, extra: Record<string, unknown> = {}) => ({
      name,
      rows: 1,
      cols: 1,
      frozenRows: 0,
      frozenCols: 0,
      ...extra,
    });
    const e = engine({ sheets: [sh('One'), sh('Two')] });
    await open();
    expect(screen.getByRole('tab', { name: 'One', selected: true })).toBeInTheDocument();
    // the engine answers the next command with the first sheet hidden again
    e.st.sheets = [sh('One', { hidden: true }), sh('Two')];
    fireEvent.click(screen.getByRole('button', { name: 'Bold' }));
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Two', selected: true })).toBeInTheDocument(),
    );
    expect(screen.queryByRole('tab', { name: 'One' })).toBeNull();
  });

  it('opens Insert Function with Shift+F3 while a formula is typed, keeping the edit', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue([
      { name: 'SUM', category: 'math', signature: 'SUM(number1, ...)', minArgs: 1, maxArgs: -1 },
    ] as never);
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '=' });
    const editor = await screen.findByLabelText<HTMLInputElement>('Edit cell A1');
    fireEvent.keyDown(editor, { key: 'F3', shiftKey: true });
    const dlg = await screen.findByTestId('sheet-function-dialog');
    fireEvent.doubleClick(await within(dlg).findByRole('option', { name: 'SUM' }));
    await waitFor(() => expect(screen.getByLabelText('Edit cell A1')).toHaveValue('=SUM('));
    expect(e.applied()).toHaveLength(0);
  });
});
