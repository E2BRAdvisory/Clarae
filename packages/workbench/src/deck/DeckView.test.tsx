import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { api, type VaultInfo } from '../app/api';
import { initI18n } from '../i18n';
import { installHotkeys } from '../test/hotkeys';
import { installWailsMock, type WailsMock } from '../test/wails-mock';
import { useAppStore } from '../state/store';
import { emptyLayout } from '../workspace/layout';
import { useSync } from '../state/sync';
import { linkInfo } from '../app/api';
import { flushAllNotes } from '../workspaces/flush';
import { decodeBase64 } from '../util/base64';
import { commandById } from '../commands/registry';
import { dialog } from '../ui/dialogs';
import { deckCommands } from './commands';
import { DeckView } from './DeckView';
import type { Deck, Shape, SlideComment } from './model';
import { LAYOUT_ID, testDeck, testSchemaDeck } from './testFixtures';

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
  /** The comments the "file" has, by slide id: what a save without `comments` leaves as they are. */
  const fileComments = new Map<string, SlideComment[]>();
  let guid = 0;
  let seq = 100;
  let next = 49;
  let layoutSeq = 20;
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
      // the comments as the core writes them: new ids become GUIDs, a slide sent without them keeps the file's
      const sentComments = s.comments;
      const sentId = s.id;
      const known = fileComments.get(sentId);
      if (sentComments) {
        const ids = new Map<string, string>();
        const saved = sentComments.map((c) => {
          const id = c.id.startsWith('new:') ? `{guid-${++guid}}` : c.id;
          ids.set(c.id, id);
          return { ...c, id };
        });
        s.comments = saved.map((c) =>
          c.parentId === undefined ? c : { ...c, parentId: ids.get(c.parentId) ?? c.parentId },
        );
      } else s.comments = known ?? [];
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
      fileComments.set(s.id, s.comments);
      delete s.duplicateOf;
      walk(s.shapes, (sh) => {
        if (sh.id <= 0) {
          sh.id = ++next;
          assigned.push(sh.id);
        }
        if (sh.picture?.media) sh.picture = { rId: 'rId9' };
        // a chart just added: the core makes its part
        if (sh.chart && !sh.chart.rId) sh.chart = { ...sh.chart, rId: 'rId11' };
        // a media file just added: the core writes it and gives the shape its relationships
        if (sh.media?.new) {
          const { new: file, ...rest } = sh.media;
          sh.media = {
            ...rest,
            rId: 'rId7',
            embedRId: 'rId8',
            posterRId: 'rId9',
            name: file.name ?? 'media1.wav',
            size: file.data.length,
          };
        }
      });
    }
    // the masters and layouts: a new layout gets the name of a part (in the slides that name it too), and the
    // shapes of the trees the ids they were missing
    for (const m of deck.masters) {
      for (const part of [m, ...m.layouts])
        for (const sh of part.tree ?? []) if (sh.id <= 0) sh.id = ++next;
      for (const l of m.layouts) {
        if (!l.id.startsWith('new-layout:')) continue;
        const real = `ppt/slideLayouts/slideLayout${++layoutSeq}.xml`;
        for (const s of deck.slides) if (s.layoutId === l.id) s.layoutId = real;
        l.id = real;
        delete l.duplicateOf;
      }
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

let offKeys = (): void => undefined;
beforeEach(async () => {
  initI18n('en');
  mock = installWailsMock();
  useSync.setState({ info: {} });
  useAppStore.setState({ layout: emptyLayout() });
  vault = await api.vault.open('/vaults/Deck');
  useAppStore.getState().setVault(vault);
  offKeys = installHotkeys();
  useAppStore.getState().openNote(PATH);
  mock.vaults.get(vault.id)?.binaries.set(PATH, btoa('PPTX'));
});

afterEach(async () => {
  cleanup();
  offKeys();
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
    const notes = screen.getByLabelText('Speaker notes');
    notes.focus();
    fireEvent.keyDown(notes, { key: 'z', ctrlKey: true });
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
    fireEvent.click(screen.getByRole('button', { name: 'Add a shape' }));
    fireEvent.click(
      within(screen.getByTestId('deck-shape-gallery')).getByRole('button', { name: 'Ellipse' }),
    );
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
    // undo and redo are the generic commands, with deck:undo and deck:redo as their aliases
    const by = (id: string) => commandById.get(id) ?? deckCommands.find((c) => c.id === id)!;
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

describe('DeckView: the editor of ADR-0080', () => {
  const select = (id: number): void => {
    fireEvent.pointerDown(shapeEl(id), { button: 0, clientX: 10, clientY: 10 });
    fireEvent.pointerUp(window);
  };

  it('formats the selected shape from the toolbar and saves the run marks', async () => {
    const { engine } = await setup();
    select(2);
    fireEvent.click(screen.getByRole('button', { name: 'Underline' }));
    fireEvent.click(screen.getByRole('button', { name: 'Bulleted list' }));
    await flush();
    const p = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 2)!.text!.paragraphs[0]!;
    expect(p.runs[0]).toMatchObject({ text: 'Quarterly review', bold: true, underline: true });
    expect(p.bullet).toEqual({ type: 'char', char: '•' });
    expect(screen.getByRole('button', { name: 'Underline' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
  });

  it('takes the keys of the stage for itself: Ctrl+B formats, Ctrl+G groups, Ctrl+C then Ctrl+V pastes', async () => {
    const { engine } = await setup();
    select(5);
    fireEvent.pointerDown(shapeEl(9), { button: 0, shiftKey: true, clientX: 10, clientY: 10 });
    fireEvent.pointerUp(window);
    fireEvent.keyDown(stage(), { key: 'g', ctrlKey: true });
    await flush();
    const slide = engine.saves.at(-1)!.slides[0]!;
    expect(slide.shapes.filter((s) => s.kind === 'group')).toHaveLength(1);
    fireEvent.keyDown(stage(), { key: 'g', ctrlKey: true, shiftKey: true });
    fireEvent.keyDown(stage(), { key: 'c', ctrlKey: true });
    fireEvent.keyDown(stage(), { key: 'v', ctrlKey: true });
    await flush();
    await waitFor(() => expect(engine.saves.at(-1)!.slides[0]!.shapes.length).toBeGreaterThan(3));
  });

  it('shows the format pane and the selection pane, and the sequence view', async () => {
    await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    expect(screen.getByTestId('deck-format-pane')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Selection pane' }));
    expect(screen.getByTestId('deck-selection-pane')).toBeTruthy();
    expect(screen.queryByTestId('deck-format-pane')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Sequence view' }));
    expect(screen.getAllByTestId('deck-sorter-item')).toHaveLength(2);
    expect(screen.queryByTestId('deck-stage')).toBeNull();
    fireEvent.keyDown(screen.getByTestId('deck-sorter'), { key: 'Enter' });
    expect(screen.getByTestId('deck-stage')).toBeTruthy();
  });

  it('hides a slide: marked in the thumbnails, skipped by the presentation, saved', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Hide the slide in the presentation' }));
    expect(thumbs()[0]!.getAttribute('aria-label')).toMatch(/hidden slide/);
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.hidden).toBe(true);
  });

  it('finds and replaces in the whole deck with the shared bar, in one undo step', async () => {
    const { engine } = await setup();
    await act(async () => void (await commandById.get('office:replace')!.run()));
    const bar = await screen.findByRole('search');
    fireEvent.change(within(bar).getByLabelText('Find'), { target: { value: 'hello' } });
    await waitFor(() => expect(within(bar).getByRole('status').textContent).toMatch(/2/));
    fireEvent.change(within(bar).getByLabelText('Replace with'), { target: { value: 'Hi' } });
    fireEvent.click(within(bar).getByRole('button', { name: 'Replace all' }));
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.notes).toEqual(['Say Hi']);
    expect(engine.saves.at(-1)!.slides[1]!.shapes[0]!.text!.paragraphs[0]!.runs[0]!.text).toBe(
      'Hi',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await flush();
    expect(engine.saves.at(-1)!.slides[0]!.notes).toEqual(['Say hello']);
  });

  it('inserts a table and merges two of its cells, and opens the shape gallery', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Insert a table' }));
    await waitFor(() => expect(screen.getByRole('toolbar', { name: 'Table tools' })).toBeTruthy());
    const tb = screen.getByRole('toolbar', { name: 'Table tools' });
    fireEvent.click(within(tb).getByRole('button', { name: 'Merge cells' }));
    await flush();
    const table = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.kind === 'table')!.table!;
    expect(table.rows[0]!.cells[0]!.gridSpan).toBe(3);
    fireEvent.click(screen.getByRole('button', { name: 'Add a shape' }));
    expect(screen.getAllByRole('button', { name: /arrow/i }).length).toBeGreaterThan(3);
  });

  it('has the copy, cut and paste commands act on the shapes, and Mod-Alt-o toggle the pane', async () => {
    const { engine } = await setup();
    select(5);
    await act(async () => void (await commandById.get('office:copy')!.run()));
    await act(async () => void (await commandById.get('office:paste')!.run()));
    await flush();
    await waitFor(() => expect(engine.saves.at(-1)!.slides[0]!.shapes).toHaveLength(4));
    await act(async () => void (await commandById.get('deck:format-pane')!.run()));
    expect(await screen.findByTestId('deck-format-pane')).toBeTruthy();
  });

  it('changes the image of a picture with the file the user picks', async () => {
    const { engine } = await setup({
      deck: (() => {
        const d = testDeck();
        d.slides[0]!.shapes.push({
          id: 7,
          kind: 'picture',
          xfrm: { x: 0, y: 0, cx: 1000000, cy: 1000000 },
          picture: { rId: 'rId2' },
        });
        return d;
      })(),
    });
    select(7);
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const input = screen.getByTestId('deck-change-picture-input');
    const file = new File([new Uint8Array([1, 2, 3])], 'p.png', { type: 'image/png' });
    fireEvent.change(input, { target: { files: [file] } });
    await waitFor(() => expect(screen.getByTestId('deck-change-picture-input')).toBeTruthy());
    await flush();
    await waitFor(() => expect(engine.saves.length).toBeGreaterThan(0));
    const pic = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.id === 7)!;
    expect(pic.picture!.media?.contentType ?? pic.picture!.rId).toBeTruthy();
  });
});

describe('DeckView, comments, themes, cells and crop (M45)', () => {
  const select = (id: number): void => {
    fireEvent.pointerDown(shapeEl(id), { button: 0, clientX: 10, clientY: 10 });
    fireEvent.pointerUp(window);
  };
  beforeEach(() => localStorage.setItem('clarae.office.author', 'Ada Lovelace'));
  afterEach(() => localStorage.clear());

  const commentsPane = (): Promise<HTMLElement> => screen.findByTestId('deck-comments-pane');
  const lastSlide0 = (engine: { saves: Deck[] }) => engine.saves.at(-1)!.slides[0]!;

  it('writes a comment on the selected shape, answers it and resolves it, saving only what changed', async () => {
    const { engine } = await setup();
    select(5);
    fireEvent.click(screen.getByRole('button', { name: 'Show or hide the comments' }));
    const pane = await commentsPane();
    fireEvent.click(within(pane).getByRole('button', { name: 'New comment' }));
    const box = within(pane).getByRole('textbox', { name: 'New comment' });
    fireEvent.change(box, { target: { value: 'Is this clear?' } });
    await act(async () => {
      await Promise.resolve();
      fireEvent.click(within(pane).getByRole('button', { name: 'Comment' }));
    });
    // the thread, with its author, and a pin on the shape
    await waitFor(() => expect(within(pane).getByTestId('office-comment-thread')).toBeTruthy());
    expect(within(pane).getByText('Is this clear?')).toBeTruthy();
    expect(within(pane).getByText('Ada Lovelace')).toBeTruthy();
    const pin = screen.getByTestId('deck-comment-pin');
    expect(pin.getAttribute('aria-label')).toBe('Comment 1 by Ada Lovelace');
    await flush();
    const first = lastSlide0(engine).comments!;
    expect(first).toHaveLength(1);
    expect(first[0]).toMatchObject({
      author: 'Ada Lovelace',
      text: 'Is this clear?',
      anchor: { shapeId: 5 },
    });
    expect(first[0]!.id).toMatch(/^new:/);
    // the slides that did not change send no comments at all
    expect(engine.saves.at(-1)!.slides[1]!.comments).toBeUndefined();

    // a reply: sent with the id the core gave to the first comment
    fireEvent.click(within(pane).getByRole('button', { name: 'Reply' }));
    fireEvent.change(within(pane).getByRole('textbox', { name: 'Reply' }), {
      target: { value: 'Yes, thanks' },
    });
    await act(async () => {
      await Promise.resolve();
      fireEvent.click(within(pane).getAllByRole('button', { name: 'Reply' }).at(-1)!);
    });
    await flush();
    const both = lastSlide0(engine).comments!;
    expect(both.map((c) => c.text)).toEqual(['Is this clear?', 'Yes, thanks']);
    expect(both[0]!.id).toMatch(/^\{guid-/);
    expect(both[1]!.parentId).toBe(both[0]!.id);

    fireEvent.click(within(pane).getByRole('button', { name: 'Resolve' }));
    await flush();
    expect(lastSlide0(engine).comments![0]!.done).toBe(true);

    // a change that is not about comments sends none for this slide
    fireEvent.keyDown(stage(), { key: 'ArrowRight' });
    await flush();
    expect(lastSlide0(engine).comments).toBeUndefined();

    // undo brings the thread back to its state before, even after the ids were adopted
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(within(pane).queryByText('Resolved')).toBeNull();
  });

  it('opens the thread from its pin, goes to the shape from the thread and deletes with its replies', async () => {
    const deck = testDeck();
    deck.slides[0]!.comments = [
      {
        id: '{c1}',
        author: 'Bob',
        text: 'First',
        anchor: { shapeId: 5 },
        date: '2026-12-05T10:00:00.000Z',
      },
      { id: '{c2}', author: 'Eve', text: 'Second', parentId: '{c1}' },
      { id: '{c3}', author: 'Eve', text: 'On the slide', anchor: { x: 100000, y: 100000 } },
    ];
    const { engine } = await setup({ deck });
    expect(screen.getAllByTestId('deck-comment-pin')).toHaveLength(2);
    fireEvent.click(screen.getAllByTestId('deck-comment-pin')[0]!);
    const pane = await commentsPane();
    expect(within(pane).getAllByTestId('office-comment-thread')).toHaveLength(2);
    expect(screen.getAllByTestId('deck-comment-pin')[0]!.className).toMatch(/pp-pin-active/);
    // the thread goes to the shape it is anchored to
    fireEvent.click(within(pane).getByRole('button', { name: 'Go to the comment of Bob' }));
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
    fireEvent.click(within(pane).getAllByRole('button', { name: 'Delete' })[0]!);
    await flush();
    expect(lastSlide0(engine).comments!.map((c) => c.id)).toEqual(['{c3}']);
    expect(screen.getAllByTestId('deck-comment-pin')).toHaveLength(1);
  });

  it('reads comments in a read-only presentation without writing them', async () => {
    const deck = testDeck();
    deck.slides[0]!.comments = [{ id: '{c1}', author: 'Bob', text: 'First' }];
    const { engine } = await setup({ deck, readOnly: true, reason: 'protected' });
    fireEvent.click(screen.getByRole('button', { name: 'Show or hide the comments' }));
    const pane = await commentsPane();
    expect(within(pane).getByText('First')).toBeTruthy();
    expect(within(pane).queryByRole('button', { name: 'New comment' })).toBeNull();
    expect(within(pane).queryByRole('button', { name: 'Resolve' })).toBeNull();
    expect(engine.save).not.toHaveBeenCalled();
  });

  it('has the new comment command open the pane with the box to write in', async () => {
    await setup();
    await act(async () => void (await commandById.get('deck:comment-new')!.run()));
    expect(within(await commentsPane()).getByRole('textbox', { name: 'New comment' })).toBeTruthy();
    expect(commandById.get('deck:comment-new')!.defaults).toEqual(['Mod-Alt-c']);
  });

  const presets = [
    {
      id: 'aurora',
      name: 'Aurora',
      majorFont: 'Georgia',
      minorFont: 'Verdana',
      colors: { dk2: '#102A43', accent1: '#1F6FB2', accent2: '#13A89E' },
    },
    {
      id: 'terra',
      name: 'Terra',
      majorFont: 'Palatino Linotype',
      minorFont: 'Trebuchet MS',
      colors: { dk2: '#3E2723', accent1: '#B5532D' },
    },
  ];
  const themed = (deck: Deck): Deck => ({
    ...deck,
    theme: {
      name: 'Aurora',
      preset: 'aurora',
      majorFont: 'Georgia',
      minorFont: 'Verdana',
      colors: { dk1: '#000000', lt1: '#FFFFFF', accent1: '#1F6FB2' },
    },
  });

  it('applies a theme: saves first, asks the core, adopts the deck it returns and saves its file', async () => {
    const { engine } = await setup();
    vi.spyOn(api.pptx, 'pptxThemes').mockResolvedValue(presets);
    const apply = vi
      .spyOn(api.pptx, 'applyPptxTheme')
      .mockImplementation(() =>
        Promise.resolve({ data: btoa('THEMED'), deck: themed(testDeck()) } as never),
      );
    // an edit not saved yet goes first
    fireEvent.keyDown(stage(), { key: 'Tab' });
    fireEvent.keyDown(stage(), { key: 'ArrowRight' });
    fireEvent.click(screen.getByRole('button', { name: 'Design' }));
    const pane = await screen.findByTestId('deck-design-pane');
    const aurora = await within(pane).findByRole('button', { name: 'Apply the theme Aurora' });
    expect(within(pane).getByText('Georgia / Verdana')).toBeTruthy();
    await act(async () => {
      await Promise.resolve();
      fireEvent.click(aurora);
    });
    await waitFor(() => expect(apply).toHaveBeenCalledWith('tok1', 'aurora'));
    expect(engine.save).toHaveBeenCalled();
    expect(engine.save.mock.invocationCallOrder[0]).toBeLessThan(
      apply.mock.invocationCallOrder[0]!,
    );
    await waitFor(() =>
      expect(
        within(pane)
          .getByRole('button', { name: 'Apply the theme Aurora' })
          .getAttribute('aria-pressed'),
      ).toBe('true'),
    );
    // the history starts over (the steps before cannot be replayed on the other theme)
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Undo' }).disabled).toBe(true);
    await flush();
    await waitFor(() => expect(disk()).toBe('THEMED'));
    expect(screen.getByText('Current theme: Aurora')).toBeTruthy();
  });

  it('locks the deck while a theme change is pending, so no edit is lost when the deck comes back', async () => {
    await setup();
    vi.spyOn(api.pptx, 'pptxThemes').mockResolvedValue(presets);
    let finish: (v: never) => void = () => undefined;
    const apply = vi.spyOn(api.pptx, 'applyPptxTheme').mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Design' }));
    const pane = await screen.findByTestId('deck-design-pane');
    await act(async () => {
      await Promise.resolve();
      fireEvent.click(await within(pane).findByRole('button', { name: 'Apply the theme Aurora' }));
    });
    await waitFor(() => expect(apply).toHaveBeenCalled());
    // meanwhile: the buttons, the keys, the notes and the commands do nothing
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'New slide after the current one' })
        .disabled,
    ).toBe(true);
    expect(screen.getByLabelText<HTMLTextAreaElement>('Speaker notes').readOnly).toBe(true);
    fireEvent.keyDown(stage(), { key: 'Tab' });
    fireEvent.keyDown(stage(), { key: 'Delete' });
    expect(thumbs()).toHaveLength(2);
    expect(commandById.get('deck:slide-add')!.enabled!()).toBe(false);
    await act(async () => {
      finish({ data: btoa('THEMED'), deck: themed(testDeck()) } as never);
      await Promise.resolve();
    });
    // unlocked again, with the deck the core returned
    await waitFor(() =>
      expect(
        screen.getByRole<HTMLButtonElement>('button', { name: 'New slide after the current one' })
          .disabled,
      ).toBe(false),
    );
    expect(thumbs()).toHaveLength(2);
  });

  it('changes a color and the fonts of the theme through the core', async () => {
    await setup();
    vi.spyOn(api.pptx, 'pptxThemes').mockResolvedValue(presets);
    const colors = vi.spyOn(api.pptx, 'setPptxThemeColors').mockResolvedValue({
      data: btoa('C'),
      deck: themed(testDeck()),
    } as never);
    const fonts = vi.spyOn(api.pptx, 'setPptxThemeFonts').mockResolvedValue({
      data: btoa('F'),
      deck: themed(testDeck()),
    } as never);
    fireEvent.click(screen.getByRole('button', { name: 'Design' }));
    const pane = await screen.findByTestId('deck-design-pane');
    const accent = within(pane).getByTestId<HTMLInputElement>('deck-theme-color-accent1');
    accent.value = '#ff8800';
    await act(async () => {
      await Promise.resolve();
      fireEvent.change(accent);
    });
    await waitFor(() => expect(colors).toHaveBeenCalledWith('tok1', { accent1: '#FF8800' }));
    await act(async () => {
      await Promise.resolve();
      fireEvent.change(within(pane).getByRole('combobox', { name: 'Heading font' }), {
        target: { value: 'Georgia' },
      });
    });
    await waitFor(() => expect(fonts).toHaveBeenCalledWith('tok1', 'Georgia', ''));
  });

  it('says why a theme could not be applied and keeps the model', async () => {
    const { engine } = await setup();
    vi.spyOn(api.pptx, 'pptxThemes').mockResolvedValue(presets);
    const failure = Object.assign(new Error('read-only: protected'), { code: 'read-only' });
    vi.spyOn(api.pptx, 'applyPptxTheme').mockRejectedValue(failure);
    const shown = vi.spyOn(dialog, 'error').mockResolvedValue(undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Design' }));
    const pane = await screen.findByTestId('deck-design-pane');
    await act(async () => {
      await Promise.resolve();
      fireEvent.click(await within(pane).findByRole('button', { name: 'Apply the theme Terra' }));
    });
    await waitFor(() => expect(shown).toHaveBeenCalledWith(failure));
    expect(thumbs()).toHaveLength(2);
    expect(engine.open).toHaveBeenCalledTimes(1);
  });

  it('types in the cell of a table, formats it with the text bar and moves on with Tab', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Insert a table' }));
    const cell = (r: number, c: number): HTMLElement =>
      screen
        .getByTestId('deck-stage')
        .querySelector<HTMLElement>(`td[data-r="${r}"][data-c="${c}"]`)!;
    fireEvent.doubleClick(cell(0, 0));
    const box = await screen.findByLabelText<HTMLTextAreaElement>('Edit the text of the shape');
    fireEvent.change(box, { target: { value: 'Name' } });
    fireEvent.click(screen.getByRole('button', { name: 'Bold' }));
    expect(screen.getByRole('button', { name: 'Bold' }).getAttribute('aria-pressed')).toBe('true');
    // Tab goes to the next cell, which gets its own editor
    fireEvent.keyDown(box, { key: 'Tab' });
    const next = await screen.findByLabelText<HTMLTextAreaElement>('Edit the text of the shape');
    expect(next.value).toBe('');
    expect(screen.getAllByLabelText('Edit the text of the shape')).toHaveLength(1);
    fireEvent.change(next, { target: { value: 'Qty' } });
    fireEvent.keyDown(next, { key: 'Escape' });
    expect(screen.queryByLabelText('Edit the text of the shape')).toBeNull();
    expect(cell(0, 1).textContent).toBe('Qty');
    await flush();
    const table = engine.saves.at(-1)!.slides[0]!.shapes.find((s) => s.kind === 'table')!.table!;
    expect(table.rows[0]!.cells[0]!.text.paragraphs[0]!.runs[0]).toMatchObject({
      text: 'Name',
      bold: true,
    });
    expect(table.rows[0]!.cells[1]!.text.paragraphs[0]!.runs[0]).toMatchObject({ text: 'Qty' });
    expect(table.rows[0]!.cells[2]!.text.paragraphs[0]?.runs ?? []).toEqual([]);
  });

  it('edits a cell from the keyboard (Enter on the selected table) and leaves with the last cell', async () => {
    await setup();
    fireEvent.click(screen.getByRole('button', { name: 'Insert a table' }));
    fireEvent.keyDown(stage(), { key: 'Enter' });
    const first = await screen.findByLabelText('Edit the text of the shape');
    expect(first).toBeTruthy();
    // 9 cells: eight Tabs reach the last one and the next Tab ends the edit
    let box = first;
    for (let i = 0; i < 8; i++) {
      fireEvent.keyDown(box, { key: 'Tab' });
      box = await screen.findByLabelText('Edit the text of the shape');
    }
    fireEvent.keyDown(box, { key: 'Tab' });
    expect(screen.queryByLabelText('Edit the text of the shape')).toBeNull();
  });

  const withPicture = (): Deck => {
    const d = testDeck();
    d.slides[0]!.shapes.push({
      id: 7,
      kind: 'picture',
      xfrm: { x: 0, y: 0, cx: 1905000, cy: 952500 },
      picture: { rId: 'rId2' },
    });
    return d;
  };

  it('crops a picture by dragging a side on the stage, as one step, and saves the crop', async () => {
    const { engine } = await setup({ deck: withPicture() });
    select(7);
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    fireEvent.click(screen.getByRole('button', { name: 'Crop on the slide' }));
    expect(
      screen.getByRole('button', { name: 'Crop on the slide' }).getAttribute('aria-pressed'),
    ).toBe('true');
    const handles = screen.getByTestId('deck-stage').querySelectorAll('[data-crop]');
    expect(handles).toHaveLength(8);
    // the resize handles are gone while cropping
    expect(screen.getByTestId('deck-stage').querySelectorAll('[data-handle]')).toHaveLength(0);
    const east = screen.getByTestId('deck-stage').querySelector<HTMLElement>('[data-crop="e"]')!;
    // the stage is drawn at half size: 100 px on screen are 200 slide px
    fireEvent.pointerDown(east, { button: 0, clientX: 300, clientY: 20 });
    fireEvent.pointerMove(window, { clientX: 200, clientY: 20 });
    fireEvent.pointerUp(window);
    await flush();
    const pic = lastSlide0(engine).shapes.find((s) => s.id === 7)!;
    expect(pic.picture!.crop!.r).toBeGreaterThan(0);
    expect(pic.picture!.crop!.l).toBe(0);
    expect(pic.xfrm!.cx).toBeLessThan(1905000);
    expect(pic.xfrm!.x).toBe(0);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await flush();
    expect(lastSlide0(engine).shapes.find((s) => s.id === 7)!.picture!.crop).toBeUndefined();
    // Escape on the stage leaves the crop mode first
    fireEvent.keyDown(stage(), { key: 'Escape' });
    expect(screen.getByTestId('deck-stage').querySelectorAll('[data-crop]')).toHaveLength(0);
    expect(screen.getAllByTestId('deck-selection')).toHaveLength(1);
  });

  it('shows the inherited line spacing of the placeholder as the value of the line spacing', async () => {
    const deck = testDeck();
    const title = deck.slides[0]!.shapes[0]!;
    deck.slides[0]!.shapes[0] = {
      ...title,
      derived: { ...title.derived, levels: [{ size: 4400, lineSpacing: { pct: 90000 } }] },
    };
    await setup({ deck });
    select(2);
    const tools = screen.getByRole('toolbar', { name: 'Slide deck tools' });
    const line = within(tools).getByRole<HTMLSelectElement>('combobox', { name: 'Line spacing' });
    expect(line.value).toBe('inherited');
    expect(within(line).getByRole('option', { name: 'Inherited (×0.9)' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const para = within(screen.getByTestId('deck-format-pane')).getByRole('combobox', {
      name: 'Line spacing',
    });
    expect(within(para).getByRole('option', { name: 'Inherited (×0.9)' })).toBeTruthy();
    // a choice of its own, and back to the level's
    fireEvent.change(line, { target: { value: '2' } });
    expect(line.value).toBe('2');
    fireEvent.change(line, { target: { value: 'inherited' } });
    expect(line.value).toBe('inherited');
  });

  it('colors the text and the fill with a color of the theme', async () => {
    const { engine } = await setup();
    select(5);
    const tools = screen.getByRole('toolbar', { name: 'Slide deck tools' });
    fireEvent.click(within(tools).getByRole('button', { name: 'Fill color: Theme colors' }));
    fireEvent.click(screen.getByTestId('theme-color-accent1'));
    await flush();
    const fill = lastSlide0(engine).shapes.find((s) => s.id === 5)!.fill!;
    expect(fill).toMatchObject({ type: 'solid', color: { scheme: 'accent1', hex: '#4472C4' } });
    select(2);
    fireEvent.click(within(tools).getByRole('button', { name: 'Theme colors' }));
    fireEvent.click(screen.getByTestId('theme-color-dk1'));
    await flush();
    const run = lastSlide0(engine).shapes.find((s) => s.id === 2)!.text!.paragraphs[0]!.runs[0]!;
    expect(run.color).toEqual({ scheme: 'dk1', hex: '#000000' });
  });
});

describe('DeckView: video and sound (ADR-0086, M51)', () => {
  const select = (id: number): void => {
    fireEvent.pointerDown(shapeEl(id), { button: 0, clientX: 10, clientY: 10 });
    fireEvent.pointerUp(window);
  };
  const WAV = (): File =>
    new File(
      [
        Uint8Array.from(
          [...'RIFF', 36, 0, 0, 0, ...'WAVEfmt '].map((c) =>
            typeof c === 'string' ? c.charCodeAt(0) : c,
          ),
        ),
      ],
      'beep.wav',
    );
  const lastShapes = (e: ReturnType<typeof fakeEngine>): Shape[] =>
    e.saves.at(-1)!.slides[0]!.shapes;

  beforeEach(() => {
    vi.spyOn(HTMLMediaElement.prototype, 'canPlayType').mockReturnValue('maybe');
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue();
    vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => undefined);
  });

  it('embeds a sound the user picks, saves its bytes once, then its relationships, and edits its options', async () => {
    const { engine } = await setup();
    // the file of a saved media is read back through the core (once)
    const read = vi
      .spyOn(api.pptx, 'readMedia')
      .mockResolvedValue({ contentType: 'audio/wav', data: 'UklGRg==' });
    fireEvent.click(screen.getByTestId('deck-audio-button'));
    fireEvent.change(screen.getByTestId('deck-audio-input'), { target: { files: [WAV()] } });
    // on the stage and in the thumbnail
    expect(await screen.findAllByRole('img', { name: 'beep.wav' })).toHaveLength(2);
    await flush();
    const sent = lastShapes(engine).find((s) => s.kind === 'media')!;
    expect(sent.id).toBeLessThan(0);
    expect(sent.media!.new!.name).toBe('beep.wav');
    expect(sent.media!.new!.contentType).toBe('audio/wav');
    expect(atob(sent.media!.new!.data).startsWith('RIFF')).toBe(true);
    expect(sent.media!.playback).toEqual({
      start: 'click',
      loop: false,
      volume: 100000,
      muted: false,
    });
    // the shape is selected; the pane has its playback options
    const pane = await screen.findByTestId('deck-format-pane').catch(() => null);
    expect(pane).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const options = await screen.findByRole('region', { name: 'Format' });
    fireEvent.change(within(options).getByRole('combobox', { name: 'Start' }), {
      target: { value: 'auto' },
    });
    fireEvent.click(within(options).getByRole('checkbox', { name: 'Repeat until stopped' }));
    fireEvent.change(within(options).getByRole('slider', { name: 'Volume (%)' }), {
      target: { value: '40' },
    });
    fireEvent.click(within(options).getByRole('checkbox', { name: 'Mute' }));
    // the sound can be tried here: the file is read through the core and the element plays it
    await within(options).findByTestId('deck-media-audio');
    await flush();
    const again = lastShapes(engine).find((s) => s.kind === 'media')!;
    // the next save names the file by the relationships the core made, and sends no bytes again
    expect(again.media!.new).toBeUndefined();
    expect(again.media).toMatchObject({ rId: 'rId7', embedRId: 'rId8', posterRId: 'rId9' });
    expect(again.id).toBeGreaterThan(0);
    expect(again.media!.playback).toEqual({
      start: 'auto',
      loop: true,
      volume: 40000,
      muted: true,
    });
    expect(read).toHaveBeenCalledWith('tok1', 'ppt/slides/slide1.xml#256', 'rId7');
    // one step each: undo the mute, then the volume
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(
      within(screen.getByRole('region', { name: 'Format' })).getByRole<HTMLInputElement>(
        'checkbox',
        {
          name: 'Mute',
        },
      ).checked,
    ).toBe(false);
  });

  it('says why a file cannot be embedded, and embeds nothing', async () => {
    const alert = vi.spyOn(dialog, 'alert').mockResolvedValue();
    const { engine } = await setup();
    const ogg = new File([new Uint8Array(12)], 'x.ogg');
    fireEvent.change(screen.getByTestId('deck-audio-input'), { target: { files: [ogg] } });
    await waitFor(() => expect(alert).toHaveBeenCalled());
    expect(alert.mock.calls[0]![1]).toMatch(/PowerPoint does not play other formats/);
    const mp4 = new File([new Uint8Array(12)], 'x.mp4');
    fireEvent.change(screen.getByTestId('deck-audio-input'), { target: { files: [mp4] } });
    await waitFor(() => expect(alert).toHaveBeenCalledTimes(2));
    expect(alert.mock.calls[1]![1]).toMatch(/not a sound file/);
    await flush();
    expect(engine.saves).toHaveLength(0);
    expect(screen.queryByRole('img', { name: 'x.ogg' })).toBeNull();
  });

  it('is inserted from the palette commands too, which open the chooser of the right kind', async () => {
    await setup();
    const click = vi.spyOn(HTMLInputElement.prototype, 'click').mockImplementation(function (
      this: HTMLInputElement,
    ) {
      return void this.dataset.clicked;
    });
    const by = (id: string) => commandById.get(id) ?? deckCommands.find((c) => c.id === id)!;
    expect(by('deck:insert-video').enabled?.()).toBe(true);
    act(() => void by('deck:insert-video').run());
    expect(click.mock.contexts.at(-1)).toBe(screen.getByTestId('deck-video-input'));
    act(() => void by('deck:insert-audio').run());
    expect(click.mock.contexts.at(-1)).toBe(screen.getByTestId('deck-audio-input'));
    expect(screen.getByTestId('deck-video-input').getAttribute('accept')).toContain('.mp4');
    expect(screen.getByTestId('deck-audio-input').getAttribute('accept')).toContain('.wav');
    // the options of a media need one selected
    expect(by('deck:media-options').enabled?.()).toBe(false);
  });

  it('shows a media of the file as its poster and its options, read-only in a protected presentation', async () => {
    const deck = testDeck();
    deck.slides[0]!.shapes.push({
      id: 7,
      kind: 'media',
      xfrm: { x: 0, y: 0, cx: 2000000, cy: 1200000 },
      media: {
        kind: 'video',
        rId: 'rId2',
        posterRId: 'rId3',
        contentType: 'video/mp4',
        name: 'clip.mp4',
        playback: { start: 'auto', loop: true, volume: 50000, muted: false },
        trim: { startMs: 1000, endMs: 9000 },
      },
    });
    await setup({ deck, readOnly: true, reason: 'protected' });
    select(7);
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const options = await screen.findByRole('region', { name: 'Format' });
    expect(within(options).getByRole<HTMLSelectElement>('combobox', { name: 'Start' }).value).toBe(
      'auto',
    );
    expect(
      within(options).getByRole<HTMLSelectElement>('combobox', { name: 'Start' }).disabled,
    ).toBe(true);
    expect(
      within(options).getByRole<HTMLInputElement>('slider', { name: 'Volume (%)' }).value,
    ).toBe('50');
    expect(options.textContent).toContain('Trim kept from the file: 0:01 to 0:09');
    const by = (id: string) => commandById.get(id) ?? deckCommands.find((c) => c.id === id)!;
    expect(by('deck:media-options').enabled?.()).toBe(true);
    expect(by('deck:insert-video').enabled?.()).toBe(false);
  });
});

describe('DeckView: the schema view (ADR-0087, M52)', () => {
  const by = (id: string) => commandById.get(id) ?? deckCommands.find((c) => c.id === id)!;
  const sent = (e: ReturnType<typeof fakeEngine>, i = -1): Deck => e.saves.at(i)!;
  const names = (d: Deck): string[] => d.masters[0]!.layouts.map((l) => l.name ?? l.id);

  it('opens from its command, duplicates and renames a layout, closes, and a slide takes the new layout', async () => {
    vi.spyOn(dialog, 'prompt').mockResolvedValue('Wide');
    const { engine } = await setup({ deck: testSchemaDeck() });
    expect(by('deck:layout-add').enabled?.()).toBe(false);
    act(() => void by('deck:master-view').run());
    const view = await screen.findByTestId('deck-master-view', {}, { timeout: 5000 });
    expect(by('deck:layout-add').enabled?.()).toBe(true);
    expect(by('deck:bold').enabled?.()).toBe(false); // nothing selected on the stage of the layout
    expect(by('deck:slide-hide').enabled?.()).toBe(false);
    fireEvent.click(within(view).getByTestId('deck-layout-duplicate'));
    fireEvent.click(within(view).getByTestId('deck-layout-rename'));
    await waitFor(() =>
      expect(
        within(view)
          .getAllByTestId('deck-master-item')
          .map((i) => i.title),
      ).toContain('Wide'),
    );
    await flush();
    const first = sent(engine, 0);
    // the file is told of the new layout by a handle, and which layout it starts from
    expect(first.masters[0]!.layouts.map((l) => l.name)).toEqual([
      'Title and Content',
      'Wide',
      'Section',
    ]);
    expect(first.masters[0]!.layouts[1]!.id).toMatch(/^new-layout:/);
    expect(first.masters[0]!.layouts[1]!.duplicateOf).toBe(LAYOUT_ID);
    expect(first.masters[0]!.layouts[1]!.showMasterShapes).toBe(true);
    // a placeholder of its own
    fireEvent.change(within(view).getByRole('combobox', { name: 'Insert a placeholder' }), {
      target: { value: 'body' },
    });
    await flush();
    const last = sent(engine);
    const wide = last.masters[0]!.layouts.find((l) => l.name === 'Wide')!;
    // the layout the core made is the one the model has now (the handle is gone), with the new placeholder
    expect(wide.id).toMatch(/^ppt\/slideLayouts\/slideLayout2\d\.xml$/);
    expect(wide.duplicateOf).toBeUndefined();
    expect(wide.tree!.filter((s) => s.kind === 'placeholder')).toHaveLength(3);
    expect(wide.tree!.at(-1)!.ph).toEqual({ type: 'body', idx: 10 });
    // the shape ids the core gave are adopted: the next save names the shapes by them
    fireEvent.click(within(view).getByRole('checkbox', { name: 'Show the master’s shapes' }));
    await flush();
    const next = sent(engine).masters[0]!.layouts.find((l) => l.name === 'Wide')!;
    expect(next.id).toBe(wide.id);
    expect(next.showMasterShapes).toBe(false);
    expect(next.tree!.every((s) => s.id > 0)).toBe(true);
    fireEvent.click(within(view).getByRole('checkbox', { name: 'Show the master’s shapes' }));

    fireEvent.click(within(view).getByTestId('deck-master-close'));
    await waitFor(() => expect(screen.queryByTestId('deck-master-view')).toBeNull());
    expect(thumbs()).toHaveLength(2);
    // the current slide is moved to the new layout from the pane of the slide, and the save names the part
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const pane = await screen.findByRole('region', { name: 'Format' });
    fireEvent.click(within(pane).getByRole('button', { name: 'Wide' }));
    await flush();
    const after = sent(engine);
    expect(after.slides[0]!.layoutId).toBe(wide.id);
    expect(after.masters[0]!.layouts.map((l) => l.id)).toContain(wide.id);
    // the slide got the empty placeholder of the new layout
    expect(after.slides[0]!.shapes.some((s) => s.kind === 'placeholder' && s.ph?.idx === 10)).toBe(
      true,
    );
  });

  it('has one history for the slides and the schema: the toolbar of the slides undoes a step made in the schema view', async () => {
    const { engine } = await setup({ deck: testSchemaDeck() });
    fireEvent.click(screen.getByTestId('deck-master-button'));
    const view = await screen.findByTestId('deck-master-view', {}, { timeout: 5000 });
    fireEvent.click(within(view).getByTestId('deck-layout-duplicate'));
    expect(within(view).getAllByTestId('deck-master-item')).toHaveLength(4);
    fireEvent.click(within(view).getByRole('button', { name: 'Undo' }));
    expect(within(view).getAllByTestId('deck-master-item')).toHaveLength(3);
    fireEvent.click(within(view).getByRole('button', { name: 'Redo' }));
    expect(within(view).getAllByTestId('deck-master-item')).toHaveLength(4);
    fireEvent.click(within(view).getByTestId('deck-master-close'));
    await waitFor(() => expect(screen.queryByTestId('deck-master-view')).toBeNull());
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    fireEvent.click(screen.getByTestId('deck-master-button'));
    const again = await screen.findByTestId('deck-master-view', {}, { timeout: 5000 });
    expect(within(again).getAllByTestId('deck-master-item')).toHaveLength(3);
    await flush();
    expect(names(sent(engine))).toEqual(['Title and Content', 'Section']);
  });

  it('says in a message that a layout in use cannot be deleted, and saves nothing for the refusal', async () => {
    const alert = vi.spyOn(dialog, 'alert').mockResolvedValue();
    const { engine } = await setup({ deck: testSchemaDeck() });
    fireEvent.click(screen.getByTestId('deck-master-button'));
    const view = await screen.findByTestId('deck-master-view', {}, { timeout: 5000 });
    fireEvent.click(within(view).getByTestId('deck-layout-delete'));
    await waitFor(() => expect(alert).toHaveBeenCalled());
    expect(alert.mock.calls[0]![1]).toMatch(/used by 2 slides/);
    await flush();
    expect(engine.saves).toHaveLength(0);
  });

  it('shows the placeholders the core resolved at a save, in the stage of the slides too', async () => {
    const { engine } = await setup({ deck: testSchemaDeck() });
    fireEvent.click(screen.getByTestId('deck-master-button'));
    const view = await screen.findByTestId('deck-master-view', {}, { timeout: 5000 });
    fireEvent.click(within(view).getByTestId('deck-layout-add'));
    await flush();
    expect(engine.saves).toHaveLength(1);
    // the view still shows the new layout, now by the part the core gave it
    await waitFor(() =>
      expect(
        within(view)
          .getAllByTestId('deck-master-item')
          .map((i) => i.title),
      ).toContain('New layout'),
    );
    expect(within(view).getAllByTestId('deck-master-item')).toHaveLength(4);
  });
});

describe('DeckView: charts (ADR-0081)', () => {
  const lastShapes = (e: ReturnType<typeof fakeEngine>): Shape[] =>
    e.saves.at(-1)!.slides[0]!.shapes;

  it('inserts a chart from the gallery, draws it, saves it as a new one, then names its part and edits its data', async () => {
    const { engine } = await setup();
    fireEvent.click(screen.getByTestId('deck-chart-button'));
    fireEvent.click(await screen.findByTestId('deck-chart-kind-line'));
    // drawn by the shared SVG component, from a chunk loaded on demand
    await waitFor(() =>
      expect(screen.getByTestId('deck-stage').querySelector('svg.chart-svg')).not.toBeNull(),
    );
    await flush();
    const sent = lastShapes(engine).find((s) => s.kind === 'chart')!;
    expect(sent.id).toBeLessThan(0);
    expect(sent.chart!.rId).toBeUndefined();
    expect(sent.chart!.kind).toBe('line');
    expect(sent.chart!.table!.series).toHaveLength(2);
    // the pane has the chart section with its grid
    fireEvent.click(screen.getByRole('button', { name: 'Format pane' }));
    const section = await screen.findByTestId('deck-chart-section');
    const cell = within(section).getByLabelText('Series 1, row 1');
    fireEvent.change(cell, { target: { value: '9' } });
    fireEvent.blur(cell);
    fireEvent.change(within(section).getByRole('combobox', { name: 'Chart type' }), {
      target: { value: 'pie' },
    });
    await flush();
    const again = lastShapes(engine).find((s) => s.kind === 'chart')!;
    // the next save names the chart the core made (no second chart), with the new data and kind
    expect(again.chart!.rId).toBe('rId11');
    expect(again.id).toBeGreaterThan(0);
    expect(again.chart!.kind).toBe('pie');
    expect(again.chart!.table!.series).toHaveLength(1);
    expect(again.chart!.table!.series[0]!.values[0]).toBe(9);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(
      within(screen.getByTestId('deck-chart-section')).getByRole<HTMLSelectElement>('combobox', {
        name: 'Chart type',
      }).value,
    ).toBe('line');
  });

  it('inserts from the palette command, and has its options reach the pane only with a chart selected', async () => {
    await setup();
    const by = (id: string) => commandById.get(id) ?? deckCommands.find((c) => c.id === id)!;
    expect(by('deck:chart-options').enabled?.()).toBe(false);
    act(() => void by('deck:insert-chart').run());
    await waitFor(() =>
      expect(screen.getByTestId('deck-stage').querySelector('svg.chart-svg')).not.toBeNull(),
    );
    expect(by('deck:chart-options').enabled?.()).toBe(true);
    act(() => void by('deck:chart-options').run());
    expect(await screen.findByTestId('deck-chart-section')).toBeTruthy();
  });

  it('duplicates a chart as a new chart made from its table', async () => {
    const { engine } = await setup();
    act(
      () =>
        void (
          commandById.get('deck:insert-chart') ??
          deckCommands.find((c) => c.id === 'deck:insert-chart')!
        ).run(),
    );
    await waitFor(() =>
      expect(screen.getByTestId('deck-stage').querySelector('svg.chart-svg')).not.toBeNull(),
    );
    await flush();
    fireEvent.keyDown(screen.getByRole('group', { name: /^Slide \d+ of \d+$/ }), {
      key: 'd',
      ctrlKey: true,
    });
    await flush();
    const charts = lastShapes(engine).filter((s) => s.kind === 'chart');
    expect(charts).toHaveLength(2);
    expect(charts[0]!.chart!.rId).toBe('rId11');
    expect(charts[1]!.chart!.rId).toBeUndefined();
    expect(charts[1]!.chart!.table).toEqual(charts[0]!.chart!.table);
  });
});
