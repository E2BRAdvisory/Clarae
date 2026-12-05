import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { initI18n } from '../i18n';
import type { MediaCache } from './media';
import { MediaPlayer } from './MediaPlayer';
import type { MediaInfo, Shape } from './model';

const play = vi.fn(() => Promise.resolve());
const pause = vi.fn();
let can: CanPlayTypeResult = 'maybe';

beforeEach(() => {
  initI18n('en');
  can = 'maybe';
  play.mockClear();
  pause.mockClear();
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(play);
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(pause);
  vi.spyOn(HTMLMediaElement.prototype, 'canPlayType').mockImplementation(() => can);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const clip = (over: Partial<MediaInfo> = {}): Shape => ({
  id: 7,
  kind: 'media',
  media: {
    kind: 'audio',
    rId: 'rId2',
    contentType: 'audio/wav',
    name: 'beep.wav',
    alt: 'A beep',
    playback: { start: 'click', loop: false, volume: 80000, muted: false },
    ...over,
  },
});

const cache = (file: Promise<string> = Promise.resolve('blob:beep')): MediaCache =>
  ({
    posterFor: () => undefined,
    fileFor: () => file,
  }) as unknown as MediaCache;

const audio = (): HTMLAudioElement => screen.getByTestId<HTMLAudioElement>('deck-media-audio');
const video = (): HTMLVideoElement => screen.getByTestId<HTMLVideoElement>('deck-media-video');

const mount = async (
  shape: Shape,
  props: { autoStart?: boolean; variant?: 'show' | 'trial'; media?: MediaCache } = {},
) => {
  const out = render(
    <MediaPlayer
      shape={shape}
      owner="slide1"
      media={props.media ?? cache()}
      variant={props.variant ?? 'show'}
      autoStart={props.autoStart ?? false}
    />,
  );
  await waitFor(() => expect(screen.getByTestId('deck-media').dataset.phase).not.toBe('loading'));
  return out;
};

describe('MediaPlayer', () => {
  it('plays a sound from the blob URL with the volume of the file, and a button to play and pause', async () => {
    await mount(clip());
    expect(audio().getAttribute('src')).toBe('blob:beep');
    expect(audio().volume).toBeCloseTo(0.8);
    expect(audio().muted).toBe(false);
    const button = screen.getByRole('button', { name: 'Play' });
    fireEvent.click(button);
    expect(play).toHaveBeenCalledTimes(1);
    act(() => void fireEvent.play(audio()));
    expect(screen.getByRole('button', { name: 'Pause' }).getAttribute('aria-pressed')).toBe('true');
    // the element says it is playing: the next press pauses (the element, not the model, knows)
    Object.defineProperty(audio(), 'paused', { value: false, configurable: true });
    fireEvent.click(screen.getByRole('button', { name: 'Pause' }));
    expect(pause).toHaveBeenCalled();
  });

  it('mutes and repeats as the file says', async () => {
    await mount(clip({ playback: { start: 'click', loop: true, volume: 100000, muted: true } }));
    expect(audio().muted).toBe(true);
    expect(audio().loop).toBe(true);
  });

  it('starts by itself only when asked to start automatically and the slide is in place', async () => {
    const auto = clip({ playback: { start: 'auto', volume: 100000 } });
    const { rerender } = await mount(auto, { autoStart: false });
    expect(play).not.toHaveBeenCalled();
    rerender(<MediaPlayer shape={auto} owner="slide1" media={cache()} variant="show" autoStart />);
    await waitFor(() => expect(play).toHaveBeenCalledTimes(1));
    cleanup();
    play.mockClear();
    await mount(clip(), { autoStart: true });
    expect(play).not.toHaveBeenCalled();
  });

  it('does not start a video by itself under prefers-reduced-motion, and still starts a sound', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('reduce'), media: q }));
    const auto = { start: 'auto', volume: 100000 };
    await mount(clip({ kind: 'video', contentType: 'video/mp4', playback: auto }), {
      autoStart: true,
    });
    expect(video().getAttribute('src')).toBe('blob:beep');
    expect(play).not.toHaveBeenCalled();
    cleanup();
    await mount(clip({ playback: auto }), { autoStart: true });
    await waitFor(() => expect(play).toHaveBeenCalledTimes(1));
  });

  it('stays in the trim of the file: starts at its beginning and stops at its end (or goes round when repeating)', async () => {
    await mount(
      clip({ trim: { startMs: 2000, endMs: 5000 }, playback: { start: 'click', loop: true } }),
    );
    const a = audio();
    // the native loop is for the whole file only
    expect(a.loop).toBe(false);
    fireEvent.loadedMetadata(a);
    expect(a.currentTime).toBe(2);
    a.currentTime = 5.1;
    fireEvent.timeUpdate(a);
    expect(a.currentTime).toBe(2);
    expect(play).toHaveBeenCalledTimes(1); // repeats
    cleanup();
    play.mockClear();
    await mount(
      clip({ trim: { startMs: 0, endMs: 3000 }, playback: { start: 'click', loop: false } }),
    );
    audio().currentTime = 3.2;
    fireEvent.timeUpdate(audio());
    expect(pause).toHaveBeenCalled();
    expect(audio().currentTime).toBe(0);
    expect(play).not.toHaveBeenCalled();
  });

  it('shows the poster and why when the system cannot play the format, and when the file cannot be read', async () => {
    can = '';
    await mount(clip({ kind: 'video', contentType: 'video/mp4' }));
    expect(screen.getByRole('status').textContent).toBe(
      'Format not playable: open it with the system app',
    );
    expect(screen.queryByTestId('deck-media-video')).toBeNull();
    expect(screen.getByRole('img', { name: 'A beep' })).toBeTruthy();
    cleanup();
    can = 'maybe';
    await mount(clip(), { media: cache(Promise.reject(new Error('not-found'))) });
    expect(screen.getByRole('status').textContent).toBe('The file of this media cannot be read');
  });

  it('turns to the same note when the element reports an error while playing', async () => {
    await mount(clip({ kind: 'video', contentType: 'video/mp4' }));
    fireEvent.error(video());
    expect(screen.getByRole('status').textContent).toMatch(/not playable/);
  });

  it('keeps a click for itself (it must not turn the page of the presentation) and pauses when it goes away', async () => {
    const outer = vi.fn();
    const { unmount } = render(
      <div onClick={outer}>
        <MediaPlayer shape={clip()} owner="s" media={cache()} variant="show" />
      </div>,
    );
    await waitFor(() => screen.getByTestId('deck-media-audio'));
    fireEvent.click(screen.getByTestId('deck-media'));
    expect(outer).not.toHaveBeenCalled();
    unmount();
    expect(pause).toHaveBeenCalled();
  });

  it('is played from the format pane with its own controls, never by itself', async () => {
    await mount(clip({ playback: { start: 'auto', loop: true, volume: 100000 } }), {
      variant: 'trial',
      autoStart: true,
    });
    expect(audio().hasAttribute('controls')).toBe(true);
    expect(audio().loop).toBe(false);
    expect(play).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Play' })).toBeNull();
  });
});
