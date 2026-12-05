import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { initI18n } from '../i18n';
import { PlotDialog } from './PlotDialog';
import { DEFAULT_PLOT, settingsOf, type LayoutInfo, type PlotSettings } from './layout';

const papers = [
  { name: 'A4', w: 297, h: 210 },
  { name: 'A3', w: 420, h: 297 },
];
const layout = {
  name: 'Layout1',
  handle: '1',
  tab: 1,
  model: false,
  paper: { w: 420, h: 297, units: 1, margins: { l: 5, b: 5, r: 5, t: 5 } },
  rotation: 0,
  plotArea: 'layout',
  scale: { num: 1, den: 50 },
  fit: false,
  center: true,
  viewports: 1,
} as LayoutInfo;

const props = (extra: Partial<React.ComponentProps<typeof PlotDialog>> = {}) => ({
  layout: null,
  viewports: [],
  papers,
  initial: DEFAULT_PLOT,
  readOnly: false,
  error: '',
  busy: false,
  onPlot: vi.fn(),
  onApply: vi.fn(),
  onPickWindow: vi.fn(),
  onClose: vi.fn(),
  ...extra,
});

beforeEach(() => initI18n('en'));
afterEach(cleanup);

const last = (f: unknown): PlotSettings => (f as Mock).mock.calls.at(-1)?.[0] as PlotSettings;

describe('PlotDialog', () => {
  it('plots the model with what it is given, a sheet at a time', () => {
    const p = props();
    render(<PlotDialog {...p} />);
    expect(screen.getByRole('dialog')).toHaveTextContent('Plot the model');
    expect(screen.queryByRole('button', { name: 'Keep as page setup' })).not.toBeInTheDocument();
    fireEvent.change(screen.getByRole('combobox', { name: 'Paper' }), { target: { value: 'A3' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Orientation' }), {
      target: { value: 'portrait' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Plot…' }));
    expect(last(p.onPlot)).toMatchObject({ paper: 'A3', w: 297, h: 420, orientation: 'portrait' });
  });

  it('takes a scale from the list or in millimetres per units, when it is not fit to paper', () => {
    const p = props();
    render(<PlotDialog {...p} />);
    expect(screen.getByRole('combobox', { name: 'Scale' })).toBeDisabled(); // fit to paper
    fireEvent.click(screen.getByRole('checkbox', { name: 'Fit to paper' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Scale' }), {
      target: { value: '1:50' },
    });
    const mm = screen.getByRole('spinbutton', { name: 'mm on paper' });
    expect(mm).toHaveValue(1);
    expect(screen.getByRole('spinbutton', { name: 'drawing units' })).toHaveValue(50);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'drawing units' }), {
      target: { value: '75' },
    });
    fireEvent.keyDown(screen.getByRole('spinbutton', { name: 'drawing units' }), { key: 'Enter' });
    expect(screen.getByRole('combobox', { name: 'Scale' })).toHaveValue('');
    fireEvent.click(screen.getByRole('button', { name: 'Plot…' }));
    expect(last(p.onPlot)).toMatchObject({ fit: false, scale: { num: 1, den: 75 } });
  });

  it('does not plot what is wrong and says so', () => {
    const p = props({ initial: { ...DEFAULT_PLOT, area: 'window', window: null } });
    render(<PlotDialog {...p} />);
    expect(screen.getByRole('alert')).toHaveTextContent('The window needs two different corners.');
    expect(screen.getByRole('button', { name: 'Plot…' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Pick on the drawing' }));
    expect(p.onPickWindow).toHaveBeenCalledTimes(1);
  });

  it('from a layout it also keeps the page setup, and the scale waits for an area other than the layout', () => {
    const p = props({ layout, initial: settingsOf(layout, papers) });
    render(<PlotDialog {...p} />);
    expect(screen.getByRole('dialog')).toHaveTextContent('Page setup and plot: Layout1');
    expect(screen.getByRole('combobox', { name: 'Paper' })).toHaveValue('A3');
    expect(screen.getByRole('combobox', { name: 'Scale' })).toBeDisabled();
    fireEvent.change(screen.getByRole('combobox', { name: 'Plot rotation' }), {
      target: { value: '90' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Keep as page setup' }));
    expect(last(p.onApply)).toMatchObject({ rotation: 90, paper: 'A3' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Plot area' }), {
      target: { value: 'extents' },
    });
    expect(screen.getByRole('combobox', { name: 'Scale' })).toBeEnabled();
  });

  it('shows the refusal of the engine and cannot keep a page setup in a read-only drawing', () => {
    const p = props({
      layout,
      initial: settingsOf(layout, papers),
      error: 'Nothing was changed.',
      readOnly: true,
    });
    render(<PlotDialog {...p} />);
    expect(screen.getAllByRole('alert').some((a) => a.textContent === 'Nothing was changed.')).toBe(
      true,
    );
    expect(screen.getByRole('button', { name: 'Keep as page setup' })).toBeDisabled();
    // plotting is allowed in a read-only drawing
    expect(screen.getByRole('button', { name: 'Plot…' })).toBeEnabled();
  });

  it('draws the page, its margins and, for a layout, its viewports', () => {
    const p = props({
      layout,
      initial: settingsOf(layout, papers),
      viewports: [{ id: 'V2', number: 2, rect: [10, 10, 100, 100], primitives: [] } as never],
    });
    render(<PlotDialog {...p} />);
    const preview = screen.getByRole('img', { name: 'Preview of the page' });
    expect(preview.querySelectorAll('rect')).toHaveLength(3);
    expect(preview.getAttribute('viewBox')).toBe('0 0 420 297');
    cleanup();
    render(<PlotDialog {...props()} />);
    expect(
      within(screen.getByRole('img', { name: 'Preview of the page' })).queryAllByRole(
        'graphics-symbol',
      ),
    ).toHaveLength(0);
  });
});
