import { describe, expect, it } from 'vitest';
import { EditorState } from '@codemirror/state';
import { lockedLines, lockedSpans } from './yamlLock';

const TEXT = [
  'clarae:',
  '  kind: kanban',
  'filters:',
  '  and:',
  "    - file.ext == 'md'",
  '    - x',
  'views: []',
].join('\n');
const make = (): EditorState =>
  EditorState.create({
    doc: TEXT,
    extensions: [
      lockedLines([
        { from: 1, to: 2 },
        { from: 5, to: 6 },
      ]),
    ],
  });
const at = (state: EditorState, line: number) => state.doc.line(line);

describe('lockedLines', () => {
  it('turns lines into positions and ignores ranges outside the document', () => {
    const spans = lockedSpans(make().doc, [
      { from: 1, to: 2 },
      { from: 6, to: 40 },
      { from: 30, to: 31 },
      { from: 0, to: 1 },
    ]);
    expect(spans).toHaveLength(2);
    expect(spans[0]).toEqual({ from: 0, to: at(make(), 2).to });
  });

  it('refuses typing in a locked line, at its start and at its end', () => {
    const s = make();
    for (const pos of [at(s, 1).from, at(s, 1).from + 3, at(s, 2).to, at(s, 5).to]) {
      const next = s.update({ changes: { from: pos, insert: 'x' } }).state;
      expect(next.doc.toString()).toBe(TEXT);
    }
  });

  it('refuses a deletion across a locked line and the joining of one with its neighbour', () => {
    const s = make();
    // From the line before to inside the locked one, and the line break right after it.
    expect(
      s.update({ changes: { from: at(s, 4).from, to: at(s, 5).from + 2 } }).state.doc.toString(),
    ).toBe(TEXT);
    expect(
      s.update({ changes: { from: at(s, 6).from - 1, to: at(s, 6).from } }).state.doc.toString(),
    ).toBe(TEXT);
    expect(
      s.update({ changes: { from: at(s, 2).to, to: at(s, 2).to + 1 } }).state.doc.toString(),
    ).toBe(TEXT);
    expect(s.update({ changes: { from: 0, to: s.doc.length } }).state.doc.toString()).toBe(TEXT);
  });

  it('lets the other lines change, and follows the locked ones when lines are added above them', () => {
    let s = make();
    s = s.update({ changes: { from: at(s, 3).from, insert: '# a comment\n' } }).state;
    expect(s.doc.toString()).toContain('# a comment');
    // The locked line moved down one line: it is still locked.
    const moved = s.doc.line(6);
    expect(moved.text).toContain("file.ext == 'md'");
    expect(s.update({ changes: { from: moved.to, insert: 'x' } }).state.doc.toString()).toBe(
      s.doc.toString(),
    );
    // And a line that is not locked can still be edited.
    const free = s.doc.line(8);
    expect(free.text).toBe('views: []');
    expect(s.update({ changes: { from: free.to, insert: 'y' } }).state.doc.line(8).text).toBe(
      'views: []y',
    );
  });

  it('locks nothing when no line is named', () => {
    const s = EditorState.create({ doc: TEXT, extensions: [lockedLines([])] });
    expect(s.update({ changes: { from: 0, insert: 'x' } }).state.doc.toString()).toBe('x' + TEXT);
  });
});
