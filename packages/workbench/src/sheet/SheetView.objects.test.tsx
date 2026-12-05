import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, type SheetModel, type VaultInfo } from '../app/api';
import type { ChartInfo, PivotInfo, SparklineSet } from '../app/sheetModel';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { encodeBase64 } from '../util/base64';
import { HEADER_H, HEADER_W } from './model';
import { SheetView } from './SheetView';

let mock: WailsMock;
let vault: VaultInfo;

type Cells = Record<string, string>;

/** A small stand-in for the engine: cells, and the charts, pivot tables and sparklines the test lists. */
function fakeEngine(cells: Cells = {}) {
  const calls: SheetModel.Op[][] = [];
  const state = {
    charts: [] as ChartInfo[],
    pivots: [] as PivotInfo[],
    sparklines: { groups: [] } as SparklineSet,
    sheets: ['Sheet1'],
    refuse: '' as string,
  };
  const info = (): SheetModel.SheetInfo[] =>
    state.sheets.map((name) => ({ name, rows: 10, cols: 5, frozenRows: 0, frozenCols: 0 }));
  const cellsIn = (sheet: string, w: { r1: number; c1: number; r2: number; c2: number }) =>
    sheet !== 'Sheet1'
      ? []
      : Object.entries(cells)
          .map(([k, t]) => {
            const [r, c] = k.split(',').map(Number) as [number, number];
            return { r, c, t, k: Number.isNaN(Number(t)) ? 's' : 'n' };
          })
          .filter((x) => x.r >= w.r1 && x.r <= w.r2 && x.c >= w.c1 && x.c <= w.c2);
  const patch = (
    win: SheetModel.Window | null,
    flags: Partial<SheetModel.Patch>,
  ): SheetModel.Patch => ({
    cells: win ? cellsIn(win.sheet, win) : [],
    reload: false,
    sheets: info(),
    recalculated: 0,
    micros: 1,
    canUndo: true,
    canRedo: false,
    dirty: true,
    ...flags,
  });
  const spies = {
    open: vi
      .spyOn(api.sheet, 'open')
      .mockImplementation((_d, name) =>
        Promise.resolve({ sessionId: 's1', name, sheets: info(), readOnly: false } as never),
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
      .mockImplementation((_s, sheet, r1, c1, r2, c2) =>
        Promise.resolve(cellsIn(sheet, { r1, c1, r2, c2 })),
      ),
    styles: vi.spyOn(api.sheet, 'styles').mockResolvedValue([]),
    cell: vi.spyOn(api.sheet, 'cell').mockImplementation((_s, _sheet, r, c) => {
      const t = cells[r + ',' + c] ?? '';
      return Promise.resolve({ input: t, text: t } as never);
    }),
    charts: vi.spyOn(api.sheet, 'charts').mockImplementation(() => Promise.resolve(state.charts)),
    chartData: vi
      .spyOn(api.sheet, 'chartData')
      .mockImplementation((_s, id) =>
        Promise.resolve(state.charts.find((c) => c.id === id) as ChartInfo),
      ),
    pivots: vi.spyOn(api.sheet, 'pivots').mockImplementation(() => Promise.resolve(state.pivots)),
    sparklines: vi
      .spyOn(api.sheet, 'sparklines')
      .mockImplementation(() => Promise.resolve(state.sparklines)),
    apply: vi.spyOn(api.sheet, 'apply').mockImplementation((_s, ops, win) => {
      calls.push(ops);
      if (state.refuse) return Promise.reject(new Error(state.refuse));
      for (const op of ops) if (op.op === 'addSheet' && op.newName) state.sheets.push(op.newName);
      return Promise.resolve(patch(win, { chartsChanged: true, pivotsChanged: true }));
    }),
    undo: vi
      .spyOn(api.sheet, 'undo')
      .mockImplementation((_s, win) =>
        Promise.resolve(patch(win, { reload: true, chartsChanged: true, pivotsChanged: true })),
      ),
    redo: vi
      .spyOn(api.sheet, 'redo')
      .mockImplementation((_s, win) => Promise.resolve(patch(win, {}))),
    serialize: vi
      .spyOn(api.sheet, 'serialize')
      .mockImplementation(() => Promise.resolve(encodeBase64(new TextEncoder().encode('XLSX')))),
    close: vi.spyOn(api.sheet, 'close').mockResolvedValue(undefined),
  };
  return { spies, state, calls };
}

/** A canvas context that does not draw (the grid is a canvas; the charts are HTML over it). */
function stubCanvas() {
  const ctx = new Proxy(
    {},
    {
      get(_t, prop: string) {
        if (prop === 'measureText') return (s: string) => ({ width: s.length * 7 });
        return () => undefined;
      },
      set: () => true,
    },
  );
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as never);
}

const open = async (path = 'Budget.xlsx') => {
  mock.vaults.get(vault.id)?.binaries.set(path, encodeBase64(new TextEncoder().encode('XLSX')));
  const view = render(<SheetView vaultId={vault.id} path={path} />);
  const grid = await screen.findByRole('application');
  await screen.findByLabelText(/Cell reference/);
  return { ...view, grid };
};

const flush = () =>
  act(async () => {
    await new Promise((r) => setTimeout(r, 80));
  });

const at = (r: number, c: number) => ({
  clientX: HEADER_W + c * 64 + 8,
  clientY: HEADER_H + r * 20 + 5,
});

const column: ChartInfo = {
  id: 'xl/charts/chart1.xml',
  sheet: 'Sheet1',
  anchor: { kind: 'twoCell', from: { col: 4, row: 1 }, to: { col: 9, row: 11 } },
  chart: {
    format: 'c',
    kind: 'column',
    drawn: true,
    editable: true,
    plotVisOnly: true,
    title: 'Sales',
    legend: { pos: 'r' },
    plots: [
      {
        type: 'bar',
        dir: 'col',
        grouping: 'clustered',
        axisIds: [1, 2],
        series: [
          {
            idx: 0,
            order: 0,
            name: 'Q1',
            cat: { f: 'Sheet1!$A$2:$A$3', kind: 'str', str: ['North', 'South'] },
            val: { f: 'Sheet1!$B$2:$B$3', kind: 'num', num: [10, 20] },
          },
        ],
      },
    ],
    axes: [
      { id: 1, kind: 'cat', pos: 'b' },
      { id: 2, kind: 'val', pos: 'l', gridlines: true },
    ],
  },
};

const pivot: PivotInfo = {
  id: 'xl/pivotTables/pivotTable1.xml',
  name: 'Totals',
  sheet: 'Sheet1',
  location: { r1: 0, c1: 0, r2: 3, c2: 1 },
  area: { r1: 0, c1: 0, r2: 3, c2: 1 },
  source: { sheet: 'Data', ref: 'A1:C9' },
  fields: [
    { name: 'Region', subtotals: true, items: ['North', 'South'] },
    { name: 'Product', subtotals: true, items: ['A', 'B'] },
    { name: 'Amount', subtotals: true },
  ],
  rows: [0],
  cols: [],
  pages: [],
  data: [{ field: 2, fn: 'sum', name: 'Sum of Amount' }],
  rowGrandTotals: true,
  colGrandTotals: true,
  layout: 'compact',
};

let offKeys = (): void => undefined;
beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  vault = await api.vault.open('/vaults/Sheets');
  useAppStore.getState().setVault(vault);
  offKeys = installHotkeys();
  useAppStore.getState().openNote('Budget.xlsx');
  stubCanvas();
});
afterEach(async () => {
  cleanup();
  offKeys();
  await new Promise((r) => setTimeout(r, 20));
  vi.restoreAllMocks();
});

describe('the charts of a sheet', () => {
  it('are drawn over the grid, named for assistive technology, and read again after a change', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    expect(chart).toHaveAttribute('role', 'group');
    expect(chart).toHaveAttribute('aria-label', 'Sales (Clustered column)');
    expect(within(chart).getByRole('img')).toBeInTheDocument();
    // placed from its anchor: column E (4 x 64 px) and row 2 (20 px), clear of the headers
    expect(chart.style.left).toBe('256px');
    expect(chart.style.top).toBe('20px');
    expect(chart.style.width).toBe('320px');
    // a chart on another sheet is not on this one
    eng.state.charts = [column, { ...column, id: 'xl/charts/chart2.xml', sheet: 'Other' }];
    fireEvent.mouseDown(screen.getByRole('application'), at(0, 0));
    fireEvent.keyDown(screen.getByRole('application'), { key: 'x' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Escape' });
    expect(screen.getAllByTestId('sheet-chart')).toHaveLength(1);
  });

  it('are selected by a press, moved by a drag as a new anchor and by the arrow keys', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    fireEvent.mouseDown(chart, { button: 0, clientX: 300, clientY: 60 });
    await waitFor(() => expect(chart).toHaveClass('selected'));
    expect(chart.querySelectorAll('.sheet-chart-handle')).toHaveLength(8);
    fireEvent.mouseMove(window, { clientX: 300 + 64, clientY: 60 + 40 });
    fireEvent.mouseUp(window);
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    const op = eng.calls[0]![0]!;
    expect(op.op).toBe('moveChart');
    expect(op.chartId).toBe('xl/charts/chart1.xml');
    expect(op.chart?.anchor).toMatchObject({
      kind: 'twoCell',
      from: { col: 5, row: 3 },
      to: { col: 10, row: 13 },
    });
    // the keys: a cell to the left, and Shift resizes
    chart.focus();
    fireEvent.keyDown(chart, { key: 'ArrowLeft' });
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]![0]!.chart?.anchor).toMatchObject({ from: { col: 3 }, to: { col: 8 } });
    fireEvent.keyDown(chart, { key: 'ArrowDown', shiftKey: true });
    await waitFor(() => expect(eng.calls).toHaveLength(3));
    expect(eng.calls[2]![0]!.chart?.anchor).toMatchObject({
      from: { col: 4, row: 1 },
      to: { col: 9, row: 12 },
    });
  });

  it('are resized by a handle and deleted with the Delete key', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    fireEvent.mouseDown(chart, { button: 0, clientX: 300, clientY: 60 });
    fireEvent.mouseUp(window);
    const handle = await waitFor(() => {
      const h = chart.querySelector('.sheet-chart-handle.se');
      if (!h) throw new Error('no handle');
      return h;
    });
    fireEvent.mouseDown(handle, { button: 0, clientX: 580, clientY: 230 });
    fireEvent.mouseMove(window, { clientX: 580 + 64, clientY: 230 + 20 });
    fireEvent.mouseUp(window);
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]![0]!.chart?.anchor).toMatchObject({
      from: { col: 4, row: 1 },
      to: { col: 10, row: 12 },
    });
    chart.focus();
    fireEvent.keyDown(chart, { key: 'Delete' });
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]).toEqual([{ op: 'deleteChart', chartId: 'xl/charts/chart1.xml' }]);
  });

  it('open the pane with Enter and change the type, the title and the legend', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    chart.focus();
    fireEvent.keyDown(chart, { key: 'Enter' });
    const pane = await screen.findByTestId('sheet-chart-pane');
    fireEvent.change(within(pane).getByTestId('sheet-chart-type'), { target: { value: 'line' } });
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]).toEqual([
      { op: 'setChart', chartId: 'xl/charts/chart1.xml', chart: { type: 'line' } },
    ]);
    const title = within(pane).getByTestId('sheet-chart-title');
    fireEvent.change(title, { target: { value: 'Revenue' } });
    fireEvent.keyDown(title, { key: 'Enter' });
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]![0]!.chart).toEqual({ title: 'Revenue' });
    fireEvent.change(within(pane).getByTestId('sheet-chart-legend'), { target: { value: '' } });
    await waitFor(() => expect(eng.calls).toHaveLength(3));
    expect(eng.calls[2]![0]!.chart).toEqual({ legend: '' });
    // a series: its range and its color
    const values = within(pane).getByTestId('sheet-chart-values');
    expect(values).toHaveValue('Sheet1!$B$2:$B$3');
    fireEvent.change(values, { target: { value: 'Sheet1!$C$2:$C$3' } });
    fireEvent.blur(values);
    await waitFor(() => expect(eng.calls).toHaveLength(4));
    expect(eng.calls[3]![0]!.chart?.series).toEqual([{ from: 0, val: 'Sheet1!$C$2:$C$3' }]);
    const color = within(pane).getByLabelText('Color of series 1');
    fireEvent.change(color, { target: { value: '#ff0000' } });
    await waitFor(() => expect(eng.calls).toHaveLength(5));
    expect(eng.calls[4]![0]!.chart?.series).toEqual([{ from: 0, color: '#ff0000' }]);
  });

  it('say why a chart is not drawn or edited, and still move, resize and delete it', async () => {
    const eng = fakeEngine();
    eng.state.charts = [
      {
        ...column,
        chart: {
          ...column.chart!,
          kind: 'other',
          drawn: false,
          editable: false,
          reason: 'radar charts are kept, not drawn',
          plots: [{ type: 'radar', series: [{ idx: 0, order: 0 }] }],
        },
      },
    ];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    expect(
      within(chart).getByText('Chart not drawn: radar charts are kept, not drawn'),
    ).toBeInTheDocument();
    chart.focus();
    fireEvent.keyDown(chart, { key: 'Enter' });
    const pane = await screen.findByTestId('sheet-chart-pane');
    expect(within(pane).getByTestId('sheet-chart-reason')).toHaveTextContent(
      'radar charts are kept',
    );
    expect(within(pane).getByTestId('sheet-chart-type')).toBeDisabled();
    expect(within(pane).queryByTestId('sheet-chart-values')).toBeNull();
    // a title and a legend still go to the engine
    expect(within(pane).getByTestId('sheet-chart-title')).toBeEnabled();
    fireEvent.keyDown(chart, { key: 'ArrowRight' });
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]![0]!.op).toBe('moveChart');
  });

  it('show a chart that cannot be read as such, and leave it to be deleted', async () => {
    const eng = fakeEngine();
    eng.state.charts = [
      {
        id: 'xl/charts/chart9.xml',
        sheet: 'Sheet1',
        anchor: column.anchor,
        error: 'invalid-document: bad xml',
      },
    ];
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    expect(chart).toHaveAttribute('aria-label', 'Chart that cannot be read');
    expect(within(chart).getByText('invalid-document: bad xml')).toBeInTheDocument();
  });

  it('are not moved or deleted in a read-only document, but can be opened', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    eng.spies.open.mockImplementation((_d, name) =>
      Promise.resolve({
        sessionId: 's1',
        name,
        sheets: [{ name: 'Sheet1', rows: 10, cols: 5, frozenRows: 0, frozenCols: 0 }],
        readOnly: true,
        reason: 'x',
      } as never),
    );
    await open();
    const chart = await screen.findByTestId('sheet-chart');
    chart.focus();
    fireEvent.keyDown(chart, { key: 'Delete' });
    fireEvent.keyDown(chart, { key: 'ArrowRight' });
    fireEvent.keyDown(chart, { key: 'Enter' });
    const pane = await screen.findByTestId('sheet-chart-pane');
    expect(within(pane).getByTestId('sheet-chart-type')).toBeDisabled();
    expect(eng.calls).toHaveLength(0);
    expect(chart.querySelectorAll('.sheet-chart-handle')).toHaveLength(0);
  });

  it('follow an undo: the lists are read again', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    const { grid } = await open();
    await screen.findByTestId('sheet-chart');
    // an edit first, so there is something to undo
    fireEvent.keyDown(grid, { key: '4' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    await flush();
    const before = eng.spies.charts.mock.calls.length;
    eng.state.charts = [];
    fireEvent.keyDown(grid, { key: 'z', ctrlKey: true });
    await waitFor(() => expect(screen.queryByTestId('sheet-chart')).toBeNull());
    expect(eng.spies.charts.mock.calls.length).toBeGreaterThan(before);
  });
});

describe('the values of a chart', () => {
  it('are read again for the charts on the sheet when cells change, not the whole list', async () => {
    const eng = fakeEngine();
    eng.state.charts = [column];
    const { grid } = await open();
    await screen.findByTestId('sheet-chart');
    await flush();
    const lists = eng.spies.charts.mock.calls.length;
    // the cells under the chart change: the engine answers with new values for it
    const changed = structuredClone(column);
    changed.chart!.plots[0]!.series[0]!.val!.num = [99, 20];
    eng.state.charts = [changed];
    eng.spies.apply.mockImplementationOnce((_s, ops, win) => {
      eng.calls.push(ops);
      return Promise.resolve({
        cells: [],
        reload: false,
        sheets: [],
        canUndo: true,
        canRedo: false,
        dirty: true,
        ...(win ? {} : {}),
      } as never);
    });
    fireEvent.keyDown(grid, { key: '4' });
    fireEvent.keyDown(await screen.findByLabelText('Edit cell A1'), { key: 'Enter' });
    await waitFor(() =>
      expect(eng.spies.chartData).toHaveBeenCalledWith('s1', 'xl/charts/chart1.xml'),
    );
    expect(eng.spies.charts.mock.calls.length).toBe(lists);
    // the bar of the first value is drawn again with the new number
    await waitFor(() => {
      const titles = [
        ...screen.getByTestId('sheet-chart').querySelectorAll('rect[fill="#4472c4"] title'),
      ];
      expect(titles[0]?.textContent).toContain('99');
    });
  });
});

describe('inserting a chart', () => {
  const cells: Cells = {
    '0,1': 'Q1',
    '0,2': 'Q2',
    '1,0': 'North',
    '1,1': '10',
    '1,2': '20',
    '2,0': 'South',
    '2,1': '5',
    '2,2': '8',
  };

  it('shows the gallery with the numbers of the selection and sends addChart for the one chosen', async () => {
    const eng = fakeEngine(cells);
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(2, 2));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-chart-insert'));
    const dlg = await screen.findByTestId('sheet-chart-dialog');
    await waitFor(() =>
      expect(within(dlg).getByTestId('sheet-chart-preview').querySelector('svg')).not.toBeNull(),
    );
    // every type is a choice, each drawn from the selection
    expect(within(dlg).getAllByRole('radio')).toHaveLength(18);
    fireEvent.click(within(dlg).getByTestId('sheet-chart-type-line'));
    fireEvent.change(within(dlg).getByTestId('sheet-chart-new-title'), {
      target: { value: 'Trend' },
    });
    fireEvent.click(within(dlg).getByRole('button', { name: 'Insert' }));
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]).toEqual([
      {
        op: 'addChart',
        sheet: 'Sheet1',
        range: { r1: 0, c1: 0, r2: 2, c2: 2 },
        chart: { type: 'line', seriesInRows: false, legend: 'r', title: 'Trend' },
      },
    ]);
    await waitFor(() => expect(screen.queryByTestId('sheet-chart-dialog')).toBeNull());
  });

  it('selects the chart that was added and opens its pane', async () => {
    const eng = fakeEngine(cells);
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(2, 2));
    fireEvent.mouseUp(window);
    fireEvent.keyDown(grid, { key: 'F1', altKey: true });
    const dlg = await screen.findByTestId('sheet-chart-dialog');
    eng.spies.apply.mockImplementationOnce((_s, ops, win) => {
      eng.calls.push(ops);
      eng.state.charts = [column];
      return Promise.resolve({
        cells: [],
        reload: false,
        sheets: [],
        canUndo: true,
        canRedo: false,
        dirty: true,
        chartsChanged: true,
        ...(win ? {} : {}),
      } as never);
    });
    fireEvent.click(within(dlg).getByRole('button', { name: 'Insert' }));
    await screen.findByTestId('sheet-chart-pane');
    expect(screen.getByTestId('sheet-chart')).toHaveClass('selected');
  });

  it('says so when the selection has no numbers, and does not insert', async () => {
    fakeEngine({ '0,0': 'a', '0,1': 'b' });
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(0, 1));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-chart-insert'));
    const dlg = await screen.findByTestId('sheet-chart-dialog');
    await waitFor(() =>
      expect(within(dlg).getByText('The selection has no numbers to draw.')).toBeInTheDocument(),
    );
    expect(within(dlg).getByRole('button', { name: 'Insert' })).toBeDisabled();
  });
});

describe('the pivot tables of a sheet', () => {
  it('protect their cells: a key press says which table they belong to', async () => {
    const eng = fakeEngine();
    eng.state.pivots = [pivot];
    const { grid } = await open();
    await waitFor(() => expect(eng.spies.pivots).toHaveBeenCalled());
    await flush();
    fireEvent.keyDown(grid, { key: 'x' });
    expect(
      await screen.findByText(/These cells belong to the pivot table "Totals"/),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText('Edit cell A1')).toBeNull();
    // the engine's own refusal reads the same
    fireEvent.mouseDown(grid, at(8, 3));
    eng.state.refuse =
      'invalid-document: the cells belong to the pivot table "Totals": change it with setPivot or refresh it';
    fireEvent.keyDown(grid, { key: 'Delete' });
    expect(
      await screen.findAllByText(
        /These cells belong to the pivot table "Totals": change it from its fields pane/,
      ),
    ).not.toHaveLength(0);
  });

  it('open the Fields pane at the table and put a field in a zone with one command', async () => {
    const eng = fakeEngine();
    eng.state.pivots = [pivot];
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, at(1, 0));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-pivot-fields'));
    const pane = await screen.findByTestId('sheet-pivot-pane');
    expect(
      within(within(pane).getByTestId('sheet-pivot-zone-rows')).getByText('Region'),
    ).toBeInTheDocument();
    expect(
      within(within(pane).getByTestId('sheet-pivot-zone-data')).getByText('Sum of Amount'),
    ).toBeInTheDocument();
    fireEvent.change(within(pane).getByTestId('sheet-pivot-place-1'), {
      target: { value: 'cols' },
    });
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]).toEqual([
      {
        op: 'setPivot',
        pivotId: 'xl/pivotTables/pivotTable1.xml',
        pivot: {
          rows: [0],
          cols: [1],
          pages: [],
          data: [{ field: 2, fn: 'sum', name: 'Sum of Amount' }],
        },
      },
    ]);
    fireEvent.change(within(pane).getByTestId('sheet-pivot-fn'), { target: { value: 'average' } });
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]![0]!.pivot).toEqual({ data: [{ field: 2, fn: 'average', name: '' }] });
  });

  it('hide an item, sort a field and set a page filter', async () => {
    const eng = fakeEngine();
    eng.state.pivots = [{ ...pivot, pages: [{ field: 1 }], rows: [0] }];
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-pivot-fields'));
    const pane = await screen.findByTestId('sheet-pivot-pane');
    const rows = within(pane).getByTestId('sheet-pivot-zone-rows');
    fireEvent.click(within(rows).getByText('Field settings'));
    fireEvent.click(within(rows).getByRole('checkbox', { name: 'South' }));
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]![0]!.pivot).toEqual({ fields: [{ field: 0, hidden: ['South'] }] });
    fireEvent.change(within(rows).getByLabelText('Sort'), { target: { value: 'desc' } });
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]![0]!.pivot).toEqual({ fields: [{ field: 0, sort: 'desc' }] });
    const pages = within(pane).getByTestId('sheet-pivot-zone-pages');
    fireEvent.change(within(pages).getByLabelText('Show'), { target: { value: 'B' } });
    await waitFor(() => expect(eng.calls).toHaveLength(3));
    expect(eng.calls[2]![0]!.pivot).toEqual({ pages: [{ field: 1, item: 'B' }] });
  });

  it('flag a stale table, refresh it from its badge, and refresh them all', async () => {
    const eng = fakeEngine();
    eng.state.pivots = [{ ...pivot, stale: true }];
    await open();
    const badge = await screen.findByTestId('sheet-pivot-stale-badge');
    expect(badge).toHaveTextContent('Totals: refresh');
    fireEvent.click(badge);
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]).toEqual([
      { op: 'refreshPivot', pivotId: 'xl/pivotTables/pivotTable1.xml' },
    ]);
    fireEvent.click(screen.getByTestId('sheet-pivot-refresh-all'));
    await waitFor(() => expect(eng.calls).toHaveLength(2));
    expect(eng.calls[1]).toEqual([{ op: 'refreshPivot', pivotId: '' }]);
  });

  it('show why a table is read-only and do not offer to change it', async () => {
    const eng = fakeEngine();
    eng.state.pivots = [{ ...pivot, readOnlyReason: 'it has a calculated field' }];
    const { grid } = await open();
    await flush();
    fireEvent.mouseDown(grid, at(1, 0));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-pivot-fields'));
    const pane = await screen.findByTestId('sheet-pivot-pane');
    expect(within(pane).getByTestId('sheet-pivot-reason')).toHaveTextContent(
      'it has a calculated field',
    );
    expect(within(pane).getByTestId('sheet-pivot-place-1')).toBeDisabled();
    expect(within(pane).getByTestId('sheet-pivot-refresh')).toBeDisabled();
    expect(eng.calls).toHaveLength(0);
  });

  it('are made from the selection into a new sheet, with the first fields chosen', async () => {
    const cells: Cells = {
      '0,0': 'Region',
      '0,1': 'Amount',
      '1,0': 'North',
      '1,1': '10',
      '2,0': 'South',
      '2,1': '5',
    };
    const eng = fakeEngine(cells);
    const { grid } = await open();
    fireEvent.mouseDown(grid, at(0, 0));
    fireEvent.mouseMove(window, at(2, 1));
    fireEvent.mouseUp(window);
    fireEvent.click(await screen.findByTestId('sheet-pivot-insert'));
    const dlg = await screen.findByTestId('sheet-pivot-dialog');
    expect(within(dlg).getByTestId('sheet-pivot-source')).toHaveValue('Sheet1!A1:B3');
    await waitFor(() => expect(within(dlg).getByTestId('sheet-pivot-row')).toHaveValue('0'));
    expect(within(dlg).getByTestId('sheet-pivot-value')).toHaveValue('1');
    fireEvent.click(within(dlg).getByRole('button', { name: 'Insert' }));
    await waitFor(() => expect(eng.calls).toHaveLength(1));
    expect(eng.calls[0]).toEqual([
      { op: 'addSheet', newName: 'Pivot 1', index: 1 },
      {
        op: 'addPivot',
        sheet: 'Pivot 1',
        row: 0,
        col: 0,
        pivot: { source: 'Sheet1!A1:B3', rows: [0], cols: [], data: [{ field: 1, fn: 'sum' }] },
      },
    ]);
  });

  it('refuse a source that is not a range with data', async () => {
    fakeEngine({ '0,0': 'x' });
    await open();
    fireEvent.click(await screen.findByTestId('sheet-pivot-insert'));
    const dlg = await screen.findByTestId('sheet-pivot-dialog');
    fireEvent.change(within(dlg).getByTestId('sheet-pivot-source'), {
      target: { value: 'nonsense' },
    });
    expect(await within(dlg).findByRole('alert')).toHaveTextContent('The source must be a range');
    expect(within(dlg).getByRole('button', { name: 'Insert' })).toBeDisabled();
  });
});

describe('the sparklines of a sheet', () => {
  it('are asked for the sheet in front and again for the next one', async () => {
    const eng = fakeEngine();
    eng.state.sparklines = {
      groups: [
        {
          type: 'line',
          displayEmptyCellsAs: 'gap',
          lineWeight: 0.75,
          minAxis: 'individual',
          maxAxis: 'individual',
          sparklines: [{ f: 'Sheet1!A1:C1', row: 0, col: 3, points: [1, 2, 3] }],
        },
      ],
    };
    await open();
    await waitFor(() => expect(eng.spies.sparklines).toHaveBeenCalledWith('s1', 'Sheet1'));
  });
});
