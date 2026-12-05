import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { initI18n } from '../../i18n';
import { swatchesOf, ThemeColorButton } from './ThemeColors';

beforeEach(() => initI18n('en'));
afterEach(cleanup);

describe('swatchesOf', () => {
  it('keeps the colors the scheme has, in the order of the palette, as lowercase #rrggbb', () => {
    const s = swatchesOf({
      accent2: '#AABBCC80',
      dk1: '#000000',
      accent1: '#112233',
      other: '#ffffff',
    });
    expect(s).toEqual([
      { key: 'dk1', hex: '#000000' },
      { key: 'accent1', hex: '#112233' },
      { key: 'accent2', hex: '#aabbcc' },
    ]);
    expect(swatchesOf(undefined)).toEqual([]);
  });
});

describe('ThemeColorButton', () => {
  const swatches = swatchesOf({ dk1: '#000000', accent1: '#4472c4' });

  it('opens a palette of named colors, marks the one the thing has and reports the pick', () => {
    const onPick = vi.fn();
    render(
      <ThemeColorButton
        label="Theme colors"
        swatches={swatches}
        selected="accent1"
        onPick={onPick}
      />,
    );
    expect(screen.queryByTestId('theme-color-dk1')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Theme colors' }));
    expect(screen.getByRole('button', { name: 'Accent 1' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(screen.getByRole('button', { name: 'Text 1' }).getAttribute('aria-pressed')).toBe(
      'false',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Text 1' }));
    expect(onPick).toHaveBeenCalledWith('dk1');
    // the palette closes after a pick
    expect(screen.queryByRole('button', { name: 'Text 1' })).toBeNull();
  });

  it('is not drawn for a document with no theme colors, and can be disabled', () => {
    const { container, rerender } = render(
      <ThemeColorButton label="Theme colors" swatches={[]} onPick={vi.fn()} />,
    );
    expect(container.textContent).toBe('');
    rerender(
      <ThemeColorButton label="Theme colors" swatches={swatches} disabled onPick={vi.fn()} />,
    );
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Theme colors' }).disabled).toBe(
      true,
    );
  });
});
