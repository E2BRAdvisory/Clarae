// The regular expression of a search query of the office editors (ADR-0080): the text is a literal unless
// the query is a regular expression, "whole word" puts word boundaries (letters, digits, underscore) around
// it, and case matters only when asked. A pattern that is not valid throws.
import type { FindQuery } from './types';

const WORD = '[\\p{L}\\p{N}_]';

const escapeRegex = (s: string): string => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** The global regular expression of a query. */
export function queryRegex(q: FindQuery): RegExp {
  const body = q.regex ? q.text : escapeRegex(q.text);
  const src = q.wholeWord ? `(?<!${WORD})(?:${body})(?!${WORD})` : body;
  return new RegExp(src, 'gu' + (q.matchCase ? '' : 'i'));
}

/**
 * What a match is replaced with: the replacement as it is, or for a regular expression with its $1, $&, $$,
 * $<name>, $` and $' filled in from the match as the search found it (`m` is the exec of the whole text, so
 * lookbehinds and anchors saw what they should).
 */
export function expandMatch(q: FindQuery, m: RegExpExecArray, replacement: string): string {
  if (!q.regex) return replacement;
  return replacement.replace(/\$(\$|&|`|'|\d{1,2}|<[^>]*>)/g, (all, k: string) => {
    if (k === '$') return '$';
    if (k === '&') return m[0];
    if (k === '`') return m.input.slice(0, m.index);
    if (k === "'") return m.input.slice(m.index + m[0].length);
    if (k.startsWith('<')) return m.groups ? (m.groups[k.slice(1, -1)] ?? '') : all;
    const n = Number(k);
    if (n >= 1 && n < m.length) return m[n] ?? '';
    // "$12" with only one group is "$1" and a "2"
    if (k.length === 2 && Number(k[0]) >= 1 && Number(k[0]) < m.length)
      return (m[Number(k[0])] ?? '') + k[1];
    return all;
  });
}
