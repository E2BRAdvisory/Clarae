import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { initI18n } from '../i18n';
import { deckActions } from './actions';
import { FormatPane } from './FormatPane';
import { MediaCache } from './media';
import { LayoutGallery } from './LayoutGallery';
import { SelectionPane } from './SelectionPane';
import { createDeckStore } from './store';
import { testDeck } from './testFixtures';

const media = new MediaCache(() => Promise.resolve({ contentType: 'image/png', data: 'AAAA' }));
/** A cache whose files never arrive: the player of the pane stays loading, and nothing updates behind the test. */
const pending = {
  posterFor: () => undefined,
  fileFor: () => new Promise<string>(() => undefined),
} as unknown as MediaCache;

function mount(readOnly = false, deck = testDeck(), cache: MediaCache = media) {
  const ds = createDeckStore(deck, () => 0);
  const actions = deckActions(ds, media);
  const view = render(
    <FormatPane
      ds={ds}
      actions={actions}
      readOnly={readOnly}
      pickPicture={() => undefined}
      media={cache}
    />,
  );
  return {
    ds,
    actions,
    view,
    shape: (id: number) => ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === id)!,
  };
}

beforeEach(() => initI18n('en'));
afterEach(cleanup);

describe('FormatPane', () => {
  it('edits the slide when nothing is selected: background, layout, hidden', () => {
    const { ds } = mount();
    const bg = screen.getByRole('combobox', { name: 'Background: Kind' });
    expect((bg as HTMLSelectElement).value).toBe('inherit');
    fireEvent.change(bg, { target: { value: 'solid' } });
    expect(ds.store.getState().deck.slides[0]!.background!.type).toBe('solid');
    fireEvent.change(screen.getByRole('combobox', { name: 'Background: Kind' }), {
      target: { value: 'inherit' },
    });
    expect(ds.store.getState().deck.slides[0]!.background).toBeUndefined();
    fireEvent.click(screen.getByRole('checkbox', { name: /Hide this slide/ }));
    expect(ds.store.getState().deck.slides[0]!.hidden).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Reset the slide' }));
    expect(ds.store.getState().deck.slides[0]!.reset).toBe(true);
  });

  it('shows the transition of the slide as the file has it', () => {
    const deck = testDeck();
    deck.slides[0]!.info = {
      transition: { type: 'push', durationMs: 700, advanceOnClick: true, advanceAfterMs: 3000 },
      builds: [{ shapeId: 2, effect: 'fade', kind: 'entr', trigger: 'click' }],
    };
    mount(false, deck);
    expect(screen.getByText(/Transition: Push, 0.7 s\..*3 s.*1 animation steps/)).toBeTruthy();
  });

  it('changes the layout from the gallery, adding what the new layout has', () => {
    const deck = testDeck();
    const l2 = {
      ...deck.masters[0]!.layouts[0]!,
      id: 'L2',
      name: 'Two',
      placeholders: [{ type: 'pic', idx: 3, xfrm: { x: 1, y: 1, cx: 2, cy: 2 } }],
    };
    deck.masters[0]!.layouts.push(l2);
    const { ds } = mount(false, deck);
    fireEvent.click(screen.getByRole('button', { name: 'Two' }));
    const s = ds.store.getState().deck.slides[0]!;
    expect(s.layoutId).toBe('L2');
    expect(s.shapes.some((x) => x.ph?.type === 'pic')).toBe(true);
  });

  it('edits the fill, the line and the frame of a shape', () => {
    const { ds, shape } = mount();
    ds.select([5]);
    // the pane follows the selection
    cleanup();
    const actions = deckActions(ds, media);
    render(<FormatPane ds={ds} actions={actions} readOnly={false} pickPicture={() => undefined} />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Fill: Kind' }), {
      target: { value: 'linear' },
    });
    expect(shape(5).fill!.type).toBe('gradient');
    expect(screen.getAllByRole('listitem')).toHaveLength(2);
    fireEvent.click(screen.getByRole('button', { name: 'Add a stop' }));
    expect(shape(5).fill!.gradient!.stops).toHaveLength(3);
    fireEvent.click(screen.getByRole('button', { name: 'Remove stop 3' }));
    expect(shape(5).fill!.gradient!.stops).toHaveLength(2);

    fireEvent.change(screen.getByRole('combobox', { name: 'Dash' }), { target: { value: 'dot' } });
    expect(shape(5).line!.dash).toBe('dot');
    const w = screen.getByRole('spinbutton', { name: 'Width (pt)' });
    fireEvent.change(w, { target: { value: '3' } });
    fireEvent.blur(w);
    expect(shape(5).line!.width).toBe(38100);

    const x = screen.getByTestId('deck-frame-x');
    fireEvent.change(x, { target: { value: '2' } });
    fireEvent.keyDown(x, { key: 'Enter' });
    expect(shape(5).xfrm!.x).toBe(720000);
    fireEvent.change(screen.getByTestId('deck-frame-rot'), { target: { value: '45' } });
    fireEvent.blur(screen.getByTestId('deck-frame-rot'));
    expect(shape(5).xfrm!.rot).toBe(45 * 60000);
    fireEvent.click(screen.getByRole('button', { name: 'Flip horizontally' }));
    expect(shape(5).xfrm!.flipH).toBe(true);
  });

  it('puts a typed number back when it is not one, and commits once', () => {
    const { ds, shape } = mount();
    ds.select([5]);
    cleanup();
    render(
      <FormatPane
        ds={ds}
        actions={deckActions(ds, media)}
        readOnly={false}
        pickPicture={() => undefined}
      />,
    );
    const w = screen.getByTestId<HTMLInputElement>('deck-frame-w');
    const before = shape(5).xfrm!.cx;
    fireEvent.change(w, { target: { value: 'abc' } });
    fireEvent.blur(w);
    expect(shape(5).xfrm!.cx).toBe(before);
  });

  it('is read-only in a read-only presentation', () => {
    const { ds } = mount(true);
    expect(
      screen.getByRole<HTMLSelectElement>('combobox', { name: 'Background: Kind' }).disabled,
    ).toBe(true);
    expect(ds.store.getState().canUndo).toBe(false);
  });
});

describe('FormatPane: video and sound', () => {
  const withSound = (): ReturnType<typeof testDeck> => {
    const d = testDeck();
    d.slides[0]!.shapes.push({
      id: 20,
      kind: 'media',
      xfrm: { x: 0, y: 0, cx: 900000, cy: 900000 },
      media: {
        kind: 'audio',
        rId: 'rId2',
        contentType: 'audio/wav',
        name: 'beep.wav',
        playback: { start: 'click', loop: false, volume: 50000, muted: false },
      },
    });
    return d;
  };
  const play = (ds: ReturnType<typeof mount>['ds']) =>
    ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === 20)!.media!.playback;

  it('shows the options of the file and changes each as one step: start, repeat, volume, mute', () => {
    const { ds } = mount(false, withSound(), pending);
    act(() => ds.select([20]));
    const start = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Start' });
    expect(start.value).toBe('click');
    expect(screen.getByRole<HTMLInputElement>('slider', { name: 'Volume (%)' }).value).toBe('50');
    fireEvent.change(start, { target: { value: 'auto' } });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Repeat until stopped' }));
    fireEvent.change(screen.getByRole('slider', { name: 'Volume (%)' }), {
      target: { value: '80' },
    });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Mute' }));
    expect(play(ds)).toEqual({ start: 'auto', loop: true, volume: 80000, muted: true });
    act(() => ds.undo());
    expect(play(ds).muted).toBe(false);
    act(() => ds.undo());
    expect(play(ds).volume).toBe(50000);
    act(() => ds.undo());
    expect(play(ds).loop).toBe(false);
  });

  it('folds a drag of the volume into one step, and is read-only in a protected presentation', () => {
    const { ds } = mount(false, withSound(), pending);
    act(() => ds.select([20]));
    const volume = screen.getByRole('slider', { name: 'Volume (%)' });
    for (const v of ['60', '70', '90']) fireEvent.change(volume, { target: { value: v } });
    expect(play(ds).volume).toBe(90000);
    act(() => ds.undo());
    expect(play(ds).volume).toBe(50000);
    cleanup();
    const ro = mount(true, withSound(), pending);
    act(() => ro.ds.select([20]));
    expect(screen.getByRole<HTMLSelectElement>('combobox', { name: 'Start' }).disabled).toBe(true);
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Mute' }).disabled).toBe(true);
  });

  it('keeps the trim of the file out of reach: it is only said', () => {
    const d = withSound();
    d.slides[0]!.shapes.at(-1)!.media!.trim = { startMs: 2000, endMs: 0 };
    const { ds } = mount(false, d, pending);
    act(() => ds.select([20]));
    expect(
      screen.getByText('Trim kept from the file: 0:02 to the end (not editable here)'),
    ).toBeTruthy();
  });
});

describe('LayoutGallery', () => {
  it('marks the layout of the slide', () => {
    render(
      <LayoutGallery
        deck={testDeck()}
        current="ppt/slideLayouts/slideLayout2.xml"
        disabled={false}
        onPick={() => undefined}
      />,
    );
    expect(
      screen.getByRole('button', { name: 'Title and Content' }).getAttribute('aria-pressed'),
    ).toBe('true');
  });
});

describe('SelectionPane', () => {
  it('lists the shapes top first, selects, renames and hides them', () => {
    const ds = createDeckStore(testDeck(), () => 0);
    const actions = deckActions(ds, media);
    render(<SelectionPane ds={ds} actions={actions} readOnly={false} />);
    const rows = screen.getAllByRole('listitem');
    expect(rows).toHaveLength(3);
    expect(within(rows[0]!).getByRole('button', { name: 'Unsupported element' })).toBeTruthy();
    fireEvent.click(within(rows[0]!).getByRole('button', { name: 'Unsupported element' }));
    expect(ds.store.getState().selection).toEqual([9]);
    fireEvent.click(within(rows[1]!).getByRole('button', { name: 'Shape' }), { shiftKey: true });
    expect(ds.store.getState().selection).toEqual([9, 5]);
    fireEvent.click(within(rows[1]!).getByRole('button', { name: 'Hide the shape' }));
    expect(ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === 5)!.hidden).toBe(true);
    // rename with F2
    fireEvent.keyDown(
      within(screen.getAllByRole('listitem')[1]!).getByRole('button', { name: 'Shape' }),
      { key: 'F2' },
    );
    const input = screen.getByRole('textbox', { name: 'Name of the shape' });
    fireEvent.change(input, { target: { value: 'Badge' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === 5)!.name).toBe('Badge');
  });
});
