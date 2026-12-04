// The column of slide thumbnails: pick, reorder by dragging or with Ctrl/Cmd+Shift+Up/Down, add after
// the current slide, duplicate and delete from the keyboard.
import { useRef, useState, type DragEvent, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import type { DeckActions } from './actions';
import type { MediaCache } from './media';
import { px } from './model';
import { SlideRender } from './SlideRender';
import type { DeckStore } from './store';

const THUMB_W = 168;

export function Thumbnails({
  ds,
  actions,
  media,
  readOnly,
  focusStage,
}: {
  ds: DeckStore;
  actions: DeckActions;
  media: MediaCache;
  readOnly: boolean;
  focusStage: () => void;
}) {
  const { t } = useTranslation();
  const deck = useStore(ds.store, (s) => s.deck);
  const slideId = useStore(ds.store, (s) => s.slideId);
  const [dragFrom, setDragFrom] = useState<number | null>(null);
  const [over, setOver] = useState<number | null>(null);
  const list = useRef<HTMLDivElement>(null);
  const at = deck.slides.findIndex((s) => s.id === slideId);
  const scale = THUMB_W / px(deck.slideW);

  const go = (i: number): void => {
    const s = deck.slides[Math.min(Math.max(i, 0), deck.slides.length - 1)];
    if (s) ds.setSlide(s.id);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    const mod = e.ctrlKey || e.metaKey;
    switch (e.key) {
      case 'ArrowUp':
      case 'ArrowDown': {
        const by = e.key === 'ArrowUp' ? -1 : 1;
        if (mod && e.shiftKey) {
          if (readOnly) return;
          actions.moveSlide(by);
        } else go(at + by);
        break;
      }
      case 'Home':
        go(0);
        break;
      case 'End':
        go(deck.slides.length - 1);
        break;
      case 'Delete':
      case 'Backspace':
        if (readOnly) return;
        actions.deleteSlide();
        break;
      case 'd':
      case 'D':
        if (!mod || readOnly) return;
        actions.duplicateSlide();
        break;
      case 'Enter':
        focusStage();
        break;
      default:
        return;
    }
    e.preventDefault();
  };

  const onDrop = (e: DragEvent, to: number): void => {
    e.preventDefault();
    const from = dragFrom;
    setDragFrom(null);
    setOver(null);
    if (from !== null && from !== to && !readOnly) actions.moveSlideTo(from, to);
  };

  return (
    <div
      ref={list}
      className="pp-thumbs"
      role="listbox"
      tabIndex={0}
      aria-label={t('office.deck.slides')}
      aria-activedescendant={at >= 0 ? `pp-thumb-${at}` : undefined}
      onKeyDown={onKeyDown}
    >
      {deck.slides.map((s, i) => (
        <div
          key={s.id}
          id={`pp-thumb-${i}`}
          role="option"
          aria-selected={s.id === slideId}
          aria-label={t('office.deck.slideLabel', { n: i + 1 })}
          data-testid="deck-thumb"
          className={`pp-thumb${s.id === slideId ? ' current' : ''}${over === i && dragFrom !== i ? ' drop' : ''}${s.hidden ? ' hidden-slide' : ''}`}
          draggable={!readOnly}
          onClick={() => ds.setSlide(s.id)}
          onDragStart={(e) => {
            setDragFrom(i);
            e.dataTransfer.effectAllowed = 'move';
            e.dataTransfer.setData('text/plain', String(i));
          }}
          onDragOver={(e) => {
            if (dragFrom === null) return;
            e.preventDefault();
            e.dataTransfer.dropEffect = 'move';
            setOver(i);
          }}
          onDragLeave={() => setOver((o) => (o === i ? null : o))}
          onDrop={(e) => onDrop(e, i)}
          onDragEnd={() => {
            setDragFrom(null);
            setOver(null);
          }}
        >
          <span className="pp-thumb-n">{i + 1}</span>
          <SlideRender deck={deck} slide={s} index={i} media={media} scale={scale} />
        </div>
      ))}
    </div>
  );
}
