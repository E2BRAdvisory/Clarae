// The commands of the document editor (ADR-0076, ADR-0080) that act on the document tab in front:
// character and paragraph formatting, styles, headers and footers, tables, pictures, the outline and
// the table of contents, comments, tracked changes and notes (the review commands), and the editable
// copy of a read-only file. Spread into the registry
// (commands/registry.ts); titles are "commands.<id>" with ':' and '-' mapped to '_'. Each command is
// one action of the editor (controller.ts).
//
// The keys that are free are the commands' own defaults (Ctrl+Shift+> and <, Ctrl+=, Ctrl+Shift++); the
// editor's own keymap answers the same keys while the page has the focus (editing.ts), so they never
// run twice.
import type { Command } from '../commands/registry';
import { officeFlagOn } from '../office/flags';
import { textFieldHasFocus } from '../office/historyCommands';
import { TEXTDOC_ACTIONS, activeTextDoc, type TextDocAction } from './controller';

type Feature =
  | 'documents.format'
  | 'documents.styles'
  | 'documents.headers'
  | 'documents.tables'
  | 'documents.images'
  | 'documents.outline'
  | 'documents.copy'
  | 'documents.comments'
  | 'documents.revisions'
  | 'documents.notes'
  | 'documents.layout'
  | 'documents.sections';

const FEATURE: Record<TextDocAction, Feature> = {
  bold: 'documents.format',
  italic: 'documents.format',
  underline: 'documents.format',
  strike: 'documents.format',
  superscript: 'documents.format',
  subscript: 'documents.format',
  'size-up': 'documents.format',
  'size-down': 'documents.format',
  highlight: 'documents.format',
  'clear-format': 'documents.format',
  'align-left': 'documents.format',
  'align-center': 'documents.format',
  'align-right': 'documents.format',
  'align-justify': 'documents.format',
  'line-single': 'documents.format',
  'line-1-5': 'documents.format',
  'line-double': 'documents.format',
  paragraph: 'documents.format',
  'keep-next': 'documents.format',
  'keep-lines': 'documents.format',
  'page-break-before': 'documents.format',
  'styles-pane': 'documents.styles',
  'style-create': 'documents.styles',
  'style-update': 'documents.styles',
  'style-edit': 'documents.styles',
  'header-edit': 'documents.headers',
  'footer-edit': 'documents.headers',
  'insert-page-number': 'documents.headers',
  'insert-page-count': 'documents.headers',
  'first-page-different': 'documents.headers',
  'odd-even-different': 'documents.headers',
  'table-merge': 'documents.tables',
  'table-split': 'documents.tables',
  'table-header-row': 'documents.tables',
  'image-alt': 'documents.images',
  'outline-pane': 'documents.outline',
  'toc-insert': 'documents.outline',
  'fields-update': 'documents.outline',
  'editable-copy': 'documents.copy',
  'comment-new': 'documents.comments',
  'comments-pane': 'documents.comments',
  'author-name': 'documents.comments',
  'track-changes': 'documents.revisions',
  'review-pane': 'documents.revisions',
  'review-accept': 'documents.revisions',
  'review-reject': 'documents.revisions',
  'review-accept-all': 'documents.revisions',
  'review-reject-all': 'documents.revisions',
  'review-next': 'documents.revisions',
  'review-prev': 'documents.revisions',
  'review-markup': 'documents.revisions',
  'footnote-insert': 'documents.notes',
  'endnote-insert': 'documents.notes',
  'table-col-wider': 'documents.tables',
  'table-col-narrower': 'documents.tables',
  'page-setup': 'documents.sections',
  'section-break-next': 'documents.sections',
  'section-break-continuous': 'documents.sections',
  'section-break-even': 'documents.sections',
  'section-break-odd': 'documents.sections',
  'print-preview': 'documents.layout',
};

/**
 * The keys of the commands that are free in the registry. Ctrl+B/I/U are the notes' own and the page
 * answers them from its keymap, so bold, italic and underline have none here.
 */
const DEFAULTS: Partial<Record<TextDocAction, readonly string[]>> = {
  'size-up': ['Mod-Shift->'],
  'size-down': ['Mod-Shift-<'],
  subscript: ['Mod-='],
  superscript: ['Mod-Shift-+'],
  // the review keys: free in the registry (Mod-Alt-f is replace, Mod-Alt-n and -d are the notes')
  'comment-new': ['Mod-Alt-m'],
  'track-changes': ['Mod-Alt-r'],
  'footnote-insert': ['Mod-Alt-k'],
  'endnote-insert': ['Mod-Alt-e'],
  'table-col-wider': ['Mod-Alt-Shift-ArrowRight'],
  'table-col-narrower': ['Mod-Alt-Shift-ArrowLeft'],
  // a break of section, from the keyboard: Ctrl+Alt+Enter is free in the registry
  'section-break-next': ['Mod-Alt-Enter'],
};

const GROUP: Partial<Record<TextDocAction, 'view' | 'file'>> = {
  'styles-pane': 'view',
  'outline-pane': 'view',
  'comments-pane': 'view',
  'print-preview': 'view',
  'review-pane': 'view',
  'review-markup': 'view',
  'editable-copy': 'file',
};

const command = (a: TextDocAction): Command => ({
  id: 'textdoc:' + a,
  group: GROUP[a] ?? 'editor',
  feature: FEATURE[a],
  defaults: DEFAULTS[a] ?? [],
  // a text field that has the focus (a dialog, the search bar) keeps its keys
  hotkeyBlocked: textFieldHasFocus,
  enabled: () => officeFlagOn('textdoc') && activeTextDoc(a) !== null,
  run: () => activeTextDoc(a)?.run(a),
});

export const textdocCommands: Command[] = TEXTDOC_ACTIONS.map(command);
