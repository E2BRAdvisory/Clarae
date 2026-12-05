import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { initI18n } from '../i18n';
import { HatchEditor, HatchPanel } from './HatchPanel';

const PATTERNS = ['SOLID', 'LINES45', 'CROSS', 'DOTS'];
const values = { pattern: 'LINES45', scale: 2, angle: 15 };

beforeEach(() => {
  initI18n('en');
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('HatchEditor', () => {
  it('lists the patterns of the engine and marks the one in use', () => {
    render(<HatchEditor values={values} patterns={PATTERNS} onChange={() => undefined} />);
    const radios = screen.getAllByRole('radio');
    expect(radios.map((r) => r.getAttribute('aria-label') ?? r.textContent)).toEqual([
      'Solid',
      'Lines 45°',
      'Cross',
      'Dots',
    ]);
    expect(screen.getByRole('radio', { name: 'Lines 45°' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(screen.getByRole('radio', { name: 'Cross' })).toHaveAttribute('aria-checked', 'false');
  });

  it('reports the whole set with one thing changed', () => {
    const onChange = vi.fn();
    render(<HatchEditor values={values} patterns={PATTERNS} onChange={onChange} />);
    fireEvent.click(screen.getByRole('radio', { name: 'Dots' }));
    expect(onChange).toHaveBeenLastCalledWith({ pattern: 'DOTS', scale: 2, angle: 15 });
    const scale = screen.getByLabelText('Scale');
    fireEvent.change(scale, { target: { value: '4' } });
    fireEvent.blur(scale);
    expect(onChange).toHaveBeenLastCalledWith({ pattern: 'LINES45', scale: 4, angle: 15 });
    const angle = screen.getByLabelText('Angle');
    fireEvent.change(angle, { target: { value: '-45' } });
    fireEvent.keyDown(angle, { key: 'Enter' });
    expect(onChange).toHaveBeenLastCalledWith({ pattern: 'LINES45', scale: 2, angle: -45 });
  });

  it('is one tab stop and the arrows move the choice', () => {
    const onChange = vi.fn();
    render(<HatchEditor values={values} patterns={PATTERNS} onChange={onChange} />);
    expect(screen.getAllByRole('radio').filter((r) => r.tabIndex === 0)).toHaveLength(1);
    expect(screen.getByRole('radio', { name: 'Lines 45°' }).tabIndex).toBe(0);
    const group = screen.getByRole('radiogroup');
    fireEvent.keyDown(group, { key: 'ArrowRight' });
    expect(onChange).toHaveBeenLastCalledWith({ ...values, pattern: 'CROSS' });
    fireEvent.keyDown(group, { key: 'ArrowLeft' });
    expect(onChange).toHaveBeenLastCalledWith({ ...values, pattern: 'SOLID' });
    // it goes round
    fireEvent.keyDown(group, { key: 'ArrowUp' });
    fireEvent.keyDown(group, { key: 'ArrowUp' });
    expect(onChange).toHaveBeenLastCalledWith({ ...values, pattern: 'SOLID' });
  });

  it('does not report the pattern that is already chosen, nor a bad scale', () => {
    const onChange = vi.fn();
    render(<HatchEditor values={values} patterns={PATTERNS} onChange={onChange} />);
    fireEvent.click(screen.getByRole('radio', { name: 'Lines 45°' }));
    const scale = screen.getByLabelText<HTMLInputElement>('Scale');
    fireEvent.change(scale, { target: { value: '0' } });
    fireEvent.blur(scale);
    expect(scale.value).toBe('2');
    fireEvent.change(scale, { target: { value: '' } });
    fireEvent.blur(scale);
    expect(scale.value).toBe('2');
    expect(onChange).not.toHaveBeenCalled();
  });

  it('shows a pattern of a file that the library lacks, first, under its own name', () => {
    render(
      <HatchEditor
        values={{ pattern: 'ZIGZAG', scale: 1, angle: 0 }}
        patterns={PATTERNS}
        onChange={() => undefined}
      />,
    );
    const first = screen.getAllByRole('radio')[0]!;
    expect(first).toHaveTextContent('ZIGZAG');
    expect(first).toHaveAttribute('aria-checked', 'true');
  });

  it('has no scale or angle for a solid fill, and nothing to edit when read-only', () => {
    const { rerender } = render(
      <HatchEditor
        values={{ pattern: 'SOLID', scale: 1, angle: 0 }}
        patterns={PATTERNS}
        onChange={() => undefined}
      />,
    );
    expect(screen.getByLabelText('Scale')).toBeDisabled();
    expect(screen.getByLabelText('Angle')).toBeDisabled();
    rerender(
      <HatchEditor values={values} patterns={PATTERNS} disabled onChange={() => undefined} />,
    );
    for (const r of screen.getAllByRole('radio')) expect(r).toBeDisabled();
    expect(screen.getByLabelText('Scale')).toBeDisabled();
  });

  it('paints each pattern on its canvas with the colors of the theme', () => {
    const calls: string[] = [];
    const ctx = new Proxy(
      {},
      {
        get:
          (_t, prop: string) =>
          (...args: unknown[]) =>
            void calls.push(prop + ':' + args.length),
        set: (_t, prop: string) => {
          calls.push('set:' + prop);
          return true;
        },
      },
    );
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(ctx as never);
    render(
      <HatchEditor values={values} patterns={['LINES45', 'SOLID']} onChange={() => undefined} />,
    );
    expect(calls).toContain('stroke:0');
    expect(calls).toContain('set:strokeStyle');
    // the solid one is a fill
    expect(calls).toContain('fillRect:4');
  });
});

describe('HatchPanel', () => {
  it('is a labelled panel around the editor', () => {
    render(<HatchPanel values={values} patterns={PATTERNS} readOnly onChange={() => undefined} />);
    const panel = screen.getByTestId('cad-hatch');
    expect(within(panel).getByRole('heading', { name: 'Hatch' })).toBeInTheDocument();
    expect(within(panel).getByRole('radio', { name: 'Cross' })).toBeDisabled();
  });
});
