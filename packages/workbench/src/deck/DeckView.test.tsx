import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { useSync } from '../state/sync';
import { linkInfo } from '../app/api';
import { flushAllNotes } from '../workspaces/flush';
import { decodeBase64 } from '../util/base64';
import { deckCommands } from './commands';
import { DeckView } from './DeckView';
import type { Deck, Shape } from './model';
import { testDeck } from './testFixtures';

let mock: WailsMock;
let vault: VaultInfo;
const PATH = 'Deck.pptx';

/**
 * A stand-in for the Go engine: opens the fixture and "saves" by echoing the deck with real ids, but
 * refuses what the real one refuses (a shape id used twice in a slide) and gives pictures a
 * relationship id.
 */
function fakeEngine(opts: { readOnly?: boolean; reason?: string; deck?: Deck } = {}) {
  const saves: Deck[] = [];
  const assigned: number[] = [];
  let seq = 100;
  let next = 49;
  const open = vi.spyOn(api.pptx, 'openPptx').mockImplementation(() =>
    Promise.resolve({
      token: 'tok1',
      deck: opts.deck ?? testDeck(),
      readOnly: opts.readOnly ?? false,
      reason: opts.reason ?? '',
    } as never),
  );
  const save = vi.spyOn(api.pptx, 'savePptx').mockImplementation((_t, json) => {
    const deck = JSON.parse(json) as Deck;
    saves.push(JSON.parse(json) as Deck);
    for (const s of deck.slides) {
      const seen = new Set<number>();
      const walk = (list: Shape[], fn: (sh: Shape) => void): void =>
        list.forEach((sh) => {
          fn(sh);
          walk(sh.children ?? [], fn);
        });
      let dup = 0;
      walk(s.shapes, (sh) => {
        if (sh.id > 0 && seen.has(sh.id)) dup = sh.id;
        seen.add(sh.id);
      });
      if (dup) return Promise.reject(new Error(`invalid-document: shape id ${dup} is used twice`));
      if (s.id.startsWith('new:')) s.id = `ppt/slides/slide${++seq}.xml#${seq}`;
      delete s.duplicateOf;
      walk(s.shapes, (sh) => {
        if (sh.id <= 0) {
          sh.id = ++next;
          assigned.push(sh.id);
        }
        if (sh.picture?.media) sh.picture = { rId: 'rId9' };
      });
    }
    return Promise.resolve({
      data: btoa(`SAVED${saves.length}`),
      slideIds: deck.slides.map((s) => s.id),
      deck,
    } as never);
  });
  const close = vi.spyOn(api.pptx, 'closePptx').mockResolvedValue();
  vi.spyOn(api.pptx, 'readMedia').mockRejectedValue(new Error('not-found: no media'));
  return { saves, assigned, open, save, close };
}

beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  useAppStore.setState({ layout: emptyLayout() });
  vault = await api.vault.open('/vaults/Deck');
  useAppStore.getState().setVault(vault);
  mock.vaults.get(vault.id)?.binaries.set(PATH, btoa('PPTX'));
});

afterEach(async () => {
  cleanup();
  await new Promise((r) => setTimeout(r, 0)); // the tab's session closes after its last save
  vi.restoreAllMocks();
});

const disk = (): string =>
  new TextDecoder().decode(decodeBase64(mock.vaults.get(vault.id)?.binaries.get(PATH) ?? ''));
const flush = async (): Promise<void> => {
  await act(async () => void (await flushAllNotes()));
};

async function setup(opts: Parameters<typeof fakeEngine>[0] = {}) {
  const engine = fakeEngine(opts);
  const view = render(<DeckView vaultId={vault.id} path={PATH} />);
  await screen.findByRole('toolbar');
  return { engine, ...view };
}

const thumbs = (): HTMLElement[] => screen.getAllByTestId('deck-thumb');
const stage = (): HTMLElement => screen.getByRole('group', { name: /^Slide \d+ of \d+$/ });
const shapeEl = (id: number): HTMLElement => {
  const el = screen.getByTestId('deck-stage').querySelector<HTMLElement>(`[data-shape-id="${id}"]`);
  if (!el) throw new Error(`no shape ${id} on the stage`);
  return el;
};

describe('DeckView', () => {
  it('opens the file through the core and shows the slides, the notes and the text', async () => {
    const { engine } = await setup();
    expect(engine.open).toHaveBeenCalledWith(btoa('PPTX'));
    expect(thumbs()).toHaveLength(2);
    expect(within(screen.getByTestId('deck-stage')).getByText('Quarterly review')).toBeTruthy();
    expect(screen.getByLabelText<HTMLTextAreaElement>('Speaker notes').value).toBe('Say hello');
    // what the model does not edit is drawn as a placeholder
    expect(
      within(screen.getByTestId('deck-stage')).getByRole('img', { name: /chart/ }),
    ).toBeTruthy();
    fireEvent.click(thumbs()[1]!);
    expect(within(screen.getByTestId('deck-stage')).getByText('Hello')).toBeTruthy();
    expect(stage().getAttribute('aria-label')).toBe('Slide 2 of 2');
  });

  it('saves an added slide through SavePptx and adopts its ids without losing undo', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'New slide after the current one' }));
    expect(thumbs()).toHaveLength(3);
    await flush();
    expect(engine.save).toHaveBeenCalledTimes(1);
    const sent = engine.saves[0]!;
    expect(sent.slides).toHaveLength(3);
    expect(sent.slides[1]!.id).toMatch(/^new:/);
    expect(sent.slides[1]!.layoutId).toBe(sent.slides[0]!.layoutId);
    expect(disk()).toBe('SAVED1');
    // the next save sends the real id of the new slide, and undo still works
    fireEvent.change(screen.getByLabelText('Speaker notes'), { target: { value: 'n' } });
    await flush();
    expect(engine.saves[1]!.slides[1]!.id).toMatch(/^ppt\/slides\/slide10\d\.xml#/);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await flush();
    expect(engine.saves[2]!.slides).toHaveLength(3);
    expect(engine.saves[2]!.slides[1]!.notes).toEqual([]);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(thumbs()).toHaveLength(2);
  });

  it('undoes and redoes with the keyboard from the view, but leaves text fields their own undo', async () => {
    await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    expect(thumbs()).toHaveLength(3);
    fireEvent.keyDown(stage(), { key: 'z', ctrlKey: true });
    expect(thumbs()).toHaveLength(2);
    fireEvent.keyDown(stage(), { key: 'z', ctrlKey: true, shiftKey: true });
    expect(thumbs()).toHaveLength(3);
    fireEvent.keyDown(stage(), { key: 'z', metaKey: true });
    fireEvent.keyDown(stage(), { key: 'y', ctrlKey: true });
    expect(thumbs()).toHaveLength(3);
    fireEvent.keyDown(screen.getByLabelText('Speaker notes'), { key: 'z', ctrlKey: true });
    expect(thumbs()).toHaveLength(3);
  });

  it('a copy of a slide of the file is sent as a copy of it', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    await flush();
    const copy = engine.saves[0]!.slides[1]!;
    expect(copy.duplicateOf).toBe('ppt/slides/slide1.xml#256');
  });

  it('selects a shape, nudges it with the arrows as one step, and saves the new position', async () => {
    const { engine } = await setup();
    fireEvent.pointerDown(shapeEl(5), { button: 0, clientX: 10, clientY: 10 });
    fireEvent.pointerUp(window);
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    expect(screen.getByRole('status', { name: '' }).textContent).toMatch(/Selected/);
    fireEvent.keyDown(stage(), { key: 'ArrowRight' });
    fireEvent.keyDown(stage(), { key: 'ArrowRight', shiftKey: true });
    await flush();
    const box = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 5)!;
    expect(box.xfrm!.x).toBe(5000000 + 9525 + 95250);
    fireEvent.keyDown(stage(), { key: 'z', ctrlKey: true });
    expect(thumbs()).toHaveLength(2);
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 5)!.xfrm!.x).toBe(5000000);
  });

  it('deletes the selection with Delete and tabs through the shapes', async () => {
    const { engine } = await setup();
    fireEvent.keyDown(stage(), { key: 'Tab' });
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    fireEvent.keyDown(stage(), { key: 'Tab' });
    fireEvent.keyDown(stage(), { key: 'Delete' });
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.shapes.map((s) => s.id)).toEqual([2, 9]);
    expect(screen.queryAllByTestId('deck-selection')).toHaveLength(0);
  });

  it('edits the text in place and writes it back into the run formatting', async () => {
    const { engine } = await setup();
    fireEvent.click(thumbs()[1]!);
    fireEvent.doubleClick(shapeEl(3));
    const box = await screen.findByLabelText<HTMLTextAreaElement>('Edit the text of the shape');
    expect(box.value).toBe('Hello\nWorld');
    fireEvent.change(box, { target: { value: 'Hello there\nWorld' } });
    await flush();
    const body = engine.saves.at(-1)!.slides[1]!.shapes[0]!.text!;
    expect(body.paragraphs[0]!.runs[0]).toMatchObject({ text: 'Hello there', italic: true });
    expect(body.paragraphs[1]!.runs[0]!.text).toBe('World');
    fireEvent.keyDown(box, { key: 'Escape' });
    expect(screen.queryByLabelText('Edit the text of the shape')).toBeNull();
  });

  it('adds a text box and a shape with their own ids, and orders the selection', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Add a text box' }));
    expect(await screen.findByLabelText('Edit the text of the shape')).toBeTruthy();
    fireEvent.keyDown(screen.getByLabelText('Edit the text of the shape'), { key: 'Escape' });
    fireEvent.change(screen.getByLabelText('Add a shape'), { target: { value: 'ellipse' } });
    fireEvent.click(screen.getByRole('button', { name: 'Send to back' }));
    await flush();
    const shapes = engine.saves.at(-1)!.slides[0]!.shapes;
    expect(shapes).toHaveLength(5);
    expect(shapes[0]).toMatchObject({ kind: 'shape', geom: 'ellipse' });
    expect(shapes.at(-1)!.kind).toBe('textbox');
    expect(shapes[0]!.id).toBeLessThanOrEqual(0 + 99);
  });

  it('shows read-only presentations with the reason and an application button, and never saves', async () => {
    const { engine } = await setup({ readOnly: true, reason: 'modify password' });
    expect(screen.getByText(/modify password/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Open with default app' })).toBeTruthy();
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'New slide after the current one' })
        .disabled,
    ).toBe(true);
    fireEvent.keyDown(stage(), { key: 'Delete' });
    fireEvent.keyDown(stage(), { key: 'z', ctrlKey: true });
    expect(screen.getByLabelText<HTMLTextAreaElement>('Speaker notes').readOnly).toBe(true);
    await flush();
    expect(engine.save).not.toHaveBeenCalled();
    // reading and presenting stay possible
    fireEvent.click(screen.getByRole('button', { name: 'Present from the first slide' }));
    expect(await screen.findByTestId('deck-show')).toBeTruthy();
  });

  it('is read-only on a read-only vault', async () => {
    useSync.setState({
      info: {
        [vault.id]: linkInfo({ linked: true, mount: true, permission: 'viewer', readOnly: true }),
      },
    });
    const { engine } = await setup();
    expect(screen.getByText(/vault is read-only/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    await flush();
    expect(thumbs()).toHaveLength(2);
    expect(engine.save).not.toHaveBeenCalled();
  });

  it('offers reload, overwrite and keep both when the file changed on disk under unsaved edits', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    act(() => {
      mock.vaults.get(vault.id)?.binaries.set(PATH, btoa('THEIRS'));
      mock.emit('vault:file-changed', { vaultId: vault.id, paths: [PATH] });
    });
    await flush();
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/changed on disk/);
    fireEvent.click(within(alert).getByRole('button', { name: 'Reload' }));
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
    // reloaded from disk: the engine opened the new bytes, the history started over
    await waitFor(() => expect(engine.open).toHaveBeenLastCalledWith(btoa('THEIRS')));
    await waitFor(() => expect(thumbs()).toHaveLength(2));
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Undo' }).disabled).toBe(true);
    expect(disk()).toBe('THEIRS');
  });

  it('shows the engine error when the file cannot be opened, without crashing', async () => {
    vi.spyOn(api.pptx, 'openPptx').mockRejectedValue(
      new Error('unsupported: .ppt is not supported'),
    );
    render(<DeckView vaultId={vault.id} path={PATH} />);
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(
      /cannot be opened here: .*does not support \(\.ppt is not supported\)/,
    );
    expect(screen.getByRole('button', { name: /Open with default app|Download/ })).toBeTruthy();
  });

  it('shows the error of a failed save and keeps the edits', async () => {
    const { engine } = await setup();
    engine.save.mockRejectedValueOnce(new Error('io: disk full'));
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    await flush();
    expect((await screen.findAllByRole('alert'))[0]!.textContent).toMatch(/could not be saved/);
    expect(thumbs()).toHaveLength(3);
  });

  it('reorders slides from the thumbnail list with the keyboard and by dragging', async () => {
    const { engine } = await setup();
    const list = screen.getByRole('listbox', { name: 'Slides' });
    fireEvent.keyDown(list, { key: 'ArrowDown', ctrlKey: true, shiftKey: true });
    await flush();
    expect(engine.saves.at(-1)!.slides.map((s) => s.id)).toEqual([
      'ppt/slides/slide2.xml#257',
      'ppt/slides/slide1.xml#256',
    ]);
    const dt = {
      data: {} as Record<string, string>,
      setData() {},
      effectAllowed: '',
      dropEffect: '',
    };
    fireEvent.dragStart(thumbs()[1]!, { dataTransfer: dt });
    fireEvent.dragOver(thumbs()[0]!, { dataTransfer: dt });
    fireEvent.drop(thumbs()[0]!, { dataTransfer: dt });
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.id).toBe('ppt/slides/slide1.xml#256');
  });

  it('deletes a slide from the list but never the last one', async () => {
    const { engine } = await setup();
    const list = screen.getByRole('listbox', { name: 'Slides' });
    fireEvent.keyDown(list, { key: 'Delete' });
    expect(thumbs()).toHaveLength(1);
    fireEvent.keyDown(list, { key: 'Delete' });
    expect(thumbs()).toHaveLength(1);
    await flush();
    expect(engine.saves.at(-1)!.slides).toHaveLength(1);
  });

  it('presents in the window: arrows, space, number and Enter, the presenter view, Escape', async () => {
    await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Present from the first slide' }));
    const show = await screen.findByTestId('deck-show');
    expect(within(show).getByText('Quarterly review')).toBeTruthy();
    expect(show.querySelector('.sr-only')?.textContent).toBe('Slide 1 of 2');
    fireEvent.keyDown(show, { key: 'ArrowRight' });
    expect(within(show).getByText('Hello')).toBeTruthy();
    fireEvent.keyDown(show, { key: 'ArrowLeft' });
    fireEvent.keyDown(show, { key: '2' });
    fireEvent.keyDown(show, { key: 'Enter' });
    expect(within(show).getByText('Hello')).toBeTruthy();
    fireEvent.keyDown(show, { key: 'p' });
    expect(within(show).getByLabelText('Elapsed time').textContent).toBe('00:00');
    expect(within(show).getByText('No notes for this slide.')).toBeTruthy();
    expect(within(show).getByText('Last slide')).toBeTruthy();
    fireEvent.keyDown(show, { key: 'Home' });
    expect(within(show).getByText('Say hello')).toBeTruthy();
    fireEvent.keyDown(show, { key: 'Escape' });
    expect(screen.queryByTestId('deck-show')).toBeNull();
  });

  it('skips hidden slides in the presentation', async () => {
    const hidden = testDeck();
    hidden.slides[0]!.hidden = true;
    vi.spyOn(api.pptx, 'openPptx').mockResolvedValue({
      token: 't',
      deck: hidden,
      readOnly: false,
      reason: '',
    } as never);
    vi.spyOn(api.pptx, 'closePptx').mockResolvedValue();
    render(<DeckView vaultId={vault.id} path={PATH} />);
    await screen.findByRole('toolbar');
    fireEvent.click(screen.getByRole('button', { name: 'Present from the first slide' }));
    const show = await screen.findByTestId('deck-show');
    expect(within(show).getByText('Hello')).toBeTruthy();
    expect(show.querySelector('.sr-only')?.textContent).toBe('Slide 2 of 2');
  });

  it('closes the engine session when the tab goes away, after saving what is pending', async () => {
    const { engine, unmount } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    unmount();
    await waitFor(() => expect(engine.close).toHaveBeenCalledWith('tok1'));
    expect(engine.save).toHaveBeenCalled();
    expect(engine.save.mock.invocationCallOrder[0]).toBeLessThan(
      engine.close.mock.invocationCallOrder[0]!,
    );
    await waitFor(() => expect(disk()).toBe('SAVED1'));
  });

  it('acts through the palette commands, only while its own tab is the active one', async () => {
    await setup();
    useAppStore.getState().openNote(PATH);
    const by = (id: string) => deckCommands.find((c) => c.id === id)!;
    expect(by('deck:undo').enabled?.()).toBe(false);
    act(() => void by('deck:slide-duplicate').run());
    expect(thumbs()).toHaveLength(3);
    expect(by('deck:undo').enabled?.()).toBe(true);
    // another tab in front: the commands are not for this one
    act(() => useAppStore.getState().openNote('Other.md', { newTab: true }));
    for (const id of ['deck:undo', 'deck:slide-add', 'deck:present'])
      expect(by(id).enabled?.()).toBe(false);
    act(() => useAppStore.getState().openNote(PATH));
    expect(by('deck:undo').enabled?.()).toBe(true);
    act(() => void by('deck:undo').run());
    expect(thumbs()).toHaveLength(2);
    act(() => void by('deck:present').run());
    expect(await screen.findByTestId('deck-show')).toBeTruthy();
  });

  it('duplicates a group with new ids for its children too', async () => {
    const deck = testDeck();
    deck.slides[0]!.shapes.push({
      id: 20,
      kind: 'group',
      xfrm: { x: 0, y: 0, cx: 1000000, cy: 1000000, chX: 0, chY: 0, chCx: 1000000, chCy: 1000000 },
      children: [
        { id: 21, kind: 'shape', geom: 'rect', xfrm: { x: 0, y: 0, cx: 10, cy: 10 } },
        { id: 22, kind: 'shape', geom: 'rect', xfrm: { x: 20, y: 0, cx: 10, cy: 10 } },
      ],
    });
    const { engine } = await setup({ deck });
    fireEvent.pointerDown(shapeEl(20), { button: 0, clientX: 1, clientY: 1 });
    fireEvent.pointerUp(window);
    fireEvent.keyDown(stage(), { key: 'd', ctrlKey: true });
    await flush();
    expect(screen.queryByRole('alert')).toBeNull();
    const shapes = engine.saves.at(-1)!.slides[0]!.shapes;
    const ids: number[] = [];
    const walk = (l: Shape[]): void => l.forEach((s) => (ids.push(s.id), walk(s.children ?? [])));
    walk(shapes);
    expect(shapes).toHaveLength(5);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('refuses to duplicate a shape tied to parts of its slide, and says why', async () => {
    const deck = testDeck();
    deck.slides[0]!.shapes[2]!.opaque = {
      label: 'chart',
      raw: '<p:graphicFrame><c:chart r:id="rId2"/></p:graphicFrame>',
    };
    const { engine } = await setup({ deck });
    fireEvent.pointerDown(shapeEl(9), { button: 0, clientX: 1, clientY: 1 });
    fireEvent.pointerUp(window);
    fireEvent.keyDown(stage(), { key: 'd', ctrlKey: true });
    expect(screen.getByTestId('deck-stage').querySelectorAll('[data-shape-id]')).toHaveLength(3);
    expect(screen.getByText(/cannot be duplicated/)).toBeTruthy();
    await flush();
    expect(engine.save).not.toHaveBeenCalled();
  });

  it('sends the original ids and relationship ids again when a deleted slide or picture comes back', async () => {
    const { engine } = await setup();
    // a picture, saved (its ids are adopted), deleted, saved, and brought back by undo
    const input = screen.getByTestId('deck-image-input');
    fireEvent.change(input, {
      target: { files: [new File([new Uint8Array([1, 2, 3])], 'p.png', { type: 'image/png' })] },
    });
    await waitFor(() => expect(screen.getAllByTestId('deck-selection')).toHaveLength(1));
    await flush();
    const picId = engine.assigned[0]!;
    fireEvent.keyDown(stage(), { key: 'Delete' });
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.shapes.some((s) => s.kind === 'picture')).toBe(false);
    fireEvent.keyDown(stage(), { key: 'z', ctrlKey: true });
    await flush();
    const pic = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.kind === 'picture')!;
    expect(pic.id).toBe(picId);
    expect(pic.picture).toEqual({ rId: 'rId9', alt: 'p.png' });
    // a slide of the file: deleted, saved, brought back, saved under its own id
    const list = screen.getByRole('listbox', { name: 'Slides' });
    fireEvent.keyDown(list, { key: 'Delete' });
    await flush();
    expect(engine.saves.at(-1)!.slides.map((s) => s.id)).toEqual(['ppt/slides/slide2.xml#257']);
    fireEvent.keyDown(list, { key: 'z', ctrlKey: true });
    await flush();
    expect(engine.saves.at(-1)!.slides.map((s) => s.id)).toEqual([
      'ppt/slides/slide1.xml#256',
      'ppt/slides/slide2.xml#257',
    ]);
  });

  it('says clearly when the engine refuses the document, and recovers after an undo', async () => {
    const { engine } = await setup();
    engine.save.mockRejectedValueOnce(new Error('invalid-document: shape id 11 is used twice'));
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate slide' }));
    await flush();
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/cannot be saved as it is/);
    expect(alert.textContent).toMatch(/shape id 11 is used twice/);
    fireEvent.click(within(alert).getByRole('button', { name: 'Undo' }));
    expect(thumbs()).toHaveLength(2);
    await flush();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(disk()).toBe('SAVED1');
  });

  it('keeps the text editor (and its caret) when a save renumbers the shape being edited', async () => {
    await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Add a text box' }));
    const box = await screen.findByLabelText<HTMLTextAreaElement>('Edit the text of the shape');
    fireEvent.change(box, { target: { value: 'abc' } });
    await flush();
    const after = screen.getByLabelText<HTMLTextAreaElement>('Edit the text of the shape');
    expect(after).toBe(box);
    expect(document.activeElement).toBe(box);
  });

  it('does not save the preview of a drag in progress', async () => {
    const { engine } = await setup();
    fireEvent.pointerDown(shapeEl(5), { button: 0, clientX: 0, clientY: 0 });
    fireEvent.pointerUp(window);
    fireEvent.keyDown(stage(), { key: 'ArrowRight' }); // makes the deck dirty
    fireEvent.pointerDown(shapeEl(5), { button: 0, clientX: 0, clientY: 0 });
    fireEvent.pointerMove(window, { clientX: 80, clientY: 0 });
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 5)!.xfrm!.x).toBe(
      5000000 + 9525,
    );
    fireEvent.pointerUp(window);
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 5)!.xfrm!.x).toBeGreaterThan(
      5000000 + 9525,
    );
  });
});
