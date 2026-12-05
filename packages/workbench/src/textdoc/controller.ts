// What the document commands (textdoc:bold, textdoc:styles-pane...) act on: each part of the editor
// registers the actions it can run while it is mounted, and a command reaches the registrations of the
// file that is the active tab of the active pane, so a document in a background tab is never touched
// (the same idea as office/controller.ts and sheet/controller.ts). Two registrations may share a path
// (the editor and the tab that holds it): the first one, last registered first, that can run an
// action runs it.
import { useAppStore } from '../state/store';
import { activeTab } from '../workspace/layout';

export const TEXTDOC_ACTIONS = [
  // character
  'bold',
  'italic',
  'underline',
  'strike',
  'superscript',
  'subscript',
  'size-up',
  'size-down',
  'highlight',
  'clear-format',
  // paragraph
  'align-left',
  'align-center',
  'align-right',
  'align-justify',
  'line-single',
  'line-1-5',
  'line-double',
  'paragraph',
  'keep-next',
  'keep-lines',
  'page-break-before',
  // styles
  'styles-pane',
  'style-create',
  'style-update',
  'style-edit',
  // header and footer
  'header-edit',
  'footer-edit',
  'insert-page-number',
  'insert-page-count',
  'first-page-different',
  'odd-even-different',
  // tables
  'table-merge',
  'table-split',
  'table-header-row',
  // pictures
  'image-alt',
  // structure
  'outline-pane',
  'toc-insert',
  'fields-update',
  // review: comments, tracked changes, notes (wave 2)
  'comment-new',
  'comments-pane',
  'author-name',
  'track-changes',
  'review-pane',
  'review-accept',
  'review-reject',
  'review-accept-all',
  'review-reject-all',
  'review-next',
  'review-prev',
  'review-markup',
  'footnote-insert',
  'endnote-insert',
  // pages and sections (ADR-0083)
  'page-setup',
  'section-break-next',
  'section-break-continuous',
  'section-break-even',
  'section-break-odd',
  'print-preview',
  // columns from the keyboard
  'table-col-wider',
  'table-col-narrower',
  // read-only files
  'editable-copy',
] as const;

export type TextDocAction = (typeof TEXTDOC_ACTIONS)[number];

export interface TextDocController {
  /** The vault path of the file this view shows. */
  path: string;
  /** Whether `a` applies right now (the document can be changed, there is a selection to act on...). */
  can(a: TextDocAction): boolean;
  run(a: TextDocAction): void;
}

const views: TextDocController[] = [];
const listeners = new Set<() => void>();
let version = 0;
const changed = (): void => {
  version++;
  listeners.forEach((l) => l());
};

/** Makes `c` available to the commands; returns the way to take it away. */
export function registerTextDoc(c: TextDocController): () => void {
  views.push(c);
  changed();
  return () => {
    const i = views.indexOf(c);
    if (i >= 0) views.splice(i, 1);
    changed();
  };
}

export const subscribeTextDoc = (l: () => void): (() => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};
export const textDocVersion = (): number => version;

/** The registration of the active tab that can run `a`, or null. */
export function activeTextDoc(a: TextDocAction): TextDocController | null {
  const path = activeTab(useAppStore.getState().layout)?.path;
  if (path === undefined) return null;
  for (let i = views.length - 1; i >= 0; i--) {
    const v = views[i]!;
    if (v.path === path && v.can(a)) return v;
  }
  return null;
}
