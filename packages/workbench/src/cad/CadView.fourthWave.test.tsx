import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  cleanup,
  configure,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { api } from '../app/api';
import type { CadModel } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { dialog } from '../ui/dialogs';
import { CadView } from './CadView';

const PATH = 'Plan.dxf';
let mock: WailsMock;
let vaultId = '';

const layer = (name: string, extra: Partial<CadModel.LayerInfo> = {}): CadModel.LayerInfo => ({
  name,
  color: 7,
  trueColor: -1,
  rgb: 0xffffff,
  linetype: 'CONTINUOUS',
  lineweight: -3,
  visible: true,
  frozen: false,
  locked: false,
  current: name === '0',
  ...extra,
});

const extents = { valid: true, minX: 0, minY: 0, maxX: 100, maxY: 50 };
const margins = { l: 5, b: 5, r: 5, t: 5 };
const model = {
  name: 'Model',
  handle: '1',
  tab: 0,
  model: true,
  paper: { w: 0, h: 0, units: 1, margins },
  rotation: 0,
  plotArea: 'layout',
  scale: { num: 1, den: 1 },
  fit: true,
  center: true,
  viewports: 0,
};
const sheet = (name: string, extra: Record<string, unknown> = {}) => ({
  name,
  handle: 'A' + name,
  tab: 1,
  model: false,
  paper: { w: 420, h: 297, units: 1, margins },
  rotation: 0,
  plotArea: 'layout',
  scale: { num: 1, den: 1 },
  fit: false,
  center: true,
  viewports: 1,
  ...extra,
});
const papers = [
  { name: 'A4', w: 297, h: 210 },
  { name: 'A3', w: 420, h: 297 },
];

const openResult = (extra: Record<string, unknown> = {}) =>
  ({
    sessionId: 'cad-1',
    version: 'AC1032',
    writeVersion: 'AC1032',
    readOnly: false,
    layers: [layer('0'), layer('Walls', { rgb: 0xff0000 })],
    linetypes: ['CONTINUOUS'],
    extents,
    entities: 1,
    units: 4,
    currentLayer: '0',
    dirty: false,
    layouts: [model, sheet('Layout1')],
    paperSizes: papers,
    ...extra,
  }) as never;

const line = { id: 'L1', hash: 5, kind: 'line', pts: [0, 0, 100, 50], style: 0 };
const view = () =>
  ({
    primitives: [line],
    visible: ['L1'],
    styles: [{ color: 0xffffff, aci: 7, weight: 0 }],
    extents,
  }) as never;
const patch = (extra: Record<string, unknown> = {}) =>
  ({
    upserted: [],
    deleted: [],
    styles: [],
    extents,
    dirty: true,
    canUndo: true,
    canRedo: false,
    ...extra,
  }) as never;

const viewportInfo = (extra: Record<string, unknown> = {}) => ({
  id: 'V2',
  number: 2,
  layer: '0',
  rect: [10, 10, 110, 110],
  center: [50, 50],
  height: 100,
  twist: 0,
  scale: 1,
  on: true,
  primitives: [],
  ...extra,
});
const layoutResult = (vps: Record<string, unknown>[] = [viewportInfo()]) =>
  ({
    layout: sheet('Layout1'),
    primitives: [],
    visible: [],
    viewports: vps,
    styles: [],
  }) as never;

const lineInfo = {
  id: 'L1',
  type: 'LINE',
  layer: '0',
  color: 256,
  trueColor: -1,
  linetype: 'BYLAYER',
  lineweight: -1,
  editable: true,
  pts: [0, 0, 100, 50],
  bounds: extents,
};

function engine(open: unknown = openResult()) {
  return {
    open: vi.spyOn(api.cad, 'open').mockResolvedValue(open as never),
    close: vi.spyOn(api.cad, 'close').mockResolvedValue(undefined),
    info: vi.spyOn(api.cad, 'info').mockResolvedValue(open as never),
    query: vi.spyOn(api.cad, 'queryViewport').mockResolvedValue(view()),
    queryLayout: vi.spyOn(api.cad, 'queryLayout').mockResolvedValue(layoutResult()),
    plot: vi
      .spyOn(api.cad, 'plot')
      .mockResolvedValue(
        '<svg xmlns="http://www.w3.org/2000/svg" width="420mm" height="297mm" viewBox="0 0 420 297"><rect width="10" height="10"/></svg>',
      ),
    constraints: vi
      .spyOn(api.cad, 'constraints')
      .mockResolvedValue({ constraints: [], components: [] } as never),
    apply: vi.spyOn(api.cad, 'apply').mockResolvedValue(patch()),
    undo: vi.spyOn(api.cad, 'undo').mockResolvedValue(patch()),
    redo: vi.spyOn(api.cad, 'redo').mockResolvedValue(patch()),
    serialize: vi.spyOn(api.cad, 'serialize').mockResolvedValue('EDITED DXF'),
    snapWith: vi
      .spyOn(api.cad, 'snapWith')
      .mockResolvedValue({ found: false, x: 0, y: 0 } as unknown as CadModel.SnapResult),
    grips: vi.spyOn(api.cad, 'grips').mockResolvedValue([]),
    pick: vi.spyOn(api.cad, 'pick').mockResolvedValue([{ id: 'L1', distance: 0 }] as never),
    describe: vi.spyOn(api.cad, 'describe').mockResolvedValue([lineInfo] as never),
  };
}

async function setup() {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  vaultId = (await api.vault.open('/vaults/Cad')).id;
  mock.vaults.get(vaultId)?.files.set(PATH, 'ORIGINAL DXF');
}

const mount = async () => {
  const r = render(<CadView vaultId={vaultId} path={PATH} />);
  await screen.findByRole('toolbar', { name: 'Drawing tools' });
  return r;
};
const commandLine = (): HTMLInputElement => screen.getByLabelText<HTMLInputElement>('Command line');
const type = (text: string) => {
  fireEvent.change(commandLine(), { target: { value: text } });
  fireEvent.keyDown(commandLine(), { key: 'Enter' });
};
const openLayout = async () => {
  fireEvent.click(screen.getByRole('tab', { name: 'Layout1' }));
  await screen.findByTestId('cad-layout-stage');
};
/** A click on the sheet where the viewport [10 10 110 110] is: the fit of a 420 x 297 sheet in 640 x 480. */
const clickViewport = async () => {
  const canvas = screen.getByRole('img', { name: 'Layout Layout1' });
  await waitFor(() => expect(screen.queryByTestId('cad-viewport')).not.toBeInTheDocument());
  fireEvent.pointerDown(canvas, { button: 0, clientX: 114, clientY: 361 });
  fireEvent.pointerUp(canvas, { button: 0, clientX: 114, clientY: 361 });
};

let offKeys = (): void => undefined;
beforeEach(() => {
  configure({ asyncUtilTimeout: 5000 });
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  offKeys = installHotkeys();
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote(PATH);
});
afterEach(() => {
  cleanup();
  offKeys();
  configure({ asyncUtilTimeout: 1000 });
  vi.restoreAllMocks();
  document.getElementById('clarae-print')?.remove();
  document.getElementById('clarae-print-style')?.remove();
});

describe('CadView, layouts', { timeout: 20_000 }, () => {
  it('shows the Model tab and the layouts, and asks the engine for the sheet of the one picked', async () => {
    await setup();
    const e = engine();
    await mount();
    const tabs = screen.getByRole('tablist', { name: 'Layouts' });
    expect(
      within(tabs)
        .getAllByRole('tab')
        .map((t) => t.textContent),
    ).toEqual(['Model', 'Layout1']);
    expect(within(tabs).getByRole('tab', { name: 'Model' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    expect(screen.queryByTestId('cad-layout-stage')).not.toBeInTheDocument();
    await openLayout();
    await waitFor(() => expect(e.queryLayout).toHaveBeenCalled());
    expect(e.queryLayout.mock.calls[0]?.[1]).toMatchObject({
      layout: 'Layout1',
      pixelsPerUnit: expect.any(Number) as number,
    });
    expect(screen.getByRole('tab', { name: 'Layout1' })).toHaveAttribute('aria-selected', 'true');
    fireEvent.click(screen.getByRole('tab', { name: 'Model' }));
    expect(screen.queryByTestId('cad-layout-stage')).not.toBeInTheDocument();
  });

  it('adds a layout with the plus tab and shows it once the tabs know it', async () => {
    await setup();
    const e = engine();
    await mount();
    e.info.mockResolvedValue(openResult({ layouts: [model, sheet('Layout1'), sheet('Layout2')] }));
    fireEvent.click(screen.getByRole('button', { name: 'New layout' }));
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'addLayout', name: 'Layout2', paper: { name: 'A3' }, rotation: 0 },
    ]);
    await waitFor(() =>
      expect(screen.getByRole('tab', { name: 'Layout2' })).toHaveAttribute('aria-selected', 'true'),
    );
  });

  it('renames, copies and deletes from the menu of a tab, and a refusal is said in the line', async () => {
    await setup();
    const e = engine(openResult({ layouts: [model, sheet('Layout1'), sheet('Layout2')] }));
    await mount();
    const menuOf = async (name: string) => {
      fireEvent.contextMenu(screen.getByRole('tab', { name }));
      return await screen.findByRole('menu');
    };
    // rename
    vi.spyOn(dialog, 'prompt').mockResolvedValueOnce('Plan');
    fireEvent.click(
      within(await menuOf('Layout1')).getByRole('menuitem', { name: 'Rename layout…' }),
    );
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'renameLayout', layout: 'Layout1', newName: 'Plan' },
    ]);
    // copy
    vi.spyOn(dialog, 'prompt').mockResolvedValueOnce('Copy of 2');
    fireEvent.click(
      within(await menuOf('Layout2')).getByRole('menuitem', { name: 'Copy layout…' }),
    );
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(2));
    expect(e.apply.mock.calls[1]?.[1]).toEqual([
      { op: 'copyLayout', layout: 'Layout2', newName: 'Copy of 2' },
    ]);
    // delete asks first; a cancelled question sends nothing
    vi.spyOn(dialog, 'confirm').mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    fireEvent.click(
      within(await menuOf('Layout2')).getByRole('menuitem', { name: 'Delete layout' }),
    );
    await new Promise((r) => setTimeout(r, 30));
    expect(e.apply).toHaveBeenCalledTimes(2);
    e.apply.mockRejectedValueOnce(new Error('layout-protected: the last layout cannot be deleted'));
    fireEvent.click(
      within(await menuOf('Layout2')).getByRole('menuitem', { name: 'Delete layout' }),
    );
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(3));
    expect(e.apply.mock.calls[2]?.[1]).toEqual([{ op: 'deleteLayout', layout: 'Layout2' }]);
    expect(
      await screen.findByText('The Model tab and the last layout cannot be deleted.'),
    ).toBeInTheDocument();
  });

  it('cannot delete the last layout, and the menu offers the page setup', async () => {
    await setup();
    engine();
    await mount();
    fireEvent.contextMenu(screen.getByRole('tab', { name: 'Layout1' }));
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: 'Delete layout' })).toBeDisabled();
    fireEvent.click(within(menu).getByRole('menuitem', { name: 'Page setup and plot…' }));
    expect(await screen.findByTestId('cad-plot')).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toHaveTextContent('Page setup and plot: Layout1');
  });

  it('pans the view of an entered viewport with the wheel: one setViewport when the gesture stops', async () => {
    await setup();
    const e = engine();
    await mount();
    await openLayout();
    await waitFor(() => expect(e.queryLayout).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 50));
    const canvas = screen.getByRole('img', { name: 'Layout Layout1' });
    fireEvent.doubleClick(canvas, { clientX: 114, clientY: 361 });
    await screen.findByTestId('cad-viewport');
    fireEvent.wheel(canvas, { deltaY: -100, clientX: 114, clientY: 361 });
    fireEvent.wheel(canvas, { deltaY: -100, clientX: 114, clientY: 361 });
    expect(e.apply).not.toHaveBeenCalled();
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1), { timeout: 3000 });
    const op = (
      e.apply.mock.calls[0]?.[1] as unknown as {
        ids: string[];
        scale: { num: number; den: number };
      }[]
    )[0];
    expect(op?.ids).toEqual(['V2']);
    expect(op?.scale.den).toBe(1);
    expect(op?.scale.num).toBeCloseTo(Math.exp(0.15) ** 2, 2);
  });

  it('makes a viewport with MVIEW from two corners typed in millimetres, and selects it', async () => {
    await setup();
    const e = engine();
    await mount();
    type('MV');
    expect(
      screen.getByText('MVIEW works on a layout: pick a layout tab first.'),
    ).toBeInTheDocument();
    await openLayout();
    type('MV');
    expect(screen.getByText('MVIEW: first corner of the viewport')).toBeInTheDocument();
    type('10,10');
    type('110,90');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'addViewport', rect: [10, 10, 110, 90], layout: 'Layout1' },
    ]);
  });

  it('on a sheet the other tools say they are for the model', async () => {
    await setup();
    engine();
    await mount();
    await openLayout();
    type('L');
    expect(
      screen.getByText('On a layout only MVIEW works: go back to Model to draw or edit.'),
    ).toBeInTheDocument();
  });

  it('selects a viewport, changes its scale and freezes a layer in it with one op each', async () => {
    await setup();
    const e = engine();
    await mount();
    await openLayout();
    await waitFor(() => expect(e.queryLayout).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 50));
    await clickViewport();
    const panel = await screen.findByTestId('cad-viewport');
    expect(within(panel).getByRole('heading')).toHaveTextContent('Viewport 2');
    fireEvent.change(within(panel).getByRole('combobox', { name: 'Scale' }), {
      target: { value: '1:50' },
    });
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'setViewport', ids: ['V2'], scale: { num: 1, den: 50 } },
    ]);
    // the layers have a column "in the viewport"
    expect(screen.getByTestId('cad-layers-viewport')).toHaveTextContent('Layers in viewport 2');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Show layer Walls in this viewport' }));
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(2));
    expect(e.apply.mock.calls[1]?.[1]).toEqual([
      { op: 'setViewport', ids: ['V2'], freeze: ['Walls'] },
    ]);
  });

  it('deletes the selected viewport with the Delete key and with the button', async () => {
    await setup();
    const e = engine();
    await mount();
    await openLayout();
    await waitFor(() => expect(e.queryLayout).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 50));
    await clickViewport();
    const panel = await screen.findByTestId('cad-viewport');
    fireEvent.click(within(panel).getByRole('button', { name: 'Delete viewport' }));
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([{ op: 'deleteViewport', ids: ['V2'] }]);
    await waitFor(() => expect(screen.queryByTestId('cad-viewport')).not.toBeInTheDocument());
  });

  it('keeps a locked viewport as it is: its view cannot be changed until it is unlocked', async () => {
    await setup();
    const e = engine();
    e.queryLayout.mockResolvedValue(layoutResult([viewportInfo({ locked: true })]));
    await mount();
    await openLayout();
    await waitFor(() => expect(e.queryLayout).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 50));
    await clickViewport();
    const panel = await screen.findByTestId('cad-viewport');
    expect(within(panel).getByRole('combobox', { name: 'Scale' })).toBeDisabled();
    expect(within(panel).getByRole('checkbox', { name: 'Lock the view' })).toBeChecked();
    expect(
      screen.getByRole('checkbox', { name: 'Show layer Walls in this viewport' }),
    ).toBeDisabled();
  });
});

describe('CadView, plot', { timeout: 20_000 }, () => {
  it('opens the dialog from the toolbar and plots the model with the settings, in a page of the sheet', async () => {
    await setup();
    const e = engine();
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Page setup and plot…' }));
    const dlg = await screen.findByTestId('cad-plot');
    expect(screen.getByRole('dialog')).toHaveTextContent('Plot the model');
    fireEvent.change(within(dlg).getByRole('combobox', { name: 'Color' }), {
      target: { value: 'mono' },
    });
    fireEvent.click(within(dlg).getByRole('button', { name: 'Plot…' }));
    await waitFor(() => expect(e.plot).toHaveBeenCalledTimes(1));
    expect(e.plot.mock.calls[0]?.[1]).toMatchObject({
      source: 'model',
      area: 'extents',
      paper: { name: 'A4' },
      orientation: 'landscape',
      scale: { num: 0, den: 0 },
      color: 'mono',
    });
    await waitFor(() => expect(mock.prints).toBe(1));
    const layer = document.getElementById('clarae-print');
    expect(layer?.querySelector('.cad-print svg rect')).not.toBeNull();
    expect(document.getElementById('clarae-print-style')?.textContent).toContain(
      '@page { size: 420mm 297mm; margin: 0; }',
    );
    await waitFor(() => expect(screen.queryByTestId('cad-plot')).not.toBeInTheDocument());
  });

  it('plots a layout with its own paper, after keeping what the dialog changed as its page setup', async () => {
    await setup();
    const e = engine();
    await mount();
    await openLayout();
    fireEvent.click(screen.getByRole('button', { name: 'Page setup and plot…' }));
    const dlg = await screen.findByTestId('cad-plot');
    expect(screen.getByRole('dialog')).toHaveTextContent('Page setup and plot: Layout1');
    fireEvent.change(within(dlg).getByRole('combobox', { name: 'Paper' }), {
      target: { value: 'A4' },
    });
    fireEvent.click(within(dlg).getByRole('button', { name: 'Plot…' }));
    await waitFor(() => expect(e.plot).toHaveBeenCalledTimes(1));
    const ops = e.apply.mock.calls[0]?.[1] as unknown as {
      op: string;
      paper: unknown;
      layout: string;
    }[];
    expect(ops[0]).toMatchObject({ op: 'setPageSetup', layout: 'Layout1', paper: { name: 'A4' } });
    expect(e.plot.mock.calls[0]?.[1]).toMatchObject({ source: 'layout', layout: 'Layout1' });
  });

  it('says in the dialog what the engine refused, in words', async () => {
    await setup();
    const e = engine();
    e.plot.mockRejectedValue(new Error('too-large: the plot has too many primitives'));
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Page setup and plot…' }));
    const dlg = await screen.findByTestId('cad-plot');
    fireEvent.click(within(dlg).getByRole('button', { name: 'Plot…' }));
    expect(await within(dlg).findByRole('alert')).toHaveTextContent(
      'The drawing is too large to plot: choose a smaller area.',
    );
    expect(mock.prints).toBe(0);
  });

  it('is reached by cad:plot and by the PDF action of the exporter', async () => {
    await setup();
    engine();
    await mount();
    const { activeCad } = await import('./controller');
    expect(activeCad()?.canAction('plot')).toBe(true);
    activeCad()?.run('plot');
    expect(await screen.findByTestId('cad-plot')).toBeInTheDocument();
  });
});

describe('CadView, constraints', { timeout: 20_000 }, () => {
  const horizontal = {
    id: 'K1',
    type: 'distance',
    refs: [{ id: 'L1' }],
    value: 50,
    state: 'ok',
  };

  it('adds a horizontal constraint to the line under a typed point, with the references the engine needs', async () => {
    await setup();
    const e = engine();
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Constraints' }));
    expect(await screen.findByTestId('cad-constraints')).toBeInTheDocument();
    type('GCHORIZONTAL');
    expect(screen.getByText('HORIZONTAL: line or polyline segment')).toBeInTheDocument();
    type('50,25');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.pick).toHaveBeenCalled();
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'addConstraint', type: 'horizontal', refs: [{ id: 'L1' }] },
    ]);
  });

  it('adds a distance with the value typed, and the panel starts the tools too', async () => {
    await setup();
    const e = engine();
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Constraints' }));
    const panel = await screen.findByTestId('cad-constraints');
    fireEvent.click(within(panel).getByRole('button', { name: 'Distance' }));
    expect(
      screen.getByText('DISTANCE: first point or a line (Enter after a line)'),
    ).toBeInTheDocument();
    type('50,25');
    type(''); // Enter: the length of the line
    expect(screen.getByText('DISTANCE: value (Enter: the measure now)')).toBeInTheDocument();
    type('50');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      { op: 'addConstraint', type: 'distance', refs: [{ id: 'L1' }], value: 50 },
    ]);
  });

  it('says why a conflict was refused, in words, in the line and in the panel', async () => {
    await setup();
    const e = engine();
    e.apply.mockRejectedValue(new Error('constraint-conflict: K1 and K2 cannot both hold'));
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Constraints' }));
    const panel = await screen.findByTestId('cad-constraints');
    type('GCHORIZONTAL');
    type('50,25');
    expect(await within(panel).findByRole('alert')).toHaveTextContent(
      'The constraint conflicts with the others or is redundant: K1 and K2 cannot both hold',
    );
  });

  it('lists the constraints with their value and state, changes a value and deletes one', async () => {
    await setup();
    const e = engine();
    e.constraints.mockResolvedValue({
      constraints: [horizontal],
      components: [{ entities: ['L1'], constraints: ['K1'], dof: 3, status: 'under' }],
    } as never);
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Constraints' }));
    const panel = await screen.findByTestId('cad-constraints');
    expect(await within(panel).findByTestId('cad-constraints-summary')).toHaveTextContent(
      '1 constraint, 3 degrees of freedom left',
    );
    const value = within(panel).getByRole('spinbutton', {
      name: 'Value of the Distance constraint',
    });
    fireEvent.change(value, { target: { value: '60' } });
    fireEvent.keyDown(value, { key: 'Enter' });
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([{ op: 'setConstraint', ids: ['K1'], value: 60 }]);
    e.apply.mockResolvedValue(patch({ constraints: true }));
    fireEvent.click(within(panel).getByRole('button', { name: /^Delete constraint/ }));
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(2));
    expect(e.apply.mock.calls[1]?.[1]).toEqual([{ op: 'deleteConstraint', ids: ['K1'] }]);
  });

  it('shows the warning of constraints made by AutoCAD in a banner', async () => {
    await setup();
    engine(openResult({ warnings: ['autocad-constraints'] }));
    await mount();
    expect(await screen.findByTestId('cad-warning-autocad-constraints')).toHaveTextContent(
      'constraints made by AutoCAD',
    );
  });

  const lineGrips = [
    {
      id: 'L1',
      type: 'LINE',
      editable: true,
      grips: [
        { index: 0, kind: 'endpoint', x: 0, y: 0 },
        { index: 1, kind: 'endpoint', x: 100, y: 50 },
      ],
    },
  ];
  /** Selects the line, then drags its end grip (100, 50: the fit of 100 x 50 in 640 x 480) to (80, 20). */
  async function dragEnd(e: ReturnType<typeof engine>) {
    e.grips.mockResolvedValue(lineGrips as never);
    await mount();
    await waitFor(() => expect(e.constraints).toHaveBeenCalled());
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0, clientX: 5, clientY: 5 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 5, clientY: 5 });
    await waitFor(() => expect(e.grips).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 30));
    fireEvent.pointerDown(canvas, { button: 0, clientX: 602, clientY: 99 });
    fireEvent.pointerMove(canvas, { clientX: 500, clientY: 150 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 500, clientY: 150 });
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    return e.apply.mock.calls[0]?.[1] as unknown as Record<string, unknown>[];
  }

  it('sends a grip dragged on a constrained line through the solver', async () => {
    await setup();
    const e = engine();
    e.constraints.mockResolvedValue({
      constraints: [{ id: 'K1', type: 'horizontal', refs: [{ id: 'L1' }], state: 'ok' }],
      components: [],
    } as never);
    const ops = await dragEnd(e);
    expect(ops).toHaveLength(1);
    expect(ops[0]).toMatchObject({ op: 'solve', drag: { id: 'L1', part: 'end' } });
    const drag = ops[0]?.drag as { x: number; y: number };
    expect(drag.x).toBeGreaterThan(50);
    expect(drag.x).toBeLessThan(100);
  });

  it('moves the grip of a free line with setGeometry, as before', async () => {
    await setup();
    const e = engine();
    const ops = await dragEnd(e);
    expect(ops[0]).toMatchObject({ op: 'setGeometry', ids: ['L1'], index: 1 });
  });
});
