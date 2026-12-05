import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api } from '../app/api';
import { initI18n } from '../i18n';
import { DesignPane } from './DesignPane';
import { createDeckStore } from './store';
import { testDeck } from './testFixtures';

const presets = [
  {
    id: 'aurora',
    name: 'Aurora',
    majorFont: 'Georgia',
    minorFont: 'Verdana',
    colors: { accent1: '#1F6FB2' },
  },
  {
    id: 'granite',
    name: 'Granite',
    majorFont: 'Arial',
    minorFont: 'Arial',
    colors: { accent1: '#C0392B' },
  },
];

function setup(over: { readOnly?: boolean; busy?: boolean; preset?: string } = {}) {
  const deck = testDeck();
  deck.theme = {
    ...deck.theme,
    name: 'Office Theme',
    ...(over.preset ? { preset: over.preset } : {}),
  };
  const ds = createDeckStore(deck, () => 0);
  const onApply = vi.fn();
  const onColors = vi.fn();
  const onFonts = vi.fn();
  render(
    <DesignPane
      ds={ds}
      readOnly={over.readOnly ?? false}
      busy={over.busy ?? false}
      onApply={onApply}
      onColors={onColors}
      onFonts={onFonts}
    />,
  );
  return { onApply, onColors, onFonts };
}

beforeEach(() => {
  initI18n('en');
  vi.spyOn(api.pptx, 'pptxThemes').mockResolvedValue(presets);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('DesignPane', () => {
  it('lists the themes of the core with their fonts, marks the current one and applies one', async () => {
    const { onApply } = setup({ preset: 'granite' });
    const aurora = await screen.findByRole('button', { name: 'Apply the theme Aurora' });
    expect(screen.getByText('Georgia / Verdana')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Apply the theme Granite' }).getAttribute('aria-pressed'),
    ).toBe('true');
    expect(aurora.getAttribute('aria-pressed')).toBe('false');
    fireEvent.click(aurora);
    expect(onApply).toHaveBeenCalledWith('aurora');
    expect(screen.getByText('Current theme: Office Theme')).toBeTruthy();
  });

  it('edits the colors of the scheme the theme has, one at a time, and ignores an unchanged one', async () => {
    const { onColors } = setup();
    await screen.findByRole('button', { name: 'Apply the theme Aurora' });
    // the fixture theme has three of the twelve colors
    expect(screen.getByTestId('deck-theme-color-accent1')).toBeTruthy();
    expect(screen.queryByTestId('deck-theme-color-accent2')).toBeNull();
    const accent = screen.getByTestId<HTMLInputElement>('deck-theme-color-accent1');
    expect(accent.value).toBe('#4472c4');
    fireEvent.change(accent);
    expect(onColors).not.toHaveBeenCalled();
    accent.value = '#00aa44';
    fireEvent.change(accent);
    expect(onColors).toHaveBeenCalledWith({ accent1: '#00AA44' });
  });

  it('changes the heading font and the body font apart', async () => {
    const { onFonts } = setup();
    await screen.findByRole('button', { name: 'Apply the theme Aurora' });
    const major = screen.getByRole('combobox', { name: 'Heading font' });
    expect((major as HTMLSelectElement).value).toBe('Calibri Light');
    expect(within(major).getByRole('option', { name: 'Calibri Light' })).toBeTruthy();
    fireEvent.change(major, { target: { value: 'Georgia' } });
    expect(onFonts).toHaveBeenLastCalledWith('Georgia', '');
    fireEvent.change(screen.getByRole('combobox', { name: 'Body font' }), {
      target: { value: 'Verdana' },
    });
    expect(onFonts).toHaveBeenLastCalledWith('', 'Verdana');
  });

  it('waits while a change is on its way and is read-only for a protected file', async () => {
    cleanup();
    setup({ busy: true });
    const aurora = await screen.findByRole<HTMLButtonElement>('button', {
      name: 'Apply the theme Aurora',
    });
    expect(aurora.disabled).toBe(true);
    expect(screen.getByTestId('deck-design-pane').getAttribute('aria-busy')).toBe('true');
    cleanup();
    setup({ readOnly: true });
    const again = await screen.findByRole<HTMLButtonElement>('button', {
      name: 'Apply the theme Aurora',
    });
    expect(again.disabled).toBe(true);
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Body font' }).disabled).toBe(
      true,
    );
  });

  it('says when the themes could not be read', async () => {
    vi.spyOn(api.pptx, 'pptxThemes').mockRejectedValue(new Error('boom'));
    setup();
    await waitFor(() => expect(screen.getByRole('alert').textContent).toMatch(/boom/));
  });
});
