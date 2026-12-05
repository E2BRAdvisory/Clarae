import { describe, expect, it } from 'vitest';
import { EditorState, NodeSelection } from '@milkdown/kit/prose/state';
import { EditorView } from '@milkdown/kit/prose/view';
import { MAX_SIZE, MIN_SIZE, ImageView, resizedSize } from './imageView';
import { schema } from './schema';
import type { ImageStore } from './session';

const START = { width: 200, height: 100 };

describe('resizedSize', () => {
  it('keeps the proportions, following the axis that moved further', () => {
    expect(resizedSize(START, 'se', 100, 0, false)).toEqual({ width: 300, height: 150 });
    expect(resizedSize(START, 'se', 10, 60, false)).toEqual({ width: 320, height: 160 });
  });
  it('the corner decides the direction', () => {
    expect(resizedSize(START, 'nw', -100, 0, false)).toEqual({ width: 300, height: 150 });
    expect(resizedSize(START, 'ne', 100, 0, false)).toEqual({ width: 300, height: 150 });
    expect(resizedSize(START, 'sw', 100, 0, false)).toEqual({ width: 100, height: 50 });
  });
  it('is free with Shift', () => {
    expect(resizedSize(START, 'se', 100, 10, true)).toEqual({ width: 300, height: 110 });
  });
  it('stays inside the limits, keeping the ratio', () => {
    const small = resizedSize(START, 'se', -1000, -1000, false);
    expect(small.height).toBeGreaterThanOrEqual(MIN_SIZE);
    expect(small.width).toBeGreaterThanOrEqual(MIN_SIZE);
    expect(small.width / small.height).toBeCloseTo(2, 0);
    const big = resizedSize(START, 'se', 100000, 0, false);
    expect(Math.max(big.width, big.height)).toBeLessThanOrEqual(MAX_SIZE);
    expect(resizedSize(START, 'se', 100000, 0, true).width).toBe(MAX_SIZE);
  });
});

const images = { get: () => new Promise<string>(() => undefined) } as unknown as ImageStore;

function mount() {
  const doc = schema.node('doc', null, [
    schema.node('paragraph', null, [
      schema.node('image', { rId: 'rId1', width: 90, height: 45, alt: 'a', opaque: 'o1' }),
    ]),
  ]);
  const el = document.createElement('div');
  document.body.append(el);
  const view: EditorView = new EditorView(el, {
    state: EditorState.create({ doc }),
    nodeViews: { image: (n, v, g) => new ImageView(n, images, v, g) },
    dispatchTransaction: (tr) => view.updateState(view.state.apply(tr)),
  });
  return view;
}

describe('ImageView', () => {
  it('shows handles only while selected, and sizes the picture from the node', () => {
    const view = mount();
    const img = view.dom.querySelector<HTMLElement>('.td-image')!;
    expect(img.style.width).toBe('120px');
    expect(view.dom.querySelectorAll('.td-image-handle')).toHaveLength(0);
    view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, 1)));
    expect(view.dom.querySelectorAll('.td-image-handle')).toHaveLength(4);
    view.destroy();
  });

  it('a drag of a corner resizes the node in one step and keeps the alt text and token', () => {
    const view = mount();
    view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, 1)));
    const handle = view.dom.querySelector<HTMLElement>('[data-handle="se"]')!;
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 0, clientY: 0, button: 0 }),
    );
    // jsdom lays nothing out: the page scale is 1, and a point is 4/3 pixel
    document.dispatchEvent(new PointerEvent('pointermove', { clientX: 40, clientY: 0 }));
    document.dispatchEvent(new PointerEvent('pointerup'));
    const img = view.state.doc.nodeAt(1)!;
    expect(img.attrs).toMatchObject({
      rId: 'rId1',
      alt: 'a',
      opaque: 'o1',
      width: 120,
      height: 60,
    });
    view.destroy();
  });

  it('has no handles in a document that cannot be edited', () => {
    const view = mount();
    view.setProps({ editable: () => false });
    view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, 1)));
    expect(view.dom.querySelectorAll('.td-image-handle')).toHaveLength(0);
    view.destroy();
  });
});
