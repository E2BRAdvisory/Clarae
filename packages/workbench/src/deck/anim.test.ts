import { describe, expect, it } from 'vitest';
import {
  REDUCED_FADE_MS,
  applyBuildState,
  buildKeyframes,
  planBuilds,
  playStep,
  transitionPlan,
} from './anim';
import type { Build, Transition } from './model';

const tr = (type: string, extra: Partial<Transition> = {}): Transition => ({
  type,
  durationMs: 700,
  advanceOnClick: true,
  ...extra,
});
const build = (shapeId: number, trigger: string, extra: Partial<Build> = {}): Build => ({
  shapeId,
  effect: 'fade',
  kind: 'entr',
  trigger,
  durationMs: 500,
  ...extra,
});

describe('transitionPlan', () => {
  it('has nothing for a cut or no transition', () => {
    expect(transitionPlan(undefined, false)).toBeNull();
    expect(transitionPlan(tr('cut'), false)).toBeNull();
  });
  it('fades what it has no name for', () => {
    const p = transitionPlan(tr('other'), false)!;
    expect(p.enter).toEqual([{ opacity: 0 }, { opacity: 1 }]);
    expect(p.duration).toBe(700);
  });
  it('pushes both slides along the way of the file', () => {
    const p = transitionPlan(tr('push', { dir: 'l' }), false)!;
    expect(p.enter![0]!.transform).toBe('translate(100%, 0%)');
    expect(p.exit![1]!.transform).toBe('translate(-100%, 0%)');
    expect(transitionPlan(tr('push', { dir: 'u' }), false)!.enter![0]!.transform).toBe(
      'translate(0%, 100%)',
    );
  });
  it('covers with the new slide on top and uncovers with the old one on top', () => {
    expect(transitionPlan(tr('cover'), false)!.top).toBe('enter');
    const un = transitionPlan(tr('uncover'), false)!;
    expect(un.top).toBe('exit');
    expect(un.enter).toBeUndefined();
  });
  it('wipes and splits with a clip', () => {
    expect(transitionPlan(tr('wipe', { dir: 'l' }), false)!.enter![0]!.clipPath).toBe(
      'inset(0 0 0 100%)',
    );
    expect(
      transitionPlan(tr('split', { dir: 'out', orient: 'vert' }), false)!.enter![0]!.clipPath,
    ).toBe('inset(50% 0 50% 0)');
    expect(transitionPlan(tr('split', { dir: 'in' }), false)!.exit).toBeDefined();
  });
  it('zooms in or out', () => {
    expect(transitionPlan(tr('zoom', { dir: 'in' }), false)!.enter).toBeDefined();
    expect(transitionPlan(tr('zoom', { dir: 'out' }), false)!.exit).toBeDefined();
  });
  it('becomes a short dissolve when the user wants less motion', () => {
    for (const type of ['push', 'wipe', 'zoom', 'split', 'fade']) {
      const p = transitionPlan(tr(type, { durationMs: 2000 }), true)!;
      expect(p.duration).toBe(REDUCED_FADE_MS);
      expect(p.exit).toBeUndefined();
      expect(p.enter).toEqual([{ opacity: 0 }, { opacity: 1 }]);
    }
    expect(transitionPlan(tr('cut'), true)).toBeNull();
  });
});

describe('planBuilds', () => {
  it('starts a step at every click and runs the rest by itself first', () => {
    const steps = planBuilds([
      build(1, 'with'),
      build(2, 'click'),
      build(3, 'with', { delayMs: 200 }),
      build(4, 'after'),
      build(5, 'click'),
    ]);
    expect(steps.map((s) => s.map((p) => p.build.shapeId))).toEqual([[1], [2, 3, 4], [5]]);
  });
  it('times the "with" and "after" effects', () => {
    const [, step] = planBuilds([
      build(1, 'click'),
      build(2, 'with', { delayMs: 100 }),
      build(3, 'after', { delayMs: 50 }),
    ]);
    expect(step!.map((p) => [p.start, p.end])).toEqual([
      [0, 500],
      [100, 600],
      [650, 1150],
    ]);
  });
  it('gives an appear no duration, and skips motion paths', () => {
    const steps = planBuilds([
      build(1, 'click', { effect: 'appear', durationMs: 0 }),
      build(2, 'with', { kind: 'path' }),
    ]);
    expect(steps[1]!).toHaveLength(1);
    expect(steps[1]![0]!.end).toBe(0);
    expect(planBuilds(undefined)).toEqual([[]]);
  });
});

describe('buildKeyframes', () => {
  const slide = { w: 1000, h: 500 };
  const frame = { x: 100, y: 50, cx: 200, cy: 100 };
  it('flies in from the side the file names', () => {
    const k = buildKeyframes(build(1, 'click', { effect: 'fly', dir: 'l' }), frame, slide)!;
    expect(k.keyframes[0]!.transform).toBe('translate(-300px, 0px)');
    expect(
      buildKeyframes(build(1, 'click', { effect: 'fly', dir: 'd' }), frame, slide)!.keyframes[0]!
        .transform,
    ).toBe('translate(0px, 450px)');
  });
  it('plays an exit backwards and has nothing for an emphasis', () => {
    const k = buildKeyframes(build(1, 'click', { kind: 'exit' }), frame, slide)!;
    expect(k.keyframes).toEqual([{ opacity: 1 }, { opacity: 0 }]);
    expect(buildKeyframes(build(1, 'click', { kind: 'emph' }), frame, slide)).toBeNull();
  });
  it('wipes from the side it starts at', () => {
    const k = buildKeyframes(build(1, 'click', { effect: 'wipe', dir: 'l' }), frame, slide)!;
    expect(k.keyframes[0]!.clipPath).toBe('inset(0 100% 0 0)');
  });
});

describe('the elements', () => {
  const make = (): HTMLElement => {
    const root = document.createElement('div');
    root.innerHTML =
      '<div data-sid="1"></div><div data-sid="2"><p class="pp-para">a</p><p class="pp-para">b</p></div><div data-sid="3"></div>';
    return root;
  };
  const vis = (root: HTMLElement, sel: string): string =>
    root.querySelector<HTMLElement>(sel)!.style.visibility;
  it('hides what comes in later and what has gone out', () => {
    const root = make();
    const plan = planBuilds([
      build(1, 'with'),
      build(2, 'click'),
      build(3, 'click', { kind: 'exit' }),
    ]);
    applyBuildState(root, plan, 0);
    expect([
      vis(root, '[data-sid="1"]'),
      vis(root, '[data-sid="2"]'),
      vis(root, '[data-sid="3"]'),
    ]).toEqual(['', 'hidden', '']);
    applyBuildState(root, plan, 2);
    expect([vis(root, '[data-sid="2"]'), vis(root, '[data-sid="3"]')]).toEqual(['', 'hidden']);
  });
  it('targets the paragraphs a build names', () => {
    const root = make();
    const plan = planBuilds([build(2, 'click', { paragraph: true, paraStart: 1, paraEnd: 1 })]);
    applyBuildState(root, plan, 0);
    const paras = root.querySelectorAll<HTMLElement>('.pp-para');
    expect([paras[0]!.style.visibility, paras[1]!.style.visibility]).toEqual(['', 'hidden']);
  });
  it('shows at once when the user wants less motion, and without Web Animations', async () => {
    const root = make();
    const plan = planBuilds([build(1, 'click'), build(2, 'click', { kind: 'exit' })]);
    applyBuildState(root, plan, 0);
    const run = playStep(root, plan[1]!, () => undefined, { w: 1, h: 1 }, true);
    await run.finished;
    expect(vis(root, '[data-sid="1"]')).toBe('');
    const exit = playStep(root, plan[2]!, () => undefined, { w: 1, h: 1 }, false);
    await exit.finished;
    expect(vis(root, '[data-sid="2"]')).toBe('hidden');
  });
});
