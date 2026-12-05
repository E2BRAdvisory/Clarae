import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { initI18n } from '../i18n';
import { BlocksPalette, blockOutline, type PaletteBlock } from './BlocksPalette';

const wide: PaletteBlock = {
  name: 'PLATE',
  baseX: 0,
  baseY: 0,
  entities: 3,
  bounds: { valid: true, minX: 0, minY: 0, maxX: 20, maxY: 10 },
  attributes: [
    { tag: 'NUM', value: '1' },
    { tag: 'MAT', value: 'x' },
  ],
};
const empty: PaletteBlock = {
  name: 'VOID',
  baseX: 0,
  baseY: 0,
  entities: 0,
  bounds: { valid: false, minX: 0, minY: 0, maxX: 0, maxY: 0 },
};

beforeEach(() => {
  initI18n('en');
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('blockOutline', () => {
  it('fits the box in the square, centered, with y going up', () => {
    const o = blockOutline(wide, 44, 6)!;
    // 20 by 10 in 32 px: 1.6 px per unit
    expect(o.rect.w).toBeCloseTo(32);
    expect(o.rect.h).toBeCloseTo(16);
    expect(o.rect.x).toBeCloseTo(6);
    expect(o.rect.y).toBeCloseTo(14);
    // the base point is the lower left corner of the box
    expect(o.base.x).toBeCloseTo(6);
    expect(o.base.y).toBeCloseTo(30);
  });
  it('keeps a base point outside the box inside the square, and has no box for an empty block', () => {
    const o = blockOutline({ ...wide, baseX: 1000, baseY: -1000 }, 44)!;
    expect(o.base.x).toBeLessThanOrEqual(42);
    expect(o.base.y).toBeLessThanOrEqual(42);
    expect(blockOutline(empty, 44)).toBeNull();
  });
  it('does not divide by zero for a block that is a point', () => {
    const point: PaletteBlock = {
      ...wide,
      bounds: { valid: true, minX: 3, minY: 3, maxX: 3, maxY: 3 },
    };
    const o = blockOutline(point, 44)!;
    expect(Number.isFinite(o.rect.w)).toBe(true);
    expect(Number.isFinite(o.base.x)).toBe(true);
  });
});

describe('BlocksPalette', () => {
  const mount = (over: Partial<Parameters<typeof BlocksPalette>[0]> = {}) => {
    const onInsert = vi.fn();
    render(
      <BlocksPalette
        blocks={[wide, empty]}
        readOnly={false}
        defaults={{ scale: 1, rotation: 0 }}
        onInsert={onInsert}
        {...over}
      />,
    );
    return onInsert;
  };

  it('lists the blocks with their object and attribute counts', () => {
    mount();
    expect(screen.getByRole('option', { name: /PLATE/ })).toHaveTextContent(
      '3 objects · 2 attributes',
    );
    expect(screen.getByRole('option', { name: /VOID/ })).toHaveTextContent('0 objects · empty');
  });

  it('inserts the picked block with the scale and the rotation of the fields', () => {
    const onInsert = mount({ defaults: { scale: 2, rotation: 90 } });
    const insert = screen.getByRole('button', { name: 'Insert' });
    expect(insert).toBeDisabled();
    fireEvent.click(screen.getByRole('option', { name: /PLATE/ }));
    expect(screen.getByRole('option', { name: /PLATE/ })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByLabelText('Scale')).toHaveValue(2);
    fireEvent.click(insert);
    expect(onInsert).toHaveBeenCalledWith({ name: 'PLATE', scale: 2, rotation: 90 });
  });

  it('inserts with a double click', () => {
    const onInsert = mount();
    fireEvent.doubleClick(screen.getByRole('option', { name: /PLATE/ }));
    expect(onInsert).toHaveBeenCalledWith({ name: 'PLATE', scale: 1, rotation: 0 });
  });

  it('keeps a scale that is not positive out of the insert', () => {
    const onInsert = mount();
    fireEvent.click(screen.getByRole('option', { name: /PLATE/ }));
    const scale = screen.getByLabelText<HTMLInputElement>('Scale');
    fireEvent.change(scale, { target: { value: '0' } });
    fireEvent.blur(scale);
    // the field goes back to what it was: the insert still works with that
    expect(scale.value).toBe('1');
    fireEvent.click(screen.getByRole('button', { name: 'Insert' }));
    expect(onInsert).toHaveBeenCalledWith({ name: 'PLATE', scale: 1, rotation: 0 });
  });

  it('inserts nothing in a read-only drawing', () => {
    const onInsert = mount({ readOnly: true });
    fireEvent.click(screen.getByRole('option', { name: /PLATE/ }));
    expect(screen.getByRole('button', { name: 'Insert' })).toBeDisabled();
    fireEvent.doubleClick(screen.getByRole('option', { name: /PLATE/ }));
    expect(onInsert).not.toHaveBeenCalled();
  });

  it('says when the drawing has no blocks, and forgets a block that is gone', () => {
    const { rerender } = render(
      <BlocksPalette
        blocks={[wide]}
        readOnly={false}
        defaults={{ scale: 1, rotation: 0 }}
        onInsert={() => undefined}
      />,
    );
    fireEvent.click(screen.getByRole('option', { name: /PLATE/ }));
    expect(screen.getByRole('button', { name: 'Insert' })).toBeEnabled();
    rerender(
      <BlocksPalette
        blocks={[]}
        readOnly={false}
        defaults={{ scale: 1, rotation: 0 }}
        onInsert={() => undefined}
      />,
    );
    expect(screen.getByText(/no blocks/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Insert' })).toBeDisabled();
  });
});
