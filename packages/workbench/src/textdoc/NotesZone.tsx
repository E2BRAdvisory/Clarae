// The notes area of the page (ADR-0080, wave 2): the footnotes under the text and the endnotes at the end of
// the document, each a small editor with the schema of the body, numbered as the references are. The notes
// the body refers to are listed in the order of the references; a note has no list of its own to delete from:
// deleting its reference in the text deletes it. A locked note (content the editor cannot rewrite) is shown
// as read-only and kept as it is.
import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { EditorView } from '@milkdown/kit/prose/view';
import { sessionSerializer, transformPastedHtml, withoutReview } from './clipboard';
import { createState } from './editing';
import { noteLabel, type NoteKind, type NoteModel } from './notes';
import { withoutImages } from './headerFooter';

interface NoteProps {
  kind: NoteKind;
  note: NoteModel;
  number: number;
  locked: boolean;
  token: string;
  /** Changes when the session is replaced, so the view is built again. */
  viewKey: string;
  onChange: (kind: NoteKind, id: string, doc: PMNode) => void;
  /** The note got the focus: the toolbar then acts on it. */
  onFocus: (view: EditorView) => void;
  onTransaction: (view: EditorView) => void;
  onView: (id: string, view: EditorView | null) => void;
}

function NoteEditor(p: NoteProps) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const live = useRef(p);
  useEffect(() => {
    live.current = p;
  });
  const label = t(`office.textdoc.notes.${p.kind}`, { number: noteLabel(p.kind, p.number) });
  // the note's text is read once per view: later edits live in the view
  const initial = p.note.doc;
  useEffect(() => {
    const el = host.current;
    if (!el || !initial) return;
    const view: EditorView = new EditorView(el, {
      state: createState(initial),
      editable: () => !live.current.locked && !live.current.note.locked,
      attributes: { role: 'textbox', 'aria-multiline': 'true', 'aria-label': label },
      dispatchTransaction(tr) {
        if (live.current.locked && tr.docChanged) return;
        const next = view.state.apply(tr);
        view.updateState(next);
        if (tr.docChanged) live.current.onChange(live.current.kind, live.current.note.id, next.doc);
        live.current.onTransaction(view);
      },
      // a picture cannot live in a note (the engine would refuse the save): pasted content loses its pictures
      transformPasted: (slice) => withoutReview(withoutImages(slice)),
      clipboardSerializer: sessionSerializer(p.token),
      transformPastedHTML: (html) => transformPastedHtml(html, live.current.token),
    });
    viewRef.current = view;
    const focused = (): void => live.current.onFocus(view);
    view.dom.addEventListener('focusin', focused);
    live.current.onView(p.note.id, view);
    return () => {
      view.dom.removeEventListener('focusin', focused);
      live.current.onView(p.note.id, null);
      viewRef.current = null;
      view.destroy();
    };
    // built once per note and session; the label is stable per language
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.note.id, p.viewKey, initial === null]);

  useEffect(() => {
    // the view asks "editable?" again when the document becomes (un)locked
    viewRef.current?.setProps({
      editable: () => !live.current.locked && !live.current.note.locked,
    });
  }, [p.locked]);

  return (
    <li className="td-note" data-note-kind={p.kind} data-testid={`textdoc-note-${p.kind}`}>
      <span className="td-note-num" aria-hidden="true">
        {noteLabel(p.kind, p.number)}
      </span>
      {p.note.locked ? (
        <p className="td-note-locked muted">{t('office.textdoc.notes.lockedNote')}</p>
      ) : (
        <div ref={host} className="td-note-body" data-note-body={p.note.id} />
      )}
    </li>
  );
}

export function NotesZone({
  notes,
  locked,
  token,
  viewKey,
  kind,
  onChange,
  onFocus,
  onTransaction,
  onView,
}: {
  kind: NoteKind;
  /** The notes the body refers to, with their numbers. */
  notes: readonly { note: NoteModel; number: number }[];
  locked: boolean;
  token: string;
  viewKey: string;
  onChange: NoteProps['onChange'];
  onFocus: NoteProps['onFocus'];
  onTransaction: NoteProps['onTransaction'];
  onView: NoteProps['onView'];
}) {
  const { t } = useTranslation();
  const list = useMemo(() => notes, [notes]);
  if (list.length === 0) return null;
  return (
    <section
      className={`td-notes td-notes-${kind}`}
      aria-label={t(`office.textdoc.notes.${kind}s`)}
      data-testid={`textdoc-notes-${kind}`}
    >
      <ol className="td-notes-list">
        {list.map(({ note, number }) => (
          <NoteEditor
            key={note.id}
            kind={kind}
            note={note}
            number={number}
            locked={locked}
            token={token}
            viewKey={viewKey}
            onChange={onChange}
            onFocus={onFocus}
            onTransaction={onTransaction}
            onView={onView}
          />
        ))}
      </ol>
    </section>
  );
}
