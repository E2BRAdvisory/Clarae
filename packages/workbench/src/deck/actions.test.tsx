import { describe, expect, it } from 'vitest';
import { deckActions } from './actions';
import { boundsOf } from './arrange';
import { clearClip } from './clipboard';
import { buildIdMap } from './model';
import { MediaCache } from './media';
import { plainText, type Shape } from './model';
import { createDeckStore } from './store';
import { testDeck } from './testFixtures';

const media = (): MediaCache =>
  new MediaCache(() => Promise.resolve({ contentType: 'image/png', data: 'AAAA' }));

function setup() {
  const ds = createDeckStore(testDeck(), () => 0);
  const m = media();
  const actions = deckActions(ds, m);
  const shape = (id: number): Shape =>
    ds.store.getState().deck.slides[0]!.shapes.find((s) => s.id === id)!;
  return { ds, actions, shape, deck: () => ds.store.getState().deck };
}

describe('text format', () => {
  it('formats all the text of a selected shape, in one undoable step', () => {
    const { ds, actions, shape } = setup();
    ds.select([2]);
    actions.toggleMark('underline');
    expect(shape(2).text!.paragraphs[0]!.runs[0]!.underline).toBe(true);
    actions.toggleMark('underline');
    expect(shape(2).text!.paragraphs[0]!.runs[0]!.underline).toBe(false);
    actions.setColor('ff0000');
    expect(shape(2).text!.paragraphs[0]!.runs[0]!.color).toEqual({ hex: '#FF0000' });
    actions.undo();
    expect(shape(2).text!.paragraphs[0]!.runs[0]!.color).toBeUndefined();
  });

  it('formats only the range selected in the text being edited', () => {
    const { ds, actions, shape } = setup();
    ds.setSlide('ppt/slides/slide2.xml#257');
    ds.select([3]);
    ds.setEditing(3);
    ds.setTextRange({ from: 0, to: 3 });
    actions.toggleMark('bold');
    const s = ds.store.getState().deck.slides[1]!.shapes[0]!;
    expect(s.text!.paragraphs[0]!.runs.map((r) => [r.text, r.bold])).toEqual([
      ['Hel', true],
      ['lo', undefined],
    ]);
    // editing and the range survive the change
    expect(ds.store.getState().editing).toBe(3);
    expect(ds.store.getState().textRange).toEqual({ from: 0, to: 3 });
    void shape;
  });

  it('folds a burst of size changes into one step', () => {
    let t = 0;
    const ds = createDeckStore(testDeck(), () => t);
    const actions = deckActions(ds, media());
    ds.select([2]);
    actions.bumpSize(200);
    t += 50;
    actions.bumpSize(200);
    expect(ds.store.getState().deck.slides[0]!.shapes[0]!.text!.paragraphs[0]!.runs[0]!.size).toBe(
      4800,
    );
    actions.undo();
    expect(ds.store.getState().canUndo).toBe(false);
  });

  it('sets the alignment, the list and the level of the paragraphs', () => {
    const { ds, actions, shape } = setup();
    ds.setSlide('ppt/slides/slide2.xml#257');
    ds.select([3]);
    actions.setAlign('center');
    actions.setBullet('char');
    const p = ds.store.getState().deck.slides[1]!.shapes[0]!.text!.paragraphs;
    expect(p.map((x) => x.align)).toEqual(['ctr', 'ctr']);
    expect(p[0]!.bullet).toEqual({ type: 'char', char: '•' });
    expect(p[0]!.marL).toBeGreaterThan(0);
    actions.indent(1);
    expect(ds.store.getState().deck.slides[1]!.shapes[0]!.text!.paragraphs[0]!.level).toBe(1);
    actions.setBullet('char'); // the same kind again takes it off
    expect(ds.store.getState().deck.slides[1]!.shapes[0]!.text!.paragraphs[0]!.bullet).toEqual({
      type: 'none',
    });
    void shape;
  });

  it('sets the line spacing and the space around the paragraphs, and gives them back', () => {
    const { ds, actions } = setup();
    ds.select([2]);
    actions.setSpacing('lineSpacing', { pct: 150000 });
    actions.setSpacing('spaceAfter', { pts: 1200 });
    const p = () => ds.store.getState().deck.slides[0]!.shapes[0]!.text!.paragraphs[0]!;
    expect(p().lineSpacing).toEqual({ pct: 150000 });
    expect(p().spaceAfter).toEqual({ pts: 1200 });
    expect(actions.textState()).toMatchObject({
      lineSpacing: { pct: 150000 },
      spaceAfter: { pts: 1200 },
    });
    actions.setSpacing('lineSpacing', null);
    expect(p().lineSpacing).toBeUndefined();
  });

  it('reads how the text looks for the toolbar', () => {
    const { ds, actions } = setup();
    expect(actions.textState()).toBeNull();
    ds.select([2]);
    expect(actions.textState()).toMatchObject({ bold: true, size: 4400 });
  });
});

describe('fill, line and frame', () => {
  it('sets a gradient fill and a line on the selected shapes', () => {
    const { ds, actions, shape } = setup();
    ds.select([5]);
    actions.setFill({
      type: 'gradient',
      gradient: { kind: 'linear', angle: 0, stops: [{ pos: 0 }, { pos: 100000 }] },
    });
    expect(shape(5).fill!.type).toBe('gradient');
    actions.setLine({ width: 25400, dash: null, head: 'triangle' });
    expect(shape(5).line).toEqual({ width: 25400, head: 'triangle' });
    actions.setLine({ none: true });
    expect(shape(5).line!.none).toBe(true);
  });

  it('sets the frame of a single shape and refuses a selection of two', () => {
    const { ds, actions, shape } = setup();
    ds.select([5]);
    actions.setFrame({ cx: 1000000, rot: 0 });
    expect(shape(5).xfrm).toMatchObject({ cx: 1000000 });
    expect(shape(5).xfrm!.rot).toBeUndefined();
    ds.select([5, 9]);
    const before = shape(5);
    actions.setFrame({ cx: 5 });
    expect(shape(5)).toBe(before);
  });

  it('keeps the adjust values it does not know and the formulas of the file', () => {
    const { ds, actions, shape } = setup();
    ds.edit('x', (d) => ({
      ...d,
      slides: d.slides.map((s, i) =>
        i === 0
          ? {
              ...s,
              shapes: s.shapes.map((x) =>
                x.id === 5
                  ? {
                      ...x,
                      adj: [
                        { name: 'adj1', fmla: '*/ w 1 3' },
                        { name: 'other', val: 5 },
                      ],
                    }
                  : x,
              ),
            }
          : s,
      ),
    }));
    actions.setAdjust(5, { adj1: 100 });
    expect(shape(5).adj).toEqual([
      { name: 'adj1', val: 100 },
      { name: 'other', val: 5 },
    ]);
  });

  it('writes every adjust value of the preset when one changes', () => {
    const { actions, shape } = setup();
    actions.setAdjust(5, { adj: 40000 });
    expect(shape(5).adj).toEqual([{ name: 'adj', val: 40000 }]);
  });

  it('crops a picture and takes the crop off when it is all zero; refuses a crop that leaves nothing', () => {
    const { ds, actions, deck } = setup();
    const pic: Shape = {
      id: 77,
      kind: 'picture',
      xfrm: { x: 0, y: 0, cx: 100, cy: 100 },
      picture: { rId: 'rId2' },
    };
    ds.edit('x', (d) => ({
      ...d,
      slides: d.slides.map((s, i) => (i === 0 ? { ...s, shapes: [...s.shapes, pic] } : s)),
    }));
    ds.select([77]);
    actions.setCrop({ l: 10000, t: 0, r: 20000, b: 0 });
    const get = (): Shape => deck().slides[0]!.shapes.find((s) => s.id === 77)!;
    expect(get().picture!.crop).toEqual({ l: 10000, t: 0, r: 20000, b: 0 });
    actions.setCrop({ l: 60000, t: 0, r: 60000, b: 0 });
    expect(get().picture!.crop!.l).toBe(10000);
    actions.setCrop({ l: 0, t: 0, r: 0, b: 0 });
    expect(get().picture!.crop).toBeUndefined();
  });
});

describe('arrange', () => {
  it('groups and ungroups, selecting the result', () => {
    const { ds, actions, deck } = setup();
    ds.select([5, 9]);
    actions.group();
    const g = deck().slides[0]!.shapes.find((s) => s.kind === 'group')!;
    expect(g.children!.map((c) => c.id).sort()).toEqual([5, 9]);
    expect(ds.store.getState().selection).toEqual([g.id]);
    actions.ungroup();
    expect(deck().slides[0]!.shapes.some((s) => s.kind === 'group')).toBe(false);
    expect(ds.store.getState().selection.sort()).toEqual([5, 9]);
    actions.undo();
    expect(deck().slides[0]!.shapes.some((s) => s.kind === 'group')).toBe(true);
  });

  it('aligns to the slide and distributes only three or more', () => {
    const { ds, actions, shape } = setup();
    ds.select([5]);
    actions.align('left');
    // the shape is rotated: it is the box it covers that touches the left edge of the slide
    expect(Math.abs(Math.round(boundsOf(shape(5).xfrm!).x))).toBe(0);
    ds.select([5, 9]);
    const before = shape(9);
    actions.distribute('horizontal');
    expect(shape(9)).toBe(before);
  });

  it('moves a shape in the z-order from the selection pane', () => {
    const { actions, deck } = setup();
    actions.moveShapeTo(2, 2);
    expect(deck().slides[0]!.shapes.map((s) => s.id)).toEqual([5, 9, 2]);
    actions.moveShapeTo(2, 99);
    expect(deck().slides[0]!.shapes.map((s) => s.id)).toEqual([5, 9, 2]);
  });

  it("renames and hides a shape, and restores the file's way when undone", () => {
    const { actions, shape } = setup();
    actions.renameShape(5, '  Box  ');
    expect(shape(5).name).toBe('Box');
    actions.renameShape(5, '');
    expect(shape(5).name).toBeUndefined();
    actions.toggleShapeHidden(5);
    expect(shape(5).hidden).toBe(true);
    actions.toggleShapeHidden(5);
    expect(shape(5).hidden).toBeUndefined();
  });
});

describe('slides', () => {
  it('changes the layout, hides and resets the picked slides', () => {
    const { ds, actions, deck } = setup();
    ds.selectSlides(['ppt/slides/slide1.xml#256', 'ppt/slides/slide2.xml#257']);
    actions.toggleHidden();
    expect(deck().slides.every((s) => s.hidden)).toBe(true);
    actions.toggleHidden();
    expect(deck().slides.some((s) => s.hidden)).toBe(false);
    ds.setSlide('ppt/slides/slide1.xml#256');
    actions.resetSlide();
    expect(deck().slides[0]!.reset).toBe(true);
    ds.clearResets();
    expect(deck().slides[0]!.reset).toBeUndefined();
    expect(ds.store.getState().canUndo).toBe(true);
  });

  it('sets and clears the background', () => {
    const { actions, deck } = setup();
    actions.setBackground({ type: 'solid', color: { hex: '#112233' } });
    expect(deck().slides[0]!.background!.type).toBe('solid');
    actions.setBackground(null);
    expect(deck().slides[0]!.background).toBeUndefined();
  });

  it('deletes the picked slides but never all of them', () => {
    const { ds, actions, deck } = setup();
    ds.selectSlides(['ppt/slides/slide1.xml#256', 'ppt/slides/slide2.xml#257']);
    actions.deleteSlide();
    expect(deck().slides).toHaveLength(2);
    ds.selectSlides(['ppt/slides/slide2.xml#257']);
    actions.deleteSlide();
    expect(deck().slides).toHaveLength(1);
    expect(ds.store.getState().slideId).toBe('ppt/slides/slide1.xml#256');
  });

  it('moves the picked slides as a block', () => {
    const { actions, deck } = setup();
    actions.addSlide();
    const ids = deck().slides.map((s) => s.id);
    actions.moveSlidesBefore([ids[2]!], ids[0]!);
    expect(deck().slides.map((s) => s.id)).toEqual([ids[2], ids[0], ids[1]]);
  });
});

describe('tables', () => {
  it('inserts a table, then fills, merges and splits its cells', () => {
    const { ds, actions, deck } = setup();
    actions.addTable(2, 2);
    const table = (): NonNullable<Shape['table']> =>
      deck().slides[0]!.shapes.find((s) => s.kind === 'table')!.table!;
    expect(table().rows).toHaveLength(2);
    actions.setCellFill({ type: 'solid', color: { hex: '#FF0000' } });
    expect(table().rows[1]!.cells[1]!.fill!.type).toBe('solid');
    ds.selectCells({
      shapeId: ds.store.getState().selection[0]!,
      range: { r1: 0, c1: 0, r2: 0, c2: 1 },
    });
    actions.mergeCells();
    expect(table().rows[0]!.cells[0]!.gridSpan).toBe(2);
    actions.splitCells();
    expect(table().rows[0]!.cells[0]!.gridSpan).toBeUndefined();
    actions.insertRow(true);
    expect(table().rows).toHaveLength(3);
    actions.deleteColumn();
    expect(table().cols).toHaveLength(1);
  });
});

describe('clipboard', () => {
  it('copies, cuts and pastes shapes with new ids', async () => {
    clearClip();
    const { ds, actions, deck } = setup();
    ds.select([5]);
    expect(actions.copyShapes(false)).toBe(0);
    await actions.pasteShapes();
    const shapes = deck().slides[0]!.shapes;
    expect(shapes).toHaveLength(4);
    const pasted = shapes.at(-1)!;
    expect(pasted.id).toBeLessThan(0);
    expect(ds.store.getState().selection).toEqual([pasted.id]);
    ds.select([5]);
    actions.copyShapes(true);
    expect(deck().slides[0]!.shapes.some((s) => s.id === 5)).toBe(false);
    await actions.pasteShapes();
    expect(deck().slides[0]!.shapes).toHaveLength(4);
  });

  it('says how many shapes it could not copy', () => {
    clearClip();
    const { ds, actions } = setup();
    ds.select([2, 5]);
    expect(actions.copyShapes(false)).toBe(1);
  });

  it('copies and pastes a slide after the current one, as a duplicate of the original', async () => {
    clearClip();
    const { ds, actions, deck } = setup();
    ds.setSlide('ppt/slides/slide1.xml#256');
    actions.copySlides(false);
    await actions.pasteSlides();
    expect(deck().slides).toHaveLength(3);
    expect(deck().slides[1]!.duplicateOf).toBe('ppt/slides/slide1.xml#256');
    expect(ds.store.getState().slideId).toBe(deck().slides[1]!.id);
  });
});

describe('change of picture', () => {
  it('keeps the first image for the undo: only the step that carried the new bytes takes the new relationship', () => {
    const ds = createDeckStore(testDeck(), () => 0);
    const pic: Shape = {
      id: 7,
      kind: 'picture',
      xfrm: { x: 0, y: 0, cx: 10, cy: 10 },
      picture: { rId: 'rId2' },
    };
    ds.edit('x', (d) => ({
      ...d,
      slides: d.slides.map((s, i) => (i === 0 ? { ...s, shapes: [...s.shapes, pic] } : s)),
    }));
    ds.adopt(buildIdMap(ds.store.getState().committed, ds.store.getState().committed));
    ds.edit('changePicture', (d) => ({
      ...d,
      slides: d.slides.map((s, i) =>
        i === 0
          ? {
              ...s,
              shapes: s.shapes.map((x) =>
                x.id === 7
                  ? {
                      ...x,
                      picture: { rId: 'rId2', media: { contentType: 'image/png', data: 'AAAA' } },
                    }
                  : x,
              ),
            }
          : s,
      ),
    }));
    const sent = ds.store.getState().committed;
    const saved = JSON.parse(JSON.stringify(sent)) as typeof sent;
    saved.slides[0]!.shapes.find((x) => x.id === 7)!.picture = { rId: 'rId9' };
    ds.adopt(buildIdMap(sent, saved));
    const get = () => ds.store.getState().deck.slides[0]!.shapes.find((x) => x.id === 7)!.picture;
    expect(get()).toEqual({ rId: 'rId9' });
    ds.undo();
    expect(get()).toEqual({ rId: 'rId2' });
    ds.redo();
    expect(get()).toEqual({ rId: 'rId9' });
  });
});

describe('replace', () => {
  it('replaces across the deck in one undoable step', () => {
    const { actions, deck, ds } = setup();
    const n = actions.replace(
      { text: 'hello', matchCase: false, wholeWord: false, regex: false },
      'Hi',
    );
    expect(n).toBe(2); // the note of the first slide and the text of the second
    expect(plainText(deck().slides[1]!.shapes[0]!.text)).toBe('Hi\nWorld');
    expect(deck().slides[0]!.notes).toEqual(['Say Hi']);
    actions.undo();
    expect(deck().slides[0]!.notes).toEqual(['Say hello']);
    expect(ds.store.getState().canUndo).toBe(false);
  });
});
