// The presentation (ADR-0077): over the application window, in full screen where the host allows it
// (the same mechanism as the note slideshow, ADR-0048), with a presenter view on the same screen:
// the current slide, the next one, the notes, the time and the number. No second window (A-03).
// The slide's transition (fade, push, wipe, split, cover, uncover, zoom) and its effects (appear, fade,
// fly, zoom, wipe, in the order and with the triggers of the file) run as Web Animations, and a slide
// advances by itself after the time the file gives it (ADR-0080). prefers-reduced-motion replaces the
// transitions with a short dissolve and shows the effects at once; nothing here writes to the file.
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type Ref,
} from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../shell/icons';
import { enterFullscreen, leaveFullscreen } from '../util/fullscreen';
import type { MediaCache } from './media';
import {
  applyBuildState,
  planBuilds,
  playStep,
  playTransition,
  prefersReducedMotion,
  transitionPlan,
} from './anim';
import { px, xfrmOf, type Deck } from './model';
import { SlideRender, type LiveShow } from './SlideRender';
import { useFit } from './useFit';

const pad = (n: number): string => String(n).padStart(2, '0');
export const clock = (ms: number): string => {
  const s = Math.floor(ms / 1000);
  return `${pad(Math.floor(s / 60))}:${pad(s % 60)}`;
};

/** The slide in front plays its media: once its transition is over (or at once) the "auto" ones start. */
const LIVE_IN: LiveShow = { autoStart: true };
const LIVE_WAITING: LiveShow = { autoStart: false };

function Fitted({
  deck,
  index,
  media,
  elRef,
  live,
}: {
  deck: Deck;
  index: number;
  media: MediaCache;
  elRef?: Ref<HTMLDivElement>;
  /** Only the slide in front plays; the one leaving and the preview of the next are pictures. */
  live?: LiveShow;
}) {
  const box = useRef<HTMLDivElement>(null);
  const scale = useFit(box, px(deck.slideW), px(deck.slideH));
  const slide = deck.slides[index];
  return (
    <div className="pp-fit" ref={box}>
      <div className="pp-fit-slide" ref={elRef}>
        {slide && (
          <SlideRender
            deck={deck}
            slide={slide}
            index={index}
            media={media}
            scale={scale}
            {...(live ? { live } : {})}
          />
        )}
      </div>
    </div>
  );
}

/** The slides a presentation goes through: the hidden ones are skipped (they keep their numbers). */
export const shownSlides = (deck: Deck): number[] =>
  deck.slides.flatMap((s, i) => (s.hidden ? [] : [i]));

export function Present({
  deck,
  start,
  media,
  onClose,
}: {
  deck: Deck;
  /** Index in the deck of the first slide shown. */
  start: number;
  media: MediaCache;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const order = useMemo(() => shownSlides(deck), [deck]);
  const [pos, setPos] = useState(() => Math.max(order.indexOf(start), 0));
  /** The slide being left while a transition runs. */
  const [leaving, setLeaving] = useState<number | null>(null);
  const [presenter, setPresenter] = useState(false);
  const [typed, setTyped] = useState('');
  const [elapsed, setElapsed] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const startedAt = useRef(0);
  const layer = useRef<HTMLDivElement | null>(null);
  const leavingLayer = useRef<HTMLDivElement | null>(null);
  const running = useRef<{ cancel(): void } | null>(null);
  const step = useRef(0);
  /** Set when the slide is entered going back: it shows with all its effects done. */
  const atEnd = useRef(false);
  const n = order.length;
  const at = Math.min(pos, Math.max(n - 1, 0));
  const index = order[at] ?? 0;
  const slide = deck.slides[index];
  const plan = useMemo(() => planBuilds(slide?.info?.builds), [slide]);
  const reduced = prefersReducedMotion();
  const tplan = useMemo(
    () => (leaving !== null ? transitionPlan(slide?.info?.transition, reduced) : null),
    [leaving, slide, reduced],
  );
  const slideSize = useMemo(() => ({ w: px(deck.slideW), h: px(deck.slideH) }), [deck]);
  const frameOf = useCallback(
    (id: number) => {
      const s = slide?.shapes.find((x) => x.id === id);
      const f = s ? xfrmOf(s) : undefined;
      return f ? { x: px(f.x), y: px(f.y), cx: px(f.cx), cy: px(f.cy) } : undefined;
    },
    [slide],
  );

  const go = (p: number, end = false): void => {
    const to = Math.min(Math.max(p, 0), Math.max(n - 1, 0));
    if (to === at) return;
    running.current?.cancel();
    running.current = null;
    atEnd.current = end;
    // a transition is the new slide's; going back shows it at once
    const forward = to > at;
    const next = deck.slides[order[to] ?? 0];
    setLeaving(
      forward && next?.info?.transition && next.info.transition.type !== 'cut' ? index : null,
    );
    setPos(to);
  };

  /** Plays the effects of step k on the slide in front. */
  const play = (k: number): void => {
    const el = layer.current;
    const s = plan[k];
    if (!el || !s) return;
    const run = playStep(el, s, frameOf, slideSize, prefersReducedMotion());
    running.current = run;
    void run.finished.then(() => {
      if (running.current === run) running.current = null;
    });
  };

  /** The next effect, or the next slide when there are none left. */
  const advance = (): void => {
    if (running.current) {
      // a key or a click during an effect finishes it first
      running.current.cancel();
      running.current = null;
      if (layer.current) applyBuildState(layer.current, plan, step.current);
    }
    if (leaving !== null) return;
    if (step.current < plan.length - 1) {
      step.current++;
      play(step.current);
    } else go(at + 1);
  };

  const retreat = (): void => {
    running.current?.cancel();
    running.current = null;
    if (leaving === null && step.current > 0 && layer.current) {
      step.current--;
      applyBuildState(layer.current, plan, step.current);
    } else go(at - 1, true);
  };

  // The slide in front: its effects start from what the file hides, after the transition that brings it.
  useLayoutEffect(() => {
    const el = layer.current;
    if (!el) return;
    let cancelled = false;
    const finish = (): void => {
      if (cancelled) return;
      setLeaving(null);
    };
    if (atEnd.current) {
      step.current = plan.length - 1;
      applyBuildState(el, plan, step.current);
    } else {
      step.current = 0;
      applyBuildState(el, plan, -1);
    }
    let transition: { finished: Promise<void>; cancel(): void } | null = null;
    if (leaving !== null && tplan) {
      transition = playTransition(tplan, el, leavingLayer.current);
      void transition.finished.then(finish);
    } else if (leaving !== null) finish();
    if (leaving === null && !atEnd.current) play(0);
    return () => {
      cancelled = true;
      transition?.cancel();
    };
    // The step runs once per slide and transition; play and plan follow the slide.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [index, leaving]);

  // The slide's own timing: it advances by itself after the time the file gives it.
  const advanceAfter = leaving === null ? slide?.info?.transition?.advanceAfterMs : undefined;
  useEffect(() => {
    if (advanceAfter === undefined || at >= n - 1) return;
    const timer = setTimeout(() => go(at + 1), advanceAfter);
    return () => clearTimeout(timer);
    // go reads the current slide: the timer is made again for each slide.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [advanceAfter, at, n]);

  // Focus and full screen, and closing when the browser leaves full screen with its own Esc.
  useEffect(() => {
    const el = root.current;
    el?.focus();
    let entered = false;
    if (el)
      void enterFullscreen(el).then(() => {
        entered = document.fullscreenElement === el;
      });
    const onFullscreen = (): void => {
      if (entered && !document.fullscreenElement) onClose();
    };
    document.addEventListener('fullscreenchange', onFullscreen);
    return () => {
      document.removeEventListener('fullscreenchange', onFullscreen);
      void leaveFullscreen();
      running.current?.cancel();
    };
    // Runs once per presentation: onClose changes with every render of the view.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    startedAt.current = Date.now();
  }, []);

  useEffect(() => {
    if (!presenter) return;
    const tick = (): void => setElapsed(Date.now() - startedAt.current);
    tick();
    const timer = setInterval(tick, 1000);
    return () => clearInterval(timer);
  }, [presenter]);

  const onKey = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    // a button, a video or a sound has its own use of Space and Enter (press, play and pause)
    if (
      (e.key === ' ' || e.key === 'Enter') &&
      (e.target instanceof HTMLButtonElement || e.target instanceof HTMLMediaElement)
    )
      return;
    if (/^[0-9]$/.test(e.key)) {
      setTyped((s) => (s + e.key).slice(0, 4));
      e.preventDefault();
      return;
    }
    switch (e.key) {
      case 'Enter':
        if (typed) {
          // The number is the slide's number in the deck; a hidden slide is not on the way.
          const target = order.findIndex((i) => i + 1 >= Number(typed));
          go(target < 0 ? n - 1 : target);
          setTyped('');
          break;
        }
        advance();
        break;
      case 'ArrowRight':
      case 'ArrowDown':
      case 'PageDown':
      case ' ':
        advance();
        break;
      case 'ArrowLeft':
      case 'ArrowUp':
      case 'PageUp':
      case 'Backspace':
        retreat();
        break;
      case 'Home':
        go(0);
        break;
      case 'End':
        go(n - 1);
        break;
      case 'p':
      case 'P':
        setPresenter((v) => !v);
        break;
      case 'Escape':
        if (typed) setTyped('');
        else onClose();
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  const counter =
    n > 0 ? t('office.deck.counter', { current: index + 1, total: deck.slides.length }) : '';
  const notes = deck.slides[index]?.notes ?? [];
  const nextIndex = order[at + 1];
  const clickable = slide?.info?.transition?.advanceOnClick !== false;

  // The old slide under or over the new one while a transition runs.
  const layers = (
    <div className="pp-layers">
      {leaving !== null && (
        <div
          key={`out-${leaving}`}
          ref={leavingLayer}
          className="pp-layer"
          data-testid="deck-show-leaving"
          style={{ zIndex: tplan?.top === 'exit' ? 2 : 1 }}
        >
          <Fitted deck={deck} index={leaving} media={media} />
        </div>
      )}
      <div
        key={`in-${index}`}
        ref={layer}
        className="pp-layer"
        data-testid="deck-show-slide"
        style={{ zIndex: tplan?.top === 'exit' ? 1 : 2 }}
      >
        <Fitted
          deck={deck}
          index={index}
          media={media}
          live={leaving === null ? LIVE_IN : LIVE_WAITING}
        />
      </div>
    </div>
  );

  return (
    <div
      ref={root}
      className={`pp-show${presenter ? ' presenter' : ''}`}
      role="dialog"
      aria-modal="true"
      aria-label={t('office.deck.presentation')}
      tabIndex={-1}
      onKeyDown={onKey}
      data-testid="deck-show"
    >
      <div className="pp-show-bar">
        <button
          type="button"
          onClick={retreat}
          disabled={at === 0 && plan.length <= 1}
          aria-label={t('office.deck.previous')}
          title={t('office.deck.previous')}
        >
          <Icon name="prev" />
        </button>
        <button
          type="button"
          onClick={advance}
          disabled={at >= n - 1 && plan.length <= 1}
          aria-label={t('office.deck.next')}
          title={t('office.deck.next')}
        >
          <Icon name="chevronRight" />
        </button>
        <button
          type="button"
          aria-pressed={presenter}
          onClick={() => setPresenter((v) => !v)}
          aria-label={t('office.deck.presenterView')}
          title={t('office.deck.presenterView')}
        >
          <Icon name="grid" />
        </button>
        <button
          type="button"
          onClick={onClose}
          aria-label={t('office.deck.exit')}
          title={t('office.deck.exit')}
        >
          <Icon name="close" size={16} />
        </button>
      </div>
      <span className="sr-only" role="status" aria-live="polite">
        {counter}
      </span>
      {typed && <div className="pp-show-typed">{typed}</div>}
      {n === 0 && <div className="pp-show-empty">{t('office.deck.noSlides')}</div>}
      {n > 0 && !presenter && (
        <div className="pp-show-stage" onClick={() => clickable && advance()}>
          {layers}
        </div>
      )}
      {n > 0 && presenter && (
        <div className="pp-presenter">
          <div className="pp-presenter-current" onClick={() => clickable && advance()}>
            {layers}
          </div>
          <div className="pp-presenter-side">
            <div className="pp-presenter-next" aria-label={t('office.deck.next')}>
              {nextIndex !== undefined ? (
                <Fitted deck={deck} index={nextIndex} media={media} />
              ) : (
                <div className="muted pad">{t('office.deck.lastSlide')}</div>
              )}
            </div>
            <div className="pp-presenter-meta">
              <span>{counter}</span>
              <span aria-label={t('office.deck.elapsed')}>{clock(elapsed)}</span>
            </div>
            <div className="pp-presenter-notes" aria-label={t('office.deck.notes')}>
              {notes.length > 0 ? (
                notes.map((l, i) => <p key={i}>{l || <>&nbsp;</>}</p>)
              ) : (
                <span className="muted">{t('office.deck.noNotes')}</span>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
