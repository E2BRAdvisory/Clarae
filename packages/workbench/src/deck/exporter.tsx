// Export of the slide deck in front as PDF (ADR-0077): one page per slide, drawn by the same SlideRender
// as the stage and the presentation, in the size of the slide, with the live model (edits not yet saved
// are in the PDF). Hidden slides are left out, as in the presentation; the notes are not printed.
import { createElement } from 'react';
import { flushSync } from 'react-dom';
import { createRoot } from 'react-dom/client';
import { printCss } from '../export/css';
import { printDocument } from '../export/print';
import type { OfficeExporter } from '../office/exporters';
import type { MediaCache } from './media';
import { px, type Deck } from './model';
import { shownSlides } from './Present';
import { SlideRender, loadChartNode } from './SlideRender';

/** The longest the export waits for the pictures of the slides. */
const MEDIA_WAIT_MS = 10_000;

/** The stylesheet of the pages: the slide's own size, no margins, colours kept, one slide per page. */
export function deckPrintCss(deck: Deck): string {
  const w = px(deck.slideW);
  const h = px(deck.slideH);
  return `${printCss()}
@media print {
  @page { size: ${w}px ${h}px; margin: 0; }
  #clarae-print * { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .deck-print { margin: 0; padding: 0; }
  .deck-print .deck-print-page { width: ${w}px; height: ${h}px; overflow: hidden; break-after: page; break-inside: avoid; }
  .deck-print .deck-print-page:last-child { break-after: auto; }
  .deck-print .pp-slide { box-shadow: none; }
}`;
}

async function printDeck(deck: Deck, media: MediaCache): Promise<void> {
  const box = document.createElement('div');
  const root = createRoot(box);
  const slides = shownSlides(deck);
  // a chart is drawn by a chunk loaded on demand: it is there before the pages are laid out
  const charts = slides.some((i) => deck.slides[i]!.shapes.some((s) => s.kind === 'chart'));
  if (charts) await loadChartNode();
  flushSync(() =>
    root.render(
      createElement(
        'div',
        null,
        slides.map((i) =>
          createElement(
            'div',
            { className: 'deck-print-page', key: deck.slides[i]!.id },
            createElement(SlideRender, { deck, slide: deck.slides[i]!, index: i, media, scale: 1 }),
          ),
        ),
      ),
    ),
  );
  if (charts) await new Promise<void>((resolve) => setTimeout(resolve, 100));
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    await Promise.race([
      media.whenIdle(),
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, MEDIA_WAIT_MS);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
  await printDocument(box, {
    css: deckPrintCss(deck),
    className: 'deck-print',
    cleanup: () => root.unmount(),
  });
}

export function deckExporter(o: {
  path: string;
  /** The live model and the pictures, or null while the deck is loading. */
  live: () => { deck: Deck; media: MediaCache } | null;
}): OfficeExporter {
  return {
    kind: 'deck',
    path: o.path,
    actions: ['pdf'],
    async run() {
      const live = o.live();
      if (live) await printDeck(live.deck, live.media);
    },
  };
}
