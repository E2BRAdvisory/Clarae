// Export of the document in front: PDF (the live ProseMirror document in the print layer) and Markdown
// (markdown.ts). Both read the editor's current state, so edits not yet saved to the file are in the
// output.
import { DOMSerializer, type Node as PMNode } from '@milkdown/kit/prose/model';
import { printCss } from '../export/css';
import { printDocument } from '../export/print';
import { saveTextExport, type OfficeExporter } from '../office/exporters';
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

export function docExporter(o: {
  vaultId: string;
  path: string;
  doc: () => PMNode | null;
  images: () => ImageStore | null;
}): OfficeExporter {
  return {
    kind: 'textdoc',
    path: o.path,
    actions: ['pdf', 'md'],
    async run(action) {
      const doc = o.doc();
      if (!doc) return;
      if (action === 'md') {
        await saveTextExport(o.vaultId, o.path, 'text/markdown', docToMarkdown(doc));
      } else if (action === 'pdf') {
        await printDocument(await docToPrintNode(doc, o.images()), {
          css: `${printCss()}\n${DOC_PRINT_CSS}`,
        });
      }
    },
  };
}
