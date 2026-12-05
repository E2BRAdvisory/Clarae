// A small deck as the core returns it, for the tests of the deck editor.
import type { Deck, Shape } from './model';

export const LAYOUT_ID = 'ppt/slideLayouts/slideLayout2.xml';

export function testDeck(): Deck {
  const frame = { x: 838200, y: 365125, cx: 10515600, cy: 1325563 };
  return {
    slideW: 12192000,
    slideH: 6858000,
    theme: {
      majorFont: 'Calibri Light',
      minorFont: 'Calibri',
      colors: { dk1: '#000000', lt1: '#FFFFFF', accent1: '#4472C4' },
    },
    masters: [
      {
        id: 'ppt/slideMasters/slideMaster1.xml',
        layouts: [
          {
            id: LAYOUT_ID,
            name: 'Title and Content',
            type: 'obj',
            showMasterShapes: true,
            placeholders: [
              {
                type: 'title',
                xfrm: frame,
                prompt: 'Click to edit the title',
                levels: [{ size: 4400 }],
              },
              { idx: 1, xfrm: { x: 838200, y: 1825625, cx: 10515600, cy: 4351338 } },
              { type: 'dt', xfrm: { x: 838200, y: 6356350, cx: 2743200, cy: 365125 } },
            ],
          },
        ],
      },
    ],
    slides: [
      {
        id: 'ppt/slides/slide1.xml#256',
        layoutId: LAYOUT_ID,
        notes: ['Say hello'],
        shapes: [
          {
            id: 2,
            kind: 'placeholder',
            ph: { type: 'title' },
            text: { paragraphs: [{ runs: [{ text: 'Quarterly review', bold: true }] }] },
            derived: { xfrm: frame, levels: [{ size: 4400 }] },
          },
          {
            id: 5,
            kind: 'shape',
            geom: 'roundRect',
            xfrm: { x: 5000000, y: 4800000, cx: 2000000, cy: 900000, rot: 900000 },
            fill: { type: 'solid', color: { scheme: 'accent1', hex: '#4472C4' } },
            line: { width: 19050, dash: 'dash' },
          },
          {
            id: 9,
            kind: 'opaque',
            opaque: { label: 'chart', raw: '<p:graphicFrame/>' },
            xfrm: { x: 914400, y: 3000000, cx: 4000000, cy: 1700000 },
          },
        ],
      },
      {
        id: 'ppt/slides/slide2.xml#257',
        layoutId: LAYOUT_ID,
        notes: [],
        shapes: [
          {
            id: 3,
            kind: 'textbox',
            xfrm: { x: 1000000, y: 1000000, cx: 3000000, cy: 800000 },
            text: {
              paragraphs: [
                { runs: [{ text: 'Hello', italic: true }] },
                { runs: [{ text: 'World' }] },
              ],
            },
          },
        ],
      },
    ],
  };
}

export const MASTER_ID = 'ppt/slideMasters/slideMaster1.xml';
export const SECOND_LAYOUT_ID = 'ppt/slideLayouts/slideLayout3.xml';

/**
 * The fixture as the core returns a deck whose master and layouts are editable (ADR-0087): the shape tree of
 * the master and of its layouts (placeholders included), the master's text styles, and a second, empty layout
 * that no slide uses.
 */
export function testSchemaDeck(): Deck {
  const d = testDeck();
  const frame = { x: 838200, y: 365125, cx: 10515600, cy: 1325563 };
  const title: Shape = {
    id: 2,
    kind: 'placeholder',
    ph: { type: 'title' },
    xfrm: frame,
    text: { paragraphs: [{ runs: [{ text: 'Click to edit the title' }] }] },
  };
  const body: Shape = {
    id: 3,
    kind: 'placeholder',
    ph: { idx: 1 },
    text: { paragraphs: [{ runs: [{ text: 'Click to edit the text' }] }] },
  };
  const logo: Shape = {
    id: 4,
    kind: 'shape',
    geom: 'rect',
    xfrm: { x: 100, y: 100, cx: 500, cy: 500 },
  };
  const master = d.masters[0]!;
  master.tree = [{ ...title }, logo];
  master.shapes = [logo];
  master.textStyles = {
    title: Array.from({ length: 9 }, (_, i) => (i === 0 ? { size: 4400, bold: true } : {})),
    body: Array.from({ length: 9 }, (_, i) => (i === 0 ? { size: 2800 } : {})),
    other: Array.from({ length: 9 }, () => ({})),
  };
  const first = master.layouts[0]!;
  first.tree = [title, body];
  first.shapes = [];
  master.layouts.push({
    id: SECOND_LAYOUT_ID,
    name: 'Section',
    showMasterShapes: false,
    placeholders: [],
    tree: [],
  });
  return d;
}
