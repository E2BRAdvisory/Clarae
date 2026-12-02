// The lines of a YAML document that the editor does not let anyone change: the marker and the system
// filters of a managed kanban (ADR-0072). The core puts them back anyway when a text is written
// (BasesAPI.WriteSource); this keeps the user from losing a line in the first place. Like the rest of
// the engine it lives in editor/source/ (ADR-0049).
import { EditorState, StateField, type Extension, type Text } from '@codemirror/state';
import { Decoration, EditorView, type DecorationSet } from '@codemirror/view';

/** A range of lines, 1-based and inclusive (the shape the core reports). */
export interface LockedLines {
  from: number;
  to: number;
}

interface Span {
  from: number;
  to: number;
}

/** The positions of the lines, clamped to the document (the core counts the lines of its own text). */
export function lockedSpans(doc: Text, lines: readonly LockedLines[]): Span[] {
  const out: Span[] = [];
  for (const r of lines) {
    if (r.from < 1 || r.to < r.from || r.from > doc.lines) continue;
    out.push({ from: doc.line(r.from).from, to: doc.line(Math.min(r.to, doc.lines)).to });
  }
  return out;
}

const touches = (spans: readonly Span[], from: number, to: number): boolean =>
  spans.some((s) => from <= s.to && to >= s.from);

const LOCKED_LINE = Decoration.line({
  class: 'cm-locked-line',
  attributes: { 'aria-readonly': 'true' },
});

/**
 * Locks lines: a change that touches one of them (typing in it, deleting across it, joining it with a
 * neighbour) is refused as a whole, and the lines are drawn apart. The locked positions follow the
 * edits made around them.
 */
export function lockedLines(lines: readonly LockedLines[]): Extension {
  const spans = StateField.define<Span[]>({
    create: (state) => lockedSpans(state.doc, lines),
    update: (value, tr) =>
      tr.docChanged
        ? value.map((s) => ({
            from: tr.changes.mapPos(s.from, 1),
            to: tr.changes.mapPos(s.to, -1),
          }))
        : value,
  });
  return [
    spans,
    EditorState.changeFilter.of((tr) => {
      const locked = tr.startState.field(spans);
      if (locked.length === 0) return true;
      let hit = false;
      tr.changes.iterChangedRanges((fromA, toA) => {
        if (touches(locked, fromA, toA)) hit = true;
      });
      return !hit;
    }),
    EditorView.decorations.compute([spans], (state): DecorationSet => {
      const marks = [];
      for (const s of state.field(spans)) {
        for (let n = state.doc.lineAt(s.from).number; n <= state.doc.lineAt(s.to).number; n++)
          marks.push(LOCKED_LINE.range(state.doc.line(n).from));
      }
      return Decoration.set(marks, true);
    }),
  ];
}
