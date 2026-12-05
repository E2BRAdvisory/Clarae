// Track changes (ADR-0080, wave 2). Turning it on makes every edit of the user a revision of the schema
// (schema.md, "Tracked changes"): typed or pasted text gets the mark `insertion`, deleted text is kept and gets
// the mark `deletion`, both with the author and the time. The rewrite is a pure function of the state and the
// transaction the editor was about to apply (`trackTransaction`), so it is tested without a view. What cannot
// be a revision stays an ordinary edit: a deletion that joins two blocks, and a change of structure (the engine
// has no mark for a paragraph mark); marks and attributes pass through.
//
// Accepting and rejecting are the other half: a revision is found from the marks (`listRevisions`) and
// resolved by removing the mark or the nodes (`resolveRevision`, `resolveAll`).
import { Fragment, Slice, type Mark, type Node as PMNode } from '@milkdown/kit/prose/model';
import { TextSelection, type EditorState, type Transaction } from '@milkdown/kit/prose/state';
import { Mapping, ReplaceStep, type Step } from '@milkdown/kit/prose/transform';
import { schema } from './schema';

/** A transaction with this meta is never rewritten (accepting a revision, anchoring a comment...). */
export const TRACK_SKIP = 'clarae-track-skip';

const insertion = schema.marks.insertion!;
const deletion = schema.marks.deletion!;
const formatChange = schema.marks.formatChange!;

export interface TrackOptions {
  author: string;
  /** ISO date-time; now when absent. */
  date?: string;
  /**
   * The key that made a deletion, when the editor knows it. A deletion the browser did itself reaches the editor
   * after the selection has already moved, so the state cannot say which way the user deleted.
   */
  key?: 'Backspace' | 'Delete';
}

const isoNow = (): string => new Date().toISOString().replace(/\.\d{3}Z$/, 'Z');

function mapInline(fragment: Fragment, fn: (n: PMNode) => PMNode): Fragment {
  const out: PMNode[] = [];
  fragment.forEach((child) => {
    out.push(child.isInline ? fn(child) : child.copy(mapInline(child.content, fn)));
  });
  return Fragment.fromArray(out);
}

/** The meta entries of a transaction, so the rewritten one is the same kind of event (history, paste...). */
function copyMeta(from: Transaction, to: Transaction): void {
  const meta = (from as unknown as { meta: Record<string, unknown> }).meta;
  for (const key of Object.keys(meta)) {
    // the states of plugins are keyed by their own object: they stay with the original
    if (key.startsWith('history$') || key.includes('$')) continue;
    to.setMeta(key, meta[key]);
  }
  if (from.scrolledIntoView) to.scrollIntoView();
}

/**
 * Rewrites `tr` so that its edits of the text are revisions. The result applies to `state`, as `tr` does;
 * a transaction that changes no text, or comes from the history (undo and redo bring back exactly what
 * was tracked), is returned as it is.
 */
export function trackTransaction(
  state: EditorState,
  tr: Transaction,
  options: TrackOptions,
): Transaction {
  if (!tr.docChanged || tr.getMeta(TRACK_SKIP) === true) return tr;
  if (tr.getMeta('history$') !== undefined) return tr;
  if (!tr.steps.some((s) => s instanceof ReplaceStep)) return tr;
  const date = options.date ?? isoNow();
  const out = state.tr;
  let map = new Mapping();
  let caret: number | null = null;
  let tracked = false;

  const markFor = (type: typeof insertion, near: PMNode | null | undefined): Mark => {
    // typing goes on in the revision it started: the same mark, so the file gets one element
    const prev = near?.marks.find((m) => m.type === type && m.attrs.author === options.author);
    return prev ?? type.create({ author: options.author, date });
  };

  tr.steps.forEach((step: Step) => {
    const start = out.steps.length;
    let handled = false;
    if (step instanceof ReplaceStep) {
      const from = map.map(step.from, -1);
      const to = Math.max(from, map.map(step.to, 1));
      const deleting = to > from;
      // a deletion that covers no text at all (a join of two blocks) has nothing to mark: it stays an ordinary edit
      let hasInline = false;
      if (deleting)
        out.doc.nodesBetween(from, to, (node) => {
          if (node.isInline) hasInline = true;
          return !node.isInline;
        });
      const trackable = deleting ? hasInline : step.slice.size > 0;
      if (trackable) {
        handled = true;
        tracked = true;
        let removed = 0;
        if (deleting) {
          // text in every block the range crosses is marked; the blocks themselves stay (the engine has no
          // mark for a paragraph mark)
          const own: { from: number; to: number }[] = [];
          out.doc.nodesBetween(from, to, (node, pos) => {
            if (!node.isInline) return true;
            const a = Math.max(pos, from);
            const b = Math.min(pos + node.nodeSize, to);
            if (node.marks.some((m) => m.type === insertion && m.attrs.author === options.author)) {
              own.push({ from: a, to: b });
            } else if (!node.marks.some((m) => m.type === deletion)) {
              out.addMark(a, b, markFor(deletion, null));
            }
            return false;
          });
          // the user's own insertions are taken back for good
          for (const r of own.reverse()) {
            out.delete(r.from, r.to);
            removed += r.to - r.from;
          }
        }
        const at = to - removed;
        if (step.slice.size > 0) {
          const near = out.doc.resolve(at).nodeBefore;
          const mark = markFor(insertion, near);
          // the text of every block of a pasted slice is an insertion; the blocks it opens come as they are
          const content = mapInline(step.slice.content, (n) => n.mark(mark.addToSet(n.marks)));
          const first = out.steps.length;
          out.replace(at, at, new Slice(content, step.slice.openStart, step.slice.openEnd));
          caret = out.steps.length > first ? out.mapping.slice(first).map(at, 1) : at;
        } else {
          // Backspace puts the cursor before what it deleted, Delete (or a selection) after it
          const sel = state.selection;
          if (options.key) caret = options.key === 'Backspace' ? from : at;
          else caret = sel.empty && sel.head >= step.to ? from : at;
        }
      }
    }
    if (!handled) {
      const mapped = step.map(map);
      if (mapped) out.maybeStep(mapped);
    }
    // positions of the original after this step, in the document being built
    const next = new Mapping();
    next.appendMap(step.getMap().invert());
    next.appendMapping(map);
    next.appendMapping(out.mapping.slice(start));
    map = next;
  });

  // nothing of it could be a revision: the edit stays what the editor made it
  if (!tracked) return tr;
  if (caret !== null) {
    out.setSelection(TextSelection.near(out.doc.resolve(Math.min(caret, out.doc.content.size))));
  } else {
    out.setSelection(tr.selection.map(out.doc, map));
  }
  copyMeta(tr, out);
  return out;
}

// ---- finding and resolving revisions ----

export type RevisionKind =
  'insertion' | 'deletion' | 'format' | 'paragraph' | 'row-insertion' | 'row-deletion';

export interface Revision {
  /** Identifies the revision between two reads of the document (mark attributes, plus the place). */
  key: string;
  kind: RevisionKind;
  author: string;
  date: string;
  /** The first and the last position it covers. */
  from: number;
  to: number;
  /** The text it covers (for the list). */
  text: string;
  /** The runs of inline nodes it covers, each with the mark that makes it. */
  ranges: { from: number; to: number; mark: Mark }[];
  /** The position of the node, for a revision of a paragraph or a row. */
  pos?: number;
}

const SEP = '\x1f';
const str = (v: unknown): string =>
  typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '';

function markKey(kind: string, m: Mark): string {
  return [kind, str(m.attrs.id), str(m.attrs.author), str(m.attrs.date)].join(SEP);
}

interface NodeRevision {
  id?: unknown;
  author?: unknown;
  date?: unknown;
}

/** Every revision of the document, in document order. */
export function listRevisions(doc: PMNode): Revision[] {
  const list: Revision[] = [];
  const open = new Map<string, Revision>();
  doc.descendants((node, pos) => {
    if (node.type === schema.nodes.paragraph || node.type === schema.nodes.heading) {
      const fc = node.attrs.formatChange as NodeRevision | null;
      if (fc) {
        list.push({
          key: ['paragraph', str(fc.id), str(fc.author), str(fc.date), pos].join(SEP),
          kind: 'paragraph',
          author: str(fc.author),
          date: str(fc.date),
          from: pos,
          to: pos + node.nodeSize,
          text: node.textContent,
          ranges: [],
          pos,
        });
      }
      return true;
    }
    if (node.type === schema.nodes.table_row) {
      const rev = node.attrs.revision as (NodeRevision & { type?: string }) | null;
      if (rev && (rev.type === 'insertion' || rev.type === 'deletion')) {
        list.push({
          key: ['row-' + rev.type, str(rev.id), str(rev.author), str(rev.date), pos].join(SEP),
          kind: rev.type === 'insertion' ? 'row-insertion' : 'row-deletion',
          author: str(rev.author),
          date: str(rev.date),
          from: pos,
          to: pos + node.nodeSize,
          text: node.textContent,
          ranges: [],
          pos,
        });
      }
      return true;
    }
    if (!node.isInline) return true;
    for (const m of node.marks) {
      const kind: RevisionKind | null =
        m.type === insertion
          ? 'insertion'
          : m.type === deletion
            ? 'deletion'
            : m.type === formatChange
              ? 'format'
              : null;
      if (!kind) continue;
      const key = markKey(kind, m);
      const end = pos + node.nodeSize;
      const cur = open.get(key);
      // adjacent runs (a block boundary is two positions) are one revision
      if (cur && pos - cur.to <= 2) {
        cur.to = end;
        cur.text += node.text ?? '';
        cur.ranges.push({ from: pos, to: end, mark: m });
      } else {
        const rev: Revision = {
          key: key + SEP + pos,
          kind,
          author: str(m.attrs.author),
          date: str(m.attrs.date),
          from: pos,
          to: end,
          text: node.text ?? '',
          ranges: [{ from: pos, to: end, mark: m }],
        };
        open.set(key, rev);
        list.push(rev);
      }
    }
    return false;
  });
  return list.sort((a, b) => a.from - b.from);
}

/** The marks that make the look of a run; a rejected format change puts back the ones it recorded. */
const FORMAT_MARKS = [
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
] as const;

/** The paragraph properties a `formatChange` records in its `before`. */
const PARAGRAPH_PROPS = [
  'style',
  'align',
  'indent',
  'spacing',
  'keepNext',
  'keepLines',
  'pageBreakBefore',
  'tabs',
  'borders',
  'shading',
] as const;

export type Resolution = 'accept' | 'reject';

function beforeMarks(m: Mark): Mark[] {
  const raw: unknown = m.attrs.before;
  if (!Array.isArray(raw)) return [];
  const out: Mark[] = [];
  for (const x of raw) {
    try {
      out.push(schema.markFromJSON(x as { type: string }));
    } catch {
      // a recorded mark the editor has no name for: it is left out rather than breaking the document
    }
  }
  return out;
}

function deleteRow(tr: Transaction, pos: number): void {
  const $row = tr.doc.resolve(pos + 1);
  const table = $row.node($row.depth - 1);
  if (table.type === schema.nodes.table && table.childCount === 1) {
    const tablePos = $row.before($row.depth - 1);
    tr.delete(tablePos, tablePos + table.nodeSize);
  } else {
    tr.delete(pos, pos + $row.parent.child($row.index()).nodeSize);
  }
}

/** Applies the resolution of one revision to `tr` (positions are those of `tr.doc`, which `rev` was read from). */
function apply(tr: Transaction, rev: Revision, how: Resolution): void {
  const accept = how === 'accept';
  switch (rev.kind) {
    case 'insertion':
    case 'deletion': {
      // accepting an insertion or rejecting a deletion keeps the text and drops the mark; the others drop the text
      const keep = (rev.kind === 'insertion') === accept;
      for (const r of [...rev.ranges].reverse()) {
        if (keep) tr.removeMark(r.from, r.to, r.mark);
        else tr.delete(r.from, r.to);
      }
      return;
    }
    case 'format': {
      for (const r of [...rev.ranges].reverse()) {
        if (!accept) {
          for (const name of FORMAT_MARKS) tr.removeMark(r.from, r.to, schema.marks[name]);
          for (const m of beforeMarks(r.mark)) tr.addMark(r.from, r.to, m);
        }
        tr.removeMark(r.from, r.to, r.mark);
      }
      return;
    }
    case 'paragraph': {
      const node = tr.doc.nodeAt(rev.pos ?? -1);
      if (!node) return;
      const attrs: Record<string, unknown> = { ...node.attrs, formatChange: null };
      if (!accept) {
        const fc = node.attrs.formatChange as { before?: Record<string, unknown> } | null;
        const before = fc?.before ?? {};
        for (const k of PARAGRAPH_PROPS) attrs[k] = before[k] ?? null;
        if (before.opaque !== undefined) attrs.opaque = before.opaque;
      }
      tr.setNodeMarkup(rev.pos ?? 0, undefined, attrs);
      return;
    }
    case 'row-insertion':
    case 'row-deletion': {
      const pos = rev.pos ?? -1;
      const node = tr.doc.nodeAt(pos);
      if (!node) return;
      const keep = (rev.kind === 'row-insertion') === accept;
      if (keep) tr.setNodeMarkup(pos, undefined, { ...node.attrs, revision: null });
      else deleteRow(tr, pos);
    }
  }
}

/** The transaction that accepts or rejects the revision `key` of the state, or null when it is no longer there. */
export function resolveRevision(
  state: EditorState,
  key: string,
  how: Resolution,
): Transaction | null {
  const rev = listRevisions(state.doc).find((r) => r.key === key);
  if (!rev) return null;
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  apply(tr, rev, how);
  return tr.docChanged ? tr : null;
}

/** Accepts or rejects every revision of the document (or the ones of one author) in one transaction. */
export function resolveAll(
  state: EditorState,
  how: Resolution,
  author?: string,
): Transaction | null {
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  // each application changes the document: it is read again, the positions of the next one are the new ones
  for (let guard = 0; guard < 10000; guard++) {
    const rev = listRevisions(tr.doc).find((r) => author === undefined || r.author === author);
    if (!rev) break;
    const before = tr.steps.length;
    apply(tr, rev, how);
    if (tr.steps.length === before) break;
  }
  return tr.docChanged ? tr : null;
}

/** The revision after (or before) a position, wrapping around; null when the document has none. */
export function adjacentRevision(doc: PMNode, pos: number, dir: 1 | -1): Revision | null {
  const list = listRevisions(doc);
  if (list.length === 0) return null;
  if (dir === 1) return list.find((r) => r.from > pos) ?? list[0] ?? null;
  for (let i = list.length - 1; i >= 0; i--) if ((list[i]?.from ?? 0) < pos) return list[i] ?? null;
  return list[list.length - 1] ?? null;
}

/**
 * The text a composition (IME) put in: while the user composes the editor must not rewrite what the platform is
 * building, so the edit goes through as it is, and at the end of the composition this marks what changed since
 * `base`, the document as it was when it started, as an insertion. Null when nothing was added.
 */
export function markComposedText(
  state: EditorState,
  base: PMNode,
  options: TrackOptions,
): Transaction | null {
  const start = base.content.findDiffStart(state.doc.content);
  if (start === null) return null;
  const end = base.content.findDiffEnd(state.doc.content);
  if (!end) return null;
  let endB = end.b;
  // the two ends can overlap when the same letter repeats: the changed range starts at `start` at the earliest
  const over = start - Math.min(end.a, end.b);
  if (over > 0) endB += over;
  if (endB <= start) return null;
  const mark = insertion.create({ author: options.author, date: options.date ?? isoNow() });
  const tr = state.tr.setMeta(TRACK_SKIP, true);
  state.doc.nodesBetween(start, Math.min(endB, state.doc.content.size), (node, pos) => {
    if (!node.isInline) return true;
    if (!node.marks.some((m) => m.type === insertion || m.type === deletion))
      tr.addMark(Math.max(pos, start), Math.min(pos + node.nodeSize, endB), mark);
    return false;
  });
  return tr.docChanged ? tr : null;
}
