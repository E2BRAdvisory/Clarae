// The player of a video or a sound of a slide (ADR-0086): an <audio> or <video> element over the blob: URL of the
// file, started by the file's own options. In the presentation a media starts as the slide comes in (auto) or on
// a click on it, repeats when the file says so, plays at the file's volume and stays within its trim; the video
// does not start by itself under prefers-reduced-motion. In the format pane (variant "trial") it only plays when
// asked. The bytes are the engine's (ReadMedia, once, in the cache); the decoding is the WebView's or the
// browser's: a format it cannot play shows the poster with the reason.
import { useEffect, useRef, useState, type SyntheticEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../shell/icons';
import { prefersReducedMotion } from './anim';
import type { MediaCache } from './media';
import { elementVolume, trimWindow } from './mediaOps';
import type { Shape } from './model';

type Phase = 'loading' | 'ready' | 'unplayable' | 'unavailable';

export function MediaPlayer({
  shape,
  owner,
  media,
  variant,
  autoStart = false,
}: {
  shape: Shape;
  /** The slide (or layout, or master part) the shape belongs to: where the core reads its file. */
  owner: string;
  media: MediaCache;
  /** "show": the presentation (the file's options); "trial": played from the format pane, on request. */
  variant: 'show' | 'trial';
  /** The slide is in place (its transition is over): an "auto" media may start. */
  autoStart?: boolean;
}) {
  const { t } = useTranslation();
  const info = shape.media;
  const el = useRef<HTMLMediaElement | null>(null);
  /** The element last mounted: React clears `el` before the cleanup of an effect runs, and a detached player plays on. */
  const last = useRef<HTMLMediaElement | null>(null);
  const [url, setUrl] = useState<string | null>(null);
  const [phase, setPhase] = useState<Phase>('loading');
  const [playing, setPlaying] = useState(false);
  const kind = info?.kind === 'audio' ? 'audio' : 'video';
  const poster = info ? media.posterFor(owner, shape) : undefined;
  const label = info?.alt || info?.name || t(`office.deck.media.${kind}`);
  const options = info?.playback;
  const start = options?.start === 'auto';
  const trial = variant === 'trial';
  const { start: from, end } = info ? trimWindow(info) : { start: 0, end: 0 };

  // the file: read once through the core; the element is not given a URL it cannot play
  useEffect(() => {
    if (!info) return;
    let live = true;
    media.fileFor(owner, shape).then(
      (u) => {
        if (!live) return;
        const probe = document.createElement(kind);
        const can = info.contentType ? probe.canPlayType(info.contentType) : 'maybe';
        if (can === '') setPhase('unplayable');
        else {
          setUrl(u);
          setPhase('ready');
        }
      },
      () => live && setPhase('unavailable'),
    );
    return () => {
      live = false;
    };
    // the file of a shape does not change under its id: the bytes are asked once per relationship
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [media, owner, shape.id, info?.rId, info?.new, kind]);

  // its options, as the element takes them
  useEffect(() => {
    const m = el.current;
    if (!m || !options) return;
    m.volume = elementVolume(options);
    m.muted = !!options.muted;
    // the native loop plays the whole file again; a trimmed one is looped by hand (below)
    m.loop = !trial && !!options.loop && from === 0 && end === 0;
  }, [options, url, trial, from, end]);

  // the start when the slide is in place: not a video under prefers-reduced-motion (it waits for the user)
  useEffect(() => {
    const m = el.current;
    if (trial || !autoStart || !start || !m || phase !== 'ready') return;
    if (kind === 'video' && prefersReducedMotion()) return;
    void m.play().catch(() => undefined);
  }, [autoStart, start, phase, trial, kind, url]);

  // it leaves with the slide: no sound is left behind
  useEffect(
    () => () => {
      last.current?.pause();
    },
    [],
  );

  const onLoaded = (e: SyntheticEvent<HTMLMediaElement>): void => {
    if (from > 0) e.currentTarget.currentTime = from;
  };
  const onTime = (e: SyntheticEvent<HTMLMediaElement>): void => {
    const m = e.currentTarget;
    if (end > 0 && m.currentTime >= end) {
      m.currentTime = from;
      if (!trial && options?.loop) void m.play().catch(() => undefined);
      else m.pause();
    }
  };
  const onEnded = (e: SyntheticEvent<HTMLMediaElement>): void => {
    const m = e.currentTarget;
    m.currentTime = from;
    if (!trial && options?.loop) void m.play().catch(() => undefined);
  };
  const toggle = (): void => {
    const m = el.current;
    if (!m) return;
    if (m.paused) void m.play().catch(() => setPhase('unplayable'));
    else m.pause();
  };

  if (!info) return null;
  const common = {
    ref: (m: HTMLMediaElement | null) => {
      el.current = m;
      if (m) last.current = m;
    },
    src: url ?? undefined,
    preload: 'auto' as const,
    onLoadedMetadata: onLoaded,
    onTimeUpdate: onTime,
    onEnded,
    onPlay: () => setPlaying(true),
    onPause: () => setPlaying(false),
    onError: () => setPhase('unplayable'),
    'aria-label': label,
  };
  const note =
    phase === 'unplayable'
      ? t('office.deck.media.unplayable')
      : phase === 'unavailable'
        ? t('office.deck.media.unavailable')
        : '';

  return (
    <div
      className={`pp-mp pp-mp-${kind} pp-mp-${variant}`}
      data-testid="deck-media"
      data-phase={phase}
      // a click on a media is for the media: it must not turn the page of the presentation
      onClick={(e) => e.stopPropagation()}
    >
      {(phase !== 'ready' || kind === 'audio') && (
        <div className="pp-mp-face" role="img" aria-label={label}>
          {poster ? <img src={poster} alt="" draggable={false} /> : <Icon name="media" size={28} />}
        </div>
      )}
      {note && (
        <p className="pp-mp-note" role="status">
          {note}
        </p>
      )}
      {phase === 'ready' && kind === 'video' && (
        <video
          {...common}
          className="pp-mp-el"
          poster={poster}
          controls
          playsInline
          data-testid="deck-media-video"
        />
      )}
      {phase === 'ready' && kind === 'audio' && (
        <>
          <audio
            {...common}
            data-testid="deck-media-audio"
            {...(trial ? { controls: true, className: 'pp-mp-el pp-mp-bar' } : {})}
          />
          {!trial && (
            <button
              type="button"
              className="pp-mp-play"
              aria-pressed={playing}
              aria-label={playing ? t('office.deck.media.pause') : t('office.deck.media.play')}
              title={playing ? t('office.deck.media.pause') : t('office.deck.media.play')}
              onClick={toggle}
            >
              <Icon name={playing ? 'pause' : 'play'} size={20} />
            </button>
          )}
        </>
      )}
    </div>
  );
}
