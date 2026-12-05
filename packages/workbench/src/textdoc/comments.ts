// The comments of the document (ADR-0080, wave 2): the model the editor keeps beside the body and the
// transactions that anchor and unanchor them. A comment lives in two places (schema.md, "Comments"): its
// text and thread in the list, its place in the body as the mark `comment {id}` on the text it covers (or the
// node `comment_anchor {id}` for a collapsed range). The body is the authority on which comments exist: a
// comment whose last anchor is gone (deleted text, an undo) is not shown and is not written, and an undo
// that brings the text back brings the comment back, because the list never forgets one.
import type { Mark, Node as PMNode } from '@milkdown/kit/prose/model';
import { Plugin, PluginKey, type EditorState, type Transaction } from '@milkdown/kit/prose/state';
import { Decoration, DecorationSet } from '@milkdown/kit/prose/view';
import type { OfficeModel } from '../app/api';
import type { OfficeComment } from '../office/types';
import { TRACK_SKIP } from './track';
import { schema } from './schema';

export type DocComment = OfficeComment;

const commentMark = schema.marks.comment!;
const anchorNode = schema.nodes.comment_anchor!;

/** A comment of the engine as the editor keeps it (the optional parts left out, not undefined). */
export function commentOf(c: OfficeModel.DocxComment): DocComment {
  return {
    id: c.id,
    author: c.author ?? '',
    text: c.text ?? '',
    ...(c.initials ? { initials: c.initials } : {}),
    ...(c.date ? { date: c.date } : {}),
    ...(c.parentId ? { parentId: c.parentId } : {}),
    ...(c.done ? { done: true } : {}),
  };
}

/** A fresh id for a comment (the engine takes any unique string up to 64 characters). */
export function newCommentId(): string {
  const rnd = Math.floor(Math.random() * 0xffffffff).toString(36);
  return `c${Date.now().toString(36)}${rnd}`;
}

/** The ids of the comments the body anchors, anywhere (a mark on text, or an anchor node). */
export function anchorIds(doc: PMNode): Set<string> {
  const ids = new Set<string>();
  doc.descendants((node) => {
    if (!node.isInline) return true;
    if (node.type === anchorNode) ids.add(String(node.attrs.id));
    for (const m of node.marks) if (m.type === commentMark) ids.add(String(m.attrs.id));
    return false;
  });
  return ids;
}

/** A stable text of the set of ids, to tell that the anchors of the body changed. */
export const anchorKey = (ids: ReadonlySet<string>): string => [...ids].sort().join('|');

/** What the document had when it was read: the comments, and which of them its body anchored. */
export interface CommentBaseline {
  ids: ReadonlySet<string>;
  anchored: ReadonlySet<string>;
}

/** The first comment of the thread `c` belongs to (a cycle or a missing parent ends the climb). */
export function threadRoot(list: readonly DocComment[], c: DocComment): DocComment {
  const byId = new Map(list.map((x) => [x.id, x]));
  const seen = new Set<string>();
  let cur = c;
  while (cur.parentId && !seen.has(cur.id)) {
    seen.add(cur.id);
    const up = byId.get(cur.parentId);
    if (!up) break;
    cur = up;
  }
  return cur;
}

/**
 * The comments to show or write: a thread is in when its first comment is. With a `baseline` that is a comment
 * the body anchored when the file was read (it stays while the body still anchors it), a comment the body could
 * not anchor (its anchor is in a note or a header, or the file has none: it stays, and the engine, which removes
 * what is not listed, keeps it), or a new one (it needs its anchor). Replies, at any depth, follow their root.
 * `removed` are threads the user deleted that no anchor of the body can take away.
 */
export function visibleComments(
  list: readonly DocComment[],
  anchored: ReadonlySet<string>,
  baseline?: CommentBaseline,
  removed: ReadonlySet<string> = new Set(),
): DocComment[] {
  const stays = (root: DocComment): boolean => {
    if (removed.has(root.id)) return false;
    if (!baseline) return anchored.has(root.id);
    if (!baseline.ids.has(root.id)) return anchored.has(root.id);
    return baseline.anchored.has(root.id) ? anchored.has(root.id) : true;
  };
  return list.filter((c) => stays(threadRoot(list, c)));
}

/** The place of a comment: the first position its anchor covers, or null when the body does not anchor it. */
export function commentPosition(doc: PMNode, id: string): { from: number; to: number } | null {
  let found: { from: number; to: number } | null = null;
  doc.descendants((node, pos) => {
    if (found) return false;
    if (!node.isInline) return true;
    const hit =
      (node.type === anchorNode && String(node.attrs.id) === id) ||
      node.marks.some((m) => m.type === commentMark && String(m.attrs.id) === id);
    if (hit) found = { from: pos, to: pos + node.nodeSize };
    return false;
  });
  if (!found) return null;
  // the end of the range: the run of nodes after the first that carry the same comment
  const range: { from: number; to: number } = found;
  doc.nodesBetween(range.to, doc.content.size, (node, pos) => {
    if (!node.isInline) return pos === range.to;
    if (pos !== range.to) return false;
    const hit = node.marks.some((m) => m.type === commentMark && String(m.attrs.id) === id);
    if (hit) range.to = pos + node.nodeSize;
    return false;
  });
  return range;
}

/** The comments whose range holds the selection (innermost last), for a click or the cursor. */
export function commentsAt(state: EditorState): string[] {
  const { $from, from, to, empty } = state.selection;
  const ids: string[] = [];
  const add = (marks: readonly Mark[]): void => {
    for (const m of marks)
      if (m.type === commentMark && !ids.includes(String(m.attrs.id))) ids.push(String(m.attrs.id));
  };
  if (empty) {
    add($from.marks());
    // the mark is not inclusive: at the end of a commented run the cursor is just outside, ask the node before
    if ($from.nodeBefore) add($from.nodeBefore.marks);
    if ($from.nodeAfter) add($from.nodeAfter.marks);
  } else {
    state.doc.nodesBetween(from, to, (node) => {
      if (node.isInline) add(node.marks);
    });
  }
  return ids;
}

/**
 * Anchors a comment on a range: the mark on the text, or an anchor node when the range is empty. Null when the
 * range holds nothing a comment can cover (a range inside no text block).
 */
export function addCommentTransaction(
  state: EditorState,
  range: { from: number; to: number },
  id: string,
): Transaction | null {
  const size = state.doc.content.size;
  const from = Math.max(0, Math.min(range.from, size));
  const to = Math.max(from, Math.min(range.to, size));
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  if (from === to) {
    const $p = state.doc.resolve(from);
    if (!$p.parent.inlineContent) return null;
    return tr.insert(from, anchorNode.create({ id }));
  }
  let covered = false;
  state.doc.nodesBetween(from, to, (node) => {
    if (node.isInline) covered = true;
  });
  if (!covered) return null;
  return tr.addMark(from, to, commentMark.create({ id }));
}

/**
 * Takes comments out of the body: their marks and their anchor nodes (the undo of it brings them back). A thread
 * goes with the replies, which the engine anchors on the same text as the comment they answer.
 */
export function removeCommentTransaction(
  state: EditorState,
  ids: string | readonly string[],
): Transaction {
  const gone = new Set(typeof ids === 'string' ? [ids] : ids);
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  const nodes: number[] = [];
  state.doc.descendants((node, pos) => {
    if (!node.isInline) return true;
    if (node.type === anchorNode && gone.has(String(node.attrs.id))) nodes.push(pos);
    return false;
  });
  for (const id of gone) tr.removeMark(0, state.doc.content.size, commentMark.create({ id }));
  for (const pos of nodes.reverse()) tr.delete(pos, pos + 1);
  return tr;
}

/** The initials of a name, for the comment the engine stores ("Ada Lovelace" is "AL"). */
export function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '';
  const first = words[0]?.[0] ?? '';
  const last = words.length > 1 ? (words[words.length - 1]?.[0] ?? '') : '';
  return (first + last).toUpperCase();
}

// ---- the comment the pane has chosen is drawn on its text ----

const highlightKey = new PluginKey<string | null>('commentHighlight');

/** Chooses the comment drawn as active (null for none); a transaction of no change to the document. */
export const highlightComment = (state: EditorState, id: string | null): Transaction =>
  state.tr.setMeta(highlightKey, id).setMeta('addToHistory', false);

/**
 * Decorates the text of the active comment with the class td-comment-active. A decoration, not a class set on the
 * element by hand: the editor owns its DOM and would redraw what it did not draw.
 */
export function commentHighlight(): Plugin {
  return new Plugin<string | null>({
    key: highlightKey,
    state: {
      init: () => null,
      apply(tr, value) {
        const next: unknown = tr.getMeta(highlightKey);
        return next === undefined ? value : (next as string | null);
      },
    },
    props: {
      decorations(state) {
        const id = highlightKey.getState(state);
        if (id === null || id === undefined) return null;
        const list: Decoration[] = [];
        state.doc.descendants((node, pos) => {
          if (!node.isInline) return true;
          const hit =
            (node.type === anchorNode && String(node.attrs.id) === id) ||
            node.marks.some((m) => m.type === commentMark && String(m.attrs.id) === id);
          if (hit)
            list.push(
              Decoration.inline(pos, pos + node.nodeSize, { class: 'td-comment-active' }, {}),
            );
          return false;
        });
        return list.length > 0 ? DecorationSet.create(state.doc, list) : null;
      },
    },
  });
}
