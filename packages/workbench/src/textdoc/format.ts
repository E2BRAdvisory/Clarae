// Character and paragraph formatting commands of the document editor (ADR-0080): the font, the size
// steps, superscript and subscript, the highlighter, clearing the formatting, and the paragraph
// properties the engine models (spacing, keep, tabs, borders, shading; schema.md). Pure state, like
// editing.ts: a command is (state, dispatch) and is tested without a DOM.
import { toggleMark } from '@milkdown/kit/prose/commands';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { EditorState, Command } from '@milkdown/kit/prose/state';
import { markOf, setMark } from './marksState';
import {
  PARAGRAPH_ATTRS,
  schema,
  type Align,
  type Borders,
  type Indent,
  type Shading,
  type Spacing,
  type TabStop,
} from './schema';

const { marks } = schema;

/** The sizes the size box offers and the steps of "bigger" and "smaller" (Word's scale). */
export const FONT_SIZES = [8, 9, 10, 10.5, 11, 12, 14, 16, 18, 20, 22, 24, 26, 28, 36, 48, 72];
/** What an unsized text is taken to be when it grows or shrinks (the usual body size). */
export const DEFAULT_SIZE = 11;

/** Fonts every document viewer has a metric-compatible face for (no access to the system's fonts). */
export const COMMON_FONTS = [
  'Arial',
  'Calibri',
  'Cambria',
  'Courier New',
  'Georgia',
  'Helvetica',
  'Times New Roman',
  'Trebuchet MS',
  'Verdana',
];

/** The size after one step up (+1) or down (-1) from `size`, within the scale. */
export function stepSize(size: number, dir: 1 | -1): number {
  const cur = size > 0 ? size : DEFAULT_SIZE;
  if (dir > 0) return FONT_SIZES.find((s) => s > cur) ?? Math.min(1638, Math.ceil(cur + 10));
  const lower = [...FONT_SIZES].reverse().find((s) => s < cur);
  return lower ?? Math.max(1, Math.floor(cur - 1));
}

export const setFontFamily = (name: string | null): Command =>
  setMark(marks.fontFamily!, name ? { value: name } : null);

export const toggleSup = toggleMark(marks.sup!);
export const toggleSub = toggleMark(marks.sub!);

/** The highlighter: a name of ST_HighlightColor ('yellow'...), null removes it. */
export const setHighlight = (name: string | null): Command =>
  setMark(marks.highlight!, name ? { value: name } : null);

/** One step up or down of the size of the selection (or of the next typing). */
export const bumpFontSize =
  (dir: 1 | -1): Command =>
  (state, dispatch, view) => {
    const cur = Number(markOf(state, marks.fontSize!)?.attrs.value);
    return setMark(marks.fontSize!, { value: stepSize(Number.isFinite(cur) ? cur : 0, dir) })(
      state,
      dispatch,
      view,
    );
  };

/** Marks that are character formatting; the others (links, tracked changes, the engine's own) stay. */
const FORMATTING = [
  'bold',
  'italic',
  'strike',
  'underline',
  'sup',
  'sub',
  'color',
  'highlight',
  'fontSize',
  'fontFamily',
] as const;

/**
 * Clear formatting: the character formatting of the selection goes, and so does the direct
 * formatting of its paragraphs (alignment, indent, spacing, keep, tabs, borders, shading). The style
 * of the paragraph, its list and the engine's opaque tokens stay.
 */
export const clearFormatting: Command = (state, dispatch) => {
  if (dispatch) {
    const tr = state.tr;
    const { from, to, empty } = state.selection;
    if (empty) {
      tr.setStoredMarks([]);
    } else {
      for (const name of FORMATTING) tr.removeMark(from, to, marks[name]);
    }
    eachBlock(state, (node, pos) => {
      const next: Record<string, unknown> = { ...node.attrs, align: null, indent: null };
      for (const k of PARAGRAPH_ATTRS) next[k] = null;
      tr.setNodeMarkup(pos, undefined, next);
    });
    dispatch(tr.scrollIntoView());
  }
  return true;
};

// ---- paragraph properties ----

/** Calls `fn` for each paragraph or heading the selection touches. */
export function eachBlock(state: EditorState, fn: (node: PMNode, pos: number) => void): void {
  const { from, to } = state.selection;
  state.doc.nodesBetween(from, to, (node, pos) => {
    if (node.type === schema.nodes.paragraph || node.type === schema.nodes.heading) {
      fn(node, pos);
      return false;
    }
    return true;
  });
}

/** A patch of paragraph attributes: undefined leaves one alone, null removes it. */
export type ParagraphPatch = Partial<{
  align: Align | null;
  indent: Indent | null;
  spacing: Spacing | null;
  keepNext: boolean | null;
  keepLines: boolean | null;
  pageBreakBefore: boolean | null;
  tabs: TabStop[] | null;
  borders: Borders | null;
  shading: Shading | null;
}>;

const empty = (v: unknown): boolean =>
  v === null ||
  v === undefined ||
  v === false ||
  (Array.isArray(v) && v.length === 0) ||
  (typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length === 0);

/** Sets paragraph properties on every paragraph of the selection; one transaction, one undo step. */
export const setParagraph =
  (patch: ParagraphPatch): Command =>
  (state, dispatch) => {
    let any = false;
    const tr = state.tr;
    eachBlock(state, (node, pos) => {
      any = true;
      const next: Record<string, unknown> = { ...node.attrs };
      for (const [k, v] of Object.entries(patch)) {
        if (v === undefined) continue;
        next[k] = empty(v) ? null : v;
      }
      tr.setNodeMarkup(pos, undefined, next);
    });
    if (!any) return false;
    if (dispatch) dispatch(tr.scrollIntoView());
    return true;
  };

const toggleFlag =
  (key: 'keepNext' | 'keepLines' | 'pageBreakBefore'): Command =>
  (state, dispatch, view) => {
    let on = true;
    eachBlock(state, (node) => {
      if (node.attrs[key] !== true) on = false;
    });
    // all on: turn off; otherwise turn on
    return setParagraph({ [key]: on ? null : true })(state, dispatch, view);
  };

export const toggleKeepNext = toggleFlag('keepNext');
export const toggleKeepLines = toggleFlag('keepLines');
export const togglePageBreakBefore = toggleFlag('pageBreakBefore');

/** The line spacings of the quick menu: 'single' = 1, and a number of lines, or exact points. */
export type LineSpacing =
  { kind: 'lines'; value: number } | { kind: 'exact' | 'atLeast'; points: number };

/** The `spacing` the engine takes for a quick line spacing, merged into the one a paragraph has. */
export function withLineSpacing(cur: Spacing | null, ls: LineSpacing): Spacing {
  const next: Spacing = { ...(cur ?? {}) };
  if (ls.kind === 'lines') {
    next.line = Math.round(Math.min(132, Math.max(0.06, ls.value)) * 240);
    next.lineRule = 'auto';
  } else {
    next.line = Math.round(Math.min(1584, Math.max(1, ls.points)) * 20);
    next.lineRule = ls.kind;
  }
  return next;
}

export const setLineSpacing =
  (ls: LineSpacing): Command =>
  (state, dispatch, view) => {
    const tr = state.tr;
    let any = false;
    eachBlock(state, (node, pos) => {
      any = true;
      tr.setNodeMarkup(pos, undefined, {
        ...node.attrs,
        spacing: withLineSpacing(node.attrs.spacing as Spacing | null, ls),
      });
    });
    if (!any) return false;
    if (dispatch) dispatch(tr.scrollIntoView());
    void view;
    return true;
  };

/** Space before and after (points); undefined leaves a side as it is. */
export const setParagraphSpace =
  (beforePt?: number, afterPt?: number): Command =>
  (state, dispatch) => {
    const tr = state.tr;
    let any = false;
    const tw = (pt: number): number => Math.round(Math.min(1584, Math.max(0, pt)) * 20);
    eachBlock(state, (node, pos) => {
      any = true;
      const sp: Spacing = { ...((node.attrs.spacing as Spacing | null) ?? {}) };
      if (beforePt !== undefined) sp.before = tw(beforePt);
      if (afterPt !== undefined) sp.after = tw(afterPt);
      tr.setNodeMarkup(pos, undefined, { ...node.attrs, spacing: sp });
    });
    if (!any) return false;
    if (dispatch) dispatch(tr.scrollIntoView());
    return true;
  };

/** What the paragraph of the cursor says about its spacing, for the menu and the dialog. */
export interface ParagraphInfo {
  align: Align | null;
  indent: Indent | null;
  spacing: Spacing | null;
  keepNext: boolean;
  keepLines: boolean;
  pageBreakBefore: boolean;
  tabs: TabStop[];
  borders: Borders | null;
  shading: Shading | null;
}

export function paragraphInfo(block: PMNode | null): ParagraphInfo {
  const a = block?.attrs ?? {};
  return {
    align: (a.align as Align | null) ?? null,
    indent: (a.indent as Indent | null) ?? null,
    spacing: (a.spacing as Spacing | null) ?? null,
    keepNext: a.keepNext === true,
    keepLines: a.keepLines === true,
    pageBreakBefore: a.pageBreakBefore === true,
    tabs: (a.tabs as TabStop[] | null) ?? [],
    borders: (a.borders as Borders | null) ?? null,
    shading: (a.shading as Shading | null) ?? null,
  };
}

/** The line spacing in "lines" of a spacing (1 for none), or null when it is exact or at least. */
export function linesOf(sp: Spacing | null): number | null {
  if (!sp || sp.line === undefined) return 1;
  if (sp.lineRule === 'exact' || sp.lineRule === 'atLeast') return null;
  return Math.round((sp.line / 240) * 100) / 100;
}

/** A border on every side of the paragraph, or none; the presets of the borders menu. */
export type BorderPreset = 'none' | 'box' | 'top' | 'bottom' | 'left' | 'right';
export function bordersOf(preset: BorderPreset, color = 'auto', sizeEighths = 4): Borders | null {
  const line = { style: 'single', size: sizeEighths, space: 1, color };
  switch (preset) {
    case 'none':
      return null;
    case 'box':
      return { top: line, left: line, bottom: line, right: line };
    default:
      return { [preset]: line };
  }
}

/** A shading of one solid fill colour (RRGGBB), or none. */
export const shadingOf = (fill: string | null): Shading | null =>
  fill ? { pattern: 'clear', fill: fill.replace(/^#/, '').toUpperCase(), color: 'auto' } : null;

/** A tab stop list the engine accepts: sorted by position, no more than the limit, ints only. */
export function cleanTabs(tabs: readonly TabStop[]): TabStop[] {
  return tabs
    .filter((t) => Number.isFinite(t.pos) && t.pos >= 0 && t.pos <= 1_000_000)
    .map((t) => ({ ...t, pos: Math.round(t.pos) }))
    .sort((a, b) => a.pos - b.pos)
    .slice(0, 256);
}

/** Puts a page number or page count field at the cursor (it keeps the formatting of the text around). */
export const insertField =
  (instr: 'PAGE' | 'NUMPAGES'): Command =>
  (state, dispatch) => {
    if (dispatch) {
      const node = schema.nodes.field!.create(
        { instr, result: '1' },
        null,
        state.storedMarks ?? state.selection.$from.marks(),
      );
      dispatch(state.tr.replaceSelectionWith(node, false).scrollIntoView());
    }
    return true;
  };
