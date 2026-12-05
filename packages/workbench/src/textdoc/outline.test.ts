import { describe, expect, it } from 'vitest';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState } from '@milkdown/kit/prose/state';
import { TextSelection } from '@milkdown/kit/prose/state';
import { createState } from './editing';
import {
  findToc,
  isTocEntry,
  missingTocStyles,
  outlineOf,
  tocEntries,
  tocLevels,
  tocTransaction,
} from './outline';
import { schema } from './schema';
import type { StyleDef } from './styles';

const h = (level: number, text: string): PMNode =>
  schema.node('heading', { level, style: 'Heading' + level }, text ? [schema.text(text)] : []);
const p = (text: string): PMNode => schema.node('paragraph', null, [schema.text(text)]);
const O = { pageOf: (pos: number) => 1 + Math.floor(pos / 40), textWidth: 9000 };

function stateOf(blocks: PMNode[], cursor = 1): EditorState {
  const s = createState(schema.node('doc', null, blocks));
  return s.apply(s.tr.setSelection(TextSelection.create(s.doc, cursor)));
}

describe('outline', () => {
  it('lists the headings in order with their level and position', () => {
    const doc = schema.node('doc', null, [h(1, 'One'), p('text'), h(2, 'Two'), h(1, '')]);
    const items = outlineOf(doc);
    expect(items.map((i) => [i.level, i.text])).toEqual([
      [1, 'One'],
      [2, 'Two'],
      [1, ''],
    ]);
    expect(doc.nodeAt(items[1]!.pos)!.textContent).toBe('Two');
  });
});

describe('table of contents', () => {
  const blocks = [h(1, 'Intro'), p('a'), h(2, 'Details'), h(4, 'Deep'), p('b')];

  it('makes one TOC paragraph per heading, with a dotted right tab and the page', () => {
    const entries = tocEntries(schema.node('doc', null, blocks), O);
    expect(entries).toHaveLength(2); // level 4 is below the default depth of 3
    expect(entries[0]!.attrs).toMatchObject({
      style: 'TOC1',
      tabs: [{ pos: 9000, align: 'right', leader: 'dot' }],
    });
    expect(entries[0]!.textContent).toBe('Intro1');
    expect(entries[1]!.attrs.style).toBe('TOC2');
    expect(entries.every(isTocEntry)).toBe(true);
  });

  it('inserts after the block of the cursor, then updates in place', () => {
    const s = stateOf(blocks, 1);
    const r = tocTransaction(s, O);
    if ('problem' in r) throw new Error(r.problem);
    expect(r.updated).toBe(false);
    const s2 = s.apply(r.tr);
    expect(s2.doc.child(0).type.name).toBe('heading');
    expect(s2.doc.child(1).attrs.style).toBe('TOC1');
    expect(s2.doc.child(2).attrs.style).toBe('TOC2');
    // edit a heading, update: the list is replaced, not duplicated
    const edited = s2.apply(s2.tr.insertText('X', 2));
    const r2 = tocTransaction(edited, O);
    if ('problem' in r2) throw new Error(r2.problem);
    expect(r2.updated).toBe(true);
    const s3 = edited.apply(r2.tr);
    expect(s3.doc.childCount).toBe(s2.doc.childCount);
    expect(s3.doc.child(1).textContent.startsWith('IXntro')).toBe(true);
    expect(findToc(s3.doc)).not.toBeNull();
  });

  it('says why it cannot: no headings, or a table of contents of Word', () => {
    expect(tocTransaction(stateOf([p('only text')]), O)).toEqual({ problem: 'none' });
    const foreign = schema.node('opaque_block', { kind: 'field', opaque: 'o1' });
    expect(tocTransaction(stateOf([foreign, h(1, 'A')], 1), O)).toEqual({ problem: 'foreign' });
  });

  it('adds only the TOC styles the file lacks', () => {
    const styles = [
      { id: 'Normal', name: 'Normal', kind: 'paragraph', default: true },
      { id: 'TOC1', name: 'toc 1', kind: 'paragraph' },
    ] as unknown as StyleDef[];
    const add = missingTocStyles(styles, [1, 2]);
    expect(add.map((s) => s.id)).toEqual(['TOC2']);
    expect(add[0]).toMatchObject({ name: 'toc 2', basedOn: 'Normal', kind: 'paragraph' });
    expect(tocLevels(schema.node('doc', null, blocks))).toEqual([1, 2]);
  });
});
