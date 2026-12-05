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
    ...extra,
  }) as never;

const line = { id: 'L1', hash: 5, kind: 'line', pts: [0, 0, 100, 50], style: 0 };
const view = (extra: Record<string, unknown> = {}) =>
  ({
    primitives: [line],
    visible: ['L1'],
    styles: [{ color: 0xffffff, aci: 7, weight: 0 }],
    extents,
    ...extra,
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

function engine(opts: { open?: unknown } = {}) {
  return {
    open: vi.spyOn(api.cad, 'open').mockResolvedValue((opts.open ?? openResult()) as never),
    openData: vi
      .spyOn(api.cad, 'openData')
      .mockResolvedValue(openResult({ readOnly: true, reasonCode: 'binary' })),
    close: vi.spyOn(api.cad, 'close').mockResolvedValue(undefined),
    query: vi.spyOn(api.cad, 'queryViewport').mockResolvedValue(view()),
    apply: vi.spyOn(api.cad, 'apply').mockResolvedValue(patch({ added: ['N1'] })),
    undo: vi.spyOn(api.cad, 'undo').mockResolvedValue(patch({ canUndo: false, canRedo: true })),
    redo: vi.spyOn(api.cad, 'redo').mockResolvedValue(patch()),
    serialize: vi.spyOn(api.cad, 'serialize').mockResolvedValue('EDITED DXF'),
    snapWith: vi
      .spyOn(api.cad, 'snapWith')
      .mockResolvedValue({ found: false, x: 0, y: 0 } as unknown as CadModel.SnapResult),
    grips: vi.spyOn(api.cad, 'grips').mockResolvedValue([]),
    measure: vi
      .spyOn(api.cad, 'measure')
      .mockResolvedValue({ kind: 'dist', distance: 5, dx: 3, dy: 4, angle: 53.13 } as never),
    construct: vi
      .spyOn(api.cad, 'construct')
      .mockResolvedValue({ shapes: [{ type: 'circle', pts: [1, 2, 3] }] } as never),
    pick: vi.spyOn(api.cad, 'pick').mockResolvedValue([{ id: 'L1', distance: 0 }] as never),
    selectBox: vi.spyOn(api.cad, 'selectBox').mockResolvedValue(['L1']),
    describe: vi.spyOn(api.cad, 'describe').mockResolvedValue([
      {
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
      },
    ] as never),
  };
}

async function setup(content = 'ORIGINAL DXF') {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  vaultId = (await api.vault.open('/vaults/Cad')).id;
  mock.vaults.get(vaultId)?.files.set(PATH, content);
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

let offKeys = (): void => undefined;
beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  // the generic undo and redo (office:undo, office:redo) reach the drawing of the active tab
  offKeys = installHotkeys();
  useAppStore.setState({ layout: emptyLayout() });
  useAppStore.getState().openNote(PATH);
});
afterEach(() => {
  cleanup();
  offKeys();
  vi.restoreAllMocks();
});

const plate = {
  name: 'PLATE',
  baseX: 0,
  baseY: 0,
  entities: 2,
  bounds: { valid: true, minX: 0, minY: 0, maxX: 10, maxY: 4 },
  attributes: [{ tag: 'NUM', prompt: 'Number', value: '7' }],
};
const dimStyles = [
  { name: 'ISO-25', current: true, scale: 1, textSize: 2.5, arrow: 2.5, decimals: 2 },
  { name: 'Big', current: false, scale: 2, textSize: 5, arrow: 5, decimals: 1 },
];
const withThirdWave = openResult({
  blocks: [plate],
  dimStyles,
  dimStyle: 'ISO-25',
  hatchPatterns: ['SOLID', 'LINES45', 'CROSS', 'ANSI31'],
});
const entity = (extra: Record<string, unknown>) =>
  ({
    id: 'L1',
    type: 'LINE',
    layer: '0',
    color: 256,
    trueColor: -1,
    linetype: 'BYLAYER',
    lineweight: -1,
    editable: true,
    bounds: extents,
    ...extra,
  }) as never;

function setupEngine() {
  const e = engine({ open: withThirdWave });
  const info = vi.spyOn(api.cad, 'info').mockResolvedValue(withThirdWave);
  return { ...e, info };
}

/** Selects the one entity the mocked pick finds, and waits for the properties to describe it. */
async function select(e: ReturnType<typeof setupEngine>, described: unknown) {
  e.describe.mockResolvedValue([described] as never);
  const canvas = screen.getByRole('img', { name: 'Technical drawing' });
  fireEvent.pointerDown(canvas, { button: 0, clientX: 5, clientY: 5 });
  fireEvent.pointerUp(canvas, { button: 0, clientX: 5, clientY: 5 });
  await waitFor(() => expect(e.describe).toHaveBeenCalled(), { timeout: 5000 });
  return canvas;
}

describe('CadView, third wave', { timeout: 20_000 }, () => {
  // the engine calls are mocked, but a loaded machine (the whole suite runs in parallel) needs more than 1 s
  beforeEach(() => configure({ asyncUtilTimeout: 5000 }));
  afterEach(() => configure({ asyncUtilTimeout: 1000 }));

  it('hatches a point with the pattern, scale and angle of the panel and says when there is no area', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    expect(screen.queryByTestId('cad-hatch')).not.toBeInTheDocument();
    type('H');
    const panel = await screen.findByTestId('cad-hatch');
    expect(within(panel).getByRole('radio', { name: 'Cross' })).toBeInTheDocument();
    fireEvent.click(within(panel).getByRole('radio', { name: 'Cross' }));
    expect(within(panel).getByRole('radio', { name: 'Cross' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    const scale = within(panel).getByTestId('cad-hatch-scale');
    fireEvent.change(scale, { target: { value: '3' } });
    fireEvent.blur(scale);
    const angle = within(panel).getByTestId('cad-hatch-angle');
    fireEvent.change(angle, { target: { value: '30' } });
    fireEvent.keyDown(angle, { key: 'Enter' });
    type('12,7');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      {
        op: 'add',
        type: 'hatch',
        pts: [12, 7],
        pattern: 'CROSS',
        patternScale: 3,
        patternAngle: 30,
      },
    ]);
    // the tool goes on; an area that does not close is told in words
    e.apply.mockRejectedValue(new Error('hatch-no-boundary: no closed area around the point'));
    type('50,50');
    expect(await screen.findByText(/No closed area was found/)).toBeInTheDocument();
    type('');
    await waitFor(() => expect(screen.queryByTestId('cad-hatch')).not.toBeInTheDocument());
  });

  it('refuses a scale that is not positive, keeping the one shown', async () => {
    await setup();
    setupEngine();
    await mount();
    type('H');
    const scale = await screen.findByTestId<HTMLInputElement>('cad-hatch-scale');
    fireEvent.change(scale, { target: { value: '-2' } });
    fireEvent.blur(scale);
    expect(scale.value).toBe('1');
  });

  it('draws a linear dimension from the command line, with a replacement text', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    type('DLI');
    type('0,0');
    type('10,0');
    type('T');
    type('approx <>');
    type('5,6');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      {
        op: 'add',
        type: 'dimension',
        kind: 'linear',
        pts: [0, 0, 10, 0, 5, 6],
        angle: 0,
        text: 'approx <>',
      },
    ]);
  });

  it('changes the current dimension style from the bar and reads the summary again', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    const select_ = screen.getByRole('combobox', { name: 'Current dimension style' });
    expect(select_).toHaveValue('ISO-25');
    fireEvent.change(select_, { target: { value: 'Big' } });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [{ op: 'setDimStyle', name: 'Big' }]),
    );
    await waitFor(() => expect(e.info).toHaveBeenCalledWith('cad-1'));
  });

  it('edits the replacement text and the style of a selected dimension', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    await select(
      e,
      entity({
        type: 'DIMENSION',
        dim: {
          kind: 'linear',
          measurement: 10,
          text: 'old',
          style: 'ISO-25',
          block: '*D1',
          pts: [0, 0, 10, 0, 5, 6],
        },
      }),
    );
    const text = await screen.findByTestId('cad-dim-text');
    expect(text).toHaveValue('old');
    fireEvent.change(text, { target: { value: 'new <>' } });
    fireEvent.keyDown(text, { key: 'Enter' });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setDimText', ids: ['L1'], text: 'new <>' },
      ]),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Show the measurement' }));
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [{ op: 'setDimText', ids: ['L1'], text: '' }]),
    );
    const style = screen.getByRole('combobox', { name: 'Dimension style' });
    fireEvent.change(style, { target: { value: 'Big' } });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setDimStyle', name: 'Big', ids: ['L1'] },
      ]),
    );
  });

  it('changes the pattern and the scale of a selected hatch', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    await select(
      e,
      entity({
        type: 'HATCH',
        hatch: { pattern: 'LINES45', solid: false, scale: 1, angle: 0, loops: 1 },
      }),
    );
    const section = await screen.findByRole('region', { name: 'Hatch pattern' });
    fireEvent.click(within(section).getByRole('radio', { name: 'Cross' }));
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setHatch', ids: ['L1'], pattern: 'CROSS', patternScale: 1, patternAngle: 0 },
      ]),
    );
    fireEvent.click(within(section).getByRole('radio', { name: 'Solid' }));
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setHatch', ids: ['L1'], pattern: 'SOLID' },
      ]),
    );
  });

  it('inserts a block from the palette, asking the attribute value at the command line', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'Blocks' }));
    const palette = await screen.findByTestId('cad-blocks');
    const insert = within(palette).getByRole('button', { name: 'Insert' });
    expect(insert).toBeDisabled();
    fireEvent.click(within(palette).getByRole('option', { name: /PLATE/ }));
    expect(within(palette).getByText(/2 objects · 1 attribute/)).toBeInTheDocument();
    const scale = within(palette).getByTestId('cad-insert-scale');
    fireEvent.change(scale, { target: { value: '2' } });
    fireEvent.blur(scale);
    fireEvent.click(insert);
    expect(await screen.findByText('INSERT PLATE: insertion point')).toBeInTheDocument();
    type('5,5');
    expect(screen.getByText('Attribute Number <7>')).toBeInTheDocument();
    type('99');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([
      {
        op: 'insert',
        name: 'PLATE',
        pts: [5, 5],
        factor: 2,
        factorY: 2,
        angle: 0,
        attributes: { NUM: '99' },
      },
    ]);
  });

  it('makes a block from the selection and reads the blocks again', async () => {
    await setup();
    const e = setupEngine();
    e.apply.mockResolvedValue(patch({ blocks: true }));
    await mount();
    await select(e, entity({}));
    type('B');
    type('0,0');
    type('Door');
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'block', name: 'Door', ids: ['L1'], baseX: 0, baseY: 0, mode: 'convert' },
      ]),
    );
    await waitFor(() => expect(e.info).toHaveBeenCalled());
  });

  it('tells a block name that is taken before the engine does', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    await select(e, entity({}));
    type('B');
    type('0,0');
    type('plate');
    expect(await screen.findByText('A block with that name already exists.')).toBeInTheDocument();
    expect(e.apply).not.toHaveBeenCalled();
  });

  it('opens the attributes of an insert with a double click and puts the focus in the first one', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    e.describe.mockResolvedValue([
      entity({
        type: 'INSERT',
        block: 'PLATE',
        attributes: [{ tag: 'NUM', prompt: 'Number', value: '7' }],
      }),
    ] as never);
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0, clientX: 5, clientY: 5 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 5, clientY: 5 });
    await waitFor(() => expect(e.describe).toHaveBeenCalled(), { timeout: 5000 });
    fireEvent.doubleClick(canvas, { clientX: 5, clientY: 5 });
    const field = await screen.findByTestId('cad-attr-NUM');
    await waitFor(() => expect(field).toHaveFocus());
    fireEvent.change(field, { target: { value: '8' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setAttribute', ids: ['L1'], name: 'NUM', text: '8' },
      ]),
    );
  });

  it('shows the array of too many items in words', async () => {
    await setup();
    const e = setupEngine();
    e.apply.mockRejectedValue(new Error('too-large: an array has at most 20000 items'));
    await mount();
    await select(e, entity({}));
    type('AR');
    type('4');
    type('5');
    type('1');
    type('1');
    expect(await screen.findByText(/too many items/)).toBeInTheDocument();
  });

  it('asks for the viewport again when the draw order changed', async () => {
    await setup();
    const e = setupEngine();
    e.apply.mockResolvedValue(patch({ reordered: true }));
    await mount();
    await waitFor(() => expect(e.query).toHaveBeenCalledTimes(1));
    await select(e, entity({}));
    type('DR');
    type('F');
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'drawOrder', ids: ['L1'], mode: 'front' },
      ]),
    );
    await waitFor(() => expect(e.query.mock.calls.length).toBeGreaterThan(1));
  });

  it('puts the selection in front from the context menu', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    const canvas = await select(e, entity({}));
    fireEvent.contextMenu(canvas, { clientX: 10, clientY: 10 });
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Bring to front' }));
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'drawOrder', ids: ['L1'], mode: 'front' },
      ]),
    );
  });

  it('copies the properties of one object onto another with MATCHPROP', async () => {
    await setup();
    const e = setupEngine();
    await mount();
    e.describe.mockResolvedValue([
      entity({ layer: 'Walls', color: 1, linetype: 'DASHED', lineweight: 50 }),
    ] as never);
    type('MA');
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0, clientX: 5, clientY: 5 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 5, clientY: 5 });
    expect(
      await screen.findByText('MATCHPROP: select the object to change (Enter to finish)'),
    ).toBeInTheDocument();
    expect(e.describe).toHaveBeenCalledWith('cad-1', ['L1']);
    fireEvent.pointerDown(canvas, { button: 0, clientX: 9, clientY: 9 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 9, clientY: 9 });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        {
          op: 'setProps',
          ids: ['L1'],
          props: { layer: 'Walls', color: 1, trueColor: -1, linetype: 'DASHED', lineweight: 50 },
        },
      ]),
    );
  });

  it('leaves the new tools off in a read-only drawing and keeps the palette to look at', async () => {
    await setup();
    setupEngine();
    vi.spyOn(api.cad, 'open').mockResolvedValue(
      openResult({ readOnly: true, reasonCode: 'solid3d', blocks: [plate] }),
    );
    await mount();
    expect(screen.getByRole('button', { name: 'Hatch' })).toBeDisabled();
    type('DLI');
    expect(screen.getByText('The drawing is read-only.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Blocks' }));
    const palette = await screen.findByTestId('cad-blocks');
    fireEvent.click(within(palette).getByRole('option', { name: /PLATE/ }));
    expect(within(palette).getByRole('button', { name: 'Insert' })).toBeDisabled();
  });
});
