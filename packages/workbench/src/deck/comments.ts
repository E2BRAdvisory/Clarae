// The comments of a slide (ADR-0080, M45): pure operations on the model (add, reply, resolve, delete, the anchor of
// the selection, where the pin is drawn) and the part of a save that concerns them. A comment is part of the
// slide, so every change is an undoable step like any other; the core writes them only when they differ from the
// file's (model.md, Comments), and the client sends them only when they changed.
import {
  mapSlide,
  xfrmOf,
  type CommentAnchor,
  type Deck,
  type Shape,
  type Slide,
  type SlideComment,
} from './model';

let seq = 0;
/** An id the file does not know: the core replaces it with a GUID at the save. */
export const tempCommentId = (): string => `new:c${++seq}`;

export const commentsOf = (slide: Slide | undefined): SlideComment[] => slide?.comments ?? [];

/** The first comment of the thread a comment belongs to (the comment itself for a first one). */
function rootOf(list: readonly SlideComment[], id: string): SlideComment | undefined {
  const c = list.find((x) => x.id === id);
  if (!c) return undefined;
  return c.parentId !== undefined ? (list.find((x) => x.id === c.parentId) ?? c) : c;
}

/** A shape of the slide at any depth, with the top-level shape that holds it. */
function findShape(shapes: readonly Shape[], id: number): { shape: Shape; top: Shape } | undefined {
  const walk = (list: readonly Shape[], top?: Shape): { shape: Shape; top: Shape } | undefined => {
    for (const s of list) {
      const t = top ?? s;
      if (s.id === id) return { shape: s, top: t };
      const inner = s.children ? walk(s.children, t) : undefined;
      if (inner) return inner;
    }
    return undefined;
  };
  return walk(shapes);
}

/** The point (slide EMU) a shape's pin sits at: the top right corner of its frame (of its group's, inside one). */
function cornerOf(top: Shape): { x: number; y: number } | undefined {
  const f = xfrmOf(top);
  return f ? { x: f.x + f.cx, y: f.y } : undefined;
}

/**
 * The anchor of a comment written on the selection: the shape when exactly one is selected and the file knows
 * it, the point of its corner while it is new (the core refuses an anchor on an id it has not given yet), and
 * none for the slide.
 */
export function anchorForSelection(
  slide: Slide | undefined,
  selection: readonly number[],
): CommentAnchor | undefined {
  if (!slide || selection.length !== 1) return undefined;
  const found = findShape(slide.shapes, selection[0]!);
  if (!found) return undefined;
  if (found.shape.id > 0) return { shapeId: found.shape.id };
  const p = cornerOf(found.top);
  return p ? { x: Math.round(p.x), y: Math.round(p.y) } : undefined;
}

/** Where the pin of a comment is drawn (slide EMU); null for a comment with no anchor or whose shape is gone. */
export function pinPoint(
  slide: Slide,
  anchor: CommentAnchor | undefined,
): { x: number; y: number } | null {
  if (!anchor) return null;
  if (anchor.shapeId) {
    const found = findShape(slide.shapes, anchor.shapeId);
    return found ? (cornerOf(found.top) ?? null) : null;
  }
  return { x: anchor.x ?? 0, y: anchor.y ?? 0 };
}

export interface NewComment {
  author: string;
  text: string;
  anchor?: CommentAnchor | undefined;
  parentId?: string | undefined;
  now?: Date;
}

/** The comment a user wrote (a reply has neither a status nor an anchor of its own). */
export function newComment(c: NewComment): SlideComment {
  const out: SlideComment = {
    id: tempCommentId(),
    author: c.author,
    date: (c.now ?? new Date()).toISOString(),
    text: c.text,
  };
  if (c.parentId !== undefined) out.parentId = c.parentId;
  else if (c.anchor) out.anchor = c.anchor;
  return out;
}

/** The comment added to the slide: a reply goes after the last one of its thread, a first comment at the end. */
export function addComment(deck: Deck, slideId: string, c: SlideComment): Deck {
  return mapSlide(deck, slideId, (s) => {
    const list = commentsOf(s);
    let comment = c;
    let at = list.length;
    if (c.parentId !== undefined) {
      const root = rootOf(list, c.parentId);
      if (!root) return s;
      comment = { ...c, parentId: root.id };
      at = 0;
      list.forEach((x, i) => {
        if (x.id === root.id || x.parentId === root.id) at = i + 1;
      });
    }
    return { ...s, comments: [...list.slice(0, at), comment, ...list.slice(at)] };
  });
}

/** Resolves or reopens the thread the comment belongs to. */
export function toggleDone(deck: Deck, slideId: string, id: string): Deck {
  return mapSlide(deck, slideId, (s) => {
    const list = commentsOf(s);
    const root = rootOf(list, id);
    if (!root) return s;
    return {
      ...s,
      comments: list.map((x) => {
        if (x.id !== root.id) return x;
        const n = { ...x };
        if (x.done) delete n.done;
        else n.done = true;
        return n;
      }),
    };
  });
}

/** Deletes a reply, or a first comment with all its replies. */
export function deleteComment(deck: Deck, slideId: string, id: string): Deck {
  return mapSlide(deck, slideId, (s) => {
    const list = commentsOf(s);
    const target = list.find((x) => x.id === id);
    if (!target) return s;
    return {
      ...s,
      comments: list.filter(
        (x) => x.id !== id && (target.parentId !== undefined || x.parentId !== id),
      ),
    };
  });
}

/**
 * Comments anchored to a shape that `after` no longer has (deleted, cut, ungrouped) keep their place as a point
 * where the shape was in `before`: the core refuses an anchor on a shape that is not on the slide.
 */
export function reanchor(before: Deck, after: Deck): Deck {
  if (before === after) return after;
  let changed = false;
  const slides = after.slides.map((s) => {
    if (!s.comments?.some((c) => c.anchor?.shapeId)) return s;
    const was = before.slides.find((x) => x.id === s.id);
    let moved = false;
    const comments = s.comments.map((c) => {
      const id = c.anchor?.shapeId;
      if (!id || findShape(s.shapes, id)) return c;
      moved = true;
      const old = was ? findShape(was.shapes, id) : undefined;
      const p = old ? cornerOf(old.top) : undefined;
      const { anchor: _gone, ...rest } = c;
      void _gone;
      return p ? { ...rest, anchor: { x: Math.round(p.x), y: Math.round(p.y) } } : rest;
    });
    if (!moved) return s;
    changed = true;
    return { ...s, comments };
  });
  return changed ? { ...after, slides } : after;
}

/** The anchors as the core takes them: a shape it knows, else the point of the shape's corner, else none. */
function sendable(s: Slide): SlideComment[] {
  return commentsOf(s).map((c) => {
    const id = c.anchor?.shapeId;
    if (!id) return c;
    const found = findShape(s.shapes, id);
    if (found && id > 0) return c;
    const { anchor: _gone, ...rest } = c;
    void _gone;
    const p = found ? cornerOf(found.top) : undefined;
    return p ? { ...rest, anchor: { x: Math.round(p.x), y: Math.round(p.y) } } : rest;
  });
}

const keyOf = (list: readonly SlideComment[] | undefined): string => JSON.stringify(list ?? []);

/**
 * What a save sends of the comments: the ones the file has are kept as they are (no `comments` on the slide),
 * those that changed since the file's last state are sent whole (an empty list deletes them).
 */
export interface CommentSync {
  /** The file's comments are these (after an open, a reload or a save). */
  reset(deck: Deck): void;
  /** The deck to send: `comments` only on the slides whose comments changed. */
  forSave(deck: Deck): Deck;
}

export function createCommentSync(): CommentSync {
  const base = new Map<string, string>();
  return {
    reset(deck) {
      base.clear();
      for (const s of deck.slides) base.set(s.id, keyOf(s.comments));
    },
    forSave(deck) {
      let changed = false;
      const slides = deck.slides.map((s) => {
        const send = sendable(s);
        const known = base.get(s.id);
        const same = known === undefined ? send.length === 0 : known === keyOf(send);
        if (same) {
          if (s.comments === undefined) return s;
          changed = true;
          const { comments: _skip, ...rest } = s;
          void _skip;
          return rest;
        }
        changed = true;
        return { ...s, comments: send };
      });
      return changed ? { ...deck, slides } : deck;
    },
  };
}
