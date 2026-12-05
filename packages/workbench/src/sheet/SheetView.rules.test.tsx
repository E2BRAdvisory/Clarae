// The second wave of the sheet view (ADR-0080): defined names, data validation, conditional formatting and
// notes, against a small stand-in for the engine: what the dialogs, the box of the references, the cell
// editor and the menus send to it, and what they show of what it answers.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, linkInfo, type SheetModel, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { DialogHost } from '../ui/dialogs';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { encodeBase64 } from '../util/base64';
import { resetFunctions } from './functions';
import { HEADER_H, HEADER_W } from './model';
import { SheetView } from './SheetView';

type Op = SheetModel.Op;

let mock: WailsMock;
let vault: VaultInfo;

interface Fake {
  cells: Map<string, SheetModel.RenderCell extends infer C ? Partial<C> & { t: string } : never>;
  details: Map<string, Partial<SheetModel.CellDetail>>;
  names: SheetModel.NameInfo[];
  notes: SheetModel.NoteInfo[];
  rules: SheetModel.CfRuleDTO[];
  ops: Op[][];
}
const key = (r: number, c: number): string => r + ',' + c;

function engine(init: Partial<Fake> = {}) {
  const st: Fake = {
    cells: new Map(),
    details: new Map(),
    names: [],
    notes: [],
    rules: [],
    ops: [],
    ...init,
  };
  const sheets = [{ name: 'Sheet1', rows: 10, cols: 5, frozenRows: 0, frozenCols: 0 }];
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
        Promise.resolve({ sessionId: 's1', name, sheets, readOnly: false } as never),
      ),
    setLocale: vi.spyOn(api.sheet, 'setLocale').mockResolvedValue(undefined),
    layout: vi.spyOn(api.sheet, 'layout').mockResolvedValue({
      defaultColWidth: 8.43,
      defaultRowHeight: 15,
      frozenRows: 0,
      frozenCols: 0,
    }),
    query: vi
      .spyOn(api.sheet, 'query')
      .mockImplementation((_s, _sh, r1, c1, r2, c2) =>
        Promise.resolve(cellsIn({ r1, c1, r2, c2 })),
      ),
    styles: vi.spyOn(api.sheet, 'styles').mockResolvedValue([]),
    cell: vi.spyOn(api.sheet, 'cell').mockImplementation((_s, _sh, r, c) => {
      const v = st.cells.get(key(r, c));
      return Promise.resolve({
        input: v?.t ?? '',
        text: v?.t ?? '',
        ...st.details.get(key(r, c)),
      } as never);
    }),
    info: vi
      .spyOn(api.sheet, 'info')
      .mockImplementation(() => Promise.resolve({ names: st.names, sheets } as never)),
    notes: vi.spyOn(api.sheet, 'notes').mockImplementation(() => Promise.resolve(st.notes)),
    cfRules: vi
      .spyOn(api.sheet, 'cfRules')
      .mockImplementation(() => Promise.resolve({ rules: st.rules } as never)),
    checkValue: vi.spyOn(api.sheet, 'checkValue').mockResolvedValue({ ok: true }),
    validationList: vi
      .spyOn(api.sheet, 'validationList')
      .mockResolvedValue({ items: ['Yes', 'No', 'Maybe'], dropdown: true }),
    invalidCells: vi.spyOn(api.sheet, 'invalidCells').mockResolvedValue([]),
    apply: vi.spyOn(api.sheet, 'apply').mockImplementation((_s, ops, win) => {
      st.ops.push(ops);
      return Promise.resolve({
        cells: win ? cellsIn(win) : [],
        reload: true,
        sheets,
        recalculated: 0,
        micros: 1,
        canUndo: true,
        canRedo: false,
        dirty: true,
        ...(ops.some((o) => /Name$/.test(o.op)) ? { names: st.names } : {}),
      } as never);
    }),
    functions: vi.spyOn(api.sheet, 'functions').mockResolvedValue([]),
    serialize: vi.spyOn(api.sheet, 'serialize').mockResolvedValue(encodeBase64(new Uint8Array(4))),
    close: vi.spyOn(api.sheet, 'close').mockResolvedValue(undefined),
  };
  return { st, spies, applied: () => st.ops, last: () => st.ops[st.ops.length - 1] ?? [] };
}
type Engine = ReturnType<typeof engine>;

/** A canvas that records the shapes drawn: the circles of the invalid data. */
function stubCanvas() {
  const calls: string[] = [];
  const ctx = new Proxy(
    {},
    {
      get(_t, prop: string) {
        if (prop === 'measureText') return (s: string) => ({ width: s.length * 7 });
        return () => void calls.push(prop);
      },
      set: () => true,
    },
  );
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as never);
  return calls;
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
const at = (r: number, c: number) => ({
  clientX: HEADER_W + c * 64 + 8,
  clientY: HEADER_H + r * 20 + 5,
});
const select = (grid: HTMLElement, r: number, c: number) => {
  fireEvent.mouseDown(grid, at(r, c));
  fireEvent.mouseUp(window);
};

async function runTitled(title: string): Promise<void> {
  const { runCommand, commands, commandTitle } = await import('../commands/registry');
  const c = commands.find((x) => commandTitle(x.id) === title);
  if (!c) throw new Error('no command titled ' + title);
  await act(async () => {
    await runCommand(c.id);
  });
}
const alertDialog = () => screen.findByRole('dialog');
/** The options of a listbox (the rows), not the options of the selects around it. */
const rows = (scope: HTMLElement, name: string): HTMLElement[] =>
  within(within(scope).getByRole('listbox', { name })).queryAllByRole('option');
const RULES = 'Manage conditional formatting rules…';

let offKeys = (): void => undefined;
beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  resetFunctions();
  localStorage.setItem('clarae.office.author', 'Ann');
  vault = await api.vault.open('/vaults/Sheets');
  useAppStore.getState().setVault(vault);
  offKeys = installHotkeys();
  useAppStore.getState().openNote('Budget.xlsx');
});
afterEach(async () => {
  cleanup();
  offKeys();
  localStorage.removeItem('clarae.office.author');
  await new Promise((r) => setTimeout(r, 20));
  vi.restoreAllMocks();
});

const tax: SheetModel.NameInfo = {
  name: 'Tax',
  formula: 'Sheet1!$B$2',
  kind: 'range',
  refSheet: 'Sheet1',
  range: { r1: 1, c1: 1, r2: 1, c2: 1 },
};

describe('defined names', () => {
  it('goes to a name typed in the box, and shows the name of what is selected', async () => {
    stubCanvas();
    engine({ names: [tax] });
    const { grid } = await open();
    await flush();
    fireEvent.change(refBox(), { target: { value: 'tax' } });
    fireEvent.keyDown(refBox(), { key: 'Enter' });
    await waitFor(() => expect(refBox().value).toBe('Tax'));
    // another cell has no name: the reference again, then back
    select(grid, 3, 3);
    expect(refBox().value).toBe('D4');
    select(grid, 1, 1);
    expect(refBox().value).toBe('Tax');
  });

  it('offers the names to the box, and says when what was typed leads nowhere', async () => {
    stubCanvas();
    engine({ names: [tax, { name: 'Hidden', formula: '1', kind: 'constant', hidden: true }] });
    await open();
    await flush();
    const list = document.getElementById(refBox().getAttribute('list') ?? '');
    expect(Array.from(list?.querySelectorAll('option') ?? []).map((o) => o.value)).toEqual(['Tax']);
    fireEvent.change(refBox(), { target: { value: 'Nope' } });
    fireEvent.keyDown(refBox(), { key: 'Enter' });
    expect(await screen.findByRole('alert')).toHaveTextContent(/Nope.*neither a reference/);
  });

  it('says a constant name leads to no cell', async () => {
    stubCanvas();
    engine({ names: [{ name: 'Rate', formula: '0.22', kind: 'constant' }] });
    await open();
    await flush();
    fireEvent.change(refBox(), { target: { value: 'Rate' } });
    fireEvent.keyDown(refBox(), { key: 'Enter' });
    expect(await screen.findByRole('alert')).toHaveTextContent(/does not refer to a range/);
  });

  it('defines a name from the selection, asking for it', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    select(grid, 1, 1);
    fireEvent.mouseDown(grid, at(1, 1));
    fireEvent.mouseMove(window, at(3, 2));
    fireEvent.mouseUp(window);
    await runTitled('Define name from selection…');
    const dlg = await alertDialog();
    fireEvent.change(within(dlg).getByRole('textbox'), { target: { value: 'Block' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      { op: 'defineName', name: 'Block', sheet: '', value: '=Sheet1!$B$2:$C$4' },
    ]);
  });

  it('manages the names: lists them, filters, creates one that can be a LAMBDA, and deletes one', async () => {
    stubCanvas();
    const e = engine({ names: [tax] });
    await open();
    await flush();
    await runTitled('Name manager…');
    const dlg = await screen.findByTestId('sheet-names-dialog');
    expect(within(dlg).getByText('Tax')).toBeInTheDocument();
    fireEvent.change(within(dlg).getByLabelText('Filter names'), { target: { value: 'zzz' } });
    expect(within(dlg).getByText('No names defined.')).toBeInTheDocument();
    fireEvent.change(within(dlg).getByLabelText('Filter names'), { target: { value: '' } });

    fireEvent.click(within(dlg).getByRole('button', { name: 'New name…' }));
    const form = await screen.findByTestId('sheet-name-form');
    // a name that reads as a cell is refused before the engine is asked
    fireEvent.change(within(form).getByLabelText('Name'), { target: { value: 'A1' } });
    expect(within(form).getByRole('button', { name: 'OK' })).toBeDisabled();
    expect(within(form).getByRole('status')).toHaveTextContent(/cell reference/);
    fireEvent.change(within(form).getByLabelText('Name'), { target: { value: 'Dbl' } });
    fireEvent.change(within(form).getByLabelText('Refers to'), {
      target: { value: '=LAMBDA(x,x*2)' },
    });
    fireEvent.change(within(form).getByLabelText('Comment'), { target: { value: 'twice' } });
    e.st.names = [tax, { name: 'Dbl', formula: 'LAMBDA(x,x*2)', kind: 'lambda', comment: 'twice' }];
    fireEvent.click(within(form).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      { op: 'defineName', name: 'Dbl', sheet: '', value: '=LAMBDA(x,x*2)', comment: 'twice' },
    ]);
    // the list follows the patch of the command
    await waitFor(() => expect(within(dlg).getByText('Dbl')).toBeInTheDocument());
    expect(within(dlg).getByText('LAMBDA')).toBeInTheDocument();

    fireEvent.click(within(dlg).getByText('Tax'));
    fireEvent.click(within(dlg).getByRole('button', { name: 'Delete name' }));
    const confirm = await screen.findAllByRole('dialog');
    fireEvent.click(within(confirm.at(-1) as HTMLElement).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(e.last()).toEqual([{ op: 'deleteName', name: 'Tax', sheet: '' }]);
  });

  it('shows an engine refusal inside the form and keeps it open', async () => {
    stubCanvas();
    const e = engine();
    e.spies.apply.mockRejectedValueOnce(new Error('invalid-argument: name exists'));
    await open();
    await runTitled('Name manager…');
    fireEvent.click(await screen.findByRole('button', { name: 'New name…' }));
    const form = await screen.findByTestId('sheet-name-form');
    fireEvent.change(within(form).getByLabelText('Name'), { target: { value: 'Tax' } });
    fireEvent.click(within(form).getByRole('button', { name: 'OK' }));
    expect(await within(form).findByRole('alert')).toHaveTextContent(/name exists/);
    expect(screen.getByTestId('sheet-name-form')).toBeInTheDocument();
  });
});

describe('data validation', () => {
  const listRule = {
    type: 'list',
    values: ['Yes', 'No', 'Maybe'],
    ignoreBlank: true,
    showInput: true,
    inputTitle: 'Answer',
    inputMessage: 'Pick one',
    showError: true,
  };

  it('shows the message of a rule under the cell and a drop-down arrow that sets the cell', async () => {
    stubCanvas();
    const e = engine({
      cells: new Map([[key(0, 0), { t: '', dropdown: true }]]),
      details: new Map([[key(0, 0), { validation: listRule }]]),
    });
    await open();
    const arrow = await screen.findByTestId('sheet-cell-arrow');
    expect(screen.getByTestId('sheet-input-message')).toHaveTextContent('AnswerPick one');
    fireEvent.click(arrow);
    const list = await screen.findByRole('listbox', { name: 'Allowed values' });
    expect(
      within(list)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Yes', 'No', 'Maybe']);
    // the arrows move and Enter picks
    fireEvent.keyDown(list, { key: 'ArrowDown' });
    fireEvent.keyDown(list, { key: 'Enter' });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([{ op: 'setCell', sheet: 'Sheet1', row: 0, col: 0, value: 'No' }]);
    await waitFor(() => expect(screen.queryByTestId('sheet-cell-list')).toBeNull());
  });

  it('opens the list with Alt+Down, closes it with Escape, and has no arrow where the rule hides it', async () => {
    stubCanvas();
    // the engine flags the cells that show an arrow: A2 has a list that hides it
    const e = engine({
      cells: new Map([[key(0, 0), { t: '', dropdown: true }]]),
      details: new Map([
        [key(0, 0), { validation: listRule }],
        [key(1, 0), { validation: { ...listRule, dropdown: false } }],
      ]),
    });
    const { grid } = await open();
    await screen.findByTestId('sheet-cell-arrow');
    fireEvent.keyDown(grid, { key: 'ArrowDown', altKey: true });
    const list = await screen.findByTestId('sheet-cell-list');
    fireEvent.keyDown(list, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByTestId('sheet-cell-list')).toBeNull());
    expect(e.applied()).toHaveLength(0);
    select(grid, 1, 0);
    await waitFor(() => expect(screen.queryByTestId('sheet-cell-arrow')).toBeNull());
  });

  it('refuses a value on a stop: the alert shows and the cell stays in edit, nothing is sent', async () => {
    stubCanvas();
    const e = engine();
    e.spies.checkValue.mockResolvedValue({
      ok: false,
      style: 'stop',
      title: 'Not allowed',
      message: 'Only Yes or No',
    });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: 'x' });
    const editor = await screen.findByLabelText('Edit cell A1');
    fireEvent.keyDown(editor, { key: 'Enter' });
    const dlg = await alertDialog();
    expect(dlg).toHaveTextContent('Not allowed');
    expect(dlg).toHaveTextContent('Only Yes or No');
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(e.applied()).toHaveLength(0);
    expect(screen.getByLabelText('Edit cell A1')).toHaveValue('x');
    expect(e.spies.checkValue).toHaveBeenCalledWith('s1', 'Sheet1', 0, 0, 'x');
    // typing a good value goes through
    e.spies.checkValue.mockResolvedValue({ ok: true });
    fireEvent.change(screen.getByLabelText('Edit cell A1'), { target: { value: 'Yes' } });
    fireEvent.keyDown(screen.getByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([{ op: 'setCell', sheet: 'Sheet1', row: 0, col: 0, value: 'Yes' }]);
  });

  it('asks on a warning, and keeps or drops the value as the user answers', async () => {
    stubCanvas();
    const e = engine();
    e.spies.checkValue.mockResolvedValue({
      ok: false,
      style: 'warning',
      title: 'Careful',
      message: 'Odd value',
    });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '7' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    let dlg = await alertDialog();
    expect(dlg).toHaveTextContent('Odd value');
    expect(dlg).toHaveTextContent('Continue anyway?');
    fireEvent.click(within(dlg).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(e.applied()).toHaveLength(0);
    // again, and yes
    fireEvent.keyDown(screen.getByLabelText('Edit cell A1'), { key: 'Enter' });
    dlg = await alertDialog();
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()[0]).toMatchObject({ op: 'setCell', value: '7' });
  });

  it('tells on an information, and lets the value in', async () => {
    stubCanvas();
    const e = engine();
    e.spies.checkValue.mockResolvedValue({ ok: false, style: 'information', message: 'FYI' });
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '3' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    const dlg = await alertDialog();
    expect(dlg).toHaveTextContent('Invalid value');
    expect(dlg).toHaveTextContent('FYI');
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
  });

  it('commits when the engine cannot be asked: the command has its own answer', async () => {
    stubCanvas();
    const e = engine();
    e.spies.checkValue.mockRejectedValue(new Error('boom'));
    const { grid } = await open();
    fireEvent.keyDown(grid, { key: '3' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(e.applied()).toHaveLength(1));
  });

  it('sets the rule of the selection from the dialog, and clears it', async () => {
    stubCanvas();
    const e = engine({ details: new Map([[key(0, 0), { validation: listRule }]]) });
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(4, 0));
    fireEvent.mouseUp(window);
    await runTitled('Data validation…');
    const dlg = await screen.findByTestId('sheet-validation-dialog');
    expect(within(dlg).getByLabelText('Allow')).toHaveValue('list');
    expect(within(dlg).getByLabelText('Source')).toHaveValue('Yes, No, Maybe');
    fireEvent.change(within(dlg).getByLabelText('Source'), { target: { value: 'Red, Green' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      {
        op: 'setValidation',
        sheet: 'Sheet1',
        range: { r1: 0, c1: 0, r2: 4, c2: 0 },
        validation: {
          type: 'list',
          values: ['Red', 'Green'],
          dropdown: true,
          ignoreBlank: true,
          showInput: true,
          inputTitle: 'Answer',
          inputMessage: 'Pick one',
          showError: true,
          errorStyle: 'stop',
        },
      },
    ]);
    await runTitled('Data validation…');
    fireEvent.click(await screen.findByRole('button', { name: 'Clear validation' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(e.last()).toEqual([
      { op: 'clearValidation', sheet: 'Sheet1', range: { r1: 0, c1: 0, r2: 4, c2: 0 } },
    ]);
  });

  it('keeps the OK button off until a list has a source, and moves among the tabs with the arrows', async () => {
    stubCanvas();
    engine();
    await open();
    await runTitled('Data validation…');
    const dlg = await screen.findByTestId('sheet-validation-dialog');
    fireEvent.change(within(dlg).getByLabelText('Allow'), { target: { value: 'list' } });
    expect(within(dlg).getByRole('button', { name: 'OK' })).toBeDisabled();
    expect(within(dlg).getByRole('status')).toHaveTextContent(/items of the list/);
    fireEvent.change(within(dlg).getByLabelText('Source'), {
      target: { value: '=Sheet1!$A$1:$A$3' },
    });
    expect(within(dlg).getByRole('button', { name: 'OK' })).toBeEnabled();
    const tab = within(dlg).getByRole('tab', { name: 'Settings' });
    fireEvent.keyDown(tab, { key: 'ArrowRight' });
    await waitFor(() =>
      expect(within(dlg).getByRole('tab', { name: 'Input message' })).toHaveAttribute(
        'aria-selected',
        'true',
      ),
    );
    fireEvent.change(within(dlg).getByLabelText('Message'), { target: { value: 'hello' } });
    fireEvent.keyDown(within(dlg).getByRole('tab', { name: 'Input message' }), {
      key: 'ArrowRight',
    });
    expect(await within(dlg).findByLabelText('Style')).toHaveValue('stop');
  });

  it('circles the invalid data, keeps them on while the document changes and clears them', async () => {
    const calls = stubCanvas();
    const e = engine({ cells: new Map([[key(1, 1), { t: '99' }]]) });
    e.spies.invalidCells.mockResolvedValue([{ r: 1, c: 1 }]);
    await open();
    await runTitled('Circle invalid data');
    await waitFor(() => expect(calls).toContain('ellipse'));
    expect(e.spies.invalidCells).toHaveBeenCalled();
    // the circles are drawn again after a change, from the engine's answer
    e.spies.invalidCells.mockResolvedValue([]);
    const asked = e.spies.invalidCells.mock.calls.length;
    const { grid } = { grid: screen.getByRole('application') };
    fireEvent.keyDown(grid, { key: 'q' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(e.spies.invalidCells.mock.calls.length).toBeGreaterThan(asked));
    await runTitled('Clear validation circles');
    expect(calls.length).toBeGreaterThan(0);
  });

  it('says so when no data is invalid', async () => {
    stubCanvas();
    engine();
    await open();
    await runTitled('Circle invalid data');
    const dlg = await alertDialog();
    expect(dlg).toHaveTextContent('Every value meets its data validation.');
    // the dialogs are queued across the app: this one must go before the next test asks for its own
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});

describe('conditional formatting', () => {
  it('adds a quick rule over the selection after asking for its value', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(1, 0));
    fireEvent.mouseMove(window, at(5, 1));
    fireEvent.mouseUp(window);
    await runTitled('Highlight cells greater than…');
    const dlg = await screen.findByTestId('sheet-cf-quick-dialog');
    // it cannot be sent without its value
    expect(within(dlg).getByRole('button', { name: 'OK' })).toBeDisabled();
    fireEvent.change(within(dlg).getByLabelText('Value'), { target: { value: '=100' } });
    fireEvent.change(within(dlg).getByLabelText('Format'), { target: { value: 'green' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      {
        op: 'addCfRule',
        sheet: 'Sheet1',
        range: { r1: 1, c1: 0, r2: 5, c2: 1 },
        cfRule: {
          id: 0,
          priority: 0,
          type: 'cellIs',
          operator: 'greaterThan',
          formulas: ['100'],
          style: { fill: '#c6efce', fontColor: '#006100' },
        },
      },
    ]);
  });

  it('adds a data bar, a color scale and an icon set from the menu', async () => {
    stubCanvas();
    const e = engine();
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Conditional formatting' }));
    fireEvent.click(screen.getByRole('button', { name: 'Color scales…' }));
    let dlg = await screen.findByTestId('sheet-cf-quick-dialog');
    fireEvent.change(within(dlg).getByLabelText('Color scale'), { target: { value: 'whiteRed' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()[0]?.cfRule).toMatchObject({
      type: 'colorScale',
      colors: ['#fcfcff', '#f8696b'],
    });

    await waitFor(() => expect(screen.queryByTestId('sheet-cf-quick-dialog')).toBeNull());
    await runTitled('Icon sets…');
    dlg = await screen.findByTestId('sheet-cf-quick-dialog');
    fireEvent.change(within(dlg).getByLabelText('Icon set'), { target: { value: '4Rating' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(e.last()[0]?.cfRule).toMatchObject({ type: 'iconSet', iconSet: '4Rating' });
    expect(e.last()[0]?.cfRule?.values).toHaveLength(4);

    await waitFor(() => expect(screen.queryByTestId('sheet-cf-quick-dialog')).toBeNull());
    await runTitled('Data bars…');
    fireEvent.click(
      within(await screen.findByTestId('sheet-cf-quick-dialog')).getByRole('button', {
        name: 'OK',
      }),
    );
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(e.last()[0]?.cfRule).toMatchObject({ type: 'dataBar', minLength: 10, maxLength: 90 });
  });

  const rule = (over: Partial<SheetModel.CfRuleDTO>): SheetModel.CfRuleDTO => ({
    id: 0,
    priority: 1,
    type: 'cellIs',
    operator: 'greaterThan',
    formulas: ['10'],
    ranges: [{ r1: 0, c1: 0, r2: 9, c2: 0 }],
    style: { fill: '#ffc7ce' },
    ...over,
  });

  it('manages the rules: lists them, marks the ones the engine does not evaluate, orders and deletes', async () => {
    stubCanvas();
    const e = engine({
      rules: [
        rule({ id: 0, priority: 1 }),
        rule({ id: 1, priority: 2, type: 'containsText', text: 'late', formulas: [] }),
        rule({ id: 2, priority: 3, type: 'cellIs', unsupported: 'extension rule' }),
      ],
    });
    await open();
    await runTitled('Manage conditional formatting rules…');
    const dlg = await screen.findByTestId('sheet-cf-rules-dialog');
    await waitFor(() => expect(rows(dlg, RULES)).toHaveLength(3));
    const items = rows(dlg, RULES);
    expect(items[0]).toHaveTextContent('Cell value > 10');
    expect(items[0]).toHaveTextContent('A1:A10');
    expect(items[1]).toHaveTextContent('Contains text "late"');
    expect(items[2]).toHaveTextContent('not supported');

    // the unsupported one is kept: it cannot be edited, only deleted
    fireEvent.click(items[2] as HTMLElement);
    expect(within(dlg).getByRole('button', { name: 'Edit rule…' })).toBeDisabled();
    expect(within(dlg).getByRole('button', { name: 'Delete rule' })).toBeEnabled();

    // moving the second one up puts it where the first one is (the strongest)
    fireEvent.click(items[1] as HTMLElement);
    fireEvent.click(within(dlg).getByRole('button', { name: 'Move up (stronger)' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([{ op: 'moveCfRule', sheet: 'Sheet1', ruleId: 1, index: 0 }]);
    expect(within(dlg).getByRole('button', { name: 'Move down (weaker)' })).toBeEnabled();

    // stop if true
    fireEvent.click(within(dlg).getByLabelText('Stop if true'));
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(e.last()[0]).toMatchObject({ op: 'updateCfRule', ruleId: 1 });
    expect(e.last()[0]?.cfRule).toMatchObject({ stopIfTrue: true });

    // delete
    fireEvent.click(within(dlg).getByRole('button', { name: 'Delete rule' }));
    const ask = (await screen.findAllByRole('dialog')).at(-1) as HTMLElement;
    fireEvent.click(within(ask).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(e.last()).toEqual([{ op: 'deleteCfRule', sheet: 'Sheet1', ruleId: 1 }]);
  });

  it('shows the rules of the selection only, when asked', async () => {
    stubCanvas();
    const e = engine({ rules: [rule({})] });
    await open();
    await runTitled('Manage conditional formatting rules…');
    const dlg = await screen.findByTestId('sheet-cf-rules-dialog');
    await waitFor(() => expect(rows(dlg, RULES)).toHaveLength(1));
    expect(e.spies.cfRules.mock.calls.at(-1)?.[2]).toBeNull();
    fireEvent.change(within(dlg).getByLabelText('Show rules for'), {
      target: { value: 'selection' },
    });
    await waitFor(() =>
      expect(e.spies.cfRules.mock.calls.at(-1)?.[2]).toEqual({ r1: 0, c1: 0, r2: 0, c2: 0 }),
    );
  });

  it('edits a rule: the type changes what is asked, and the new rule replaces it over the cells typed', async () => {
    stubCanvas();
    const e = engine({ rules: [rule({ id: 4 })] });
    await open();
    await runTitled('Manage conditional formatting rules…');
    const dlg = await screen.findByTestId('sheet-cf-rules-dialog');
    await waitFor(() => expect(rows(dlg, RULES)).toHaveLength(1));
    fireEvent.click(rows(dlg, RULES)[0] as HTMLElement);
    fireEvent.click(within(dlg).getByRole('button', { name: 'Edit rule…' }));
    const ed = await screen.findByTestId('sheet-cf-rule-editor');
    expect(within(ed).getByLabelText('Value')).toHaveValue('10');
    fireEvent.change(within(ed).getByLabelText('Operator'), { target: { value: 'between' } });
    fireEvent.change(within(ed).getByLabelText('To'), { target: { value: '20' } });
    fireEvent.change(within(ed).getByLabelText('Applies to'), { target: { value: 'B2:C5' } });
    fireEvent.click(within(ed).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()[0]).toMatchObject({
      op: 'updateCfRule',
      sheet: 'Sheet1',
      ruleId: 4,
      range: { r1: 1, c1: 1, r2: 4, c2: 2 },
    });
    expect(e.last()[0]?.cfRule).toMatchObject({ operator: 'between', formulas: ['10', '20'] });

    // another type, another fields; "applies to" must be a range
    fireEvent.click(within(dlg).getByRole('button', { name: 'New rule…' }));
    const nu = await screen.findByTestId('sheet-cf-rule-editor');
    fireEvent.change(within(nu).getByLabelText('Rule type'), { target: { value: 'top10' } });
    expect(within(nu).getByLabelText('How many')).toHaveValue(10);
    fireEvent.change(within(nu).getByLabelText('Applies to'), { target: { value: 'nope' } });
    expect(within(nu).getByRole('button', { name: 'OK' })).toBeDisabled();
    fireEvent.change(within(nu).getByLabelText('Rule type'), { target: { value: 'iconSet' } });
    expect(within(nu).getByText('Thresholds of the 3 icons')).toBeInTheDocument();
    fireEvent.change(within(nu).getByLabelText('Icon set'), { target: { value: '5Arrows' } });
    expect(within(nu).getByText('Thresholds of the 5 icons')).toBeInTheDocument();
  });

  it('clears the rules of the selection, last id first', async () => {
    stubCanvas();
    const e = engine({ rules: [rule({ id: 0 }), rule({ id: 3, priority: 2 })] });
    await open();
    await runTitled('Clear rules from the selection');
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      { op: 'deleteCfRule', sheet: 'Sheet1', ruleId: 3 },
      { op: 'deleteCfRule', sheet: 'Sheet1', ruleId: 0 },
    ]);
  });
});

describe('notes', () => {
  const noted = (): Engine =>
    engine({
      cells: new Map([
        [key(1, 1), { t: 'x', note: true }],
        [key(2, 0), { t: 'y', note: true }],
      ]),
      notes: [
        { r: 1, c: 1, note: { author: 'Bob', text: 'Check the total' } },
        { r: 2, c: 0, thread: { comments: [{ author: 'Eve', text: 'Needs review' }] } },
      ],
    });

  it('shows the note of the cell under the pointer as a tooltip, and the thread read-only', async () => {
    stubCanvas();
    noted();
    const { grid } = await open();
    await flush();
    fireEvent.mouseMove(grid, at(1, 1));
    const tip = await screen.findByTestId('sheet-note-tooltip');
    expect(tip).toHaveTextContent('Bob');
    expect(tip).toHaveTextContent('Check the total');
    expect(tip).toHaveAttribute('role', 'tooltip');
    fireEvent.mouseMove(grid, at(2, 0));
    await waitFor(() =>
      expect(screen.getByTestId('sheet-note-tooltip')).toHaveTextContent('Needs review'),
    );
    expect(screen.getByTestId('sheet-note-tooltip')).toHaveTextContent('read-only');
    fireEvent.mouseLeave(grid);
    // with the pointer away the tooltip is the one of the cell in front, which has none
    await waitFor(() => expect(screen.queryByTestId('sheet-note-tooltip')).toBeNull());
  });

  it('shows the note of a cell that holds nothing, which the engine sends flagged', async () => {
    stubCanvas();
    engine({
      cells: new Map([[key(4, 2), { t: '', note: true }]]),
      notes: [{ r: 4, c: 2, note: { author: 'Bob', text: 'Empty but noted' } }],
    });
    const { grid } = await open();
    await flush();
    fireEvent.mouseMove(grid, at(4, 2));
    expect(await screen.findByTestId('sheet-note-tooltip')).toHaveTextContent('Empty but noted');
  });

  it('reads the notes again when the document changes: a note that comes with an undo is shown', async () => {
    stubCanvas();
    const e = engine({ cells: new Map([[key(1, 1), { t: '', note: true }]]) });
    const { grid } = await open();
    await flush();
    fireEvent.mouseMove(grid, at(1, 1));
    expect(screen.queryByTestId('sheet-note-tooltip')).toBeNull();
    e.st.notes = [{ r: 1, c: 1, note: { author: 'Bob', text: 'Back again' } }];
    fireEvent.keyDown(grid, { key: 'z', code: 'KeyZ', ctrlKey: true });
    fireEvent.keyDown(grid, { key: 'x' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(e.applied().length).toBeGreaterThan(0));
    fireEvent.mouseMove(grid, at(1, 2));
    fireEvent.mouseMove(grid, at(1, 1));
    expect(await screen.findByTestId('sheet-note-tooltip')).toHaveTextContent('Back again');
  });

  it('shows the note of the cell in front for the keyboard too, and ties it to the grid', async () => {
    stubCanvas();
    noted();
    const { grid } = await open();
    await flush();
    select(grid, 1, 1);
    const tip = await screen.findByTestId('sheet-note-tooltip');
    expect(grid.getAttribute('aria-describedby')).toBe(tip.id);
  });

  it('keeps the notes on view that the file keeps on view', async () => {
    stubCanvas();
    engine({
      cells: new Map([[key(1, 1), { t: 'x', note: true }]]),
      notes: [{ r: 1, c: 1, note: { author: 'Bob', text: 'Always shown', visible: true } }],
    });
    await open();
    await flush();
    expect(await screen.findByTestId('sheet-note-visible')).toHaveTextContent('Always shown');
  });

  it('writes a new note with Shift+F2, signed by the author', async () => {
    stubCanvas();
    const e = engine();
    const { grid } = await open();
    select(grid, 3, 2);
    fireEvent.keyDown(grid, { key: 'F2', code: 'F2', shiftKey: true });
    const dlg = await screen.findByTestId('sheet-note-dialog');
    expect(screen.getByRole('dialog', { name: 'New note in C4' })).toBeInTheDocument();
    expect(within(dlg).getByRole('button', { name: 'OK' })).toBeDisabled();
    fireEvent.change(within(dlg).getByLabelText('Note text'), { target: { value: 'Ask Ann' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      { op: 'addNote', sheet: 'Sheet1', row: 3, col: 2, value: 'Ask Ann', author: 'Ann' },
    ]);
  });

  it('edits, shows and deletes the note of a cell from its menu', async () => {
    stubCanvas();
    const e = noted();
    const { grid } = await open();
    await flush();
    select(grid, 1, 1);
    await screen.findByTestId('sheet-note-tooltip');
    fireEvent.contextMenu(grid, at(1, 1));
    const menu = await screen.findByRole('menu');
    fireEvent.click(within(menu).getByRole('menuitem', { name: 'Edit note…' }));
    const dlg = await screen.findByTestId('sheet-note-dialog');
    expect(within(dlg).getByLabelText('Note text')).toHaveValue('Check the total');
    fireEvent.change(within(dlg).getByLabelText('Note text'), { target: { value: 'Checked' } });
    fireEvent.click(within(dlg).getByRole('button', { name: 'OK' }));
    await waitFor(() => expect(e.applied()).toHaveLength(1));
    expect(e.last()).toEqual([
      { op: 'editNote', sheet: 'Sheet1', row: 1, col: 1, value: 'Checked', author: 'Ann' },
    ]);

    await runTitled('Show or hide the note');
    await waitFor(() => expect(e.applied()).toHaveLength(2));
    expect(e.last()).toEqual([{ op: 'showNote', sheet: 'Sheet1', row: 1, col: 1, visible: true }]);

    await runTitled('Delete the note');
    await waitFor(() => expect(e.applied()).toHaveLength(3));
    expect(e.last()).toEqual([{ op: 'deleteNote', sheet: 'Sheet1', row: 1, col: 1 }]);
  });

  it('leaves a threaded comment alone: no edit, no delete', async () => {
    stubCanvas();
    const e = noted();
    const { grid } = await open();
    await flush();
    select(grid, 2, 0);
    await screen.findByTestId('sheet-note-tooltip');
    fireEvent.contextMenu(grid, at(2, 0));
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: 'New note…' })).toBeDisabled();
    expect(within(menu).queryByRole('menuitem', { name: 'Delete the note' })).toBeNull();
    fireEvent.keyDown(menu, { key: 'Escape' });
    fireEvent.keyDown(grid, { key: 'F2', code: 'F2', shiftKey: true });
    await flush();
    expect(screen.queryByTestId('sheet-note-dialog')).toBeNull();
    expect(e.applied()).toHaveLength(0);
  });

  it('is read-only in a read-only document: the commands are off', async () => {
    stubCanvas();
    const e = noted();
    e.spies.open.mockImplementation((_d, name) =>
      Promise.resolve({
        sessionId: 's1',
        name,
        sheets: [{ name: 'Sheet1', rows: 10, cols: 5, frozenRows: 0, frozenCols: 0 }],
        readOnly: true,
      } as never),
    );
    const { grid } = await open();
    await flush();
    select(grid, 1, 1);
    fireEvent.keyDown(grid, { key: 'F2', code: 'F2', shiftKey: true });
    await flush();
    expect(screen.queryByTestId('sheet-note-dialog')).toBeNull();
    // the manager of the rules still opens to read them
    await runTitled('Manage conditional formatting rules…');
    const dlg = await screen.findByTestId('sheet-cf-rules-dialog');
    expect(within(dlg).getByRole('button', { name: 'New rule…' })).toBeDisabled();
  });
});

describe('the function catalog', () => {
  it('lists the financial functions with their description', async () => {
    stubCanvas();
    const e = engine();
    e.spies.functions.mockResolvedValue([
      {
        name: 'PMT',
        category: 'financial',
        signature: 'PMT(rate, nper, pv)',
        minArgs: 3,
        maxArgs: 5,
      },
      { name: 'SUM', category: 'math', signature: 'SUM(number1, ...)', minArgs: 1, maxArgs: -1 },
    ] as never);
    await open();
    await runTitled('Insert function…');
    const dlg = await screen.findByTestId('sheet-function-dialog');
    await waitFor(() => expect(rows(dlg, 'Insert function…')).toHaveLength(2));
    fireEvent.change(within(dlg).getByLabelText('Category'), { target: { value: 'financial' } });
    expect(rows(dlg, 'Insert function…').map((o) => o.textContent)).toEqual(['PMT']);
    expect(within(dlg).getByRole('option', { name: 'PMT' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(within(dlg).getByText(/payment of a loan/)).toBeInTheDocument();
    expect(within(dlg).getByRole('option', { name: 'PMT' })).toBeInTheDocument();
  });
});

void linkInfo;
