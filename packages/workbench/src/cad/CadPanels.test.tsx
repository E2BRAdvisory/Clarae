import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { initI18n } from '../i18n';
import type { CadModel } from '../app/api';
import { PropertiesPanel } from './CadPanels';

const bounds = { valid: true, minX: 0, minY: 0, maxX: 1, maxY: 1 };
const base = {
  id: 'E1',
  type: 'LINE',
  layer: '0',
  color: 256,
  trueColor: -1,
  linetype: 'BYLAYER',
  lineweight: -1,
  editable: true,
  bounds,
} as unknown as CadModel.EntityInfo;

const styles = [
  { name: 'ISO-25', current: true, scale: 1, textSize: 2.5, arrow: 2.5, decimals: 2 },
  { name: 'Big', current: false, scale: 2, textSize: 5, arrow: 5, decimals: 1 },
] as CadModel.DimStyleInfo[];

function mount(info: Partial<CadModel.EntityInfo>, over: Record<string, unknown> = {}) {
  const h = {
    onSetHatch: vi.fn(),
    onSetDimText: vi.fn(),
    onSetDimStyle: vi.fn(),
    onSetAttribute: vi.fn(),
    onFocused: vi.fn(),
  };
  render(
    <PropertiesPanel
      total={1}
      infos={[{ ...base, ...info } as CadModel.EntityInfo]}
      layers={[]}
      linetypes={[]}
      readOnly={false}
      onLayer={() => undefined}
      onSetProps={() => undefined}
      onEditText={() => undefined}
      hatchPatterns={['SOLID', 'CROSS']}
      dimStyles={styles}
      focus={null}
      {...h}
      {...over}
    />,
  );
  return h;
}

beforeEach(() => {
  initI18n('en');
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const attrs = [
  { tag: 'NUM', prompt: 'Number', value: '7' },
  { tag: 'FIX', value: 'const', constant: true },
];

describe('the attributes of an insert', () => {
  it('shows each attribute with its value, the constant ones locked', () => {
    mount({ type: 'INSERT', block: 'PLATE', attributes: attrs });
    expect(screen.getByTestId('cad-attr-NUM')).toHaveValue('7');
    expect(screen.getByText('Number')).toBeInTheDocument();
    expect(screen.getByTestId('cad-attr-FIX')).toBeDisabled();
  });
  it('commits a value on Enter and on leaving the field, once', () => {
    const h = mount({ type: 'INSERT', attributes: attrs });
    const f = screen.getByTestId('cad-attr-NUM');
    fireEvent.change(f, { target: { value: '8' } });
    fireEvent.keyDown(f, { key: 'Enter' });
    fireEvent.blur(f);
    expect(h.onSetAttribute).toHaveBeenCalledTimes(1);
    expect(h.onSetAttribute).toHaveBeenCalledWith('NUM', '8');
    // Escape puts back the value the drawing has
    fireEvent.change(f, { target: { value: '9' } });
    fireEvent.keyDown(f, { key: 'Escape' });
    expect(f).toHaveValue('7');
  });
  it('takes the focus when a double click asked for it, then says so', () => {
    const h = mount({ type: 'INSERT', attributes: attrs }, { focus: { kind: 'attrs' } });
    expect(screen.getByTestId('cad-attr-NUM')).toHaveFocus();
    expect(h.onFocused).toHaveBeenCalled();
  });
  it('is read-only when the drawing is', () => {
    mount({ type: 'INSERT', attributes: attrs }, { readOnly: true });
    expect(screen.getByTestId('cad-attr-NUM')).toBeDisabled();
  });
});

describe('the dimension section', () => {
  const dim = {
    kind: 'radius',
    measurement: 12.5,
    text: '',
    style: 'Ghost',
    block: '*D1',
    pts: [0, 0],
  };
  it('shows the kind and the measurement, and keeps a style the drawing lacks selectable', () => {
    mount({ type: 'DIMENSION', dim });
    expect(screen.getByText('Radius')).toBeInTheDocument();
    expect(screen.getByText('12.5')).toBeInTheDocument();
    const select = screen.getByRole('combobox', { name: 'Dimension style' });
    expect(
      within(select)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Ghost', 'ISO-25', 'Big']);
    expect(screen.queryByRole('button', { name: 'Show the measurement' })).not.toBeInTheDocument();
  });
  it('commits the replacement text, and takes it away', () => {
    const h = mount({ type: 'DIMENSION', dim: { ...dim, text: 'x' } });
    const f = screen.getByTestId('cad-dim-text');
    fireEvent.change(f, { target: { value: 'y <>' } });
    fireEvent.blur(f);
    expect(h.onSetDimText).toHaveBeenCalledWith('y <>');
    fireEvent.click(screen.getByRole('button', { name: 'Show the measurement' }));
    expect(h.onSetDimText).toHaveBeenLastCalledWith('');
  });
  it('changes the style', () => {
    const h = mount({ type: 'DIMENSION', dim });
    fireEvent.change(screen.getByRole('combobox', { name: 'Dimension style' }), {
      target: { value: 'Big' },
    });
    expect(h.onSetDimStyle).toHaveBeenCalledWith('Big');
  });
});

describe('the hatch section', () => {
  it('shows the hatch the engine described and reports a change', () => {
    const h = mount({
      type: 'HATCH',
      hatch: { pattern: 'CROSS', solid: false, gradient: true, scale: 2, angle: 10, loops: 1 },
    });
    expect(screen.getByRole('radio', { name: 'Cross' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByText(/gradient is kept/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('radio', { name: 'Solid' }));
    expect(h.onSetHatch).toHaveBeenCalledWith({ pattern: 'SOLID', scale: 2, angle: 10 });
  });
  it('has no section for a plain line', () => {
    mount({});
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
  });
});
