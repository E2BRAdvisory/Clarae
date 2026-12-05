// A header or a footer of the page (ADR-0080): a ProseMirror view with the schema and the keys of the
// body, over or under the text. It shows the part the file has; a double click (or Enter on the zone) makes
// it editable and Escape leaves it. A part with content the editor cannot rewrite (`locked`) is shown as
// a notice and kept as it is. The history of a part is its own: undo inside it never touches the body.
import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import { EditorView } from '@milkdown/kit/prose/view';
import { sessionSerializer, transformPastedHtml, withoutReview } from './clipboard';
import { createState } from './editing';
import {
  hasImage,
  partChanged,
  partDocOf,
  withoutImages,
  type HFKind,
  type HFPart,
} from './headerFooter';
import { ImageView } from './imageView';
import type { ImageStore } from './session';

interface Props {
  kind: HFKind;
  /** The part to show: the one of the slot on show, or the one being edited. */
  part: HFPart;
  /** Changes with the slot: the view is built again for another part. */
  viewKey: string;
  /** The document cannot be changed (protected file, read-only vault). */
  locked: boolean;
  editing: boolean;
  token: string;
  images: ImageStore | null;
  onEnter: () => void;
  onExit: () => void;
  /** After every transaction of the part, with the new state: the editor re-reads its toolbar. */
  onTransaction: (view: EditorView, docChanged: boolean) => void;
  /** The part got the keyboard focus (the editor's toolbar then acts on it). */
  onFocus: (view: EditorView) => void;
  /** The view is built or gone (the editor needs it to run commands while the part has the focus). */
  onView: (view: EditorView | null) => void;
}

export function HeaderFooterZone(p: Props) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const live = useRef(p);
  useEffect(() => {
    live.current = p;
  });
  const label = t(`office.textdoc.hf.${p.kind}`);
  const initial = useMemo<PMNode | null>(
    () => (p.part.locked ? null : partDocOf(p.part)),
    // the document is read once per view: later edits live in the view
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [p.viewKey, p.part.locked],
  );

  useEffect(() => {
    const el = host.current;
    if (!el || !initial) return;
    const view: EditorView = new EditorView(el, {
      state: createState(initial),
      editable: () => live.current.editing && !live.current.locked && !live.current.part.locked,
      attributes: {
        role: 'textbox',
        'aria-multiline': 'true',
        'aria-label': label,
      },
      nodeViews: {
        image: (node, v, getPos) =>
          live.current.images
            ? new ImageView(node, live.current.images, v, getPos)
            : new ImageView(node, {
                get: () => Promise.reject(new Error('no pictures')),
              } as unknown as ImageStore),
      },
      dispatchTransaction(tr) {
        if (!live.current.editing && tr.docChanged) return;
        const next = view.state.apply(tr);
        // a picture cannot live here (the engine would refuse every later save): whatever brings one in is dropped
        if (tr.docChanged && hasImage(next.doc)) return;
        view.updateState(next);
        live.current.onTransaction(view, tr.docChanged);
      },
      // pasted and dropped content (the same hook) loses its pictures
      transformPasted: (slice) => withoutReview(withoutImages(slice)),
      clipboardSerializer: sessionSerializer(p.token),
      transformPastedHTML: (html) => transformPastedHtml(html, live.current.token),
      handleKeyDown(_v, event) {
        if (event.key === 'Escape') {
          event.preventDefault();
          live.current.onExit();
          return true;
        }
        return false;
      },
    });
    viewRef.current = view;
    const focused = (): void => live.current.onFocus(view);
    view.dom.addEventListener('focusin', focused);
    live.current.onView(view);
    if (live.current.editing) view.focus();
    return () => {
      viewRef.current = null;
      view.dom.removeEventListener('focusin', focused);
      live.current.onView(null);
      view.destroy();
    };
    // built once per part on show; the label is stable per language
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initial]);

  // the view asks "editable?" again when the zone becomes editable or stops being so
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.setProps({
      editable: () => live.current.editing && !live.current.locked && !live.current.part.locked,
    });
    if (p.editing) view.focus();
  }, [p.editing, p.locked, p.part.locked]);

  return (
    <div
      className={`td-hf td-${p.kind}${p.editing ? ' td-hf-editing' : ''}`}
      role="region"
      aria-label={label}
      data-testid={`textdoc-${p.kind}`}
      tabIndex={p.editing ? -1 : 0}
      onDoubleClick={() => {
        if (!p.locked && !p.part.locked) p.onEnter();
      }}
      onKeyDown={(e) => {
        if (
          !p.editing &&
          e.key === 'Enter' &&
          e.target === e.currentTarget &&
          !p.locked &&
          !p.part.locked
        ) {
          e.preventDefault();
          p.onEnter();
        }
      }}
    >
      {p.part.locked ? (
        <p className="td-hf-locked muted">{t('office.textdoc.hf.lockedPart', { kind: label })}</p>
      ) : (
        <>
          <div ref={host} className="td-hf-body" />
          {!p.part.present && !p.editing && !p.locked && !partChanged(p.part) && (
            <p className="td-hf-empty muted" aria-hidden="true">
              {t('office.textdoc.hf.empty', { kind: label })}
            </p>
          )}
        </>
      )}
    </div>
  );
}
