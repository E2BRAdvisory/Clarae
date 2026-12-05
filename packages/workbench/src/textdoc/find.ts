// Find and replace in the document (ADR-0080): a ProseMirror plugin that holds the query and its
// matches and draws them as decorations, plus the commands behind the shared FindBar (OfficeFind).
// A match lies inside one paragraph (a text block); the marks do not split it, and an inline atom (a
// picture, a field) is a character that no query matches. Replacing all is one transaction, so it is one
// undo step.
import {
  Plugin,
  PluginKey,
  TextSelection,
  type EditorState,
  type Transaction,
} from '@milkdown/kit/prose/state';
import { Decoration, DecorationSet, type EditorView } from '@milkdown/kit/prose/view';
import i18next from 'i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { FindQuery, FindResult, OfficeFind } from '../office/types';
import { schema } from './schema';

export interface Match {
  from: number;
  to: number;
  /** The text a replacement puts there, for a regular expression with groups ($1, $&); else undefined. */
  expand?: (replacement: string) => string;
}

interface FindPluginState {
  query: FindQuery | null;
  matches: readonly Match[];
  /** Index of the current match, -1 for none. */
  current: number;
}

const key = new PluginKey<FindPluginState>('textdoc-find');
const MAX_MATCHES = 20_000;
/** The longest pattern accepted: a regular expression of a few kilobytes can take the page for seconds. */
export const MAX_PATTERN = 500;
/** Characters of one text block that are searched (a paragraph longer than this is not searched past it). */
const MAX_BLOCK = 100_000;
const WORD = '[\\p{L}\\p{N}_]';
/** What stands for an inline atom in the text of a block: no query matches it. */
const ATOM = '\x00';

const escapeRegex = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** The regular expression of a query; throws for an invalid one. */
export function queryRegex(q: FindQuery): RegExp {
  if (q.text.length > MAX_PATTERN) throw new Error('pattern-too-long');
  const body = q.regex ? q.text : escapeRegex(q.text);
  const src = q.wholeWord ? `(?<!${WORD})(?:${body})(?!${WORD})` : body;
  return new RegExp(src, 'gu' + (q.matchCase ? '' : 'i'));
}

/** "$1", "$&", "$$", "$<name>" in a replacement, from a match of a regular expression. */
function expandReplacement(m: RegExpExecArray, replacement: string): string {
  return replacement.replace(/\$(\$|&|\d{1,2}|<[^>]*>)/g, (all, what: string) => {
    if (what === '$') return '$';
    if (what === '&') return m[0];
    if (what.startsWith('<')) return m.groups?.[what.slice(1, -1)] ?? '';
    const n = Number(what);
    return n < m.length ? (m[n] ?? '') : all;
  });
}

/**
 * Every match of the query in the document, in reading order (throws for an invalid expression). With
 * `ranges` only the text blocks that touch one of them are searched (the blocks an edit changed).
 */
export function findMatches(
  doc: PMNode,
  q: FindQuery,
  ranges: readonly (readonly [number, number])[] = [[0, doc.content.size]],
): Match[] {
  if (q.text === '') return [];
  const re = queryRegex(q);
  const out: Match[] = [];
  const seen = new Set<number>();
  for (const [from, to] of ranges) {
    doc.nodesBetween(Math.max(0, from), Math.min(doc.content.size, to), (node, pos) => {
      if (out.length >= MAX_MATCHES) return false;
      if (!node.isTextblock) return true;
      if (seen.has(pos)) return false;
      seen.add(pos);
      let text = '';
      const at: number[] = []; // document position of each character of `text`
      node.forEach((child, offset) => {
        const start = pos + 1 + offset;
        if (child.isText) {
          const s = child.text ?? '';
          for (let i = 0; i < s.length && text.length < MAX_BLOCK; i++) {
            text += s[i];
            at.push(start + i);
          }
        } else if (text.length < MAX_BLOCK) {
          text += ATOM;
          at.push(start);
        }
      });
      re.lastIndex = 0;
      let m: RegExpExecArray | null;
      while ((m = re.exec(text)) !== null && out.length < MAX_MATCHES) {
        if (m[0] === '') {
          re.lastIndex++;
          continue;
        }
        if (m[0].includes(ATOM)) continue;
        const hit = m;
        out.push({
          from: at[hit.index]!,
          to: at[hit.index + hit[0].length - 1]! + 1,
          ...(q.regex ? { expand: (r: string) => expandReplacement(hit, r) } : {}),
        });
      }
      return false;
    });
  }
  return out.sort((a, b) => a.from - b.from);
}

/** The text blocks of the new document that an edit touched (and the ones next to its edges). */
function touchedBlocks(tr: Transaction): [number, number][] {
  const size = tr.doc.content.size;
  const blocks = new Map<number, [number, number]>();
  tr.mapping.maps.forEach((map, i) => {
    map.forEach((_a, _b, from, to) => {
      const rest = tr.mapping.slice(i + 1);
      const f = Math.max(0, rest.map(from, -1) - 1);
      const t = Math.min(size, rest.map(to, 1) + 1);
      tr.doc.nodesBetween(f, t, (n, pos) => {
        if (!n.isTextblock) return true;
        blocks.set(pos, [pos, pos + n.nodeSize]);
        return false;
      });
    });
  });
  return [...blocks.values()];
}

/**
 * The matches after an edit: the ones outside the blocks it touched are kept, moved with the document, and
 * only those blocks are searched again (not the whole document at every key).
 */
function updateMatches(tr: Transaction, old: readonly Match[], q: FindQuery): Match[] {
  const touched = touchedBlocks(tr);
  const inTouched = (a: number, b: number): boolean => touched.some(([f, t]) => a < t && b > f);
  const kept: Match[] = [];
  for (const m of old) {
    const from = tr.mapping.mapResult(m.from, 1);
    const to = tr.mapping.mapResult(m.to, -1);
    if (from.deleted || to.deleted || to.pos <= from.pos || inTouched(from.pos, to.pos)) continue;
    kept.push({ ...m, from: from.pos, to: to.pos });
  }
  const fresh = touched.length > 0 ? findMatches(tr.doc, q, touched) : [];
  return [...kept, ...fresh].sort((a, b) => a.from - b.from).slice(0, MAX_MATCHES);
}

export function findPlugin(): Plugin<FindPluginState> {
  return new Plugin<FindPluginState>({
    key,
    state: {
      init: () => ({ query: null, matches: [], current: -1 }),
      apply(tr, value) {
        const meta = tr.getMeta(key) as Partial<FindPluginState> | undefined;
        if (meta) return { ...value, ...meta };
        if (!tr.docChanged || !value.query) return value;
        // the document changed under the matches: look again in the blocks it touched, keeping the one
        // nearest the old current
        let matches: Match[];
        try {
          matches = updateMatches(tr, value.matches, value.query);
        } catch {
          matches = [];
        }
        const old = value.matches[value.current];
        const anchor = old ? tr.mapping.map(old.from) : 0;
        const i = matches.findIndex((m) => m.from >= anchor);
        return { ...value, matches, current: matches.length === 0 ? -1 : i < 0 ? 0 : i };
      },
    },
    props: {
      decorations(state) {
        const s = key.getState(state);
        if (!s || s.matches.length === 0) return null;
        return DecorationSet.create(
          state.doc,
          s.matches.map((m, i) =>
            Decoration.inline(m.from, m.to, {
              class: i === s.current ? 'td-find td-find-current' : 'td-find',
            }),
          ),
        );
      },
    },
  });
}

export const findState = (state: EditorState): FindPluginState | undefined => key.getState(state);

/** Scrolls the current match to the middle without taking the focus from the search field. */
function reveal(view: EditorView, m: Match | undefined): void {
  if (!m) return;
  try {
    const { node } = view.domAtPos(m.from);
    const el = node instanceof Element ? node : node.parentElement;
    el?.scrollIntoView?.({ block: 'center', inline: 'nearest' });
  } catch {
    // a position the view cannot show (a hidden node): nothing to scroll to
  }
}

/** Looks for a query: from the cursor on, the first match is the current one. Throws for a bad regex. */
export function search(view: EditorView, q: FindQuery): FindResult {
  if (q.text === '') {
    clearFind(view);
    return { count: 0, current: -1 };
  }
  const matches = findMatches(view.state.doc, q);
  const head = view.state.selection.from;
  const i = matches.findIndex((m) => m.from >= head);
  const current = matches.length === 0 ? -1 : i < 0 ? 0 : i;
  view.dispatch(
    view.state.tr.setMeta(key, { query: q, matches, current }).setMeta('addToHistory', false),
  );
  reveal(view, matches[current]);
  return { count: matches.length, current };
}

/** Moves to the next (1) or previous (-1) match, wrapping around. */
export function step(view: EditorView, dir: 1 | -1): FindResult {
  const s = key.getState(view.state);
  if (!s || s.matches.length === 0) return { count: 0, current: -1 };
  const current = (s.current + dir + s.matches.length) % s.matches.length;
  view.dispatch(view.state.tr.setMeta(key, { current }).setMeta('addToHistory', false));
  reveal(view, s.matches[current]);
  return { count: s.matches.length, current };
}

/** Removes the highlighting (the bar closed). */
export function clearFind(view: EditorView): void {
  if (!key.getState(view.state)?.query) return;
  view.dispatch(
    view.state.tr
      .setMeta(key, { query: null, matches: [], current: -1 })
      .setMeta('addToHistory', false),
  );
}

/** Selects the current match (what the cursor does when the bar closes). */
export function selectCurrent(view: EditorView): void {
  const s = key.getState(view.state);
  const m = s?.matches[s.current];
  if (!m) return;
  view.dispatch(
    view.state.tr.setSelection(TextSelection.create(view.state.doc, m.from, m.to)).scrollIntoView(),
  );
}

/** The transaction that puts `replacement` over `ms` (taking the marks of the text it replaces). */
function replaceTr(state: EditorState, ms: readonly Match[], replacement: string) {
  const tr = state.tr;
  // from the end, so the positions of the earlier matches stay valid
  for (let i = ms.length - 1; i >= 0; i--) {
    const m = ms[i]!;
    const text = m.expand ? m.expand(replacement) : replacement;
    if (text === '') tr.delete(m.from, m.to);
    else {
      const marks = state.doc.resolve(m.from).nodeAfter?.marks ?? [];
      tr.replaceWith(m.from, m.to, schema.text(text, marks));
    }
  }
  return tr;
}

/** Replaces the current match or all of them; returns the number of replacements. */
export function replace(view: EditorView, replacement: string, all: boolean): number {
  const s = key.getState(view.state);
  if (!s || s.matches.length === 0) return 0;
  const ms = all ? s.matches : [s.matches[s.current]!];
  view.dispatch(replaceTr(view.state, ms, replacement).scrollIntoView());
  return ms.length;
}

/** The OfficeFind of an editor whose ProseMirror view is `ref.current` (null while it is not built). */
export function docFind(ref: { readonly current: EditorView | null }): OfficeFind {
  const none: FindResult = { count: 0, current: -1 };
  return {
    search: (q) => {
      const v = ref.current;
      if (!v) return Promise.resolve(none);
      try {
        return Promise.resolve(search(v, q));
      } catch (e) {
        const message = e instanceof Error ? e.message : String(e);
        return Promise.reject(
          new Error(message === 'pattern-too-long' ? i18next.t('office.find.tooLong') : message),
        );
      }
    },
    next: () => {
      const v = ref.current;
      if (v) step(v, 1);
    },
    prev: () => {
      const v = ref.current;
      if (v) step(v, -1);
    },
    replace: (w, all) => {
      const v = ref.current;
      return Promise.resolve(v ? replace(v, w, all) : 0);
    },
  };
}
