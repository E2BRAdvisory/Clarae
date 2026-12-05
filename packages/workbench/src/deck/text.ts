// Formatting of the text of a shape (ADR-0080): marks of the runs and properties of the paragraphs over a
// range of the shape's plain text (the offsets of plainText: paragraphs joined by a newline), or over all of
// it. Pure functions on the model: the actions (actions.ts) turn them into undoable steps.
import {
  levelOf,
  paragraphText,
  resolveRun,
  type Bullet,
  type Deck,
  type Paragraph,
  type Run,
  type Spacing,
  type Shape,
  type TextBody,
} from './model';

/** A range of plain-text offsets; null is the whole text. */
export type TextRange = { from: number; to: number } | null;

/** Marks of a run a patch sets; null takes the mark off (the run inherits again). */
export interface RunPatch {
  bold?: boolean | null;
  italic?: boolean | null;
  underline?: boolean | null;
  strike?: boolean | null;
  color?: Run['color'] | null;
  size?: number | null;
  font?: string | null;
}

/** Properties of a paragraph a patch sets; null takes the property off. */
export interface ParagraphPatch {
  align?: string | null;
  level?: number | null;
  bullet?: Bullet | null;
  marL?: number | null;
  indent?: number | null;
  lineSpacing?: Spacing | null;
  spaceBefore?: Spacing | null;
  spaceAfter?: Spacing | null;
}

const MARK_KEYS = ['bold', 'italic', 'underline', 'strike', 'color', 'size', 'font'] as const;

function withPatch<T extends object>(target: T, patch: Record<string, unknown>): T {
  const out = { ...target } as Record<string, unknown>;
  let changed = false;
  for (const [k, v] of Object.entries(patch)) {
    if (v === undefined) continue;
    if (v === null) {
      if (k in out) changed = true;
      delete out[k];
    } else if (JSON.stringify(out[k]) !== JSON.stringify(v)) {
      out[k] = v;
      changed = true;
    }
  }
  return changed ? (out as T) : target;
}

const runLength = (r: Run): number => (r.break ? 1 : (r.text ?? '').length);

/** Whether two runs carry the same marks (so that they can be one). */
function sameMarks(a: Run, b: Run): boolean {
  if (a.break || b.break || a.field || b.field) return false;
  return (
    MARK_KEYS.every((k) => JSON.stringify(a[k]) === JSON.stringify(b[k])) &&
    Object.keys(a).every((k) => k === 'text' || (MARK_KEYS as readonly string[]).includes(k))
  );
}

function mergeRuns(runs: Run[]): Run[] {
  const out: Run[] = [];
  for (const r of runs) {
    const last = out[out.length - 1];
    if (last && sameMarks(last, r))
      out[out.length - 1] = { ...last, text: (last.text ?? '') + (r.text ?? '') };
    else out.push(r);
  }
  return out;
}

/**
 * The paragraphs overlapping the range have the runs inside it patched (a run is cut at the ends of the
 * range). A collapsed range (a caret) takes its whole paragraph; null takes every paragraph. A paragraph
 * with no runs is left alone: the model carries no marks for an empty line.
 */
export function mapRunsIn(
  body: TextBody,
  range: TextRange,
  fn: (r: Run, p: Paragraph) => Run,
): TextBody {
  let pos = 0;
  let changed = false;
  const paragraphs = body.paragraphs.map((p) => {
    const start = pos;
    const end = start + paragraphText(p).length;
    pos = end + 1;
    const collapsed = range !== null && range.from === range.to;
    const lo = range === null || collapsed ? start : range.from;
    const hi = range === null || collapsed ? end : range.to;
    const touches =
      range === null ||
      (collapsed ? range.from >= start && range.from <= end : lo < end && hi > start);
    if (!touches) return p;
    let at = start;
    const runs: Run[] = [];
    for (const r of p.runs) {
      const len = runLength(r);
      const a = at;
      const b = at + len;
      at = b;
      if (r.break) {
        runs.push(r);
        continue;
      }
      const outside = len > 0 ? hi <= a || lo >= b : hi < a || lo > a;
      if (outside) {
        runs.push(r);
        continue;
      }
      if (r.field || len === 0 || (lo <= a && hi >= b)) {
        runs.push(fn(r, p));
        continue;
      }
      const text = r.text ?? '';
      const i = Math.max(lo - a, 0);
      const j = Math.min(hi - a, len);
      if (i > 0) runs.push({ ...r, text: text.slice(0, i) });
      runs.push(fn({ ...r, text: text.slice(i, j) }, p));
      if (j < len) runs.push({ ...r, text: text.slice(j) });
    }
    const merged = mergeRuns(runs);
    if (merged.length === p.runs.length && merged.every((r, i) => r === p.runs[i])) return p;
    changed = true;
    return { ...p, runs: merged };
  });
  return changed ? { ...body, paragraphs } : body;
}

/** The marks of a patch over the range (see mapRunsIn). */
export function patchRuns(body: TextBody, range: TextRange, patch: RunPatch): TextBody {
  return mapRunsIn(body, range, (r) => withPatch(r, patch as Record<string, unknown>));
}

/** The paragraphs the range touches (all of them for null; the caret's for a collapsed range). */
export function patchParagraphs(
  body: TextBody,
  range: TextRange,
  fn: (p: Paragraph) => Paragraph,
): TextBody {
  let pos = 0;
  let changed = false;
  const paragraphs = body.paragraphs.map((p) => {
    const start = pos;
    const end = start + paragraphText(p).length;
    pos = end + 1;
    const hit =
      range === null ||
      (range.from === range.to
        ? range.from >= start && range.from <= end
        : range.from <= end && range.to > start);
    if (!hit) return p;
    const n = fn(p);
    if (n !== p) changed = true;
    return n;
  });
  return changed ? { ...body, paragraphs } : body;
}

export const patchParagraph = (p: Paragraph, patch: ParagraphPatch): Paragraph =>
  withPatch(p, patch as Record<string, unknown>);

/** The step of an indent level, in EMU (a quarter inch: what the layouts use). */
export const LEVEL_STEP = 342900;

export const BULLET_CHAR: Bullet = { type: 'char', char: '•' };
export const BULLET_NUMBER: Bullet = { type: 'auto', auto: 'arabicPeriod' };

/** Whether a paragraph shows a marker, its own or the one its level gives. */
export function hasBullet(shape: Shape, p: Paragraph): boolean {
  const b = p.bullet ?? levelOf(shape, p.level ?? 0).bullet;
  return !!b && b.type !== 'none';
}

/** A paragraph given a list marker: a text box has no hanging indent of its own, so one is added. */
export function withBullet(p: Paragraph, bullet: Bullet | null, inherited: boolean): Paragraph {
  if (bullet === null) return patchParagraph(p, { bullet: { type: 'none' } });
  const level = p.level ?? 0;
  const patch: ParagraphPatch = { bullet };
  if (!inherited) {
    patch.marL = p.marL ?? LEVEL_STEP * (level + 1);
    patch.indent = p.indent ?? -LEVEL_STEP;
  }
  return patchParagraph(p, patch);
}

/** The paragraph one level deeper or shallower (0 to 8); its own margin moves with it. */
export function shiftLevel(p: Paragraph, by: number): Paragraph {
  const level = Math.min(8, Math.max(0, (p.level ?? 0) + by));
  if (level === (p.level ?? 0)) return p;
  const patch: ParagraphPatch = { level: level === 0 ? null : level };
  if (p.marL !== undefined) patch.marL = Math.max(0, p.marL + by * LEVEL_STEP);
  return patchParagraph(p, patch);
}

// ---- reading the format of a selection ---------------------------------------------------------------

export interface TextSnapshot {
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  /** Hex without '#'. */
  color: string;
  font: string;
  /** Hundredths of a point. */
  size: number;
  align: 'left' | 'center' | 'right' | 'justify' | null;
  bullet: 'char' | 'auto' | 'none';
  level: number;
  /** Absent: inherited (single). */
  lineSpacing: Spacing | undefined;
  spaceBefore: Spacing | undefined;
  spaceAfter: Spacing | undefined;
  /** What the paragraph's level gives it where it has no spacing of its own (shown as "inherited"). */
  inherited: { lineSpacing?: Spacing; spaceBefore?: Spacing; spaceAfter?: Spacing };
  /** The theme color of the text (a scheme name, aliases resolved), '' for a fixed or an automatic color. */
  colorScheme: string;
}

const SCHEME_NAME: Record<string, string> = { tx1: 'dk1', tx2: 'dk2', bg1: 'lt1', bg2: 'lt2' };

const ALIGN_OUT: Record<string, TextSnapshot['align']> = {
  l: 'left',
  ctr: 'center',
  r: 'right',
  just: 'justify',
};

/** A spacing as a short text for a label: "×1.5" (a multiple of the line), "20%" or "12 pt". */
export function spacingLabel(s: Spacing, multiple: boolean): string {
  if (s.pts !== undefined) return `${Math.round(s.pts) / 100} pt`;
  const pct = s.pct ?? 0;
  return multiple ? `×${Math.round(pct / 1000) / 100}` : `${Math.round(pct / 100) / 10}%`;
}

const schemeOf = (c: Run['color']): string =>
  c?.scheme ? (SCHEME_NAME[c.scheme] ?? c.scheme) : '';

/** What the first run of the range looks like (inherited marks resolved), for the toolbar. */
export function snapshot(deck: Deck, shape: Shape, range: TextRange): TextSnapshot {
  const body = shape.text;
  let pos = 0;
  let para: Paragraph | undefined;
  let run: Run | undefined;
  for (const p of body?.paragraphs ?? []) {
    const start = pos;
    const end = start + paragraphText(p).length;
    pos = end + 1;
    const hit =
      range === null ||
      (range.from === range.to
        ? range.from >= start && range.from <= end
        : range.from <= end && range.to > start);
    if (!hit) continue;
    para = para ?? p;
    run = p.runs.find((r) => !r.break);
    if (run) {
      para = p;
      break;
    }
  }
  para = para ?? body?.paragraphs[0];
  const lvl = levelOf(shape, para?.level ?? 0);
  const rs = resolveRun(deck.theme, lvl, run ?? {});
  const bullet = para?.bullet ?? lvl.bullet;
  return {
    bold: rs.bold,
    italic: rs.italic,
    underline: rs.underline,
    strike: rs.strike,
    color: rs.color.replace('#', '').toUpperCase(),
    font: run?.font ?? lvl.font ?? '',
    size: rs.size,
    align: ALIGN_OUT[para?.align ?? lvl.align ?? 'l'] ?? 'left',
    bullet: bullet && bullet.type !== 'none' ? (bullet.type === 'auto' ? 'auto' : 'char') : 'none',
    level: para?.level ?? 0,
    lineSpacing: para?.lineSpacing,
    spaceBefore: para?.spaceBefore,
    spaceAfter: para?.spaceAfter,
    inherited: {
      ...(lvl.lineSpacing ? { lineSpacing: lvl.lineSpacing } : {}),
      ...(lvl.spaceBefore ? { spaceBefore: lvl.spaceBefore } : {}),
      ...(lvl.spaceAfter ? { spaceAfter: lvl.spaceAfter } : {}),
    },
    colorScheme: schemeOf(run?.color ?? lvl.color),
  };
}
