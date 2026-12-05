// The transitions and the builds (animations) of a slide, run by the presentation (ADR-0080). The file's
// own description is read-only (SlideInfo, from p:transition and p:timing): this turns it into Web
// Animations on the elements of the slides, and nothing is ever written back. A transition or an effect the
// model has no name for (type "other", effect "other") is a fade. With prefers-reduced-motion nothing
// moves: a transition is a short dissolve, an effect shows at once.
import type { Build, Transition } from './model';

export const REDUCED_FADE_MS = 150;

/** The user asks the system for less motion. */
export const prefersReducedMotion = (): boolean =>
  typeof window !== 'undefined' &&
  typeof window.matchMedia === 'function' &&
  window.matchMedia('(prefers-reduced-motion: reduce)').matches;

// ---- transitions -------------------------------------------------------------------------------------

export interface TransitionPlan {
  duration: number;
  /** The new slide's keyframes (absent: it does not move). */
  enter?: Keyframe[];
  /** The old slide's keyframes (absent: it stays where it is until the end). */
  exit?: Keyframe[];
  /** Which of the two is on top while it runs. */
  top: 'enter' | 'exit';
}

const SIDE: Record<string, [number, number]> = { l: [-1, 0], r: [1, 0], u: [0, -1], d: [0, 1] };
const slideBy = (dir: string, k: number): string => {
  const [x, y] = SIDE[dir] ?? SIDE.l!;
  return `translate(${x * k * 100}%, ${y * k * 100}%)`;
};
const clipFrom = (dir: string): string =>
  ({
    l: 'inset(0 0 0 100%)',
    r: 'inset(0 100% 0 0)',
    u: 'inset(100% 0 0 0)',
    d: 'inset(0 0 100% 0)',
  })[dir] ?? 'inset(0 0 0 100%)';

/**
 * How a slide change looks. `dir` is the way things move (the file's: a push with "l" moves the slides
 * toward the left, so the new one comes in from the right). A "cut" has no plan (null).
 */
export function transitionPlan(t: Transition | undefined, reduced: boolean): TransitionPlan | null {
  if (!t || t.type === 'cut') return null;
  if (reduced) {
    return {
      duration: Math.min(t.durationMs || REDUCED_FADE_MS, REDUCED_FADE_MS),
      enter: [{ opacity: 0 }, { opacity: 1 }],
      top: 'enter',
    };
  }
  const duration = Math.min(Math.max(t.durationMs || 500, 100), 5000);
  const dir = t.dir && t.dir in SIDE ? t.dir : 'l';
  switch (t.type) {
    case 'push':
      return {
        duration,
        enter: [{ transform: slideBy(dir, -1) }, { transform: 'translate(0, 0)' }],
        exit: [{ transform: 'translate(0, 0)' }, { transform: slideBy(dir, 1) }],
        top: 'enter',
      };
    case 'cover':
      return {
        duration,
        enter: [{ transform: slideBy(dir, -1) }, { transform: 'translate(0, 0)' }],
        top: 'enter',
      };
    case 'uncover':
      return {
        duration,
        exit: [{ transform: 'translate(0, 0)' }, { transform: slideBy(dir, 1) }],
        top: 'exit',
      };
    case 'wipe':
      return {
        duration,
        enter: [{ clipPath: clipFrom(dir) }, { clipPath: 'inset(0 0 0 0)' }],
        top: 'enter',
      };
    case 'split': {
      const horizontal = t.orient !== 'vert';
      const open = t.dir === 'out';
      const closed = horizontal ? 'inset(0 50% 0 50%)' : 'inset(50% 0 50% 0)';
      const edges = horizontal ? 'inset(0 50% 0 50%)' : 'inset(50% 0 50% 0)';
      return open
        ? {
            duration,
            enter: [{ clipPath: closed }, { clipPath: 'inset(0 0 0 0)' }],
            top: 'enter',
          }
        : {
            duration,
            exit: [{ clipPath: 'inset(0 0 0 0)' }, { clipPath: edges }],
            top: 'exit',
          };
    }
    case 'zoom':
      return t.dir === 'out'
        ? {
            duration,
            exit: [
              { transform: 'scale(1)', opacity: 1 },
              { transform: 'scale(1.6)', opacity: 0 },
            ],
            top: 'exit',
          }
        : {
            duration,
            enter: [
              { transform: 'scale(0.2)', opacity: 0 },
              { transform: 'scale(1)', opacity: 1 },
            ],
            top: 'enter',
          };
    default: // fade and every effect the model has no name for
      return { duration, enter: [{ opacity: 0 }, { opacity: 1 }], top: 'enter' };
  }
}

// ---- builds -------------------------------------------------------------------------------------------

export interface PlannedBuild {
  build: Build;
  /** When it starts, in ms from the start of its step (its own delay included). */
  start: number;
  end: number;
}

const DEFAULT_MS = 500;

/**
 * The effects of a slide grouped in steps: step 0 is what runs by itself when the slide appears (effects
 * that start "with" or "after" the previous one before any click), and each click starts the next step.
 */
export function planBuilds(builds: readonly Build[] | undefined): PlannedBuild[][] {
  const steps: PlannedBuild[][] = [[]];
  let cursor = 0;
  let base = 0;
  for (const b of builds ?? []) {
    if (b.kind === 'path') continue; // motion paths are not run
    if (b.trigger === 'click') {
      steps.push([]);
      cursor = 0;
      base = 0;
    } else if (b.trigger === 'after') base = cursor;
    // "with": the base of the effect before it
    const step = steps[steps.length - 1]!;
    const start = base + (b.delayMs ?? 0);
    const end = start + (b.effect === 'appear' ? 0 : (b.durationMs ?? DEFAULT_MS));
    step.push({ build: b, start, end });
    cursor = Math.max(cursor, end);
  }
  return steps;
}

export interface Frame {
  x: number;
  y: number;
  cx: number;
  cy: number;
}

/** The keyframes of an effect on a shape of frame `frame` (slide units); null when it has no motion. */
export function buildKeyframes(
  b: Build,
  frame: Frame | undefined,
  slide: { w: number; h: number },
): { keyframes: Keyframe[]; duration: number } | null {
  if (b.kind === 'emph') return null;
  const duration = b.effect === 'appear' ? 1 : Math.max(b.durationMs || DEFAULT_MS, 1);
  let from: Keyframe;
  let to: Keyframe = { opacity: 1 };
  switch (b.effect) {
    case 'appear':
      from = { opacity: 0 };
      break;
    case 'zoom':
      from = { transform: 'scale(0.1)', opacity: 0 };
      to = { transform: 'scale(1)', opacity: 1 };
      break;
    case 'wipe':
      from = {
        clipPath: clipFrom(
          ({ l: 'r', r: 'l', u: 'd', d: 'u' } as Record<string, string>)[b.dir ?? 'l'] ?? 'r',
        ),
      };
      to = { clipPath: 'inset(0 0 0 0)' };
      break;
    case 'fly': {
      const f = frame ?? { x: 0, y: 0, cx: 0, cy: 0 };
      const dir = b.dir ?? 'l';
      const dx = dir === 'l' ? -(f.x + f.cx) : dir === 'r' ? slide.w - f.x : 0;
      const dy = dir === 'u' ? -(f.y + f.cy) : dir === 'd' ? slide.h - f.y : 0;
      from = { transform: `translate(${dx}px, ${dy}px)` };
      to = { transform: 'translate(0, 0)' };
      break;
    }
    default: // fade and every other effect
      from = { opacity: 0 };
  }
  return { keyframes: b.kind === 'exit' ? [to, from] : [from, to], duration };
}

const targets = (root: HTMLElement, b: Build): HTMLElement[] => {
  const el = root.querySelector<HTMLElement>(`[data-sid="${b.shapeId}"]`);
  if (!el) return [];
  if (!b.paragraph) return [el];
  const paras = [...el.querySelectorAll<HTMLElement>('.pp-para')];
  const from = b.paraStart ?? 0;
  const to = b.paraEnd ?? from;
  const picked = paras.slice(from, to + 1);
  return picked.length > 0 ? picked : [el];
};

const hide = (els: HTMLElement[], on: boolean): void => {
  for (const e of els) e.style.visibility = on ? 'hidden' : '';
};

/** Shows the slide as it is once `done` steps have run (0: only before step 0), no animation. */
export function applyBuildState(root: HTMLElement, plan: PlannedBuild[][], done: number): void {
  for (const el of root.querySelectorAll<HTMLElement>('[data-sid], .pp-para'))
    if (typeof el.getAnimations === 'function') el.getAnimations().forEach((a) => a.cancel());
  plan.forEach((step, i) => {
    for (const { build } of step) {
      const els = targets(root, build);
      const shown = i <= done;
      if (build.kind === 'entr') hide(els, !shown);
      else if (build.kind === 'exit') hide(els, shown);
    }
  });
}

/** Runs one step (its effects at their times); resolves when they have all ended. */
export function playStep(
  root: HTMLElement,
  step: PlannedBuild[],
  frameOf: (shapeId: number) => Frame | undefined,
  slide: { w: number; h: number },
  reduced: boolean,
): { finished: Promise<void>; cancel(): void } {
  const running: Animation[] = [];
  for (const p of step) {
    const els = targets(root, p.build);
    hide(els, false);
    if (reduced) {
      // no motion: the effect is its end state, when its turn comes
      if (p.build.kind === 'exit') hide(els, true);
      continue;
    }
    const spec = buildKeyframes(p.build, frameOf(p.build.shapeId), slide);
    if (!spec || typeof els[0]?.animate !== 'function') {
      if (p.build.kind === 'exit') hide(els, true);
      continue;
    }
    for (const el of els) {
      running.push(
        el.animate(spec.keyframes, {
          duration: spec.duration,
          delay: p.start,
          fill: p.build.kind === 'exit' ? 'both' : 'backwards',
          easing: 'ease-out',
        }),
      );
    }
  }
  return {
    finished: Promise.allSettled(running.map((a) => a.finished)).then(() => undefined),
    cancel: () => running.forEach((a) => a.cancel()),
  };
}

/** Plays a transition between two layer elements; resolves when it has ended. */
export function playTransition(
  plan: TransitionPlan,
  enter: HTMLElement,
  exit: HTMLElement | null,
): { finished: Promise<void>; cancel(): void } {
  const running: Animation[] = [];
  const opts: KeyframeAnimationOptions = {
    duration: plan.duration,
    easing: 'ease-in-out',
    fill: 'both',
  };
  if (plan.enter && typeof enter.animate === 'function')
    running.push(enter.animate(plan.enter, opts));
  if (plan.exit && exit && typeof exit.animate === 'function')
    running.push(exit.animate(plan.exit, opts));
  return {
    finished: Promise.allSettled(running.map((a) => a.finished)).then(() => undefined),
    cancel: () => running.forEach((a) => a.cancel()),
  };
}
