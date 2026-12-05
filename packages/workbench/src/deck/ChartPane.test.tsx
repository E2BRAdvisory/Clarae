import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { initI18n } from '../i18n';
import { deckActions } from './actions';
import { sampleTable } from './chartOps';
import { FormatPane } from './FormatPane';
import type { MediaCache } from './media';
import { newChartShape, type Deck, type Shape } from './model';
import { createDeckStore } from './store';
import { testDeck } from './testFixtures';

const media = {
  posterFor: () => undefined,
  fileFor: () => new Promise<string>(() => undefined),
} as unknown as MediaCache;

const withChart = (
  kind = 'column',
  over: Partial<NonNullable<Shape['chart']>> = {},
  noTable = false,
): Deck => {
  const d = testDeck();
  const s = newChartShape(d, kind, sampleTable(kind));
  const chart = { ...s.chart!, rId: 'rId5', ...over };
  if (noTable) delete chart.table;
  d.slides[0]!.shapes.push({ ...s, id: 30, chart });
  return d;
};

async function mount(deck: Deck, readOnly = false) {
  const ds = createDeckStore(deck, () => 0);
  const actions = deckActions(ds, media);
  render(
    <FormatPane
      ds={ds}
      actions={actions}
      readOnly={readOnly}
      pickPicture={() => undefined}
      media={media}
    />,
  );
  act(() => ds.select([30]));
  const section = await screen.findByTestId('deck-chart-section');
  const chart = (): NonNullable<Shape['chart']> =>
    ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === 30)!.chart!;
  return { ds, section, chart };
}

beforeEach(() => initI18n('en'));
afterEach(cleanup);

const blur = (el: HTMLElement, value: string): void => {
  fireEvent.change(el, { target: { value } });
  fireEvent.blur(el);
};

describe('the chart section of the format pane', () => {
  it('changes the kind with the data that follow, the titles and the legend, one step each', async () => {
    const { section, chart, ds } = await mount(withChart());
    fireEvent.change(within(section).getByRole('combobox', { name: 'Chart type' }), {
      target: { value: 'scatter' },
    });
    expect(chart().kind).toBe('scatter');
    expect(chart().table!.categories).toBeUndefined();
    expect(chart().table!.series[0]!.x).toEqual([1, 2, 3, 4]);
    blur(within(section).getByRole('textbox', { name: 'Title' }), 'Sales');
    expect(chart().title).toBe('Sales');
    blur(within(section).getByRole('textbox', { name: 'Category axis title' }), 'Year');
    expect(chart().catTitle).toBe('Year');
    fireEvent.change(within(section).getByRole('combobox', { name: 'Legend' }), {
      target: { value: '' },
    });
    expect(chart().legend).toBe('');
    act(() => ds.undo());
    expect(chart().legend).toBe('r');
    act(() => ds.undo());
    act(() => ds.undo());
    act(() => ds.undo());
    expect(chart().kind).toBe('column');
    expect(chart().table!.categories).toHaveLength(4);
  });

  it('edits the data in a grid: a value, a name, a category, a blank, and refuses text for a number', async () => {
    const { section, chart } = await mount(withChart());
    blur(within(section).getByLabelText('Series 1, row 2'), '7,5');
    expect(chart().table!.series[0]!.values[1]).toBe(7.5);
    blur(within(section).getByLabelText('Series 1, row 3'), '');
    expect(chart().table!.series[0]!.values[2]).toBeNull();
    const cell = within(section).getByLabelText<HTMLInputElement>('Series 1, row 1');
    blur(cell, 'abc');
    expect(chart().table!.series[0]!.values[0]).toBe(4.3);
    expect(cell.value).toBe('4.3');
    blur(within(section).getByLabelText('Name of series 2'), 'Costs');
    expect(chart().table!.series[1]!.name).toBe('Costs');
    blur(within(section).getByLabelText('Category of row 4'), 'Dec');
    expect(chart().table!.categories![3]).toBe('Dec');
    // the model of the file is gone: the shape is drawn from its table
    expect(chart().model).toBeUndefined();
  });

  it('adds and removes rows and series, one of each at least', async () => {
    const { section, chart } = await mount(withChart());
    fireEvent.click(within(section).getByRole('button', { name: 'Add a row' }));
    expect(chart().table!.categories).toHaveLength(5);
    fireEvent.click(within(section).getByRole('button', { name: 'Add a series' }));
    expect(chart().table!.series).toHaveLength(3);
    fireEvent.click(within(section).getByRole('button', { name: 'Remove row 1' }));
    expect(chart().table!.categories![0]).toBe('Category 2');
    fireEvent.click(within(section).getByRole('button', { name: 'Remove Series 3' }));
    fireEvent.click(within(section).getByRole('button', { name: 'Remove Series 2' }));
    expect(chart().table!.series).toHaveLength(1);
    expect(
      within(section).getByRole<HTMLButtonElement>('button', { name: 'Remove Series 1' }).disabled,
    ).toBe(true);
  });

  it('draws X and Y columns for a scatter chart and one series for a pie', async () => {
    const xy = await mount(withChart('scatter'));
    expect(within(xy.section).getByLabelText('X of Series 1, row 1')).toBeTruthy();
    blur(within(xy.section).getByLabelText('X of Series 1, row 1'), '10');
    expect(xy.chart().table!.series[0]!.x![0]).toBe(10);
    cleanup();
    const pie = await mount(withChart('pie'));
    expect(
      within(pie.section).getByRole<HTMLButtonElement>('button', { name: 'Add a series' }).disabled,
    ).toBe(true);
    expect(within(pie.section).queryByRole('textbox', { name: 'Category axis title' })).toBeNull();
  });

  it('says why a chart cannot be edited, and still lets its title change', async () => {
    const { section, chart } = await mount(
      withChart('combo', { editable: false, reason: 'a combination chart' }, true),
    );
    expect(section.textContent).toContain('This chart cannot be edited here: a combination chart');
    expect(
      within(section).getByRole<HTMLSelectElement>('combobox', { name: 'Chart type' }).disabled,
    ).toBe(true);
    expect(within(section).queryByTestId('deck-chart-data')).toBeNull();
    blur(within(section).getByRole('textbox', { name: 'Title' }), 'Plan');
    expect(chart().title).toBe('Plan');
    expect(chart().kind).toBe('combo');
  });

  it('is read-only in a read-only presentation', async () => {
    const { section } = await mount(withChart(), true);
    expect(
      within(section).getByRole<HTMLSelectElement>('combobox', { name: 'Chart type' }).disabled,
    ).toBe(true);
    expect(within(section).getByLabelText<HTMLInputElement>('Series 1, row 1').disabled).toBe(true);
    expect(
      within(section).getByRole<HTMLButtonElement>('button', { name: 'Add a row' }).disabled,
    ).toBe(true);
  });
});
