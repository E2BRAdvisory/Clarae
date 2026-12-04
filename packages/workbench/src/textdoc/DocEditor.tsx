// The page view of the document editor: a ProseMirror view on sheets of the size of the document's
// section, a toolbar over it, and the glue to the tab's save pipeline. The view lives outside React
// (React only renders the frame and the toolbar), so typing never re-renders the document.
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { useTranslation } from 'react-i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import type { Command } from '@milkdown/kit/prose/state';
import { EditorView } from '@milkdown/kit/prose/view';
import { api, type OfficeModel } from '../app/api';
import { registerExporter } from '../office/exporters';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { openExternal } from '../util/external';
import { sessionSerializer, transformPastedHtml } from './clipboard';
import { docExporter } from './exporter';
import { createState, insertImage, normalizeUrl, setLink, toolbarState } from './editing';
import { isOpenable } from './url';
import { ImageView } from './imageView';
import { twipToPx } from './schema';
import { ImageStore, type DocSession } from './session';
import { Toolbar } from './Toolbar';

const A4 = { pageW: 11906, pageH: 16838, margin: 1440 };
const IMAGE_TYPES: Record<string, string> = {
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  gif: 'image/gif',
  bmp: 'image/bmp',
  tif: 'image/tiff',
  tiff: 'image/tiff',
};

/** The content type of a picked file: the browser's, else from the extension. */
export function imageType(file: { name: string; type: string }): string {
  if (file.type) return file.type;
  return IMAGE_TYPES[file.name.split('.').pop()?.toLowerCase() ?? ''] ?? '';
}

interface Props {
  vaultId: string;
  /** The vault path of the file, for the export commands. */
  path: string;
  session: DocSession;
  res: OfficeModel.DocxOpenResult;
  initial: PMNode;
  /** The document cannot be changed: protective read-only (the engine's or the vault's). */
  locked: boolean;
  /** Called after every transaction that changed the document. */
  onDoc: (doc: PMNode) => void;
  onSave: () => void;
}

export function DocEditor({ vaultId, path, session, res, initial, locked, onDoc, onSave }: Props) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const imagesRef = useRef<ImageStore | null>(null);
  // The latest callbacks and flag, read by the view's handlers without rebuilding the view.
  const live = useRef({ locked, onDoc, onSave });
  useEffect(() => {
    live.current = { locked, onDoc, onSave };
  });

  const initialState = useMemo(() => createState(initial), [initial]);
  const [state, setState] = useState(initialState);
  const [zoom, setZoom] = useState(100);
  const [pages, setPages] = useState(1);
  const [notice, setNotice] = useState('');
  const ui = useMemo(() => toolbarState(state), [state]);

  const s = res.section;
  const page = {
    w: s.pageW > 0 ? s.pageW : A4.pageW,
    h: s.pageH > 0 ? s.pageH : A4.pageH,
    top: s.marginTop >= 0 && s.pageW > 0 ? s.marginTop : A4.margin,
    right: s.pageW > 0 ? s.marginRight : A4.margin,
    bottom: s.pageW > 0 ? s.marginBottom : A4.margin,
    left: s.pageW > 0 ? s.marginLeft : A4.margin,
  };
  const pageHeightPx = twipToPx(page.h);

  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const images = new ImageStore(session.token);
    imagesRef.current = images;
    const view: EditorView = new EditorView(el, {
      state: initialState,
      editable: () => !live.current.locked,
      attributes: {
        role: 'textbox',
        'aria-multiline': 'true',
        'aria-label': t('office.textdoc.editor'),
      },
      nodeViews: { image: (node) => new ImageView(node, images) },
      dispatchTransaction(tr) {
        // Protective read-only: no command, shortcut or paste may change the document.
        if (live.current.locked && tr.docChanged) return;
        const before = view.state;
        const next = before.apply(tr);
        view.updateState(next);
        setState(next);
        if (next.doc !== before.doc) live.current.onDoc(next.doc);
      },
      clipboardSerializer: sessionSerializer(session.token),
      transformPastedHTML: (html) => transformPastedHtml(html, session.token),
      handleKeyDown(_v, event) {
        // Ctrl/Cmd+S saves now, as everywhere in the workbench (the pipeline's flush)
        if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
          event.preventDefault();
          live.current.onSave();
          return true;
        }
        return false;
      },
      handleDOMEvents: {
        click(v, event) {
          const a = (event.target as Element | null)?.closest?.('a[href]');
          if (!a) return false;
          // A link is edited like text; Ctrl/Cmd+click (or a read-only document) opens it.
          event.preventDefault();
          const href = a.getAttribute('href') ?? '';
          // never an address the engine would not have written (javascript:, data:, tel:...)
          if ((event.ctrlKey || event.metaKey || !v.editable) && isOpenable(href))
            openExternal(href);
          return true;
        },
      },
    });
    viewRef.current = view;
    return () => {
      viewRef.current = null;
      view.destroy();
      imagesRef.current = null;
      images.dispose();
    };
    // t is stable per language; the view is rebuilt only with the session (a reload from disk).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, initialState]);

  // What the export commands (textdoc:export-pdf, textdoc:export-md) act on while this tab is in front.
  useEffect(
    () =>
      registerExporter(
        docExporter({
          vaultId,
          path,
          doc: () => viewRef.current?.state.doc ?? null,
          images: () => imagesRef.current,
        }),
      ),
    [vaultId, path],
  );

  useEffect(() => {
    // editable is read through live: setProps makes the view ask again.
    viewRef.current?.setProps({ editable: () => !live.current.locked });
  }, [locked]);

  // Pages are a guide (the real pagination is the office suite's): the height of the text over the
  // height of a sheet, counted after a pause in typing so the layout is not read at every key.
  useEffect(() => {
    const id = setTimeout(() => {
      const h = host.current?.offsetHeight ?? 0;
      setPages(Math.max(1, Math.round(h / pageHeightPx)));
    }, 250);
    return () => clearTimeout(id);
  }, [state.doc, pageHeightPx]);

  const run = useCallback((cmd: Command) => {
    const view = viewRef.current;
    if (!view) return;
    cmd(view.state, view.dispatch, view);
    view.focus();
  }, []);

  const onLink = async (): Promise<void> => {
    const view = viewRef.current;
    if (!view) return;
    const input = await dialog.prompt(
      t('office.textdoc.linkTitle'),
      toolbarState(view.state).link ?? '',
      t('office.textdoc.linkLabel'),
    );
    if (input === null) return;
    if (input.trim() === '') return run(setLink(null));
    const href = normalizeUrl(input);
    if (href === null) return setNotice(t('office.textdoc.linkInvalid'));
    run(setLink(href));
  };

  const onImage = async (file: File): Promise<void> => {
    try {
      const bytes = new Uint8Array(await file.arrayBuffer());
      const type = imageType(file);
      const added = await api.docx.addDocxImage(session.token, encodeBase64(bytes), type);
      // The size in points; a picture wider than the text is scaled to it.
      const contentPt = Math.max(72, (page.w - page.left - page.right) / 20);
      let width = added.width > 0 ? added.width : 240;
      let height = added.height > 0 ? added.height : (width * 2) / 3;
      if (width > contentPt) {
        height = (height * contentPt) / width;
        width = contentPt;
      }
      imagesRef.current?.prime(added.rId, bytes, type);
      run(insertImage({ rId: added.rId, width, height, alt: file.name }));
    } catch (e) {
      setNotice(errorMessage(e));
    }
  };

  const vars = {
    '--td-page-w': twipToPx(page.w) + 'px',
    '--td-page-h': pageHeightPx + 'px',
    '--td-mt': twipToPx(page.top) + 'px',
    '--td-mr': twipToPx(page.right) + 'px',
    '--td-mb': twipToPx(page.bottom) + 'px',
    '--td-ml': twipToPx(page.left) + 'px',
  } as CSSProperties;

  return (
    <div className="td-root">
      <Toolbar
        ui={ui}
        styles={res.styles ?? []}
        disabled={locked}
        zoom={zoom}
        pages={pages}
        run={run}
        onLink={() => void onLink()}
        onImage={(f) => void onImage(f)}
        onZoom={setZoom}
      />
      {notice !== '' && (
        <div className="banner" role="alert">
          <span>{notice}</span>
          <button onClick={() => setNotice('')}>{t('office.textdoc.dismiss')}</button>
        </div>
      )}
      <div className="td-scroll">
        <div className="td-zoom" style={{ zoom: zoom / 100 }}>
          <div className="td-paper" ref={host} style={vars} data-testid="textdoc-paper" />
        </div>
      </div>
    </div>
  );
}
