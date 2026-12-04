// The presentation (ADR-0077): over the application window, in full screen where the host allows it
// (the same mechanism as the note slideshow, ADR-0048), with a presenter view on the same screen:
// the current slide, the next one, the notes, the time and the number. No second window (A-03).
// Transitions and animations are kept in the file but not run: slides change at once.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../shell/icons';
import { enterFullscreen, leaveFullscreen } from '../util/fullscreen';
import type { MediaCache } from './media';
import { px, type Deck } from './model';
import { SlideRender } from './SlideRender';
import { useFit } from './useFit';

const pad = (n: number): string => String(n).padStart(2, '0');
export const clock = (ms: number): string => {
  const s = Math.floor(ms / 1000);
  return `${pad(Math.floor(s / 60))}:${pad(s % 60)}`;
};

function Fitted({ deck, index, media }: { deck: Deck; index: number; media: MediaCache }) {
  const box = useRef<HTMLDivElement>(null);
  const scale = useFit(box, px(deck.slideW), px(deck.slideH));
  const slide = deck.slides[index];
  return (
    <div className="pp-fit" ref={box}>
      {slide && <SlideRender deck={deck} slide={slide} index={index} media={media} scale={scale} />}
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
  const [presenter, setPresenter] = useState(false);
  const [typed, setTyped] = useState('');
  const [elapsed, setElapsed] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const startedAt = useRef(0);
  const n = order.length;
  const at = Math.min(pos, Math.max(n - 1, 0));
  const index = order[at] ?? 0;
  const go = (p: number): void => setPos(Math.min(Math.max(p, 0), Math.max(n - 1, 0)));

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
    if ((e.key === ' ' || e.key === 'Enter') && e.target instanceof HTMLButtonElement) return;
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
        go(at + 1);
        break;
      case 'ArrowRight':
      case 'ArrowDown':
      case 'PageDown':
      case ' ':
        go(at + 1);
        break;
      case 'ArrowLeft':
      case 'ArrowUp':
      case 'PageUp':
      case 'Backspace':
        go(at - 1);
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
          onClick={() => go(at - 1)}
          disabled={at === 0}
          aria-label={t('office.deck.previous')}
          title={t('office.deck.previous')}
        >
          <Icon name="prev" />
        </button>
        <button
          type="button"
          onClick={() => go(at + 1)}
          disabled={at >= n - 1}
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
        <div className="pp-show-stage" onClick={() => go(at + 1)}>
          <Fitted deck={deck} index={index} media={media} />
        </div>
      )}
      {n > 0 && presenter && (
        <div className="pp-presenter">
          <div className="pp-presenter-current">
            <Fitted deck={deck} index={index} media={media} />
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
