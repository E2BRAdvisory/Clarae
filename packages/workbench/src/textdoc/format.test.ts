import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import {
  AllSelection,
  TextSelection,
  type EditorState,
  type Command,
} from '@milkdown/kit/prose/state';
import { undo } from '@milkdown/kit/prose/history';
import { createState, currentBlock, toolbarState } from './editing';
import {
  bordersOf,
  bumpFontSize,
  clearFormatting,
  cleanTabs,
  linesOf,
  paragraphInfo,
  setFontFamily,
  setHighlight,
  setLineSpacing,
  setParagraph,
  setParagraphSpace,
  shadingOf,
  stepSize,
  toggleKeepNext,
  togglePageBreakBefore,
  toggleSub,
  toggleSup,
  withLineSpacing,
} from './format';
import { schema } from './schema';

const para = (text: string, attrs: Record<string, unknown> = {}): PMNode =>
  schema.node('paragraph', attrs, text ? [schema.text(text)] : []);

function stateOf(blocks: PMNode[], from?: number, to?: number): EditorState {
  const s = createState(schema.node('doc', null, blocks));
  return s.apply(s.tr.setSelection(TextSelection.create(s.doc, from ?? 1, to ?? from ?? 1)));
}

function run(s: EditorState, cmd: Command): EditorState {
  let out = s;
  cmd(s, (tr) => (out = s.apply(tr)));
  return out;
}

describe('character formatting', () => {
  it('sets the font and reads it back', () => {
    const s = run(stateOf([para('Hello')], 1, 6), setFontFamily('Georgia'));
    expect(s.doc.firstChild!.firstChild!.marks.map((m) => m.type.name)).toEqual(['fontFamily']);
    expect(toolbarState(s).fontFamily).toBe('Georgia');
    expect(toolbarState(run(s, setFontFamily(null))).fontFamily).toBe('');
  });

  it('sup and sub exclude each other', () => {
    let s = run(stateOf([para('x2')], 2, 3), toggleSup);
    expect(toolbarState(s).sup).toBe(true);
    s = run(s, toggleSub);
    expect(toolbarState(s)).toMatchObject({ sup: false, sub: true });
  });

  it('highlights and removes the highlight', () => {
    let s = run(stateOf([para('Hello')], 1, 6), setHighlight('yellow'));
    expect(toolbarState(s).highlight).toBe('yellow');
    s = run(s, setHighlight(null));
    expect(toolbarState(s).highlight).toBe('');
  });

  it('steps the size along the scale', () => {
    expect(stepSize(0, 1)).toBe(12); // an unsized text is 11
    expect(stepSize(12, -1)).toBe(11);
    expect(stepSize(72, 1)).toBeGreaterThan(72);
    expect(stepSize(8, -1)).toBe(7);
    let s = run(stateOf([para('Hello')], 1, 6), bumpFontSize(1));
    expect(toolbarState(s).fontSize).toBe(12);
    s = run(s, bumpFontSize(-1));
    s = run(s, bumpFontSize(-1));
    expect(toolbarState(s).fontSize).toBe(10.5);
  });

  it('clears the character and paragraph formatting but keeps style, list and opaque', () => {
    const p = schema.node(
      'paragraph',
      {
        style: 'Quote',
        align: 'center',
        indent: { left: 720 },
        spacing: { before: 100 },
        keepNext: true,
        opaque: 'o9',
      },
      [
        schema.text('Bold', [
          schema.marks.bold!.create(),
          schema.marks.color!.create({ value: 'FF0000' }),
        ]),
      ],
    );
    const s = run(stateOf([p], 1, 5), clearFormatting);
    const block = s.doc.firstChild!;
    expect(block.firstChild!.marks).toHaveLength(0);
    expect(block.attrs).toMatchObject({
      style: 'Quote',
      opaque: 'o9',
      align: null,
      indent: null,
      spacing: null,
      keepNext: null,
    });
  });
});

describe('what the toolbar reads from a selection that starts outside a paragraph', () => {
  it('select all describes the first paragraph', () => {
    const s0 = stateOf([para('One', { keepNext: true, style: 'Quote' }), para('Two')]);
    const s = s0.apply(s0.tr.setSelection(new AllSelection(s0.doc)));
    expect(paragraphInfo(currentBlock(s)).keepNext).toBe(true);
    expect(toolbarState(s).style).toBe('Quote');
  });
});

describe('paragraph properties', () => {
  it('sets the spacing of every paragraph of the selection in one undo step', () => {
    let s = stateOf([para('One'), para('Two'), para('Three')], 2, 12);
    s = run(s, setParagraphSpace(6, 12));
    expect(s.doc.child(0).attrs.spacing).toEqual({ before: 120, after: 240 });
    expect(s.doc.child(1).attrs.spacing).toEqual({ before: 120, after: 240 });
    expect(s.doc.child(2).attrs.spacing).toEqual({ before: 120, after: 240 });
    s = run(s, undo);
    expect(s.doc.child(0).attrs.spacing).toBeNull();
    expect(s.doc.child(1).attrs.spacing).toBeNull();
  });

  it('line spacing keeps before and after, and uses the right rule', () => {
    expect(withLineSpacing({ before: 20 }, { kind: 'lines', value: 1.15 })).toEqual({
      before: 20,
      line: 276,
      lineRule: 'auto',
    });
    expect(withLineSpacing(null, { kind: 'exact', points: 18 })).toEqual({
      line: 360,
      lineRule: 'exact',
    });
    expect(linesOf({ line: 360, lineRule: 'auto' })).toBe(1.5);
    expect(linesOf({ line: 360, lineRule: 'exact' })).toBeNull();
    expect(linesOf(null)).toBe(1);
    const s = run(stateOf([para('Hi')]), setLineSpacing({ kind: 'lines', value: 2 }));
    expect(paragraphInfo(s.doc.firstChild).spacing).toEqual({ line: 480, lineRule: 'auto' });
  });

  it('toggles keep with next: on, then off', () => {
    let s = run(stateOf([para('A'), para('B')], 1, 4), toggleKeepNext);
    expect(s.doc.child(0).attrs.keepNext).toBe(true);
    expect(s.doc.child(1).attrs.keepNext).toBe(true);
    s = run(s, toggleKeepNext);
    expect(s.doc.child(0).attrs.keepNext).toBeNull();
    s = run(s, togglePageBreakBefore);
    expect(paragraphInfo(s.doc.child(0)).pageBreakBefore).toBe(true);
  });

  it('an empty value removes the property, and a patch leaves the rest alone', () => {
    let s = run(
      stateOf([para('A', { keepLines: true })]),
      setParagraph({
        tabs: [{ pos: 720, align: 'left' }],
        borders: bordersOf('box'),
        shading: shadingOf('#ffee00'),
      }),
    );
    const a = s.doc.firstChild!.attrs;
    expect(a.keepLines).toBe(true);
    expect(a.tabs).toEqual([{ pos: 720, align: 'left' }]);
    expect(Object.keys(a.borders as object).sort()).toEqual(['bottom', 'left', 'right', 'top']);
    expect(a.shading).toEqual({ pattern: 'clear', fill: 'FFEE00', color: 'auto' });
    s = run(s, setParagraph({ tabs: [], borders: null, shading: null }));
    expect(s.doc.firstChild!.attrs).toMatchObject({
      tabs: null,
      borders: null,
      shading: null,
      keepLines: true,
    });
  });

  it('cleans the tab stops to what the engine accepts', () => {
    expect(
      cleanTabs([
        { pos: 2000.4, align: 'right', leader: 'dot' },
        { pos: -5, align: 'left' },
        { pos: 100, align: 'center' },
      ]),
    ).toEqual([
      { pos: 100, align: 'center' },
      { pos: 2000, align: 'right', leader: 'dot' },
    ]);
  });

  it('does nothing outside a paragraph', () => {
    const s = createState(schema.node('doc', null, [para('x')]));
    expect(
      setParagraph({ keepNext: true })(
        s.apply(s.tr.setSelection(TextSelection.create(s.doc, 1))),
        undefined,
      ),
    ).toBe(true);
  });
});
