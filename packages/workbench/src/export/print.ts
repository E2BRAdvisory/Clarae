// The print layer shared by every "export to PDF" (notes, Marp decks, sheets, documents, slide decks,
// technical drawings). The document goes into #clarae-print, a stylesheet shows only that layer when the
// page is printed and hides it on screen, the system print dialog opens ("Save as PDF" there makes the
// PDF) and the layer is removed afterwards.
import { api } from '../app/api';
import { printCss } from './css';

export const PRINT_ID = 'clarae-print';
export const PRINT_STYLE_ID = 'clarae-print-style';

/** What to run once the layer is removed (for example the unmount of a React root inside it). */
let onEnd: (() => void) | null = null;

/** Removes the print layer (the application is back to normal). */
export function endPrint(): void {
  document.getElementById(PRINT_ID)?.remove();
  document.getElementById(PRINT_STYLE_ID)?.remove();
  document.body.classList.remove('printing');
  const f = onEnd;
  onEnd = null;
  f?.();
}

export interface PrintOptions {
  /** Replaces the paper stylesheet (a presentation brings its theme and one slide per page). */
  css?: string;
  className?: string;
  /** Runs when the layer goes away. */
  cleanup?: () => void;
}

/**
 * Builds the print layer: the document in a light, paper-oriented layout. `content` is HTML already
 * sanitized by its producer (renderExportBody, renderDeck) or DOM built by the application (a node:
 * no markup is parsed, so styles set through the CSSOM survive the CSP).
 */
export function beginPrint(content: string | Node, opts: PrintOptions = {}): void {
  endPrint();
  onEnd = opts.cleanup ?? null;
  const style = document.createElement('style');
  style.id = PRINT_STYLE_ID;
  style.textContent = opts.css ?? printCss();
  const layer = document.createElement('div');
  layer.id = PRINT_ID;
  const doc = document.createElement('article');
  doc.className = opts.className ?? 'export-doc';
  if (typeof content === 'string') doc.innerHTML = content;
  else doc.append(content);
  layer.append(doc);
  document.head.append(style);
  document.body.append(layer);
  document.body.classList.add('printing');
}

/**
 * Prints `content`: builds the layer, waits for its images, opens the print dialog (the web view's own
 * print where there is no native binding) and removes the layer when the dialog is done. A failure
 * removes the layer and is rethrown.
 */
export async function printDocument(
  content: string | Node,
  opts: PrintOptions = {},
): Promise<void> {
  try {
    beginPrint(content, opts);
    const imgs = [...document.querySelectorAll<HTMLImageElement>(`#${PRINT_ID} img`)];
    await Promise.all(imgs.map((i) => (i.decode?.() ?? Promise.resolve()).catch(() => undefined)));
    window.addEventListener('afterprint', endPrint, { once: true });
    try {
      await api.exporter.print();
    } catch {
      window.print();
    }
  } catch (e) {
    endPrint();
    throw e;
  }
}
