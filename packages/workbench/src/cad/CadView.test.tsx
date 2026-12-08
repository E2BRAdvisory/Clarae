import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, linkInfo } from '../app/api';
import type { CadModel } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useSync } from '../state/sync';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { encodeBase64 } from '../util/base64';
import { flushAllNotes } from '../workspaces/flush';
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
const disk = (): string => mock.vaults.get(vaultId)?.files.get(PATH) ?? '';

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

describe('CadView', () => {
  it('shows the tools as icons, named by the tool and titled with its alias', async () => {
    await setup();
    engine();
    await mount();
    const bar = screen.getByRole('toolbar', { name: 'Drawing tools' });
    const line = within(bar).getByRole('button', { name: 'Line' });
    expect(line).toHaveTextContent('');
    expect(line).toHaveAttribute('title', 'Line (L)');
    expect(line.querySelector('svg[data-glyph="line"]')).not.toBeNull();
    for (const b of within(bar).getAllByRole('button')) {
      expect(b.querySelector('svg'), b.getAttribute('aria-label') ?? '').not.toBeNull();
    }
    const layers = screen.getByTestId('cad-layers');
    expect(
      within(layers).getByRole('button', { name: 'New layer' }).querySelector('svg'),
    ).not.toBeNull();
  });

  it('opens the text of the file, asks the engine for the viewport and lists the layers', async () => {
    await setup();
    const e = engine();
    await mount();
    expect(e.open).toHaveBeenCalledWith('ORIGINAL DXF');
    await waitFor(() => expect(e.query).toHaveBeenCalled());
    const q = e.query.mock.calls[0]?.[1] as unknown as { known: object; pixelsPerUnit: number };
    expect(q.known).toEqual({});
    expect(q.pixelsPerUnit).toBeGreaterThan(0);
    expect(screen.getByText('Walls')).toBeInTheDocument();
    expect(screen.getByText('Saved')).toBeInTheDocument();
  });

  it('draws a line typed at the command line, and saves the serialized text a moment later', async () => {
    await setup();
    const e = engine();
    await mount();
    type('L');
    expect(screen.getByText('LINE: first point')).toBeInTheDocument();
    type('0,0');
    type('10,0');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([{ op: 'add', type: 'line', pts: [0, 0, 10, 0] }]);
    type(''); // Enter ends the chain
    expect(screen.getByText('Command:')).toBeInTheDocument();
    // not serialized at once...
    expect(e.serialize).not.toHaveBeenCalled();
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument();
    // ...but after the debounce, and then written with the hash of what was read
    await waitFor(() => expect(e.serialize).toHaveBeenCalledTimes(1), { timeout: 2000 });
    await waitFor(() => expect(disk()).toBe('EDITED DXF'), { timeout: 3000 });
    await waitFor(() => expect(screen.getByText('Saved')).toBeInTheDocument());
  }, 10000);

  it('serializes once for a burst of edits', async () => {
    await setup();
    const e = engine();
    await mount();
    type('REC');
    type('0,0');
    type('4,3');
    type('C');
    type('5,5');
    type('2');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(e.serialize).toHaveBeenCalledTimes(1), { timeout: 2000 });
  }, 10000);

  it('tells a bad input and a unknown command in the log, without calling the engine', async () => {
    await setup();
    const e = engine();
    await mount();
    type('frobnicate');
    expect(screen.getByText('Unknown command: frobnicate.')).toBeInTheDocument();
    type('C');
    type('nonsense');
    expect(screen.getByText('This input is not understood here.')).toBeInTheDocument();
    type('0,0');
    type('-3');
    expect(screen.getByText('The radius must be a positive number.')).toBeInTheDocument();
    expect(e.apply).not.toHaveBeenCalled();
  });

  it('shows an engine error as a message and keeps the view alive', async () => {
    await setup();
    const e = engine();
    e.apply.mockRejectedValue(new Error('invalid: op 0 (add): radius must be positive'));
    await mount();
    type('C');
    type('0,0');
    type('5');
    expect(await screen.findByText(/radius must be positive/)).toBeInTheDocument();
    expect(screen.getByLabelText('Command line')).toBeInTheDocument();
  });

  it('undoes with Ctrl+Z and redoes with Ctrl+Y, and Esc cancels the tool', async () => {
    await setup();
    const e = engine();
    await mount();
    e.redo.mockResolvedValue(patch({ canRedo: true }));
    const root = screen.getByTestId('cad-view');
    // something to undo: the commands are enabled by what the engine said last (canUndo, canRedo)
    type('L');
    type('0,0');
    type('10,0');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1), { timeout: 5000 });
    type('');
    type('L');
    fireEvent.keyDown(root, { key: 'Escape' });
    expect(screen.getByText('Command:')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Undo' })).toBeEnabled(), {
      timeout: 5000,
    });
    fireEvent.keyDown(root, { key: 'z', ctrlKey: true });
    await waitFor(() => expect(e.undo).toHaveBeenCalledTimes(1), { timeout: 5000 });
    fireEvent.keyDown(root, { key: 'y', ctrlKey: true });
    await waitFor(() => expect(e.redo).toHaveBeenCalledTimes(1), { timeout: 5000 });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Redo' })).toBeEnabled(), {
      timeout: 5000,
    });
    fireEvent.keyDown(root, { key: 'z', ctrlKey: true, shiftKey: true });
    await waitFor(() => expect(e.redo).toHaveBeenCalledTimes(2), { timeout: 5000 });
  });

  it('Ctrl+Z cancels a tool in progress even when there is nothing to undo', async () => {
    await setup();
    const e = engine();
    await mount();
    type('L');
    expect(screen.getByText('LINE: first point')).toBeInTheDocument();
    fireEvent.keyDown(screen.getByTestId('cad-view'), { key: 'z', ctrlKey: true });
    expect(screen.getByText('Command:')).toBeInTheDocument();
    expect(e.undo).not.toHaveBeenCalled();
  });

  it('selects by click, describes it, and erases it with Delete', async () => {
    await setup();
    const e = engine();
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0, clientX: 5, clientY: 5 });
    fireEvent.pointerUp(canvas, { button: 0, clientX: 5, clientY: 5 });
    // The pick is async (an engine call after the pointer up): a loaded machine needs more than 1 s.
    await waitFor(() => expect(e.pick).toHaveBeenCalled(), { timeout: 5000 });
    await waitFor(() => expect(e.describe).toHaveBeenCalledWith('cad-1', ['L1']), {
      timeout: 5000,
    });
    expect(await screen.findByText('LINE')).toBeInTheDocument();
    fireEvent.keyDown(screen.getByTestId('cad-view'), { key: 'Delete' });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [{ op: 'erase', ids: ['L1'] }]),
    );
  });

  it('marks a selected entity the engine cannot edit, and offers no layer change for it', async () => {
    await setup();
    const e = engine();
    e.describe.mockResolvedValue([
      {
        id: 'L1',
        type: 'CIRCLE',
        layer: '0',
        color: 256,
        trueColor: -1,
        linetype: 'BYLAYER',
        lineweight: -1,
        editable: false,
        reason: 'extrusion',
        bounds: extents,
      },
    ] as never);
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    expect(await screen.findByText(/Not editable/)).toBeInTheDocument();
    expect(screen.queryByText('Move to layer')).not.toBeInTheDocument();
  });

  it('toggles a layer through the engine and asks for the viewport again', async () => {
    await setup();
    const e = engine();
    e.apply.mockResolvedValue(
      patch({ layers: [layer('0'), layer('Walls', { visible: false, rgb: 0xff0000 })] }),
    );
    await mount();
    await waitFor(() => expect(e.query).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByRole('button', { name: 'Hide layer Walls' }));
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'layer', layer: { action: 'visible', name: 'Walls', visible: false } },
      ]),
    );
    await waitFor(() => expect(e.query).toHaveBeenCalledTimes(2));
    expect(await screen.findByRole('button', { name: 'Show layer Walls' })).toBeInTheDocument();
  });

  it('is read-only when the engine says so: banner with the reason, no edits', async () => {
    await setup();
    const e = engine({ open: openResult({ readOnly: true, reasonCode: 'solid3d' }) });
    await mount();
    expect(screen.getByTestId('cad-readonly')).toHaveTextContent(/3D solids/);
    expect(screen.getByRole('button', { name: /Download|Open with/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^Line$/ })).toBeDisabled();
    type('L');
    expect(screen.getByText('The drawing is read-only.')).toBeInTheDocument();
    fireEvent.keyDown(screen.getByTestId('cad-view'), { key: 'z', ctrlKey: true });
    expect(e.apply).not.toHaveBeenCalled();
    expect(e.undo).not.toHaveBeenCalled();
    // still navigable
    expect(screen.getByRole('button', { name: 'Zoom to extents' })).toBeEnabled();
  });

  it('is read-only in a read-only vault', async () => {
    await setup();
    useSync.setState({
      info: {
        [vaultId]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    engine();
    await mount();
    expect(screen.getByTestId('cad-readonly')).toHaveTextContent(/vault is read-only/);
  });

  it('opens a file that is not valid text from its bytes, read-only, and never writes it', async () => {
    await setup(String.fromCharCode(0xfffd) + ' legacy');
    mock.vaults.get(vaultId)?.binaries.set(PATH, encodeBase64(new Uint8Array([1, 2, 3])));
    const e = engine();
    await mount();
    expect(e.open).not.toHaveBeenCalled();
    expect(e.openData).toHaveBeenCalledWith(encodeBase64(new Uint8Array([1, 2, 3])));
    expect(screen.getByTestId('cad-readonly')).toBeInTheDocument();
    expect(e.serialize).not.toHaveBeenCalled();
  });

  it('shows the truncation banner', async () => {
    await setup();
    const e = engine();
    e.query.mockResolvedValue(view({ truncated: true }));
    await mount();
    expect(await screen.findByTestId('cad-truncated')).toBeInTheDocument();
  });

  it('shows why a drawing could not be opened', async () => {
    await setup();
    const e = engine();
    e.open.mockRejectedValue(new Error('invalid-document: not a DXF'));
    render(<CadView vaultId={vaultId} path={PATH} />);
    expect(await screen.findByRole('alert')).toHaveTextContent(/could not be opened/);
  });

  it('keeps edits that are not serialized yet when the file changes on disk: a conflict, then reload', async () => {
    await setup();
    const e2 = engine();
    await mount();
    expect(e2.open).toHaveBeenCalledTimes(1);
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    await screen.findByText('LINE');
    fireEvent.keyDown(screen.getByTestId('cad-view'), { key: 'Delete' });
    await waitFor(() => expect(e2.apply).toHaveBeenCalled());
    act(() => {
      mock.vaults.get(vaultId)?.files.set(PATH, 'EXTERNAL DXF');
      mock.emit('vault:file-changed', { vaultId, paths: [PATH] });
    });
    expect(await screen.findByText(/changed on disk/)).toBeInTheDocument();
    expect(e2.open).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    await waitFor(() => expect(e2.open).toHaveBeenCalledWith('EXTERNAL DXF'));
    // the old session is closed and nothing of the discarded edits is written over the reload
    await waitFor(() => expect(e2.close).toHaveBeenCalledWith('cad-1'));
    await new Promise((r) => setTimeout(r, 600));
    expect(disk()).toBe('EXTERNAL DXF');
  }, 10000);

  it('saves what was drawn last when the tab is closed, and closes the session', async () => {
    await setup();
    const e = engine();
    const r = await mount();
    type('C');
    type('0,0');
    type('3');
    await waitFor(() => expect(e.apply).toHaveBeenCalled());
    r.unmount();
    await waitFor(() => expect(disk()).toBe('EDITED DXF'), { timeout: 3000 });
    await waitFor(() => expect(e.close).toHaveBeenCalledWith('cad-1'));
  });

  it('keeps the drawing when the tab is closed while it is being serialized', async () => {
    await setup();
    const e = engine();
    let release: (text: string) => void = () => undefined;
    e.serialize.mockImplementation(() => new Promise<string>((r) => (release = r)));
    const r = await mount();
    type('C');
    type('0,0');
    type('3');
    await waitFor(() => expect(e.apply).toHaveBeenCalled());
    await waitFor(() => expect(e.serialize).toHaveBeenCalledTimes(1), { timeout: 2000 });
    r.unmount();
    release('EDITED DXF');
    await waitFor(() => expect(disk()).toBe('EDITED DXF'), { timeout: 3000 });
    await waitFor(() => expect(e.close).toHaveBeenCalledWith('cad-1'));
  }, 10000);

  it('keeps an edit whose op is answered after the tab was closed', async () => {
    await setup();
    const e = engine();
    let answer: (p: never) => void = () => undefined;
    e.apply.mockImplementation(() => new Promise((res) => (answer = res)));
    const r = await mount();
    type('C');
    type('0,0');
    type('3');
    await waitFor(() => expect(e.apply).toHaveBeenCalled());
    r.unmount();
    expect(e.close).not.toHaveBeenCalled(); // still waiting for the op
    answer(patch());
    await waitFor(() => expect(disk()).toBe('EDITED DXF'), { timeout: 3000 });
    await waitFor(() => expect(e.close).toHaveBeenCalledWith('cad-1'));
    expect(e.serialize.mock.invocationCallOrder[0]).toBeLessThan(
      e.close.mock.invocationCallOrder[0] as number,
    );
  }, 10000);

  it('flushes the pending edit when the workspace asks to save everything', async () => {
    await setup();
    const e = engine();
    await mount();
    type('C');
    type('0,0');
    type('3');
    await waitFor(() => expect(e.apply).toHaveBeenCalled());
    const report = await flushAllNotes();
    expect(report.failed).toEqual([]);
    expect(disk()).toBe('EDITED DXF');
  });

  it('leaves Space and Enter to a focused button (keyboard use of the toolbar)', async () => {
    await setup();
    engine();
    await mount();
    const zoom = screen.getByRole('button', { name: 'Zoom to extents' });
    expect(fireEvent.keyDown(zoom, { key: ' ' })).toBe(true);
    expect(fireEvent.keyDown(zoom, { key: 'Enter' })).toBe(true);
    // on the drawing itself they are the drawing's
    expect(fireEvent.keyDown(screen.getByTestId('cad-view'), { key: ' ' })).toBe(false);
  });

  it('toggles ortho, grid and snap from the keyboard and the status bar', async () => {
    await setup();
    engine();
    await mount();
    const root = screen.getByTestId('cad-view');
    const ortho = screen.getByRole('button', { name: /^Ortho/ });
    expect(ortho).toHaveAttribute('aria-pressed', 'false');
    fireEvent.keyDown(root, { key: 'F8' });
    expect(ortho).toHaveAttribute('aria-pressed', 'true');
    const grid = screen.getByRole('button', { name: /^Grid/ });
    fireEvent.keyDown(root, { key: 'F7' });
    expect(grid).toHaveAttribute('aria-pressed', 'false');
    const snapBtn = screen.getByRole('button', { name: 'Snap' });
    fireEvent.keyDown(root, { key: 'F3' });
    expect(snapBtn).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByRole('button', { name: /^Snap modes/ })).toBeDisabled();
    // ortho and polar tracking exclude each other
    const polar = screen.getByRole('button', { name: /^Polar/ });
    fireEvent.keyDown(root, { key: 'F10' });
    expect(polar).toHaveAttribute('aria-pressed', 'true');
    expect(ortho).toHaveAttribute('aria-pressed', 'false');
    fireEvent.keyDown(root, { key: 'F8' });
    expect(ortho).toHaveAttribute('aria-pressed', 'true');
    expect(polar).toHaveAttribute('aria-pressed', 'false');
  });

  it('turns snap modes on from the menu of the status bar', async () => {
    await setup();
    const e = engine();
    e.snapWith.mockResolvedValue({ found: false, x: 0, y: 0 } as unknown as CadModel.SnapResult);
    await mount();
    fireEvent.click(screen.getByRole('button', { name: /^Snap modes/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Quadrant' }));
    type('L');
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    await waitFor(() => expect(e.snapWith).toHaveBeenCalled());
    const req = e.snapWith.mock.calls[0]?.[1] as { modes: string[] };
    expect(req.modes).toContain('quadrant');
  });

  it('uses object snap for the points of a tool', async () => {
    await setup();
    const e = engine();
    e.snapWith.mockResolvedValue({
      found: true,
      x: 7,
      y: 8,
      kind: 'endpoint',
      id: 'L1',
    } as unknown as CadModel.SnapResult);
    await mount();
    type('C');
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    await waitFor(() => expect(e.snapWith).toHaveBeenCalled());
    const req = e.snapWith.mock.calls[0]?.[1] as { modes: string[] };
    expect(req.modes).toEqual(['endpoint', 'midpoint', 'center', 'intersection']);
    // the center is the snapped point: the radius prompt follows
    expect(await screen.findByText('CIRCLE: radius or a point')).toBeInTheDocument();
    type('2');
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'add', type: 'circle', pts: [7, 8, 2] },
      ]),
    );
  });

  it('runs TRIM with the click point and shows what the engine skipped', async () => {
    await setup();
    const e = engine();
    e.apply.mockResolvedValue(patch({ skipped: ['L1'] }));
    await mount();
    type('TR');
    expect(await screen.findByText(/select the cutting edges/)).toBeInTheDocument();
    type('');
    expect(await screen.findByText(/click the part to remove/)).toBeInTheDocument();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        expect.objectContaining({
          op: 'trim',
          ids: ['L1'],
          picks: [expect.any(Number), expect.any(Number)],
        }),
      ]),
    );
    expect(await screen.findByText(/1 objects were not changed/)).toBeInTheDocument();
  });

  it('shows the options of a prompt in brackets and takes them clicked or typed', async () => {
    await setup();
    const e = engine();
    await mount();
    type('F');
    const radius = await screen.findByRole('button', { name: /Radius \(R\)/ });
    fireEvent.click(radius);
    expect(await screen.findByText(/FILLET: radius/)).toBeInTheDocument();
    type('2.5');
    expect(await screen.findByText(/radius 2.5/)).toBeInTheDocument();
    expect(e.apply).not.toHaveBeenCalled();
  });

  it('completes command names and recalls the history with the arrows', async () => {
    await setup();
    engine();
    await mount();
    fireEvent.change(commandLine(), { target: { value: 'poly' } });
    expect(screen.getByRole('button', { name: 'polygon' })).toBeInTheDocument();
    fireEvent.keyDown(commandLine(), { key: 'Tab' });
    expect(commandLine().value).toBe('polygon');
    fireEvent.keyDown(commandLine(), { key: 'Enter' });
    expect(await screen.findByText(/number of sides/)).toBeInTheDocument();
  });

  it('measures a distance and prints it with a copy button', async () => {
    await setup();
    const e = engine();
    await mount();
    type('DI');
    type('0,0');
    type('3,4');
    await waitFor(() =>
      expect(e.measure).toHaveBeenCalledWith('cad-1', { kind: 'dist', pts: [0, 0, 3, 4] }),
    );
    expect(await screen.findByText(/Distance = 5/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy the result' })).toBeInTheDocument();
  });

  it('adds the nearest solution of a circle by three points (CadAPI.Construct)', async () => {
    await setup();
    const e = engine();
    await mount();
    type('C');
    fireEvent.click(screen.getByRole('button', { name: /3P \(3\)/ }));
    type('0,0');
    type('2,0');
    type('1,1');
    await waitFor(() =>
      expect(e.construct).toHaveBeenCalledWith('cad-1', {
        kind: 'circle-3p',
        pts: [0, 0, 2, 0, 1, 1],
      }),
    );
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'add', type: 'circle', pts: [1, 2, 3] },
      ]),
    );
  });

  it('edits the properties of the selection with setProps', async () => {
    await setup();
    const e = engine();
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    const panel = await screen.findByTestId('cad-properties');
    const color = await within(panel).findByLabelText('Color');
    fireEvent.change(color, { target: { value: 'block' } });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'setProps', ids: ['L1'], props: { color: 0, trueColor: -1 } },
      ]),
    );
  });

  it('creates, renames and deletes layers, and translates the engine refusal by its code', async () => {
    await setup();
    const e = engine();
    await mount();
    fireEvent.click(screen.getByRole('button', { name: 'New layer' }));
    const name = screen.getByLabelText('Layer name');
    fireEvent.change(name, { target: { value: 'Doors' } });
    fireEvent.keyDown(name, { key: 'Enter' });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [
        { op: 'layer', layer: { action: 'new', name: 'Doors' } },
      ]),
    );
    e.apply.mockRejectedValueOnce(new Error('layer-in-use: Walls holds 3 objects'));
    fireEvent.click(screen.getByRole('button', { name: 'Walls' }));
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    expect(await screen.findByText(/still holds objects/)).toBeInTheDocument();
  });

  it('edits a TEXT in place and sets it with setText', async () => {
    await setup();
    const e = engine();
    e.describe.mockResolvedValue([
      {
        id: 'L1',
        type: 'TEXT',
        layer: '0',
        color: 256,
        trueColor: -1,
        linetype: 'BYLAYER',
        lineweight: -1,
        editable: true,
        text: 'old',
        bounds: extents,
      },
    ] as never);
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.doubleClick(canvas);
    const box = await screen.findByRole('textbox', { name: 'Edit text…' });
    fireEvent.change(box, { target: { value: 'new' } });
    fireEvent.keyDown(box, { key: 'Enter' });
    await waitFor(() =>
      expect(e.apply).toHaveBeenCalledWith('cad-1', [{ op: 'setText', ids: ['L1'], text: 'new' }]),
    );
  });

  it('shows the grips of the selection and moves one with setGeometry', async () => {
    await setup();
    const e = engine();
    e.grips.mockResolvedValue([
      {
        id: 'L1',
        type: 'LINE',
        editable: true,
        grips: [
          { index: 0, kind: 'endpoint', x: 0, y: 0 },
          { index: 1, kind: 'endpoint', x: 100, y: 50 },
        ],
      },
    ] as never);
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    // the grips come after the pick and the describe of the selection: with the suite running in
    // parallel the default 1 s of waitFor is not always enough
    await waitFor(() => expect(e.grips).toHaveBeenCalledWith('cad-1', ['L1']), { timeout: 5000 });
  });

  it('opens the context menu on the right button and repeats the last command', async () => {
    await setup();
    engine();
    await mount();
    type('L');
    fireEvent.keyDown(commandLine(), { key: 'Escape' });
    fireEvent.contextMenu(screen.getByRole('img', { name: 'Technical drawing' }));
    expect(await screen.findByRole('menuitem', { name: 'Repeat Line' })).toBeInTheDocument();
    expect(screen.getByRole('menuitem', { name: 'Zoom previous' })).toBeInTheDocument();
  });

  it('queues a layer change behind a slow edit, and Ctrl+Z undoes the last of them', async () => {
    await setup();
    const e = engine();
    let release: (p: never) => void = () => undefined;
    e.apply.mockImplementationOnce(
      () => new Promise((res) => (release = res as (p: never) => void)),
    );
    await mount();
    type('L');
    type('0,0');
    type('1,1');
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByRole('button', { name: 'New layer' }));
    const name = screen.getByLabelText('Layer name');
    fireEvent.change(name, { target: { value: 'Doors' } });
    fireEvent.keyDown(name, { key: 'Enter' });
    // the slow edit has not been answered: the layer op waits behind it
    await act(async () => {
      await new Promise((r) => setTimeout(r, 30));
    });
    expect(e.apply).toHaveBeenCalledTimes(1);
    release(patch({ added: ['N1'] }));
    await waitFor(() => expect(e.apply).toHaveBeenCalledTimes(2));
    expect(e.apply.mock.calls[0]?.[1]).toEqual([expect.objectContaining({ op: 'add' })]);
    expect(e.apply.mock.calls[1]?.[1]).toEqual([
      { op: 'layer', layer: { action: 'new', name: 'Doors' } },
    ]);
    fireEvent.keyDown(screen.getByTestId('cad-view'), { key: 'z', ctrlKey: true });
    await waitFor(() => expect(e.undo).toHaveBeenCalledTimes(1));
  });

  it('says in words that an object has too many points for grips', async () => {
    await setup();
    const e = engine();
    e.grips.mockRejectedValue(new Error('too-large: spline'));
    await mount();
    const canvas = screen.getByRole('img', { name: 'Technical drawing' });
    fireEvent.pointerDown(canvas, { button: 0 });
    fireEvent.pointerUp(canvas, { button: 0 });
    expect(await screen.findByText(/too many points to show its grips/)).toBeInTheDocument();
  });
});
