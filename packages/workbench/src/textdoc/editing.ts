// Editing commands and plugins of the document editor: ProseMirror (through @milkdown/kit/prose, no
// Crepe), with the schema of schema.ts. Everything here is pure state: the view in TextDocView only
// dispatches transactions and reads the toolbar state back, so the commands are tested without a DOM.
import { baseKeymap, chainCommands, toggleMark } from '@milkdown/kit/prose/commands';
import { dropCursor } from '@milkdown/kit/prose/dropcursor';
import { gapCursor } from '@milkdown/kit/prose/gapcursor';
import { history, redo, redoDepth, undo, undoDepth } from '@milkdown/kit/prose/history';
import { inputRules, wrappingInputRule } from '@milkdown/kit/prose/inputrules';
import { keymap } from '@milkdown/kit/prose/keymap';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import {
  liftListItem,
  sinkListItem,
  splitListItem,
  wrapInList,
} from '@milkdown/kit/prose/schema-list';
import {
  EditorState,
  Plugin,
  TextSelection,
  type Command,
  type Transaction,
} from '@milkdown/kit/prose/state';
import { goToNextCell, tableEditing } from '@milkdown/kit/prose/tables';
import { AddMarkStep } from '@milkdown/kit/prose/transform';
import { findPlugin } from './find';
import { sectGuard } from './layout/sectGuard';
import { bumpFontSize, toggleSub, toggleSup } from './format';
import { schema, type Align, type Indent } from './schema';

export { normalizeUrl } from './url';
export { activeMarks, markOf, setMark } from './marksState';
import { markOf, setMark } from './marksState';

const { nodes, marks } = schema;

/** One step of "increase indent" outside lists: half an inch, in twips. */
export const INDENT_STEP = 720;

// ---- reading the state (toolbar) ----

/** The first text block of the selection (the one the style gallery and the alignment describe). */
export function currentBlock(state: EditorState): PMNode | null {
  const { $from } = state.selection;
  for (let d = $from.depth; d > 0; d--) {
    const n = $from.node(d);
    if (n.isTextblock) return n;
  }
  // a selection that starts outside a text block (select all, a cell selection, a picture) describes
  // the first text block it covers
  let found: PMNode | null = null;
  state.doc.nodesBetween(state.selection.from, state.selection.to, (node) => {
    if (found) return false;
    if (node.isTextblock) {
      found = node;
      return false;
    }
    return true;
  });
  return found;
}

/** The innermost list around the selection, with its depth in the document. */
function listAround(state: EditorState): { depth: number; node: PMNode } | null {
  const { $from } = state.selection;
  for (let d = $from.depth; d > 0; d--) {
    const n = $from.node(d);
    if (n.type === nodes.bullet_list || n.type === nodes.ordered_list) return { depth: d, node: n };
    if (n.type === nodes.table_cell) return null;
  }
  return null;
}

export const inTable = (state: EditorState): boolean => {
  const { $from } = state.selection;
  for (let d = $from.depth; d > 0; d--) if ($from.node(d).type === nodes.table_cell) return true;
  return false;
};

export interface ToolbarState {
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  /** RRGGBB of the text colour, '' when none. */
  color: string;
  /** Points, 0 when the text has no explicit size. */
  fontSize: number;
  /** The font of the text, '' when it has none of its own. */
  fontFamily: string;
  sup: boolean;
  sub: boolean;
  /** A name of ST_HighlightColor, '' when none. */
  highlight: string;
  align: Align;
  /** The style id of the block, '' when it names none. */
  style: string;
  headingLevel: number;
  list: 'bullet' | 'ordered' | null;
  inTable: boolean;
  link: string | null;
  canUndo: boolean;
  canRedo: boolean;
}

export function toolbarState(state: EditorState): ToolbarState {
  const block = currentBlock(state);
  const list = listAround(state);
  const color: unknown = markOf(state, marks.color!)?.attrs.value;
  const size = Number(markOf(state, marks.fontSize!)?.attrs.value);
  const link: unknown = markOf(state, marks.link!)?.attrs.href;
  const family: unknown = markOf(state, marks.fontFamily!)?.attrs.value;
  const highlight: unknown = markOf(state, marks.highlight!)?.attrs.value;
  const blockStyle: unknown = block?.attrs.style;
  return {
    bold: markOf(state, marks.bold!) !== undefined,
    italic: markOf(state, marks.italic!) !== undefined,
    underline: markOf(state, marks.underline!) !== undefined,
    strike: markOf(state, marks.strike!) !== undefined,
    color: typeof color === 'string' ? color : '',
    fontSize: Number.isFinite(size) ? size : 0,
    fontFamily: typeof family === 'string' ? family : '',
    sup: markOf(state, marks.sup!) !== undefined,
    sub: markOf(state, marks.sub!) !== undefined,
    highlight: typeof highlight === 'string' ? highlight : '',
    align: (block?.attrs.align as Align | null) ?? 'left',
    style: typeof blockStyle === 'string' ? blockStyle : '',
    headingLevel: block && block.type === nodes.heading ? Number(block.attrs.level) : 0,
    list: !list ? null : list.node.type === nodes.bullet_list ? 'bullet' : 'ordered',
    inTable: inTable(state),
    link: typeof link === 'string' ? link : null,
    canUndo: undoDepth(state) > 0,
    canRedo: redoDepth(state) > 0,
  };
}

// ---- marks ----

export const toggleBold = toggleMark(marks.bold!);
export const toggleItalic = toggleMark(marks.italic!);
export const toggleUnderline = toggleMark(marks.underline!);
export const toggleStrike = toggleMark(marks.strike!);

export const setColor = (rrggbb: string | null): Command =>
  setMark(marks.color!, rrggbb ? { value: rrggbb.replace(/^#/, '').toUpperCase() } : null);

export const setFontSize = (points: number | null): Command =>
  setMark(marks.fontSize!, points ? { value: points } : null);

// ---- links ----

/** The range of the link the cursor is in (the whole run of it), or the selection. */
export function linkRange(state: EditorState): { from: number; to: number } | null {
  const { from, to, empty, $from } = state.selection;
  if (!empty) return { from, to };
  const type = marks.link!;
  const here = $from.marks().find((m) => m.type === type);
  if (!here) return null;
  let a = $from.index();
  let b = $from.index();
  const parent = $from.parent;
  while (a > 0 && here.isInSet(parent.child(a - 1).marks)) a--;
  while (b < parent.childCount - 1 && here.isInSet(parent.child(b + 1).marks)) b++;
  let pos = $from.start();
  for (let i = 0; i < a; i++) pos += parent.child(i).nodeSize;
  let end = pos;
  for (let i = a; i <= b; i++) end += parent.child(i).nodeSize;
  return { from: pos, to: end };
}

/** Links the selection to an address; null removes the link. Without a selection it inserts the address as text. */
export const setLink =
  (href: string | null): Command =>
  (state, dispatch) => {
    const type = marks.link!;
    const range = linkRange(state);
    if (href === null) {
      if (!range) return false;
      if (dispatch) dispatch(state.tr.removeMark(range.from, range.to, type));
      return true;
    }
    if (dispatch) {
      const tr = state.tr;
      if (!range) {
        tr.replaceSelectionWith(schema.text(href, [type.create({ href })]), false);
      } else {
        tr.removeMark(range.from, range.to, type).addMark(
          range.from,
          range.to,
          type.create({ href }),
        );
      }
      dispatch(tr.scrollIntoView());
    }
    return true;
  };

// ---- blocks ----

function eachTextblock(state: EditorState, fn: (node: PMNode, pos: number) => void): void {
  const { from, to } = state.selection;
  state.doc.nodesBetween(from, to, (node, pos) => {
    if (node.isTextblock) {
      fn(node, pos);
      return false;
    }
    return true;
  });
}

/**
 * Applies a style of the document to the paragraphs of the selection. A heading style (level 1 to 6)
 * makes them headings, any other makes them paragraphs; the default style is stored as no style, as
 * a paragraph without one already is. Every other attribute (alignment, indent, opaque) is kept.
 */
export const setParagraphStyle =
  (id: string, headingLevel: number, isDefault: boolean): Command =>
  (state, dispatch) => {
    if (!dispatch) return true;
    const tr = state.tr;
    eachTextblock(state, (node, pos) => {
      const a = node.attrs as Record<string, unknown>;
      const base = {
        style: isDefault ? null : id,
        align: a.align,
        indent: a.indent,
        sect: a.sect,
        opaque: a.opaque,
      };
      if (headingLevel > 0) tr.setNodeMarkup(pos, nodes.heading, { ...base, level: headingLevel });
      else tr.setNodeMarkup(pos, nodes.paragraph, base);
    });
    dispatch(tr.scrollIntoView());
    return true;
  };

export const setAlign =
  (align: Align): Command =>
  (state, dispatch) => {
    if (!dispatch) return true;
    const tr = state.tr;
    eachTextblock(state, (node, pos) =>
      tr.setNodeMarkup(pos, undefined, { ...node.attrs, align: align === 'left' ? null : align }),
    );
    dispatch(tr);
    return true;
  };

function bulletAttrs(level: number): Record<string, unknown> {
  return { numId: null, level };
}
function orderedAttrs(level: number): Record<string, unknown> {
  return { numId: null, level, format: 'decimal', start: 1 };
}

/**
 * Toggles a bullet or numbered list: in a list of that kind it takes the items out of it, in the
 * other kind it turns the list into this one (a new definition is written on save), elsewhere it
 * wraps the paragraphs.
 */
export const toggleList =
  (kind: 'bullet' | 'ordered'): Command =>
  (state, dispatch, view) => {
    const type = kind === 'bullet' ? nodes.bullet_list! : nodes.ordered_list!;
    const around = listAround(state);
    if (around) {
      if (around.node.type === type) return liftListItem(nodes.list_item!)(state, dispatch, view);
      if (dispatch) {
        const pos = state.selection.$from.before(around.depth);
        const level = Number(around.node.attrs.level) || 0;
        dispatch(
          state.tr.setNodeMarkup(
            pos,
            type,
            kind === 'bullet' ? bulletAttrs(level) : orderedAttrs(level),
          ),
        );
      }
      return true;
    }
    return wrapInList(type, kind === 'bullet' ? bulletAttrs(0) : orderedAttrs(0))(
      state,
      dispatch,
      view,
    );
  };

const sink = sinkListItem(nodes.list_item!);
const lift = liftListItem(nodes.list_item!);

/** Deeper: a list item goes one level down, any other block takes one more step of left indent. */
export const increaseIndent: Command = (state, dispatch, view) => {
  if (listAround(state)) return sink(state, dispatch, view) || true;
  return changeIndent(INDENT_STEP)(state, dispatch);
};

/** Shallower: a list item goes one level up (out of the list from the first), others lose a step. */
export const decreaseIndent: Command = (state, dispatch, view) => {
  if (listAround(state)) return lift(state, dispatch, view) || true;
  return changeIndent(-INDENT_STEP)(state, dispatch);
};

export const changeIndent =
  (delta: number): Command =>
  (state, dispatch) => {
    const block = currentBlock(state);
    if (!block) return false;
    if (!dispatch) return true;
    const tr = state.tr;
    eachTextblock(state, (node, pos) => {
      const cur = (node.attrs.indent as Indent | null) ?? {};
      const left = Math.max(0, (cur.left ?? 0) + delta);
      const next: Indent = { ...cur };
      if (left > 0) next.left = left;
      else delete next.left;
      tr.setNodeMarkup(pos, undefined, {
        ...node.attrs,
        indent: Object.keys(next).length > 0 ? next : null,
      });
    });
    dispatch(tr);
    return true;
  };

export const insertPageBreak: Command = (state, dispatch) => {
  if (dispatch)
    dispatch(state.tr.replaceSelectionWith(nodes.page_break!.create(), true).scrollIntoView());
  return true;
};

const insertHardBreak: Command = (state, dispatch) => {
  if (dispatch)
    dispatch(state.tr.replaceSelectionWith(nodes.hard_break!.create(), true).scrollIntoView());
  return true;
};

const insertTab: Command = (state, dispatch) => {
  if (dispatch) dispatch(state.tr.replaceSelectionWith(nodes.tab!.create(), true).scrollIntoView());
  return true;
};

export const insertImage =
  (attrs: { rId: string; width: number; height: number; alt: string }): Command =>
  (state, dispatch) => {
    if (dispatch) {
      dispatch(state.tr.replaceSelectionWith(nodes.image!.create(attrs), false).scrollIntoView());
    }
    return true;
  };

export const insertTable =
  (rows = 3, cols = 3): Command =>
  (state, dispatch) => {
    if (inTable(state)) return false; // no tables in cells from the toolbar: Word-style flat tables
    if (dispatch) {
      const cell = (): PMNode => nodes.table_cell!.createAndFill()!;
      const row = (): PMNode =>
        nodes.table_row!.create(
          null,
          Array.from({ length: cols }, () => cell()),
        );
      const table = nodes.table!.create(
        null,
        Array.from({ length: rows }, () => row()),
      );
      const tr = state.tr.replaceSelectionWith(table);
      let at = -1;
      tr.doc.descendants((n, p) => {
        if (at >= 0) return false;
        if (n === table) {
          at = p;
          return false;
        }
        return !n.isTextblock;
      });
      // A table that ends the document leaves no place for the cursor after it.
      if (tr.doc.lastChild?.type === nodes.table) {
        tr.insert(tr.doc.content.size, nodes.paragraph!.create());
      }
      if (at >= 0) tr.setSelection(TextSelection.near(tr.doc.resolve(at + 1)));
      dispatch(tr.scrollIntoView());
    }
    return true;
  };

// ---- lists: the level attribute follows the nesting ----

/**
 * "level" of a list is the ilvl of its items: a nested list is deeper than the list around it.
 * Sinking an item copies the parent list (and so its level), so this plugin raises a nested list
 * to at least parent + 1 after every change. It never lowers one: a file may start a list at a
 * level above 0 and that is written back as it was. Lists in table cells start again at 0.
 */
function listLevels(): Plugin {
  const walk = (tr: Transaction, node: PMNode, contentStart: number, min: number): void => {
    let pos = contentStart;
    node.forEach((child) => {
      const t = child.type;
      if (t === nodes.bullet_list || t === nodes.ordered_list) {
        const level = Math.max(Number(child.attrs.level) || 0, min);
        if (child.attrs.level !== level)
          tr.setNodeMarkup(pos, undefined, { ...child.attrs, level });
        let itemPos = pos + 1;
        child.forEach((item) => {
          walk(tr, item, itemPos + 1, level + 1);
          itemPos += item.nodeSize;
        });
      } else if (t === nodes.table || t === nodes.table_row || t === nodes.table_cell) {
        walk(tr, child, pos + 1, 0);
      }
      pos += child.nodeSize;
    });
  };
  return new Plugin({
    appendTransaction(trs, _old, state) {
      if (!trs.some((t) => t.docChanged)) return null;
      const tr = state.tr;
      // Attribute changes keep every size, so the positions of the original document stay valid.
      walk(tr, state.doc, 0, 0);
      if (tr.steps.length === 0) return null;
      return tr; // joins the undo event of the change that caused it
    },
  });
}

// ---- marks that pictures and opaque atoms must not take ----

/**
 * Pictures and the atoms the editor does not model accept every mark (the engine writes revisions, comments and run
 * properties on them, schema.md), but the user's formatting must not reach them: bold on a selection that holds a
 * picture would put a mark on it the file has no use for. After a mark is added over a range, the formatting marks
 * are taken off the atoms in it again.
 */
const FORMATTING = new Set([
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
  'lang',
]);

function atomMarks(): Plugin {
  return new Plugin({
    appendTransaction(trs, _old, state) {
      let tr: Transaction | null = null;
      for (const t of trs) {
        for (const step of t.steps) {
          if (!(step instanceof AddMarkStep) || !FORMATTING.has(step.mark.type.name)) continue;
          // the step's range is in the document it was applied to: map it to the final one
          const from = t.mapping.slice(t.steps.indexOf(step) + 1).map(step.from, 1);
          const to = t.mapping.slice(t.steps.indexOf(step) + 1).map(step.to, -1);
          state.doc.nodesBetween(
            Math.max(0, from),
            Math.min(to, state.doc.content.size),
            (n, pos) => {
              if (
                (n.type === nodes.image || n.type === nodes.opaque_inline) &&
                n.marks.some((m) => m.type === step.mark.type)
              ) {
                tr ??= state.tr;
                tr.removeMark(pos, pos + n.nodeSize, step.mark.type);
              }
            },
          );
        }
      }
      return tr;
    },
  });
}

// ---- the state ----

const bulletRule = wrappingInputRule(/^\s*([-+*])\s$/, nodes.bullet_list!, bulletAttrs(0));
const orderedRule = wrappingInputRule(
  /^(\d+)\.\s$/,
  nodes.ordered_list!,
  (m) => ({ ...orderedAttrs(0), start: Number(m[1]) }),
  (m, node) => node.childCount + Number(node.attrs.start) === Number(m[1]),
);

/** The keys of the editor (Mod is Ctrl, or Cmd on macOS). */
export function editorKeymap(): Plugin {
  return keymap({
    'Mod-z': undo,
    'Mod-y': redo,
    'Mod-Shift-z': redo,
    'Mod-b': toggleBold,
    'Mod-i': toggleItalic,
    'Mod-u': toggleUnderline,
    'Mod-Shift-x': toggleStrike,
    'Mod-Enter': insertPageBreak,
    // Word's keys: Ctrl+Shift+> and < change the size by a step, Ctrl+= is subscript, Ctrl+Shift+= superscript
    'Mod-Shift->': bumpFontSize(1),
    'Mod-Shift-.': bumpFontSize(1),
    'Mod-Shift-<': bumpFontSize(-1),
    'Mod-Shift-,': bumpFontSize(-1),
    'Mod-=': toggleSub,
    'Mod-Shift-+': toggleSup,
    'Shift-Enter': insertHardBreak,
    Enter: splitListItem(nodes.list_item!),
    Tab: chainCommands(
      goToNextCell(1),
      (s, d, v) => (listAround(s) ? sink(s, d, v) || true : false),
      insertTab,
    ),
    'Shift-Tab': chainCommands(goToNextCell(-1), (s, d, v) =>
      listAround(s) ? lift(s, d, v) || true : false,
    ),
  });
}

export function createState(doc: PMNode, extra: readonly Plugin[] = []): EditorState {
  return EditorState.create({
    doc,
    plugins: [
      ...extra,
      history(),
      inputRules({ rules: [bulletRule, orderedRule] }),
      editorKeymap(),
      keymap(baseKeymap),
      tableEditing(),
      gapCursor(),
      dropCursor(),
      listLevels(),
      atomMarks(),
      findPlugin(),
      sectGuard(),
    ],
  });
}

/** The document of a JSON text of OpenDocx; throws when it does not fit the schema. */
export function parseDoc(json: string): PMNode {
  const doc = schema.nodeFromJSON(JSON.parse(json) as unknown);
  doc.check();
  return doc;
}

/** What SaveDocx takes. */
export const docJSON = (doc: PMNode): string => JSON.stringify(doc.toJSON());
