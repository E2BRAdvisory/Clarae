import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { initI18n } from '../i18n';
import { ConstraintsPanel } from './ConstraintsPanel';
import { LayoutTabs } from './LayoutTabs';
import { ViewportPanel } from './ViewportPanel';
import type { LayoutInfo, ViewportInfo } from './layout';

beforeEach(() => initI18n('en'));
afterEach(cleanup);

const sheet = (name: string, extra: Partial<LayoutInfo> = {}) =>
  ({ name, model: false, ...extra }) as LayoutInfo;
const layouts = [sheet('Model', { model: true }), sheet('A'), sheet('B')];

describe('LayoutTabs', () => {
  it('is a tablist with the model first, moved with the arrow keys and a menu key', () => {
    const onPick = vi.fn();
    const onMenu = vi.fn();
    render(
      <LayoutTabs
        layouts={layouts}
        active=""
        readOnly={false}
        onPick={onPick}
        onAdd={vi.fn()}
        onMenu={onMenu}
      />,
    );
    const tabs = screen.getAllByRole('tab');
    expect(tabs.map((t) => t.textContent)).toEqual(['Model', 'A', 'B']);
    expect(tabs.map((t) => t.getAttribute('tabindex'))).toEqual(['0', '-1', '-1']);
    fireEvent.keyDown(tabs[0] as HTMLElement, { key: 'ArrowRight' });
    expect(onPick).toHaveBeenLastCalledWith('A');
    fireEvent.keyDown(tabs[0] as HTMLElement, { key: 'ArrowLeft' });
    expect(onPick).toHaveBeenLastCalledWith('B');
    fireEvent.keyDown(tabs[0] as HTMLElement, { key: 'End' });
    expect(onPick).toHaveBeenLastCalledWith('B');
    fireEvent.keyDown(tabs[1] as HTMLElement, { key: 'ContextMenu' });
    expect(onMenu).toHaveBeenLastCalledWith(
      'A',
      expect.objectContaining({ x: expect.any(Number) as number }),
    );
    fireEvent.contextMenu(tabs[2] as HTMLElement);
    expect(onMenu).toHaveBeenLastCalledWith('B', expect.any(Object));
  });

  it('adds a layout with the plus, unless the drawing is read-only', () => {
    const onAdd = vi.fn();
    const { rerender } = render(
      <LayoutTabs
        layouts={layouts}
        active="A"
        readOnly={false}
        onPick={vi.fn()}
        onAdd={onAdd}
        onMenu={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'New layout' }));
    expect(onAdd).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('tab', { name: 'A' })).toHaveAttribute('aria-selected', 'true');
    rerender(
      <LayoutTabs
        layouts={layouts}
        active="A"
        readOnly
        onPick={vi.fn()}
        onAdd={onAdd}
        onMenu={vi.fn()}
      />,
    );
    expect(screen.getByRole('button', { name: 'New layout' })).toBeDisabled();
  });
});

const vp = (extra: Partial<ViewportInfo> = {}) =>
  ({
    id: 'V2',
    number: 2,
    layer: '0',
    rect: [0, 0, 10, 10],
    center: [5, 6],
    height: 10,
    twist: 0,
    scale: 0.02,
    on: true,
    primitives: [],
    ...extra,
  }) as ViewportInfo;

describe('ViewportPanel', () => {
  const setup = (
    v: ViewportInfo,
    extra: Partial<React.ComponentProps<typeof ViewportPanel>> = {},
  ) => {
    const onSet = vi.fn();
    const onDelete = vi.fn();
    render(
      <ViewportPanel
        vp={v}
        readOnly={false}
        modelCenter={{ x: 50, y: 25 }}
        onSet={onSet}
        onDelete={onDelete}
        focusScale={0}
        {...extra}
      />,
    );
    return { onSet, onDelete };
  };

  it('shows the scale as a standard one and sends the one picked', () => {
    const { onSet } = setup(vp());
    const scale = screen.getByRole('combobox', { name: 'Scale' });
    expect(scale).toHaveValue('1:50');
    fireEvent.change(scale, { target: { value: '2:1' } });
    expect(onSet).toHaveBeenLastCalledWith({ scale: { num: 2, den: 1 } });
  });

  it('takes a custom scale typed as paper:drawing, and ignores what is not one', () => {
    const { onSet } = setup(vp({ scale: 1 / 75 }));
    expect(screen.getByRole('combobox', { name: 'Scale' })).toHaveValue('__custom__');
    const text = screen.getByRole('textbox', { name: 'Custom…' });
    expect(text).toHaveValue('1:75');
    fireEvent.change(text, { target: { value: '1:80' } });
    fireEvent.keyDown(text, { key: 'Enter' });
    expect(onSet).toHaveBeenLastCalledWith({ scale: { num: 1, den: 80 } });
    onSet.mockClear();
    fireEvent.change(text, { target: { value: 'abc' } });
    fireEvent.keyDown(text, { key: 'Enter' });
    expect(onSet).not.toHaveBeenCalled();
  });

  it('centres, turns, locks, switches off and deletes', () => {
    const { onSet, onDelete } = setup(vp());
    fireEvent.click(screen.getByRole('button', { name: 'Centre on the drawing' }));
    expect(onSet).toHaveBeenLastCalledWith({ center: [50, 25] });
    const x = screen.getByRole('spinbutton', { name: 'Centre X' });
    fireEvent.change(x, { target: { value: '12' } });
    fireEvent.keyDown(x, { key: 'Enter' });
    expect(onSet).toHaveBeenLastCalledWith({ center: [12, 6] });
    const twist = screen.getByRole('spinbutton', { name: 'Rotation (°)' });
    fireEvent.change(twist, { target: { value: '30' } });
    fireEvent.keyDown(twist, { key: 'Enter' });
    expect(onSet).toHaveBeenLastCalledWith({ twist: 30 });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Lock the view' }));
    expect(onSet).toHaveBeenLastCalledWith({ locked: true });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Viewport on' }));
    expect(onSet).toHaveBeenLastCalledWith({ on: false });
    fireEvent.click(screen.getByRole('button', { name: 'Delete viewport' }));
    expect(onDelete).toHaveBeenCalledTimes(1);
  });

  it('keeps a locked viewport, a frame and a read-only drawing from changing its view', () => {
    setup(vp({ locked: true }));
    expect(screen.getByRole('combobox', { name: 'Scale' })).toBeDisabled();
    expect(screen.getByRole('checkbox', { name: 'Lock the view' })).toBeEnabled();
    expect(screen.getByRole('checkbox', { name: 'Viewport on' })).toBeDisabled();
    cleanup();
    setup(vp({ frame: true, warnings: ['view-3d'] }));
    expect(screen.getByRole('status')).toHaveTextContent('Shown as a frame only');
    expect(
      screen.getByText('The view is 3D or in perspective: only the frame is shown.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Scale' })).toBeDisabled();
    cleanup();
    setup(vp(), { readOnly: true });
    expect(screen.getByRole('button', { name: 'Delete viewport' })).toBeDisabled();
  });

  it('takes the focus on the scale when it is asked for', () => {
    const { rerender } = render(
      <ViewportPanel
        vp={vp()}
        readOnly={false}
        modelCenter={null}
        onSet={vi.fn()}
        onDelete={vi.fn()}
        focusScale={0}
      />,
    );
    rerender(
      <ViewportPanel
        vp={vp()}
        readOnly={false}
        modelCenter={null}
        onSet={vi.fn()}
        onDelete={vi.fn()}
        focusScale={1}
      />,
    );
    expect(screen.getByRole('combobox', { name: 'Scale' })).toHaveFocus();
  });
});

describe('ConstraintsPanel', () => {
  const result = {
    constraints: [
      { id: 'K1', type: 'horizontal', refs: [{ id: 'A' }], state: 'ok' },
      {
        id: 'K2',
        type: 'distance',
        refs: [
          { id: 'A', part: 'start' },
          { id: 'B', part: 'end' },
        ],
        value: 5,
        state: 'conflict',
        reason: 'conflicts with K1',
      },
      {
        id: 'K3',
        type: 'radius',
        refs: [{ id: 'C' }],
        value: 2,
        reference: true,
        state: 'reference',
      },
    ],
    components: [{ entities: ['A', 'B'], constraints: ['K1', 'K2'], dof: 1, status: 'conflict' }],
  } as never;
  const props = () => ({
    result,
    readOnly: false,
    picked: '',
    showMarks: true,
    error: '',
    activeTool: '',
    onPick: vi.fn(),
    onDelete: vi.fn(),
    onValue: vi.fn(),
    onToggleMarks: vi.fn(),
    onTool: vi.fn(),
  });

  it('lists the constraints, the groups that are in trouble and the degrees of freedom', () => {
    render(<ConstraintsPanel {...props()} />);
    expect(screen.getByTestId('cad-constraints-summary')).toHaveTextContent(
      '3 constraints, 1 degrees of freedom left',
    );
    expect(screen.getByRole('alert')).toHaveTextContent(
      '1 group of constraints is over-constrained',
    );
    expect(screen.getAllByRole('listitem')).toHaveLength(3);
    // a reference dimension shows the measure and does not take a value
    expect(
      screen.getByRole('spinbutton', { name: 'Value of the Radius constraint' }),
    ).toBeDisabled();
    expect(
      screen.getByRole('spinbutton', { name: 'Value of the Distance constraint' }),
    ).toBeEnabled();
    expect(screen.getByText('conflict', { selector: '.cad-con-state' })).toHaveAttribute(
      'title',
      'conflicts with K1',
    );
  });

  it('starts a tool from its button, picks a row, deletes and switches the signs', () => {
    const p = props();
    render(
      <ConstraintsPanel
        {...p}
        activeTool="conTangent"
        onTool={p.onTool}
        onPick={p.onPick}
        onDelete={p.onDelete}
        onValue={p.onValue}
        onToggleMarks={p.onToggleMarks}
        result={result}
        readOnly={false}
        picked=""
        showMarks
        error=""
      />,
    );
    const geo = screen.getByRole('group', { name: 'Geometric constraints' });
    expect(within(geo).getAllByRole('button')).toHaveLength(9);
    expect(within(geo).getByRole('button', { name: 'Tangent' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    fireEvent.click(within(geo).getByRole('button', { name: 'Parallel' }));
    expect(p.onTool).toHaveBeenLastCalledWith('conParallel');
    const dim = screen.getByRole('group', { name: 'Dimensional constraints' });
    expect(within(dim).getAllByRole('button')).toHaveLength(3);
    fireEvent.click(screen.getAllByRole('button', { name: /Horizontal/ })[1] as HTMLElement);
    expect(p.onPick).toHaveBeenLastCalledWith('K1');
    fireEvent.click(
      screen.getAllByRole('button', { name: /^Delete constraint/ })[0] as HTMLElement,
    );
    expect(p.onDelete).toHaveBeenLastCalledWith('K1');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Show constraints' }));
    expect(p.onToggleMarks).toHaveBeenCalledTimes(1);
    const v = screen.getByRole('spinbutton', { name: 'Value of the Distance constraint' });
    fireEvent.change(v, { target: { value: '8' } });
    fireEvent.keyDown(v, { key: 'Enter' });
    expect(p.onValue).toHaveBeenLastCalledWith('K2', 8);
  });

  it('turns the tools and the deletion off in a read-only drawing and says when there are none', () => {
    render(
      <ConstraintsPanel
        {...props()}
        readOnly
        result={{ constraints: [], components: [] } as never}
      />,
    );
    expect(
      screen.getByText('No constraints. Pick a tool above and an object.'),
    ).toBeInTheDocument();
    for (const b of within(
      screen.getByRole('group', { name: 'Geometric constraints' }),
    ).getAllByRole('button'))
      expect(b).toBeDisabled();
  });
});
