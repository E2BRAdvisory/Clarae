// Export of the document in front: PDF (the live ProseMirror document in the print layer) and Markdown
// (markdown.ts). Both read the editor's current state, so edits not yet saved to the file are in the
// output.
import { DOMSerializer, type Node as PMNode } from '@milkdown/kit/prose/model';
import i18next from 'i18next';
import { api } from '../app/api';
import { displayName } from '../embeds/media';
import { printCss } from '../export/css';
import { buildHtmlDocument } from '../export/html';
import { printDocument } from '../export/print';
import { saveTextExport, type OfficeExporter } from '../office/exporters';
import { buildPages, pagesPrintCss, resolveImages, type PagesContext } from './layout/pages';
import { dialog } from '../ui/dialogs';
import { sanitizeHtml } from '../util/sanitize';
import { docToMarkdown } from './markdown';
import { schema } from './schema';
import type { ImageStore } from './session';

/** What the paper layout adds to the export stylesheet: alignment, page breaks, tracked deletions. */
const DOC_PRINT_CSS = `@media print {
  .export-doc .td-align-center { text-align: center; }
  .export-doc .td-align-right { text-align: right; }
  .export-doc .td-align-justify { text-align: justify; }
  .export-doc .td-list-lower-alpha { list-style-type: lower-alpha; }
  .export-doc .td-list-upper-alpha { list-style-type: upper-alpha; }
  .export-doc .td-list-lower-roman { list-style-type: lower-roman; }
  .export-doc .td-list-upper-roman { list-style-type: upper-roman; }
  .export-doc .td-pagebreak { display: block; break-after: page; }
  .export-doc .td-del, .export-doc .td-opaque, .export-doc .td-opaque-block { display: none; }
  .export-doc .td-tab { white-space: pre; }
  .export-doc .td-pg .td-pagebreak { display: none; }
}`;

/**
 * The document as DOM for the print layer. It is built with the schema's own serializer (DOM calls, no
 * markup parsed, so the looks that come from the file stay on elements through the CSSOM), and the
 * pictures get the blob: URL the editor shows.
 */
export async function docToPrintNode(doc: PMNode, images: ImageStore | null): Promise<Node> {
  const frag = DOMSerializer.fromSchema(schema).serializeFragment(doc.content);
  const box = document.createElement('div');
  box.append(frag);
  if (images) {
    await Promise.all(
      [...box.querySelectorAll<HTMLImageElement>('img[data-pm]')].map(async (img) => {
        try {
          const rId = (JSON.parse(img.getAttribute('data-pm') ?? '{}') as { rId?: unknown }).rId;
          if (typeof rId === 'string') img.src = await images.get(rId);
        } catch {
          // a picture that cannot be read stays as its alternative text
        }
      }),
    );
  }
  return box;
}

/** Size of the legacy <font size> (1 to 7) nearest to a size in points. */
const fontSizeOf = (pt: number): string => {
  const steps = [8, 10, 12, 14, 18, 24, 36];
  let best = 3;
  steps.forEach((s, i) => {
    if (pt >= s) best = i + 1;
  });
  return String(best);
};

const px = (v: string): string => (v.endsWith('px') ? String(Math.round(parseFloat(v))) : '');

/**
 * The document as the body of a standalone HTML page. The generated HTML has no `style` attribute (CSP,
 * ADR-0010 and the rules of the notes' export): the looks that come from the file go to the attributes of
 * plain HTML (<font color face size>, align, width) and the rest (spacing, borders, shading) is left out.
 * Pictures are embedded as data: URLs, and the whole is sanitized like every HTML of the workbench.
 */
export async function docToHtmlBody(
  doc: PMNode,
  images: Pick<ImageStore, 'dataUri'> | null,
): Promise<string> {
  const box = document.createElement('div');
  box.append(DOMSerializer.fromSchema(schema).serializeFragment(doc.content));
  for (const el of [
    ...box.querySelectorAll<HTMLElement>('span.td-color, span.td-font, span.td-size'),
  ]) {
    const font = document.createElement('font');
    if (el.classList.contains('td-color') && el.style.color)
      font.setAttribute('color', rgbToHex(el.style.color));
    if (el.classList.contains('td-font') && el.style.fontFamily)
      font.setAttribute('face', el.style.fontFamily.replace(/["']/g, ''));
    if (el.classList.contains('td-size') && el.style.fontSize)
      font.setAttribute('size', fontSizeOf(parseFloat(el.style.fontSize)));
    font.append(...el.childNodes);
    el.replaceWith(font);
  }
  for (const el of [...box.querySelectorAll('.td-opaque, .td-opaque-block')]) el.remove();
  for (const el of [...box.querySelectorAll('.td-pagebreak')])
    el.replaceWith(document.createElement('hr'));
  for (const el of [...box.querySelectorAll('.td-field')])
    el.replaceWith(document.createTextNode(el.textContent ?? ''));
  for (const el of [...box.querySelectorAll<HTMLElement>('[class*="td-align-"]')]) {
    const m = /td-align-(left|center|right|justify)/.exec(el.className);
    if (m) el.setAttribute('align', m[1]!);
  }
  for (const el of [...box.querySelectorAll<HTMLElement>('img, td')]) {
    const w = px(el.style.width);
    const h = px(el.style.height);
    if (w) el.setAttribute('width', w);
    if (h && el.tagName === 'IMG') el.setAttribute('height', h);
  }
  if (images) {
    await Promise.all(
      [...box.querySelectorAll<HTMLImageElement>('img[data-pm]')].map(async (img) => {
        try {
          const rId = (JSON.parse(img.getAttribute('data-pm') ?? '{}') as { rId?: unknown }).rId;
          if (typeof rId === 'string') img.src = await images.dataUri(rId);
        } catch {
          // a picture that cannot be read stays as its alternative text
        }
      }),
    );
  }
  // the editor's own bookkeeping does not belong in a page
  for (const el of box.querySelectorAll<HTMLElement>('*')) {
    el.removeAttribute('data-pm');
    el.removeAttribute('data-style');
    el.removeAttribute('contenteditable');
    el.removeAttribute('class');
    el.removeAttribute('title');
    if (el.tagName !== 'A') el.removeAttribute('rel');
  }
  return sanitizeHtml(box.innerHTML);
}

function rgbToHex(css: string): string {
  const m = /^rgb\((\d+),\s*(\d+),\s*(\d+)\)$/.exec(css);
  if (!m) return css.startsWith('#') ? css : '';
  return '#' + [m[1], m[2], m[3]].map((n) => Number(n).toString(16).padStart(2, '0')).join('');
}

/**
 * The document as pages of the size of the paper, from the layout (ADR-0083): what the PDF prints. Every page is an element
 * of fixed size with a page break after it, the paper size is named per section in the stylesheet, and the pictures are read
 * through the session before the print dialog opens.
 */
export async function docToPagesNode(
  ctx: PagesContext,
  images: ImageStore | null,
): Promise<{ node: HTMLElement; css: string }> {
  const node = buildPages(ctx, 'td-print-pages');
  if (images) await resolveImages(node, images, () => true);
  return { node, css: pagesPrintCss(ctx.map) };
}

export function docExporter(o: {
  vaultId: string;
  path: string;
  doc: () => PMNode | null;
  images: () => ImageStore | null;
  /** The pages of the true layout, or null when it cannot be made (the print then uses the estimate). */
  pages?: () => Promise<PagesContext | null>;
}): OfficeExporter {
  return {
    kind: 'textdoc',
    path: o.path,
    actions: ['pdf', 'md', 'html'],
    async run(action) {
      const doc = o.doc();
      if (!doc) return;
      if (action === 'md') {
        await saveTextExport(o.vaultId, o.path, 'text/markdown', docToMarkdown(doc));
      } else if (action === 'html') {
        const body = await docToHtmlBody(doc, o.images());
        const html = buildHtmlDocument({
          title: displayName(o.path),
          lang: i18next.language || 'en',
          body,
        });
        const res = await api.exporter.saveHtml(o.vaultId, displayName(o.path), html);
        if (res.cancelled) return;
        await dialog.alert(
          i18next.t('office.export.title'),
          i18next.t('office.export.done', { path: res.path }),
        );
      } else if (action === 'pdf') {
        const ctx = (await o.pages?.()) ?? null;
        if (ctx) {
          const { node, css } = await docToPagesNode(ctx, o.images());
          await printDocument(node, {
            css: `${printCss()}\n${DOC_PRINT_CSS}\n${css}`,
            className: 'export-doc td-print-doc',
          });
          return;
        }
        await printDocument(await docToPrintNode(doc, o.images()), {
          css: `${printCss()}\n${DOC_PRINT_CSS}`,
        });
      }
    },
  };
}
