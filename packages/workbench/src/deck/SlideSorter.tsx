// The sequence view (ADR-0080): the slides of the deck as a grid of thumbnails. Click picks one, Ctrl or
// Cmd adds, Shift picks a range; a double click or Enter opens the slide on the stage; dragging moves
// the picked slides as a block; Delete removes them, and Ctrl/Cmd+C, X and V copy, cut and paste them. Hidden
// slides are marked (they are skipped by the presentation).
import { useRef, useState, type DragEvent, type KeyboardEvent, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import type { DeckActions } from './actions';
import type { MediaCache } from './media';
import { px } from './model';
import { SlideRender } from './SlideRender';
import type { DeckStore } from './store';

const CARD_W = 220;

export function SlideSorter({
  ds,
  actions,
  media,
  readOnly,
}: {
  ds: DeckStore;
  actions: DeckActions;
  media: MediaCache;
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const picked = useStore(ds.store, (s) => s.slideSel);
  const [over, setOver] = useState<string | null>(null);
  const [dragging, setDragging] = useState<string[]>([]);
  const anchor = useRef(slideId);
  const scale = CARD_W / px(deck.slideW);
  const at = deck.slides.findIndex((s) => s.id === slideId);

  const pick = (id: string, e: { shiftKey: boolean; ctrlKey: boolean; metaKey: boolean }): void => {
    if (e.shiftKey) {
      const a = deck.slides.findIndex((s) => s.id === anchor.current);
      const b = deck.slides.findIndex((s) => s.id === id);
      const [lo, hi] = [Math.min(a, b), Math.max(a, b)];
      ds.selectSlides([
        id,
        ...deck.slides
          .slice(lo, hi + 1)
          .map((s) => s.id)
          .filter((x) => x !== id),
      ]);
    } else if (e.ctrlKey || e.metaKey) {
      const next = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id];
      if (next.length > 0)
        ds.selectSlides(next.includes(id) ? [id, ...next.filter((x) => x !== id)] : next);
    } else {
      anchor.current = id;
      ds.setSlide(id);
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    const mod = e.ctrlKey || e.metaKey;
    const go = (i: number): void => {
      const s = deck.slides[Math.min(Math.max(i, 0), deck.slides.length - 1)];
      if (!s) return;
      if (e.shiftKey) pick(s.id, e);
      else {
        anchor.current = s.id;
        ds.setSlide(s.id);
      }
    };
    switch (e.key) {
      case 'ArrowRight':
      case 'ArrowDown':
        go(at + 1);
        break;
      case 'ArrowLeft':
      case 'ArrowUp':
        go(at - 1);
        break;
      case 'Home':
        go(0);
        break;
      case 'End':
        go(deck.slides.length - 1);
        break;
      case 'Enter':
        ds.setView('normal');
        break;
      case 'Delete':
      case 'Backspace':
        if (readOnly) return;
        actions.deleteSlide();
        break;
      case 'a':
      case 'A':
        if (!mod) return;
        ds.selectSlides([slideId, ...deck.slides.map((s) => s.id).filter((x) => x !== slideId)]);
        break;
      case 'c':
      case 'C':
        if (!mod) return;
        actions.copySlides(false);
        break;
      case 'x':
      case 'X':
        if (!mod || readOnly) return;
        actions.copySlides(true);
        break;
      case 'v':
      case 'V':
        if (!mod || readOnly) return;
        void actions.pasteSlides();
        break;
      case 'd':
      case 'D':
        if (!mod || readOnly) return;
        actions.duplicateSlide();
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  const onDrop = (e: DragEvent, before: string | null): void => {
    e.preventDefault();
    const ids = dragging;
    setDragging([]);
    setOver(null);
    if (ids.length > 0 && !readOnly) actions.moveSlidesBefore(ids, before);
  };

  return (
    <div
      className="pp-sorter"
      role="listbox"
      aria-multiselectable="true"
      aria-label={t('office.deck.sorter')}
      tabIndex={0}
      data-testid="deck-sorter"
      aria-activedescendant={at >= 0 ? `pp-sort-${at}` : undefined}
      onKeyDown={onKeyDown}
    >
      {deck.slides.map((s, i) => (
        <div
          key={s.id}
          id={`pp-sort-${i}`}
          role="option"
          aria-selected={picked.includes(s.id)}
          aria-label={
            t('office.deck.slideLabel', { n: i + 1 }) +
            (s.hidden ? ', ' + t('office.deck.hiddenSlide') : '')
          }
          data-testid="deck-sorter-item"
          className={`pp-sorter-item${picked.includes(s.id) ? ' current' : ''}${s.id === slideId ? ' active' : ''}${s.hidden ? ' hidden-slide' : ''}${over === s.id && !dragging.includes(s.id) ? ' drop' : ''}`}
          draggable={!readOnly}
          onClick={(e: MouseEvent) => pick(s.id, e)}
          onDoubleClick={() => {
            ds.setSlide(s.id);
            ds.setView('normal');
          }}
          onDragStart={(e) => {
            const ids = picked.includes(s.id) ? picked : [s.id];
            setDragging(deck.slides.filter((x) => ids.includes(x.id)).map((x) => x.id));
            e.dataTransfer.effectAllowed = 'move';
            e.dataTransfer.setData('text/plain', ids.join(','));
          }}
          onDragOver={(e) => {
            if (dragging.length === 0) return;
            e.preventDefault();
            e.dataTransfer.dropEffect = 'move';
            setOver(s.id);
          }}
          onDragLeave={() => setOver((o) => (o === s.id ? null : o))}
          onDrop={(e) => onDrop(e, s.id)}
          onDragEnd={() => {
            setDragging([]);
            setOver(null);
          }}
        >
          <span className="pp-thumb-n">{i + 1}</span>
          {s.hidden && (
            <span className="pp-hidden-mark" title={t('office.deck.hiddenSlide')}>
              {t('office.deck.hiddenShort')}
            </span>
          )}
          <SlideRender deck={deck} slide={s} index={i} media={media} scale={scale} />
        </div>
      ))}
      <div
        className={`pp-sorter-end${over === '__end' ? ' drop' : ''}`}
        aria-hidden="true"
        onDragOver={(e) => {
          if (dragging.length === 0) return;
          e.preventDefault();
          setOver('__end');
        }}
        onDragLeave={() => setOver((o) => (o === '__end' ? null : o))}
        onDrop={(e) => onDrop(e, null)}
      />
    </div>
  );
}
