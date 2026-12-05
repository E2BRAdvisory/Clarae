// The M45 additions to the deck model and actions: typing in the cell of a table, the spacing and the theme color a
// level hands down, the comment actions and the crop mode.
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { deckActions } from './actions';
import { commentsOf } from './comments';
import { mapShapes, plainText, type Deck, type Shape } from './model';
import { createDeckStore } from './store';
import { firstEditable, mergeRange, newTable, nextCell, setCellText } from './tableOps';
import { snapshot, spacingLabel } from './text';
import { testDeck } from './testFixtures';

const S1 = 'ppt/slides/slide1.xml#256';
const textOf = (s: Shape | undefined, r: number, c: number): string =>
  plainText(s?.table?.rows[r]?.cells[c]?.text);

/** The test deck with a 2 x 3 table, shape 20, on its first slide. */
function withTable(): Deck {
  const d = testDeck();
  const table: Shape = {
    id: 20,
    kind: 'table',
    xfrm: { x: 0, y: 0, cx: 3000000, cy: 600000 },
    table: newTable(2, 3, 3000000, 600000),
  };
  d.slides[0] = { ...d.slides[0]!, shapes: [...d.slides[0]!.shapes, table] };
  return d;
}

function setup(deck: Deck = withTable()) {
  const ds = createDeckStore(deck, () => 0);
  const actions = deckActions(ds);
  const table = (): Shape => ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === 20)!;
  return { ds, actions, table };
}

describe('the cells of a table', () => {
  it('replaces the text of one cell and keeps the table when nothing changes', () => {
    const t = newTable(2, 2, 100, 100);
    const body = { paragraphs: [{ runs: [{ text: 'x' }] }] };
    const next = setCellText(t, 1, 0, body);
    expect(next.rows[1]!.cells[0]!.text).toBe(body);
    expect(next.rows[0]).toBe(t.rows[0]);
    expect(setCellText(next, 1, 0, body)).toBe(next);
    expect(setCellText(t, 5, 5, body)).toBe(t);
  });

  it('walks the cells in reading order, skipping the ones a merge covers', () => {
    let t = newTable(2, 3, 300, 100);
    expect(nextCell(t, 0, 0, 1)).toEqual({ r: 0, c: 1 });
    expect(nextCell(t, 0, 2, 1)).toEqual({ r: 1, c: 0 });
    expect(nextCell(t, 1, 2, 1)).toBeNull();
    expect(nextCell(t, 0, 0, -1)).toBeNull();
    expect(nextCell(t, 1, 0, -1)).toEqual({ r: 0, c: 2 });
    t = mergeRange(t, { r1: 0, c1: 0, r2: 0, c2: 1 });
    expect(nextCell(t, 0, 0, 1)).toEqual({ r: 0, c: 2 });
    expect(firstEditable(t, 0, 1)).toEqual({ r: 0, c: 2 });
    expect(firstEditable(t, 1, 1)).toEqual({ r: 1, c: 1 });
  });

  it('formats the text of the cell being typed in, as one undoable step', () => {
    const { ds, actions, table } = setup();
    ds.select([20]);
    ds.setEditingCell({ shapeId: 20, r: 1, c: 2 });
    ds.edit(
      'text',
      (d) =>
        mapShapes(d, S1, [20], (s) => ({
          ...s,
          table: setCellText(s.table!, 1, 2, { paragraphs: [{ runs: [{ text: 'Total' }] }] }),
        })),
      { keepEditing: true },
    );
    // the editor keeps its cell across the change
    expect(ds.store.getState().editCell).toEqual({ r: 1, c: 2 });
    ds.setTextRange({ from: 0, to: 5 });
    actions.toggleMark('bold');
    actions.setColor('ff0000');
    actions.setAlign('center');
    const cell = table().table!.rows[1]!.cells[2]!;
    expect(cell.text.paragraphs[0]!.runs[0]).toMatchObject({
      text: 'Total',
      bold: true,
      color: { hex: '#FF0000' },
    });
    expect(cell.text.paragraphs[0]!.align).toBe('ctr');
    // the other cells are as they were
    expect(textOf(table(), 0, 0)).toBe('');
    expect(table().table!.rows[0]!.cells[0]!.text.paragraphs[0]!.runs ?? []).toEqual([]);
    // what the toolbar reads is the cell's
    expect(actions.textState()?.bold).toBe(true);
    actions.undo();
    actions.undo();
    actions.undo();
    expect(table().table!.rows[1]!.cells[2]!.text.paragraphs[0]!.runs[0]!.bold).toBeUndefined();
  });

  it('ends the cell edit with a selection, another slide or the end of the edit', () => {
    const { ds } = setup();
    ds.select([20]);
    ds.setEditingCell({ shapeId: 20, r: 0, c: 1 });
    expect(ds.store.getState()).toMatchObject({ editing: 20, editCell: { r: 0, c: 1 } });
    ds.select([5]);
    expect(ds.store.getState()).toMatchObject({ editing: null, editCell: null });
    ds.select([20]);
    ds.setEditingCell({ shapeId: 20, r: 0, c: 1 });
    ds.setEditingCell(null);
    expect(ds.store.getState()).toMatchObject({ editing: null, editCell: null });
    ds.setEditingCell({ shapeId: 20, r: 0, c: 1 });
    ds.setEditing(null);
    expect(ds.store.getState().editCell).toBeNull();
    ds.setEditingCell({ shapeId: 20, r: 0, c: 1 });
    const serial = ds.store.getState().editSerial;
    ds.setEditingCell({ shapeId: 20, r: 0, c: 2 });
    expect(ds.store.getState().editSerial).toBe(serial + 1);
  });
});

describe('what a level hands down', () => {
  const deckWith = (levels: object[]): Deck => {
    const d = testDeck();
    const s = d.slides[0]!.shapes[0]!;
    d.slides[0]!.shapes[0] = { ...s, derived: { ...s.derived, levels } };
    return d;
  };

  it('is the inherited spacing and theme color of the snapshot', () => {
    const d = deckWith([
      {
        lineSpacing: { pct: 90000 },
        spaceBefore: { pts: 1000 },
        color: { scheme: 'tx2', hex: '#44546A' },
      },
    ]);
    const snap = snapshot(d, d.slides[0]!.shapes[0]!, null);
    expect(snap.inherited).toEqual({ lineSpacing: { pct: 90000 }, spaceBefore: { pts: 1000 } });
    expect(snap.lineSpacing).toBeUndefined();
    expect(snap.colorScheme).toBe('dk2');
  });

  it('has none for a shape whose levels say nothing, and none for a fixed color', () => {
    const d = testDeck();
    const snap = snapshot(d, d.slides[0]!.shapes[0]!, null);
    expect(snap.inherited).toEqual({});
    expect(snap.colorScheme).toBe('');
  });

  it('is written as a short label', () => {
    expect(spacingLabel({ pct: 90000 }, true)).toBe('×0.9');
    expect(spacingLabel({ pct: 150000 }, true)).toBe('×1.5');
    expect(spacingLabel({ pts: 1200 }, false)).toBe('12 pt');
    expect(spacingLabel({ pct: 20000 }, false)).toBe('20%');
  });

  it('colors the text with a color of the theme, with the hex it resolves to', () => {
    const { ds, actions } = setup(deckWith([]));
    ds.select([2]);
    actions.setThemeColor('accent1');
    const run = ds.store.getState().deck.slides[0]!.shapes[0]!.text!.paragraphs[0]!.runs[0]!;
    expect(run.color).toEqual({ scheme: 'accent1', hex: '#4472C4' });
    expect(actions.textState()?.colorScheme).toBe('accent1');
  });
});

describe('comment actions', () => {
  beforeEach(() => localStorage.setItem('clarae.office.author', 'Ada Lovelace'));
  afterEach(() => localStorage.clear());

  it('writes a comment on the selected shape, answers it, resolves it and deletes it', async () => {
    const { ds, actions } = setup();
    ds.select([5]);
    const id = await actions.addComment('  Is this right?  ');
    expect(id).not.toBeNull();
    const slide = () => ds.store.getState().deck.slides[0];
    expect(commentsOf(slide())[0]).toMatchObject({
      id,
      author: 'Ada Lovelace',
      text: 'Is this right?',
      anchor: { shapeId: 5 },
    });
    expect(new Date(commentsOf(slide())[0]!.date ?? '').getTime()).toBeGreaterThan(0);
    const reply = await actions.addComment('Yes', id!);
    expect(commentsOf(slide()).map((c) => c.parentId)).toEqual([undefined, id]);
    expect(commentsOf(slide())[1]!.anchor).toBeUndefined();
    actions.toggleCommentDone(reply!);
    expect(commentsOf(slide())[0]!.done).toBe(true);
    actions.undo();
    expect(commentsOf(slide())[0]!.done).toBeUndefined();
    actions.deleteComment(id!);
    expect(commentsOf(slide())).toEqual([]);
    actions.undo();
    expect(commentsOf(slide())).toHaveLength(2);
  });

  it('writes a comment on the slide when nothing is selected, and refuses an empty one', async () => {
    const { ds, actions } = setup();
    expect(await actions.addComment('   ')).toBeNull();
    expect(ds.store.getState().canUndo).toBe(false);
    await actions.addComment('General remark');
    expect(commentsOf(ds.store.getState().deck.slides[0])[0]!.anchor).toBeUndefined();
  });

  it('keeps the comment of a deleted shape where the shape was', async () => {
    const { ds, actions } = setup();
    ds.select([5]);
    await actions.addComment('Look at this');
    ds.select([5]);
    actions.deleteShapes();
    const c = commentsOf(ds.store.getState().deck.slides[0])[0]!;
    expect(c.anchor).toEqual({ x: 7000000, y: 4800000 });
    actions.undo();
    expect(commentsOf(ds.store.getState().deck.slides[0])[0]!.anchor).toEqual({ shapeId: 5 });
  });

  it('writes nothing without the author name', async () => {
    localStorage.clear();
    const { ds, actions } = setup();
    // no name stored and no account: the question is asked; a cancelled question writes nothing
    const { dialog } = await import('../ui/dialogs');
    const spy = (await import('vitest')).vi.spyOn(dialog, 'prompt').mockResolvedValue(null);
    expect(await actions.addComment('Hi')).toBeNull();
    expect(commentsOf(ds.store.getState().deck.slides[0])).toEqual([]);
    spy.mockRestore();
  });
});

describe('the crop mode', () => {
  const picture: Shape = {
    id: 30,
    kind: 'picture',
    xfrm: { x: 0, y: 0, cx: 1000000, cy: 500000 },
    picture: { rId: 'rId2' },
  };
  const withPicture = (): Deck => {
    const d = testDeck();
    d.slides[0] = { ...d.slides[0]!, shapes: [...d.slides[0]!.shapes, picture] };
    return d;
  };

  it('is toggled for one selected picture and ends with another selection or slide', () => {
    const { ds, actions } = setup(withPicture());
    actions.toggleCropping();
    expect(ds.store.getState().cropping).toBe(false); // nothing selected
    ds.select([5]);
    actions.toggleCropping();
    expect(ds.store.getState().cropping).toBe(false); // not a picture
    ds.select([30]);
    actions.toggleCropping();
    expect(ds.store.getState().cropping).toBe(true);
    // a crop edit keeps the mode: the handles follow the new frame
    actions.setCrop({ l: 10000, t: 0, r: 0, b: 0 });
    expect(ds.store.getState().cropping).toBe(true);
    actions.toggleCropping();
    expect(ds.store.getState().cropping).toBe(false);
    actions.toggleCropping();
    ds.select([2]);
    expect(ds.store.getState().cropping).toBe(false);
    ds.select([30]);
    actions.toggleCropping();
    ds.setSlide('ppt/slides/slide2.xml#257');
    expect(ds.store.getState().cropping).toBe(false);
  });
});
