import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { initI18n } from '../i18n';
import { dialog } from '../ui/dialogs';
import { MediaCache } from './media';
import { MasterView, type MasterApi } from './MasterView';
import { buildIdMap, type Deck } from './model';
import { findLayout } from './schema';
import { createDeckStore, type DeckStore } from './store';
import { LAYOUT_ID, MASTER_ID, SECOND_LAYOUT_ID, testSchemaDeck } from './testFixtures';

const media = new MediaCache(() => Promise.reject(new Error('not-found')));
let api: MasterApi | null = null;

function setup(deck: Deck = testSchemaDeck(), readOnly = false) {
  const real: DeckStore = createDeckStore(deck);
  real.setView('master');
  const out = render(
    <MasterView real={real} media={media} readOnly={readOnly} onApi={(a) => (api = a)} />,
  );
  return { real, ...out };
}

const items = (): HTMLElement[] => screen.getAllByTestId('deck-master-item');
const current = (): string =>
  items().find((i) => i.getAttribute('aria-current') === 'true')?.title ?? '';
const layouts = (real: DeckStore): string[] =>
  real.store.getState().deck.masters[0]!.layouts.map((l) => l.name ?? l.id);
const stage = (): HTMLElement => screen.getByTestId('deck-stage');

beforeEach(() => {
  initI18n('en');
  api = null;
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('MasterView', () => {
  it('lists the master and its layouts, opens on the layout of the slide in front and shows its shapes on the stage', () => {
    setup();
    expect(items().map((i) => i.title)).toEqual(['Slide master', 'Title and Content', 'Section']);
    expect(items().map((i) => i.dataset.kind)).toEqual(['master', 'layout', 'layout']);
    expect(current()).toBe('Title and Content');
    expect(screen.getByRole('group', { name: 'Editing: Title and Content' })).toBeTruthy();
    expect(within(stage()).getByText('Click to edit the title')).toBeTruthy();
    fireEvent.click(items()[0]!);
    expect(current()).toBe('Slide master');
    expect(screen.getByRole('group', { name: 'Editing: Slide master' })).toBeTruthy();
    fireEvent.click(items()[2]!);
    expect(current()).toBe('Section');
  });

  it('duplicates a layout after its source with a handle and its shapes, as one step that undo takes back', () => {
    const { real } = setup();
    fireEvent.click(screen.getByTestId('deck-layout-duplicate'));
    expect(layouts(real)).toEqual(['Title and Content', 'Title and Content (copy)', 'Section']);
    const copy = real.store.getState().deck.masters[0]!.layouts[1]!;
    expect(copy.id).toMatch(/^new-layout:/);
    expect(copy.duplicateOf).toBe(LAYOUT_ID);
    expect(copy.tree).toHaveLength(2);
    expect(items().map((i) => i.title)).toEqual([
      'Slide master',
      'Title and Content',
      'Title and Content (copy)',
      'Section',
    ]);
    // the copy is the part in front, with its shapes
    expect(current()).toBe('Title and Content (copy)');
    expect(within(stage()).getByText('Click to edit the title')).toBeTruthy();
    expect(real.store.getState().undoLabel).toBe('duplicateLayout');
    act(() => real.undo());
    expect(layouts(real)).toEqual(['Title and Content', 'Section']);
    expect(items()).toHaveLength(3);
    // the view follows: the part that was in front is gone, a neighbour takes its place
    expect(items().map((i) => i.title)).not.toContain('Title and Content (copy)');
    act(() => real.redo());
    expect(items()).toHaveLength(4);
  });

  it('adds a layout from the one in front and renames it with the name asked for', async () => {
    vi.spyOn(dialog, 'prompt').mockResolvedValue('  Wide  ');
    const { real } = setup();
    fireEvent.click(screen.getByTestId('deck-layout-add'));
    expect(layouts(real)).toContain('New layout');
    fireEvent.click(screen.getByTestId('deck-layout-rename'));
    await waitFor(() => expect(layouts(real)).toContain('Wide'));
    expect(layouts(real)).not.toContain('New layout');
    expect(current()).toBe('Wide');
    expect(dialog.prompt).toHaveBeenCalledWith('Rename the layout', 'New layout', 'Name');
  });

  it('renames from the field of the pane on Enter, and Escape gives the name back', () => {
    const { real } = setup();
    const field = screen.getByTestId<HTMLInputElement>('deck-layout-name');
    fireEvent.change(field, { target: { value: 'Agenda' } });
    fireEvent.keyDown(field, { key: 'Escape' });
    expect(field.value).toBe('Title and Content');
    fireEvent.change(field, { target: { value: 'Agenda' } });
    fireEvent.blur(field);
    expect(layouts(real)[0]).toBe('Agenda');
    expect(current()).toBe('Agenda');
  });

  it('moves a layout with the buttons and by dragging, and the master shapes show under it when asked', () => {
    const { real } = setup();
    fireEvent.click(screen.getByRole('button', { name: 'Move the layout down' }));
    expect(layouts(real)).toEqual(['Section', 'Title and Content']);
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Move the layout down' }).disabled,
    ).toBe(true);
    // drag Title and Content (now second) before Section
    const from = items().find((i) => i.title === 'Title and Content')!;
    const to = items().find((i) => i.title === 'Section')!;
    const data = new Map<string, string>();
    const dataTransfer = {
      effectAllowed: '',
      setData: (k: string, v: string) => data.set(k, v),
      getData: (k: string) => data.get(k) ?? '',
    };
    fireEvent.dragStart(from, { dataTransfer });
    fireEvent.dragOver(to, { dataTransfer });
    fireEvent.drop(to, { dataTransfer });
    expect(layouts(real)).toEqual(['Title and Content', 'Section']);
    const show = screen.getByRole<HTMLInputElement>('checkbox', {
      name: 'Show the master’s shapes',
    });
    expect(show.checked).toBe(true);
    fireEvent.click(show);
    expect(findLayout(real.store.getState().deck, LAYOUT_ID)!.layout.showMasterShapes).toBe(false);
  });

  it('refuses to delete a layout that slides use, saying how many, and deletes an unused one after asking', async () => {
    const alert = vi.spyOn(dialog, 'alert').mockResolvedValue();
    const confirm = vi.spyOn(dialog, 'confirm').mockResolvedValue(true);
    const { real } = setup();
    fireEvent.click(screen.getByTestId('deck-layout-delete'));
    await waitFor(() => expect(alert).toHaveBeenCalled());
    expect(alert.mock.calls[0]![1]).toBe(
      'The layout is used by 2 slides: change the layout of those slides first.',
    );
    expect(confirm).not.toHaveBeenCalled();
    expect(layouts(real)).toHaveLength(2);
    fireEvent.click(items()[2]!);
    fireEvent.click(screen.getByTestId('deck-layout-delete'));
    await waitFor(() => expect(layouts(real)).toEqual(['Title and Content']));
    expect(confirm.mock.calls[0]![1]).toBe('Delete the layout “Section”? You can undo it.');
    // the view moves to the layout that is left, and undo brings the deleted one back
    expect(current()).toBe('Title and Content');
    act(() => real.undo());
    expect(layouts(real)).toEqual(['Title and Content', 'Section']);
    expect(findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)).toBeDefined();
  });

  it('keeps the choice when the delete is not confirmed', async () => {
    vi.spyOn(dialog, 'confirm').mockResolvedValue(false);
    const { real } = setup();
    fireEvent.click(items()[2]!);
    fireEvent.click(screen.getByTestId('deck-layout-delete'));
    await act(async () => void (await Promise.resolve()));
    expect(layouts(real)).toHaveLength(2);
  });

  it('adds a placeholder of a type to the layout, with its prompt and the first free index, as one undo step', () => {
    const { real } = setup();
    fireEvent.click(items()[2]!);
    fireEvent.change(screen.getByRole('combobox', { name: 'Insert a placeholder' }), {
      target: { value: 'pic' },
    });
    const tree = findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.tree!;
    expect(tree).toHaveLength(1);
    expect(tree[0]).toMatchObject({ kind: 'placeholder', ph: { type: 'pic', idx: 10 } });
    expect(tree[0]!.id).toBeLessThan(0);
    expect(within(stage()).getByText('Click to add a picture')).toBeTruthy();
    // the slides that use another layout, and the layout's own list of placeholders, follow
    expect(
      findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.placeholders[0],
    ).toMatchObject({
      type: 'pic',
      idx: 10,
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Insert a placeholder' }), {
      target: { value: 'pic' },
    });
    expect(
      findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.tree!.map((s) => s.ph?.idx),
    ).toEqual([10, 11]);
    expect(real.store.getState().undoLabel).toBe('addPlaceholder');
    act(() => real.undo());
    expect(findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.tree).toHaveLength(1);
    act(() => real.undo());
    expect(findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.tree).toHaveLength(0);
    expect(within(stage()).queryByText('Click to add a picture')).toBeNull();
  });

  it('offers a master only the placeholders it can have, and changes the type of the one selected', () => {
    const { real } = setup();
    fireEvent.click(items()[0]!);
    const select = screen.getByRole('combobox', { name: 'Insert a placeholder' });
    const options = within(select)
      .getAllByRole('option')
      .map((o) => o.textContent);
    expect(options).toEqual(['Placeholder', 'Title', 'Text', 'Date', 'Footer', 'Slide number']);
    // a layout offers all nine
    fireEvent.click(items()[1]!);
    expect(
      within(screen.getByRole('combobox', { name: 'Insert a placeholder' })).getAllByRole('option'),
    ).toHaveLength(10);
    // select the body placeholder and make it a content placeholder
    fireEvent.pointerDown(stage().querySelector('[data-shape-id="3"]')!, {
      button: 0,
      clientX: 5,
      clientY: 5,
    });
    const type = screen.getByRole('combobox', { name: 'Placeholder type' });
    fireEvent.change(type, { target: { value: 'obj' } });
    const tree = findLayout(real.store.getState().deck, LAYOUT_ID)!.layout.tree!;
    expect(tree.find((s) => s.id === 3)!.ph).toEqual({ idx: 1, type: 'obj' });
  });

  it('hands what the stage changes to the deck as one step of its history, and takes a change from there back', () => {
    const { real } = setup();
    expect(real.store.getState().canUndo).toBe(false);
    act(() => api!.actions.addTextbox());
    const before = () => findLayout(real.store.getState().deck, LAYOUT_ID)!.layout.tree!;
    expect(before()).toHaveLength(3);
    expect(before()[2]!.kind).toBe('textbox');
    expect(real.store.getState().canUndo).toBe(true);
    act(() => real.undo());
    expect(before()).toHaveLength(2);
    expect(real.store.getState().canUndo).toBe(false);
    // the new text box is being typed in: the stage waits for the end of the edit, then shows what the deck has
    expect(stage().querySelectorAll('[data-shape-id]')).toHaveLength(3);
    act(() => api!.ds.setEditing(null));
    expect(stage().querySelectorAll('[data-shape-id]')).toHaveLength(2);
    expect(real.store.getState().deck.slides).toHaveLength(2);
  });

  it('edits the master: its shapes, its background, and the text styles of its levels', () => {
    const { real } = setup();
    fireEvent.click(items()[0]!);
    act(() => api!.actions.addTextbox());
    expect(real.store.getState().deck.masters[0]!.tree).toHaveLength(3);
    act(() => api!.actions.setBackground({ type: 'solid', color: { hex: '#112233' } }));
    expect(real.store.getState().deck.masters[0]!.background).toEqual({
      type: 'solid',
      color: { hex: '#112233' },
    });
    fireEvent.click(screen.getByTestId('deck-master-styles-button'));
    const pane = screen.getByTestId('deck-text-styles-pane');
    const size = within(pane).getByTestId('deck-style-size');
    expect((size as HTMLInputElement).value).toBe('44');
    fireEvent.change(size, { target: { value: '40' } });
    fireEvent.blur(size);
    expect(real.store.getState().deck.masters[0]!.textStyles!.title[0]).toEqual({
      size: 4000,
      bold: true,
    });
    fireEvent.change(within(pane).getByRole('combobox', { name: 'Text' }), {
      target: { value: 'body' },
    });
    fireEvent.change(within(pane).getByRole('combobox', { name: 'Level' }), {
      target: { value: '1' },
    });
    fireEvent.click(within(pane).getByRole('checkbox', { name: 'Italic' }));
    expect(real.store.getState().deck.masters[0]!.textStyles!.body[1]).toEqual({ italic: true });
    expect(real.store.getState().undoLabel).toBe('textStyles');
    act(() => real.undo());
    expect(real.store.getState().deck.masters[0]!.textStyles!.body[1]).toEqual({});
  });

  it('locks a master or layout the core cannot rewrite, with the reason, and edits nothing in it', () => {
    const deck = testSchemaDeck();
    deck.masters[0]!.layouts[1]!.readOnly = 'it has no shape tree';
    setup(deck);
    fireEvent.click(items()[2]!);
    expect(screen.getByTestId('deck-master-readonly').textContent).toBe(
      'Read-only: it has no shape tree',
    );
    for (const id of ['deck-layout-duplicate', 'deck-layout-rename', 'deck-layout-delete'])
      expect(screen.getByTestId<HTMLButtonElement>(id).disabled).toBe(true);
    expect(
      screen.getByRole<HTMLSelectElement>('combobox', { name: 'Insert a placeholder' }).disabled,
    ).toBe(true);
    expect(api!.can('layout-delete')).toBe(false);
    expect(api!.can('placeholder-add')).toBe(false);
    // the other layouts stay editable
    fireEvent.click(items()[1]!);
    expect(screen.queryByTestId('deck-master-readonly')).toBeNull();
    expect(api!.can('layout-duplicate')).toBe(true);
  });

  it('is only for looking in a read-only presentation', () => {
    setup(testSchemaDeck(), true);
    expect(screen.getByTestId<HTMLButtonElement>('deck-layout-add').disabled).toBe(true);
    expect(api!.can('layout-add')).toBe(false);
    expect(api!.can('bold')).toBe(false);
    expect(api!.can('master-text-styles')).toBe(true);
    expect(api!.can('master-close')).toBe(true);
  });

  it('gives the commands the actions that make sense on a master, and closes', () => {
    const { real } = setup();
    expect(api!.can('layout-move-up')).toBe(false);
    expect(api!.can('layout-move-down')).toBe(true);
    expect(api!.can('slide-hide')).toBe(false);
    expect(api!.can('insert-table')).toBe(false);
    expect(api!.can('arrange-align-left')).toBe(false); // nothing selected yet
    act(() => api!.run('layout-move-down'));
    expect(layouts(real)).toEqual(['Section', 'Title and Content']);
    act(() => api!.run('placeholder-add'));
    expect(findLayout(real.store.getState().deck, LAYOUT_ID)!.layout.tree!).toHaveLength(3);
    act(() => api!.run('master-text-styles'));
    expect(screen.getByTestId('deck-text-styles-pane')).toBeTruthy();
    act(() => api!.run('master-text-styles'));
    expect(screen.queryByTestId('deck-text-styles-pane')).toBeNull();
    fireEvent.click(screen.getByTestId('deck-master-close'));
    expect(real.store.getState().view).toBe('normal');
  });

  it('keeps the selection of a shape the core renumbered at a save', () => {
    const { real } = setup();
    fireEvent.click(items()[2]!);
    fireEvent.change(screen.getByRole('combobox', { name: 'Insert a placeholder' }), {
      target: { value: 'body' },
    });
    const sent = real.store.getState().deck;
    const temp = findLayout(sent, SECOND_LAYOUT_ID)!.layout.tree![0]!.id;
    expect(temp).toBeLessThan(0);
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    // the save came back: the shape has its real id
    const saved = structuredClone<Deck>(sent);
    findLayout(saved, SECOND_LAYOUT_ID)!.layout.tree![0]!.id = 77;
    act(() => real.adopt(buildIdMap(sent, saved), saved));
    expect(findLayout(real.store.getState().deck, SECOND_LAYOUT_ID)!.layout.tree![0]!.id).toBe(77);
    expect(stage().querySelector('[data-shape-id="77"]')).not.toBeNull();
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
  });

  it('projects again what the core resolved at a save, keeping the selection, and waits while a text is being typed', () => {
    const { real } = setup();
    fireEvent.pointerDown(stage().querySelector('[data-shape-id="3"]')!, {
      button: 0,
      clientX: 5,
      clientY: 5,
    });
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    // what a save returns: the placeholders of the layout have their geometry resolved
    const saved = structuredClone<Deck>(real.store.getState().deck);
    saved.masters[0]!.layouts[0]!.placeholders = [
      { idx: 1, xfrm: { x: 1000000, y: 2000000, cx: 3000000, cy: 1000000 } },
    ];
    act(() => real.adopt({ slides: new Map(), layouts: new Map(), trees: new Map() }, saved));
    const body = stage().querySelector<HTMLElement>('[data-shape-id="3"]')!;
    expect(parseFloat(body.style.left)).toBeCloseTo(1000000 / 9525, 2);
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    expect(MASTER_ID).toBeTruthy();
  });
});
