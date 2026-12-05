import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { initI18n } from '../i18n';
import { MediaCache } from './media';
import type { Deck, Slide, SlideInfo } from './model';
import { Present } from './Present';
import { testDeck } from './testFixtures';

const media = new MediaCache(() => Promise.resolve({ contentType: 'image/png', data: 'AAAA' }));

function deckWith(infos: (SlideInfo | undefined)[]): Deck {
  const d = testDeck();
  const base = d.slides[0]!;
  const slides: Slide[] = infos.map((info, i) => ({
    ...base,
    id: 'slide' + i,
    notes: [],
    ...(info ? { info } : {}),
  }));
  return { ...d, slides };
}

const show = (): HTMLElement => screen.getByTestId('deck-show');
const counter = (): string => screen.getByRole('status').textContent ?? '';
const press = (key: string): void => {
  fireEvent.keyDown(show(), { key });
};
const shape = (id: number): HTMLElement =>
  screen.getByTestId('deck-show-slide').querySelector<HTMLElement>(`[data-sid="${id}"]`)!;

const animations: { keyframes: Keyframe[]; options: KeyframeAnimationOptions }[] = [];

beforeEach(() => {
  initI18n('en');
  animations.length = 0;
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  delete (Element.prototype as { animate?: unknown }).animate;
});

function stubAnimate(): void {
  (Element.prototype as unknown as { animate: unknown }).animate = function (
    keyframes: Keyframe[],
    options: KeyframeAnimationOptions,
  ) {
    animations.push({ keyframes, options });
    return { finished: Promise.resolve(), cancel: () => undefined };
  };
}

describe('Present: the effects of a slide', () => {
  const builds = [
    { shapeId: 5, effect: 'fade', kind: 'entr', trigger: 'click', durationMs: 400 },
    { shapeId: 9, effect: 'appear', kind: 'entr', trigger: 'click' },
  ];

  it('hides what comes in and shows it one click at a time before the next slide', () => {
    render(
      <Present
        deck={deckWith([{ builds }, undefined])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    expect(shape(5).style.visibility).toBe('hidden');
    expect(shape(9).style.visibility).toBe('hidden');
    press('ArrowRight');
    expect(shape(5).style.visibility).toBe('');
    expect(shape(9).style.visibility).toBe('hidden');
    expect(counter()).toBe('Slide 1 of 2');
    press('ArrowRight');
    expect(shape(9).style.visibility).toBe('');
    expect(counter()).toBe('Slide 1 of 2');
    press('ArrowRight');
    expect(counter()).toBe('Slide 2 of 2');
  });

  it('goes back one effect, then back to the previous slide fully built', () => {
    render(
      <Present
        deck={deckWith([{ builds }, undefined])}
        start={1}
        media={media}
        onClose={() => undefined}
      />,
    );
    press('ArrowLeft');
    expect(counter()).toBe('Slide 1 of 2');
    expect(shape(5).style.visibility).toBe('');
    expect(shape(9).style.visibility).toBe('');
    press('ArrowLeft');
    expect(shape(9).style.visibility).toBe('hidden');
    expect(shape(5).style.visibility).toBe('');
  });

  it('runs the effect with Web Animations, with the delay and the duration of the file', () => {
    stubAnimate();
    render(
      <Present
        deck={deckWith([
          {
            builds: [
              {
                shapeId: 5,
                effect: 'fly',
                kind: 'entr',
                trigger: 'click',
                dir: 'l',
                delayMs: 100,
                durationMs: 300,
              },
            ],
          },
        ])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    press('ArrowRight');
    expect(animations).toHaveLength(1);
    expect(animations[0]!.options).toMatchObject({ duration: 300, delay: 100 });
    expect(String(animations[0]!.keyframes[0]!.transform)).toMatch(/^translate\(-/);
  });

  it('shows the effects at once with prefers-reduced-motion', () => {
    stubAnimate();
    vi.stubGlobal('matchMedia', () => ({
      matches: true,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
    render(
      <Present deck={deckWith([{ builds }])} start={0} media={media} onClose={() => undefined} />,
    );
    press('ArrowRight');
    expect(shape(5).style.visibility).toBe('');
    expect(animations).toHaveLength(0);
  });

  it('runs the effects that come with the slide by themselves', () => {
    render(
      <Present
        deck={deckWith([
          {
            builds: [
              { shapeId: 5, effect: 'fade', kind: 'entr', trigger: 'with' },
              { shapeId: 9, effect: 'fade', kind: 'entr', trigger: 'click' },
            ],
          },
        ])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    expect(shape(5).style.visibility).toBe('');
    expect(shape(9).style.visibility).toBe('hidden');
  });

  it('hides a shape that leaves', () => {
    render(
      <Present
        deck={deckWith([
          { builds: [{ shapeId: 5, effect: 'fade', kind: 'exit', trigger: 'click' }] },
        ])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    expect(shape(5).style.visibility).toBe('');
    press(' ');
    expect(shape(5).style.visibility).toBe('hidden');
  });
});

describe('Present: the transition of a slide', () => {
  const push = { type: 'push', dir: 'l', durationMs: 600, advanceOnClick: true };

  it('keeps the old slide under the new one while it runs, with the animation of the file', async () => {
    stubAnimate();
    const releases: (() => void)[] = [];
    (Element.prototype as unknown as { animate: unknown }).animate = function (
      keyframes: Keyframe[],
      options: KeyframeAnimationOptions,
    ) {
      animations.push({ keyframes, options });
      return { finished: new Promise<void>((r) => releases.push(r)), cancel: () => undefined };
    };
    render(
      <Present
        deck={deckWith([undefined, { transition: push }])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    press('ArrowRight');
    expect(screen.getByTestId('deck-show-leaving')).toBeTruthy();
    expect(animations.map((a) => a.options.duration)).toEqual([600, 600]);
    expect(String(animations[0]!.keyframes[0]!.transform)).toBe('translate(100%, 0%)');
    await act(() => Promise.resolve(releases.forEach((r) => r())));
    expect(screen.queryByTestId('deck-show-leaving')).toBeNull();
  });

  it('is a short dissolve with prefers-reduced-motion', () => {
    stubAnimate();
    vi.stubGlobal('matchMedia', () => ({
      matches: true,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
    render(
      <Present
        deck={deckWith([undefined, { transition: push }])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    press('ArrowRight');
    expect(animations).toHaveLength(1);
    expect(animations[0]!.options.duration).toBe(150);
    expect(animations[0]!.keyframes).toEqual([{ opacity: 0 }, { opacity: 1 }]);
  });

  it('has none for a cut, and none going back', () => {
    stubAnimate();
    render(
      <Present
        deck={deckWith([undefined, { transition: { ...push, type: 'cut' } }])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    press('ArrowRight');
    expect(animations).toHaveLength(0);
    expect(screen.queryByTestId('deck-show-leaving')).toBeNull();
  });
});

describe('Present: advancing', () => {
  it('goes on by itself after the time of the slide, and not past the last one', () => {
    vi.useFakeTimers();
    render(
      <Present
        deck={deckWith([
          {
            transition: {
              type: 'fade',
              durationMs: 500,
              advanceOnClick: true,
              advanceAfterMs: 2000,
            },
          },
          {
            transition: { type: 'cut', durationMs: 0, advanceOnClick: true, advanceAfterMs: 1000 },
          },
        ])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    expect(counter()).toBe('Slide 1 of 2');
    act(() => void vi.advanceTimersByTime(1999));
    expect(counter()).toBe('Slide 1 of 2');
    act(() => void vi.advanceTimersByTime(2));
    expect(counter()).toBe('Slide 2 of 2');
    act(() => void vi.advanceTimersByTime(5000));
    expect(counter()).toBe('Slide 2 of 2');
  });

  it('does not advance on a click when the slide asks for the keyboard, but does with a key', () => {
    render(
      <Present
        deck={deckWith([
          { transition: { type: 'cut', durationMs: 0, advanceOnClick: false } },
          undefined,
        ])}
        start={0}
        media={media}
        onClose={() => undefined}
      />,
    );
    fireEvent.click(document.querySelector('.pp-show-stage')!);
    expect(counter()).toBe('Slide 1 of 2');
    press('ArrowRight');
    expect(counter()).toBe('Slide 2 of 2');
  });
});

describe('Present: video and sound (ADR-0086)', () => {
  const play = vi.fn(() => Promise.resolve());
  const pause = vi.fn();
  const sound = new MediaCache(() => Promise.resolve({ contentType: 'audio/wav', data: 'AAAA' }));

  function deckWithSound(start: string): Deck {
    const d = deckWith([undefined, undefined]);
    d.slides[0] = {
      ...d.slides[0]!,
      shapes: [
        {
          id: 31,
          kind: 'media',
          xfrm: { x: 100000, y: 100000, cx: 900000, cy: 900000 },
          media: {
            kind: 'audio',
            rId: 'rId5',
            contentType: 'audio/wav',
            name: 'beep.wav',
            playback: { start, loop: false, volume: 100000 },
          },
        },
      ],
    };
    return d;
  }

  beforeEach(() => {
    play.mockClear();
    pause.mockClear();
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(play);
    vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(pause);
    vi.spyOn(HTMLMediaElement.prototype, 'canPlayType').mockImplementation(() => 'maybe');
  });
  afterEach(() => {
    cleanup(); // the players pause while the stubs are still there
    vi.restoreAllMocks();
  });

  it('plays a sound that starts automatically as its slide comes in, and stops it with the slide', async () => {
    render(
      <Present deck={deckWithSound('auto')} start={0} media={sound} onClose={() => undefined} />,
    );
    await screen.findByTestId('deck-media-audio');
    await vi.waitFor(() => expect(play).toHaveBeenCalledTimes(1));
    press('ArrowRight');
    expect(counter()).toBe('Slide 2 of 2');
    expect(pause).toHaveBeenCalled();
    expect(screen.queryByTestId('deck-media-audio')).toBeNull();
  });

  it('keeps a sound that starts on click until the button is pressed, and a press does not turn the page', async () => {
    render(
      <Present deck={deckWithSound('click')} start={0} media={sound} onClose={() => undefined} />,
    );
    await screen.findByTestId('deck-media-audio');
    expect(play).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Play' }));
    expect(play).toHaveBeenCalledTimes(1);
    expect(counter()).toBe('Slide 1 of 2');
    // Space on a player is the player's own
    fireEvent.keyDown(screen.getByTestId('deck-media-audio'), { key: ' ' });
    expect(counter()).toBe('Slide 1 of 2');
  });

  it('shows the media of the slide it leaves and of the next one as pictures: only the slide in front plays', async () => {
    const d = deckWithSound('auto');
    d.slides[1] = { ...d.slides[0]!, id: 'slide-b' };
    render(<Present deck={d} start={0} media={sound} onClose={() => undefined} />);
    await screen.findByTestId('deck-media-audio');
    fireEvent.keyDown(show(), { key: 'p' }); // the presenter view shows the next slide too
    await vi.waitFor(() => expect(screen.getAllByTestId('deck-media-audio')).toHaveLength(1));
  });
});
