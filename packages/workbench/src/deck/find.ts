// Find and replace over the text of a deck (ADR-0080): the shapes' text (groups and table cells too) and
// the speaker notes, slide by slide in reading order. A match lies inside one paragraph. Replacing all is a
// pure function of the model, so the action makes it one undo step. Fields (the slide number) are not text:
// no query matches them.
import { expandMatch, queryRegex } from '../office/queryRegex';
import type { FindQuery } from '../office/types';
import type { Deck, Paragraph, Run, Shape, TextBody } from './model';

export type Target =
  | { t: 'para'; shapeId: number; cell?: [number, number]; para: number }
  | { t: 'note'; line: number };

export interface Match {
  slideId: string;
  target: Target;
  start: number;
  end: number;
}

const MAX_MATCHES = 20_000;
const FIELD = '\x00';

const searchText = (p: Paragraph): string =>
  p.runs
    .map((r) =>
      r.break ? '\n' : r.field ? FIELD.repeat(Math.max((r.text ?? '').length, 1)) : (r.text ?? ''),
    )
    .join('');

const runLength = (r: Run): number =>
  r.break ? 1 : r.field ? Math.max((r.text ?? '').length, 1) : (r.text ?? '').length;

interface Body {
  shapeId: number;
  cell?: [number, number];
  body: TextBody;
}

function* bodies(shapes: Shape[]): Generator<Body> {
  for (const s of shapes) {
    if (s.text) yield { shapeId: s.id, body: s.text };
    if (s.table)
      for (const [ri, row] of s.table.rows.entries())
        for (const [ci, c] of row.cells.entries())
          if (!c.hMerge && !c.vMerge) yield { shapeId: s.id, cell: [ri, ci], body: c.text };
    if (s.children) yield* bodies(s.children);
  }
}

const sameTarget = (a: Target, b: Target): boolean =>
  a.t === 'note' && b.t === 'note'
    ? a.line === b.line
    : a.t === 'para' &&
      b.t === 'para' &&
      a.shapeId === b.shapeId &&
      a.para === b.para &&
      a.cell?.[0] === b.cell?.[0] &&
      a.cell?.[1] === b.cell?.[1];

/** The stretches of a text between the placeholders of fields, with where each starts. */
function segments(text: string): { start: number; text: string }[] {
  const out: { start: number; text: string }[] = [];
  const re = new RegExp(`[^${FIELD}]+`, 'g');
  for (let m = re.exec(text); m; m = re.exec(text)) out.push({ start: m.index, text: m[0] });
  return out;
}

/** Every match of the query in reading order. Throws for a regular expression that is not valid. */
export function findMatches(deck: Deck, q: FindQuery): Match[] {
  if (q.text === '') return [];
  const re = queryRegex(q);
  const out: Match[] = [];
  const scan = (text: string, slideId: string, target: Target): void => {
    // a field is not text: no match reaches into one, each stretch of text between fields is searched on its own
    for (const seg of segments(text)) {
      re.lastIndex = 0;
      for (let m = re.exec(seg.text); m && out.length < MAX_MATCHES; m = re.exec(seg.text)) {
        if (m[0] === '') {
          re.lastIndex++;
          continue;
        }
        out.push({
          slideId,
          target,
          start: seg.start + m.index,
          end: seg.start + m.index + m[0].length,
        });
      }
    }
  };
  for (const slide of deck.slides) {
    for (const b of bodies(slide.shapes))
      b.body.paragraphs.forEach((p, para) =>
        scan(searchText(p), slide.id, {
          t: 'para',
          shapeId: b.shapeId,
          para,
          ...(b.cell ? { cell: b.cell } : {}),
        }),
      );
    slide.notes.forEach((line, i) => scan(line, slide.id, { t: 'note', line: i }));
  }
  return out;
}

interface Range {
  start: number;
  end: number;
  text: string;
}

/** The paragraph with the ranges replaced (from the last, so the offsets before stay true). */
export function replaceInParagraph(p: Paragraph, ranges: Range[]): Paragraph {
  let runs = p.runs;
  for (const r of [...ranges].sort((a, b) => b.start - a.start)) {
    const next: Run[] = [];
    let at = 0;
    let placed = false;
    for (const run of runs) {
      const len = runLength(run);
      const a = at;
      const b = at + len;
      at = b;
      if (b <= r.start || a >= r.end) {
        next.push(run);
        continue;
      }
      if (run.break || run.field) continue; // a line break inside the match goes with it
      const text = run.text ?? '';
      const head = text.slice(0, Math.max(r.start - a, 0));
      const tail = text.slice(Math.min(r.end - a, len));
      if (!placed) {
        placed = true;
        next.push({ ...run, text: head + r.text + (r.end <= b ? tail : '') });
      } else if (tail !== '') next.push({ ...run, text: tail });
    }
    runs = next;
  }
  return { ...p, runs: runs.filter((r) => r.break || r.field || (r.text ?? '') !== '') };
}

const mapBody = (body: TextBody, para: number, fn: (p: Paragraph) => Paragraph): TextBody => ({
  ...body,
  paragraphs: body.paragraphs.map((p, i) => (i === para ? fn(p) : p)),
});

function mapShapeTarget(
  shapes: Shape[],
  t: Target & { t: 'para' },
  fn: (p: Paragraph) => Paragraph,
): Shape[] {
  return shapes.map((s) => {
    if (s.id === t.shapeId) {
      if (t.cell && s.table) {
        const [ri, ci] = t.cell;
        return {
          ...s,
          table: {
            ...s.table,
            rows: s.table.rows.map((row, r) =>
              r !== ri
                ? row
                : {
                    ...row,
                    cells: row.cells.map((c, k) =>
                      k !== ci ? c : { ...c, text: mapBody(c.text, t.para, fn) },
                    ),
                  },
            ),
          },
        };
      }
      return s.text ? { ...s, text: mapBody(s.text, t.para, fn) } : s;
    }
    return s.children ? { ...s, children: mapShapeTarget(s.children, t, fn) } : s;
  });
}

/** The replacement of one match: the search is run again on its stretch of text, from the match, so the groups are the ones it found. */
function expansion(q: FindQuery, re: RegExp, text: string, m: Match, replacement: string): string {
  if (!q.regex) return replacement;
  const seg = segments(text).find((s) => s.start <= m.start && m.start < s.start + s.text.length);
  if (!seg) return replacement;
  re.lastIndex = m.start - seg.start;
  const e = re.exec(seg.text);
  return e && e.index === m.start - seg.start ? expandMatch(q, e, replacement) : replacement;
}

/**
 * The deck with the matches replaced: all of them, or only `only` (the current one). `count` is how many
 * were replaced.
 */
export function replaceMatches(
  deck: Deck,
  q: FindQuery,
  replacement: string,
  only?: Match,
): { deck: Deck; count: number } {
  const re = queryRegex(q);
  const all = findMatches(deck, q).filter(
    (m) =>
      !only ||
      (m.slideId === only.slideId && sameTarget(m.target, only.target) && m.start === only.start),
  );
  if (all.length === 0) return { deck, count: 0 };
  const textOf = (slideId: string, t: Target): string => {
    const slide = deck.slides.find((s) => s.id === slideId)!;
    if (t.t === 'note') return slide.notes[t.line] ?? '';
    for (const b of bodies(slide.shapes))
      if (b.shapeId === t.shapeId && b.cell?.[0] === t.cell?.[0] && b.cell?.[1] === t.cell?.[1]) {
        const p = b.body.paragraphs[t.para];
        return p ? searchText(p) : '';
      }
    return '';
  };
  const slides = deck.slides.map((slide) => {
    const mine = all.filter((m) => m.slideId === slide.id);
    if (mine.length === 0) return slide;
    let next = slide;
    // one transformation per paragraph or note line, with all of its matches
    const groups: Match[][] = [];
    for (const m of mine) {
      const g = groups.find((x) => sameTarget(x[0]!.target, m.target));
      if (g) g.push(m);
      else groups.push([m]);
    }
    for (const g of groups) {
      const t = g[0]!.target;
      const src = textOf(slide.id, t);
      const ranges = g.map((m) => ({
        start: m.start,
        end: m.end,
        text: expansion(q, re, src, m, replacement),
      }));
      if (t.t === 'note') {
        const line = next.notes[t.line] ?? '';
        const out = [...ranges]
          .sort((a, b) => b.start - a.start)
          .reduce((s, r) => s.slice(0, r.start) + r.text + s.slice(r.end), line);
        next = { ...next, notes: next.notes.map((n, i) => (i === t.line ? out : n)) };
      } else {
        next = {
          ...next,
          shapes: mapShapeTarget(next.shapes, t, (p) => replaceInParagraph(p, ranges)),
        };
      }
    }
    return next;
  });
  return { deck: { ...deck, slides }, count: all.length };
}
