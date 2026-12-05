import { describe, expect, it } from 'vitest';
import { useAppStore } from '../state/store';
import { copyShapes, getClip } from './clipboard';
import { MediaCache } from './media';
import type { Slide } from './model';

describe('the clipboard of the deck', () => {
  it('is emptied when another vault is opened', () => {
    const slide: Slide = {
      id: 's',
      layoutId: 'l',
      notes: [],
      shapes: [{ id: 1, kind: 'shape', geom: 'rect', xfrm: { x: 0, y: 0, cx: 1, cy: 1 } }],
    };
    const media = new MediaCache(() => Promise.reject(new Error('none')));
    useAppStore.setState({ vault: { id: 'a', name: 'A', path: '/a' } as never });
    copyShapes({}, slide, [1], media);
    expect(getClip()).not.toBeNull();
    useAppStore.setState({ vault: { id: 'b', name: 'B', path: '/b' } as never });
    expect(getClip()).toBeNull();
  });
});
