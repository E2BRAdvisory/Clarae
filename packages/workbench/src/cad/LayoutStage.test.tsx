import { createRef } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, waitFor } from '@testing-library/react';
import { api } from '../app/api';
import type { CadModel } from '../app/api';
import { initI18n } from '../i18n';
import { GESTURE_MS, LayoutStage, type StageHandle, type ViewChange } from './LayoutStage';
import type { LayoutInfo } from './layout';

const layout = {
  name: 'L',
  model: false,
  paper: { w: 420, h: 297, units: 1, margins: { l: 5, b: 5, r: 5, t: 5 } },
} as LayoutInfo;
const result = {
  layout,
  primitives: [],
  visible: [],
  viewports: [
    {
      id: 'V2',
      number: 2,
      layer: '0',
      rect: [10, 10, 110, 110],
      center: [50, 50],
      height: 100,
      twist: 0,
      scale: 1,
      on: true,
      primitives: [],
    },
  ],
  styles: [],
} as unknown as CadModel.LayoutResult;

beforeEach(() => {
  initI18n('en');
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('LayoutStage, a pan or zoom inside a viewport', () => {
  it('keeps the steps made while the first ones were being answered, and sends only those next', async () => {
    const asked = vi.spyOn(api.cad, 'queryLayout').mockResolvedValue(result);
    const changes: ViewChange[] = [];
    const props = (rev: number) => ({
      sid: 's',
      layout,
      rev,
      readOnly: false,
      selected: 'V2',
      active: 'V2',
      wantsPoint: false,
      handle: createRef<StageHandle | null>() as { current: StageHandle | null },
      spaceRef: { current: false },
      onFocusRequest: () => undefined,
      onResult: () => undefined,
      onSelect: () => undefined,
      onActivate: () => undefined,
      onPoint: () => undefined,
      onCursor: () => undefined,
      onViewChange: (c: ViewChange) => void changes.push(c),
      onError: () => undefined,
    });
    const view = render(<LayoutStage {...props(0)} />);
    await waitFor(() => expect(asked).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 30));
    const canvas = view.getByRole('img');
    const wheel = (): boolean =>
      fireEvent.wheel(canvas, { deltaY: -100, clientX: 114, clientY: 361 });
    wheel();
    await waitFor(() => expect(changes).toHaveLength(1), { timeout: GESTURE_MS * 10 });
    const first = changes[0]!.k;
    expect(first).toBeCloseTo(Math.exp(0.15), 3);
    // a step after the send, before the answer: the engine is asked again (the edit was applied), and the
    // answer must not take that step away
    wheel();
    view.rerender(<LayoutStage {...props(1)} />);
    await waitFor(() => expect(asked).toHaveBeenCalledTimes(2));
    await new Promise((r) => setTimeout(r, 30));
    await waitFor(() => expect(changes).toHaveLength(2), { timeout: GESTURE_MS * 10 });
    // the second command carries the one step, not the two
    expect(changes[1]!.k).toBeCloseTo(Math.exp(0.15), 3);
  });
});
