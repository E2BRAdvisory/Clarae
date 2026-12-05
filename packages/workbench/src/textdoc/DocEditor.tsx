// The page view of the document editor: a ProseMirror view on sheets of the size of the document's
// section, a toolbar over it, and the glue to the tab's save pipeline. The view lives outside React
// (React only renders the frame and the toolbar), so typing never re-renders the document.
//
// Besides the body, the page holds the header and the footer (their own views, HeaderFooterZone), and
// the editor keeps the styles and the headers and footers the user changed: an edit hands the tab the
// body and what changed with it (DocExtras), and the tab's save sends all of it in one SaveDocxFull.
import {
  useCallback,
  useEffect,
  useMemo,
  useReducer,
  useRef,
  useState,
  type CSSProperties,
} from 'react';
import { useTranslation } from 'react-i18next';
import type { Node as PMNode } from '@milkdown/kit/prose/model';
import {
  NodeSelection,
  TextSelection,
  type Command,
  type EditorState,
} from '@milkdown/kit/prose/state';
import { EditorView } from '@milkdown/kit/prose/view';
import { redo, undo } from '@milkdown/kit/prose/history';
import { DecorationSet } from '@milkdown/kit/prose/view';
import { api, type OfficeModel } from '../app/api';
import { commandById, currentCombos, isEnabled } from '../commands/registry';
import { combosFromEvent, comboIndex, normalizeCombo } from '../commands/hotkeys';
import { useSettings } from '../state/settings';
import { authorName, askAuthor, ensureAuthor } from '../office/author';
import { CommentsPane } from '../office/ui/CommentsPane';
import { registerOffice } from '../office/controller';
import { registerExporter } from '../office/exporters';
import { FindBar } from '../office/ui/FindBar';
import { OfficeToolbar, ToolButton, ToolGroup, ToolSelect } from '../office/ui/OfficeToolbar';
import type { OfficeFind } from '../office/types';
import { dialog } from '../ui/dialogs';
import { encodeBase64 } from '../util/base64';
import { errorMessage } from '../util/errors';
import { openExternal } from '../util/external';
import { sessionSerializer, transformPastedHtml, withoutReview } from './clipboard';
import { registerTextDoc, type TextDocAction } from './controller';
import { docExporter } from './exporter';
import { applyCuts, buildCuts, cutsPlugin, inlineCutSupported } from './layout/cuts';
import { LayoutEngine, pagesContextOf, type LayoutResult } from './layout/engine';
import type { PagesContext } from './layout/pages';
import { locate } from './layout/locate';
import { pageAt } from './layout/paginate';
import { canBreak, removeBreak, sectionAtSelection, sectionBreak } from './layout/sectionOps';
import {
  editSection,
  parseSections,
  sectionLayout,
  sectionsOutgoing,
  textWidth as sectionTextWidth,
  toLayoutSection,
  type SectionPatch,
  type SectionsModel,
} from './layout/sections';
import type { BreakType } from './layout/types';
import { PagePreview } from './PagePreview';
import { PageSetupDialog } from './PageSetupDialog';
import {
  createState,
  currentBlock,
  insertImage,
  normalizeUrl,
  setAlign,
  setLink,
  setParagraphStyle,
  toggleBold,
  toggleItalic,
  toggleStrike,
  toggleUnderline,
  toolbarState,
} from './editing';
import {
  addCommentTransaction,
  anchorIds,
  commentOf,
  anchorKey,
  commentPosition,
  commentHighlight,
  commentsAt,
  highlightComment,
  initialsOf,
  newCommentId,
  removeCommentTransaction,
  visibleComments,
  type DocComment,
} from './comments';
import { clearFind, docFind, selectCurrent } from './find';
import { NotesZone } from './NotesZone';
import {
  dedupeRefs,
  insertNote,
  notesInput,
  parseNotes,
  referencedNotes,
  setNoteDoc,
  type NoteKind,
  type NotesModel,
} from './notes';
import { RevisionsPane, type Markup } from './RevisionsPane';
import { DocStyleSheet, newScope, styleCss } from './styleSheet';
import {
  adjacentRevision,
  listRevisions,
  markComposedText,
  resolveAll,
  resolveRevision,
  trackTransaction,
  type Revision,
} from './track';
import {
  bumpFontSize,
  clearFormatting,
  insertField,
  paragraphInfo,
  setHighlight,
  setLineSpacing,
  setParagraph,
  toggleKeepLines,
  toggleKeepNext,
  togglePageBreakBefore,
  toggleSub,
  toggleSup,
  type ParagraphPatch,
} from './format';
import {
  HF_SLOTS,
  displaySlot,
  hfInput,
  parseHeaderFooter,
  withFlags,
  withPartDoc,
  type HFKind,
  type HFModel,
  type HFSlot,
} from './headerFooter';
import { HeaderFooterZone } from './HeaderFooterZone';
import { ImageView } from './imageView';
import {
  missingTocStyles,
  outlineOf,
  tocLevels,
  tocTransaction,
  type OutlineItem,
} from './outline';
import { OutlinePane, StylesPane } from './Panes';
import { twipToPx } from './schema';
import { ImageStore, type DocExtras, type DocSession } from './session';
import {
  applyCharacterStyle,
  changedIds,
  nameTaken,
  styleFromSelection,
  updateFromSelection,
  touchedStyles,
  upsert,
  type StyleDef,
} from './styles';
import {
  canMerge,
  canSplit,
  columnResize,
  COLUMN_STEP,
  inHeaderRow,
  mergeSelectedCells,
  resizeColumn,
  splitSelectedCell,
  toggleHeaderRow,
} from './tables';
import { ParagraphDialog, StyleDialog } from './TextDocDialogs';
import { Toolbar, styleValue, type ImageInfo, type TableInfo } from './Toolbar';
import { isOpenable } from './url';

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

/** The fonts a document uses: those of its marks and of its styles. */
export function fontsOf(doc: PMNode, styles: readonly StyleDef[]): string[] {
  const out = new Set<string>();
  doc.descendants((n) => {
    for (const m of n.marks) {
      const v: unknown = m.attrs.value;
      if (m.type.name === 'fontFamily' && typeof v === 'string' && v !== '') out.add(v);
    }
    return true;
  });
  for (const s of styles) {
    const f = (s.rPr as Record<string, unknown> | undefined)?.fontFamily;
    if (typeof f === 'string' && f !== '') out.add(f);
  }
  return [...out];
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
  /** Called after every change: the body, and the styles and headers and footers that changed with it. */
  onDoc: (doc: PMNode, extras: DocExtras) => void;
  onSave: () => void;
}

type Pane = 'styles' | 'outline' | 'comments' | 'revisions' | null;
type DialogState =
  { kind: 'paragraph' } | { kind: 'page' } | { kind: 'style'; style: StyleDef } | null;

/** A layout and the document it was made for. */
interface Snapshot {
  result: LayoutResult;
  doc: PMNode;
}

export function DocEditor({ vaultId, path, session, res, initial, locked, onDoc, onSave }: Props) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const sheet = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const imagesRef = useRef<ImageStore | null>(null);
  // the pictures of the session, for the header and footer views (which are built with the editor)
  const [images, setImages] = useState<ImageStore | null>(null);
  // The latest callbacks and flag, read by the view's handlers without rebuilding the view.
  const live = useRef({ locked, onDoc, onSave });
  useEffect(() => {
    live.current = { locked, onDoc, onSave };
  });
  // a click on the page: set below, once the state it acts on is declared
  const clickAt = useRef<(el: Element) => void>(() => undefined);

  const zoomRef = useRef(100);
  const initialState = useMemo(() => createState(initial), [initial]);
  const [state, setState] = useState(initialState);
  // the state of the header or footer that has the focus; null while the body has it
  const [hfState, setHfState] = useState<EditorState | null>(null);
  const [zoom, setZoom] = useState(100);
  // the page count the sheet's height gives: what the toolbar shows until the layout (or when it stops at the limit)
  const [estimatedPages, setEstimatedPages] = useState(1);
  const [preview, setPreview] = useState(false);
  const [notice, setNotice] = useState('');
  const [pane, setPane] = useState<Pane>(null);
  const [dlg, setDlg] = useState<DialogState>(null);
  const [findOpen, setFindOpen] = useState<{ replace: boolean; n: number } | null>(null);
  const [, bump] = useReducer((n: number) => n + 1, 0);

  const original = useMemo(() => res.styles ?? [], [res.styles]);
  const [styles, setStylesState] = useState<readonly StyleDef[]>(original);
  const stylesRef = useRef(styles);
  // the styles the user changed in this session: all of them travel with every save (see touchedStyles)
  const touchedStyleIds = useRef<Set<string>>(new Set());
  const [hf, setHfModel] = useState<HFModel>(() => parseHeaderFooter(res.headerFooter));
  const hfRef = useRef(hf);
  const [hfEditing, setHfEditing] = useState<{ kind: HFKind; slot: HFSlot } | null>(null);
  const hfViews = useRef<Record<HFKind, EditorView | null>>({ header: null, footer: null });
  const focused = useRef<EditorView | null>(null);

  // ---- review: comments, tracked changes, notes (wave 2) ----
  const [comments, setCommentsState] = useState<DocComment[]>(() =>
    (res.comments ?? []).map(commentOf),
  );
  const commentsRef = useRef(comments);
  // set once the user changed a comment; until then the file's comments are left as they are
  const commentsTouched = useRef(false);
  const initialAnchorIds = useMemo(() => anchorIds(initial), [initial]);
  const initialAnchors = useMemo(() => anchorKey(initialAnchorIds), [initialAnchorIds]);
  // what the file had: the comments the body can anchor are judged by it, the others always stay (visibleComments)
  const baseline = useMemo(
    () => ({ ids: new Set(comments0(res)), anchored: initialAnchorIds }),
    [res, initialAnchorIds],
  );
  // threads deleted by the user whose anchor is not in the body (nothing to take away)
  const removedThreads = useRef(new Set<string>());
  const [removedShown, setRemovedShown] = useState<ReadonlySet<string>>(new Set());
  const [chosenComment, setActiveComment] = useState<string | null>(null);
  // with the pane open, the comment the cursor is in is the active one; else the last one chosen
  const cursorComment = useMemo(() => {
    if (pane !== 'comments' || hfState) return undefined;
    const ids = commentsAt(state);
    return ids[ids.length - 1];
  }, [pane, hfState, state]);
  const activeComment = cursorComment ?? chosenComment;
  const [composer, setComposerState] = useState<{ from: number; to: number } | null>(null);
  const composerRef = useRef(composer);
  const setComposer = useCallback((c: { from: number; to: number } | null) => {
    composerRef.current = c;
    setComposerState(c);
  }, []);
  const [tracking, setTrackingState] = useState(res.trackChanges === true);
  const trackRef = useRef(tracking);
  const trackTouched = useRef(false);
  // the document as it was when a composition (IME) started while changes were tracked, and the timer that ends it
  const composeBase = useRef<PMNode | null>(null);
  const lastDeleteKey = useRef<{ key: 'Backspace' | 'Delete'; at: number } | null>(null);
  const composeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [markup, setMarkup] = useState<Markup>('all');
  const [notes, setNotesState] = useState<NotesModel>(() => parseNotes(res.notes));
  const notesRef = useRef(notes);
  const noteViews = useRef(new Map<string, EditorView>());
  // the note whose editor gets the focus when it is built (a note just inserted)
  const focusNote = useRef<string | null>(null);
  const [scope] = useState(newScope);
  useEffect(() => {
    // a click on commented text opens the comment, on a note's number goes to the note
    clickAt.current = (el) => {
      const comment = el.closest('.td-comment, .td-comment-anchor')?.getAttribute('data-comment');
      if (comment) {
        setActiveComment(comment);
        setPane('comments');
      }
      const note = el.closest('.td-noteref')?.getAttribute('data-note');
      if (note) noteViews.current.get(note)?.focus();
    };
  });

  const setNotes = useCallback((next: NotesModel) => {
    notesRef.current = next;
    setNotesState(next);
  }, []);

  /** The comments the document writes: null while neither they nor their anchors changed. */
  const commentsOutgoing = useCallback(
    (doc: PMNode): DocComment[] | null => {
      const ids = anchorIds(doc);
      if (!commentsTouched.current && anchorKey(ids) === initialAnchors) return null;
      return visibleComments(commentsRef.current, ids, baseline, removedThreads.current);
    },
    [initialAnchors, baseline],
  );

  const source = hfState ?? state;
  const ui = useMemo(() => toolbarState(source), [source]);
  const block = useMemo(() => currentBlock(source), [source]);
  const paragraph = useMemo(() => paragraphInfo(block), [block]);
  const tableInfo = useMemo<TableInfo>(
    () => ({
      canMerge: ui.inTable && canMerge(source),
      canSplit: ui.inTable && canSplit(source),
      headerRow: ui.inTable && inHeaderRow(source),
    }),
    [source, ui.inTable],
  );
  const imageInfo = useMemo<ImageInfo | null>(() => {
    const sel = source.selection;
    if (!(sel instanceof NodeSelection) || sel.node.type.name !== 'image') return null;
    const a = sel.node.attrs as { width: number | null; height: number | null; alt: string | null };
    return { width: Number(a.width) || 0, height: Number(a.height) || 0, alt: a.alt ?? '' };
  }, [source]);
  const documentFonts = useMemo(() => fontsOf(state.doc, styles), [state.doc, styles]);
  const outline = useMemo(
    () => (pane === 'outline' ? outlineOf(state.doc) : []),
    [pane, state.doc],
  );
  // what the commands read (they run from the registry, outside the render)
  const latest = useRef({ ui, source, styles, pane });
  useEffect(() => {
    latest.current = { ui, source, styles, pane };
  });

  // ---- sections (ADR-0083): what the engine lists, with the user's edits ----
  const [sectionsModel, setSectionsState] = useState<SectionsModel>(() => parseSections(res));
  const sectionsRef = useRef(sectionsModel);
  const setSections = useCallback((next: SectionsModel) => {
    sectionsRef.current = next;
    setSectionsState(next);
  }, []);
  const sl = useMemo(() => sectionLayout(state.doc, sectionsModel), [state.doc, sectionsModel]);
  // the sheet is drawn with the first section's page (the editor is one column of text of one width: the others are in the preview)
  const first = sl.infos[0]!;
  const page = {
    w: first.pageW,
    h: first.pageH,
    top: first.marginTop,
    right: first.marginRight,
    bottom: first.marginBottom,
    left: first.marginLeft + first.gutter,
  };
  const pageHeightPx = twipToPx(page.h);
  useEffect(() => {
    zoomRef.current = zoom;
  });

  /** What the edit carries besides the body, as the tab saves it. */
  const extras = useCallback(
    (doc?: PMNode): DocExtras => {
      const d = doc ?? viewRef.current?.state.doc;
      return {
        styles: touchedStyles(stylesRef.current, touchedStyleIds.current),
        headerFooter: hfInput(hfRef.current),
        comments: d ? commentsOutgoing(d) : null,
        notes: d ? notesInput(notesRef.current, d) : null,
        trackChanges: trackTouched.current ? trackRef.current : undefined,
        sections: d ? sectionsOutgoing(sectionsRef.current, d) : null,
      };
    },
    [commentsOutgoing],
  );
  // the view's handlers ask for the latest extras without being rebuilt
  const extrasRef = useRef(extras);
  useEffect(() => {
    extrasRef.current = extras;
  });
  const emit = useCallback(() => {
    const v = viewRef.current;
    if (v) live.current.onDoc(v.state.doc, extras());
  }, [extras]);

  const setStyles = useCallback(
    (next: readonly StyleDef[]) => {
      for (const id of changedIds(stylesRef.current, next)) touchedStyleIds.current.add(id);
      stylesRef.current = next;
      setStylesState(next);
      emit();
    },
    [emit],
  );
  const setHf = useCallback(
    (next: HFModel) => {
      hfRef.current = next;
      setHfModel(next);
      emit();
    },
    [emit],
  );

  /** The view the toolbar and the commands act on: the part that has the focus, else the body. */
  const activeView = useCallback((): EditorView | null => {
    const f = focused.current;
    return f && !f.isDestroyed ? f : viewRef.current;
  }, []);

  const run = useCallback(
    (cmd: Command) => {
      const view = activeView();
      if (!view) return;
      cmd(view.state, view.dispatch, view);
      view.focus();
    },
    [activeView],
  );

  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const images = new ImageStore(session.token);
    imagesRef.current = images;
    setImages(images);
    const view: EditorView = new EditorView(el, {
      // the column resize reads the zoom of the page, which lives in a ref: it joins the state here
      state: initialState.reconfigure({
        plugins: [...initialState.plugins, columnResize(zoomRef), commentHighlight(), cutsPlugin()],
      }),
      editable: () => !live.current.locked,
      attributes: {
        role: 'textbox',
        'aria-multiline': 'true',
        'aria-label': t('office.textdoc.editor'),
      },
      nodeViews: { image: (node, v, getPos) => new ImageView(node, images, v, getPos) },
      dispatchTransaction(original) {
        let tr = original;
        // Protective read-only: no command, shortcut or paste may change the document.
        if (live.current.locked && tr.docChanged) return;
        const before = view.state;
        // "Track changes": the user's edits of the text become revisions (track.ts)
        // while the user composes (IME) the edit goes through as it is; it is marked when the composition ends
        if (trackRef.current && tr.docChanged) {
          if (view.composing) composeBase.current ??= before.doc;
          else {
            const k = lastDeleteKey.current;
            const key = k && Date.now() - k.at < 1000 ? k.key : undefined;
            tr = trackTransaction(before, tr, {
              author: authorName() || 'Unknown',
              ...(key ? { key } : {}),
            });
          }
        }
        const next = before.apply(tr);
        // a comment being written keeps its range while the text around it changes
        const pending = composerRef.current;
        if (pending && tr.docChanged)
          setComposer({
            from: tr.mapping.map(pending.from, 1),
            to: tr.mapping.map(pending.to, -1),
          });
        view.updateState(next);
        setState(next);
        if (focused.current === view || focused.current === null) setHfState(null);
        if (next.doc !== before.doc) {
          // a reference pasted inside the document repeats a note's id: the copy gets a note of its own
          const fix = dedupeRefs(next, notesRef.current);
          if (fix) {
            notesRef.current = fix.model;
            setNotesState(fix.model);
            view.dispatch(fix.tr);
            return;
          }
          live.current.onDoc(next.doc, extrasRef.current(next.doc));
        }
      },
      clipboardSerializer: sessionSerializer(session.token),
      transformPasted: withoutReview,
      transformPastedHTML: (html) => transformPastedHtml(html, session.token),
      handleKeyDown(_v, event) {
        const mod = event.ctrlKey || event.metaKey;
        // which way a deletion goes, for where the cursor is left when it is tracked
        // (kept for a moment: the browser's own deletion reaches the editor after the next key may have come)
        if (event.key === 'Backspace' || event.key === 'Delete')
          lastDeleteKey.current = { key: event.key, at: Date.now() };
        if (mod && !event.altKey && event.key.toLowerCase() === 's') {
          // Ctrl/Cmd+S saves now, as everywhere in the workbench (the pipeline's flush)
          event.preventDefault();
          live.current.onSave();
          return true;
        }
        // Ctrl+F and Ctrl+Alt+F open the search bar and the replace (the registry gives Ctrl+F to the notes'
        // own search); the key is the physical one, as Alt changes the character on macOS
        const isF = event.code === 'KeyF' || event.key.toLowerCase() === 'f';
        const review = pageCommand(event);
        if (review) {
          event.preventDefault();
          void review.run();
          return true;
        }
        const id =
          mod && !event.shiftKey && isF ? (event.altKey ? 'office:replace' : 'office:find') : null;
        const c = id ? commandById.get(id) : undefined;
        if (c && isEnabled(c)) {
          event.preventDefault();
          void c.run();
          return true;
        }
        return false;
      },
      handleDOMEvents: {
        focus() {
          focused.current = view;
          setHfState(null);
          return false;
        },
        compositionend() {
          // the editor settles the composed text first, then it is marked as the user's insertion
          if (composeTimer.current !== null) clearTimeout(composeTimer.current);
          composeTimer.current = setTimeout(() => {
            composeTimer.current = null;
            const base = composeBase.current;
            composeBase.current = null;
            if (!base || view.isDestroyed || !trackRef.current) return;
            const tr = markComposedText(view.state, base, { author: authorName() || 'Unknown' });
            if (tr) view.dispatch(tr);
          }, 50);
          return false;
        },
        click(v, event) {
          if (event.target instanceof Element) clickAt.current(event.target);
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
    focused.current = null;
    return () => {
      if (composeTimer.current !== null) clearTimeout(composeTimer.current);
      composeTimer.current = null;
      composeBase.current = null;
      viewRef.current = null;
      focused.current = null;
      view.destroy();
      imagesRef.current = null;
      setImages(null);
      images.dispose();
    };
    // t is stable per language; the view is rebuilt only with the session (a reload from disk).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, initialState]);

  // The paragraph styles of the file draw the paragraphs that name them (styleSheet.ts).
  const docSheet = useRef<DocStyleSheet | null>(null);
  useEffect(() => {
    const s = new DocStyleSheet();
    docSheet.current = s;
    return () => {
      s.dispose();
      docSheet.current = null;
    };
  }, []);
  useEffect(() => {
    docSheet.current?.set(styleCss(styles, '.' + scope));
  }, [styles, scope]);

  // The comment chosen in the pane (or the one the cursor is in) is drawn on its text.
  useEffect(() => {
    const v = viewRef.current;
    if (v && !v.isDestroyed)
      v.dispatch(highlightComment(v.state, pane === 'comments' ? activeComment : null));
  }, [activeComment, pane]);
  useEffect(() => {
    // editable is read through live: setProps makes the view ask again.
    viewRef.current?.setProps({ editable: () => !live.current.locked });
  }, [locked]);

  // ---- the real pagination (ADR-0083) ----
  // One engine per editor: it measures the blocks on the DOM (layout/measure.ts) and keeps what did not change. The editor's
  // layout (one column, the first section's width) gives the cuts it draws; `real` is the true one (each section at its width,
  // columns filled) and gives the page numbers, the count, the table of contents and the fields.
  const engineRef = useRef<LayoutEngine | null>(null);
  const [layoutEpoch, setLayoutEpoch] = useState(0);
  const [layout, setLayout] = useState<Snapshot | null>(null);
  const [real, setReal] = useState<Snapshot | null>(null);
  const layoutRef = useRef<Snapshot | null>(null);
  // a WebView that cannot show a cut inside a paragraph (probeInlineCut) cuts between blocks only
  const [cutMode] = useState<'lines' | 'blocks'>(() => (inlineCutSupported() ? 'lines' : 'blocks'));
  useEffect(() => {
    const e = new LayoutEngine(scope);
    engineRef.current = e;
    // the metrics of the text change when a font arrives: measure again
    const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
    const onFonts = (): void => {
      e.invalidate();
      setLayoutEpoch((n) => n + 1);
    };
    fonts?.addEventListener?.('loadingdone', onFonts);
    return () => {
      fonts?.removeEventListener?.('loadingdone', onFonts);
      engineRef.current = null;
      e.dispose();
    };
  }, [scope]);
  const stylesSeen = useRef(styles);
  useEffect(() => {
    if (stylesSeen.current === styles) return;
    stylesSeen.current = styles;
    engineRef.current?.invalidate();
    setLayoutEpoch((n) => n + 1);
  }, [styles]);

  const layoutBase = useCallback(
    (doc: PMNode) => ({
      doc,
      sections: sectionsRef.current,
      hfParts: res.hfParts,
      hf: hfRef.current,
      notes: notesRef.current,
    }),
    [res.hfParts],
  );

  useEffect(() => {
    const engine = engineRef.current;
    if (!engine) return;
    let stopped = false;
    const doc = state.doc;
    // the first layout at once, later ones after a pause in typing (250 ms)
    const id = setTimeout(
      () => {
        void (async () => {
          try {
            const cancelled = (): boolean => stopped;
            const started = performance.now();
            const firstRun = layoutRef.current === null;
            const base = layoutBase(doc);
            const editor = await engine.compute(
              { ...base, columns: false, uniform: true, cutMode },
              { cancelled },
            );
            if (!editor || stopped) return;
            const infos = sectionLayout(doc, base.sections).infos;
            const w0 = sectionTextWidth(toLayoutSection(infos[0]!, { header: {}, footer: {} }));
            // one width and one column everywhere, and paragraphs cut as the print cuts them: the editor's layout is the true one
            const same =
              cutMode === 'lines' &&
              infos.every(
                (i) =>
                  i.columns <= 1 &&
                  Math.abs(sectionTextWidth(toLayoutSection(i, { header: {}, footer: {} })) - w0) <
                    1,
              );
            const whole = same
              ? editor
              : await engine.compute(
                  { ...base, columns: true, uniform: false, cutMode: 'lines' },
                  { cancelled },
                );
            if (!whole || stopped) return;
            const a = { result: editor, doc };
            layoutRef.current = a;
            setLayout(a);
            setReal(same ? a : { result: whole, doc });
            // what the layout cost (ADR-0083, decision 8): the e2e spec and the benchmark read it
            try {
              performance.measure('clarae-td-layout', {
                start: started,
                end: performance.now(),
                detail: { pages: whole.map.pages.length, blocks: doc.childCount, firstRun },
              });
            } catch {
              // a browser without the User Timing level 3 options: nothing to report
            }
          } catch {
            // the measure is a help: without it the page shows the estimate and no cuts
            if (!stopped) {
              layoutRef.current = null;
              setLayout(null);
              setReal(null);
            }
          }
        })();
      },
      layoutRef.current ? 250 : 0,
    );
    return () => {
      stopped = true;
      clearTimeout(id);
    };
  }, [state.doc, hf, notes, sectionsModel, layoutEpoch, cutMode, layoutBase]);

  // the cuts the editor draws: where the pages end, the marks of the section breaks, the notices of the columns
  useEffect(() => {
    const view = viewRef.current;
    if (!view || !layout) return;
    const { result, doc } = layout;
    if (result.map.truncated) {
      applyCuts(view, doc, DecorationSet.empty);
      return;
    }
    const lay = sectionLayout(doc, sectionsRef.current);
    const sectionEnds = lay.ids.slice(0, -1).map((_id, i) => ({
      block: lay.endBlock[i]!,
      type: lay.infos[i + 1]?.type ?? 'nextPage',
    }));
    const columnNotices = lay.infos
      .map((info, i) => ({ n: info.columns, block: i === 0 ? 0 : (lay.endBlock[i - 1] ?? 0) + 1 }))
      .filter((c) => c.n > 1 && c.block < doc.childCount)
      .map((c) => ({ block: c.block, n: c.n }));
    applyCuts(
      view,
      doc,
      buildCuts({
        doc,
        ctx: pagesContextOf(result, doc, scope),
        inline: cutMode === 'lines',
        sectionEnds,
        columnNotices,
        labels: {
          page: (label) => t('office.textdoc.page.cutLabel', { label }),
          sectionEnd: (type) => t(`office.textdoc.page.endMark.${type}`),
          columns: (n) => t('office.textdoc.page.columnsNotice', { count: n }),
        },
      }),
    );
  }, [layout, cutMode, scope, t]);

  // the count of pages the layout says; the sheet's height over the page's when it stopped (more than 2,000 pages)
  const truth = real ?? layout;
  const layoutStopped = truth?.result.map.truncated === true;
  const pages = truth && !layoutStopped ? truth.result.map.pages.length : estimatedPages;
  useEffect(() => {
    if (truth && !layoutStopped) return;
    const id = setTimeout(() => {
      const h = sheet.current?.offsetHeight ?? host.current?.offsetHeight ?? 0;
      setEstimatedPages(Math.max(1, Math.round(h / pageHeightPx)));
    }, 250);
    return () => clearTimeout(id);
  }, [state.doc, hf, pageHeightPx, truth, layoutStopped]);

  /** The page (as the section writes its number) a position of the body is on in a layout, or null. */
  const pageLabelIn = useCallback((snap: Snapshot | null, pos: number): string | null => {
    if (!snap || snap.result.map.truncated) return null;
    const { block, rel } = locate(snap.doc, pos);
    const i = pageAt(snap.result.map, block, rel);
    return i < 0 ? null : (snap.result.map.pages[i]?.label ?? null);
  }, []);

  /** The estimated page of a position of the body (the layout is not there yet): its height over the page's. */
  const estimatePage = useCallback(
    (pos: number): number => {
      const v = viewRef.current;
      const top = sheet.current?.getBoundingClientRect().top;
      if (!v || top === undefined) return 1;
      try {
        const y = (v.coordsAtPos(pos).top - top) / (zoomRef.current / 100);
        return Math.max(1, Math.floor(y / pageHeightPx) + 1);
      } catch {
        return 1;
      }
    },
    [pageHeightPx],
  );

  /** The true layout of the document as it is now (the table of contents and the fields use it), or null. */
  const freshReal = useCallback((): Promise<Snapshot | null> => {
    const engine = engineRef.current;
    const view = viewRef.current;
    if (!engine || !view) return Promise.resolve(null);
    const doc = view.state.doc;
    return engine
      .compute({ ...layoutBase(doc), columns: true, uniform: false, cutMode: 'lines' })
      .then((result) => (result ? { result, doc } : null));
  }, [layoutBase]);

  // What the export commands (textdoc:export-pdf, -md, -html) act on while this tab is in front. The PDF is the pages of the
  // true layout (layout/pages.ts); the estimate of the print layer is the way out when the layout cannot be made.
  const printRef = useRef<() => Promise<PagesContext | null>>(() => Promise.resolve(null));
  useEffect(() => {
    printRef.current = async () => {
      const snap = await freshReal();
      return snap && !snap.result.map.truncated
        ? pagesContextOf(snap.result, snap.doc, scope)
        : null;
    };
  });
  useEffect(
    () =>
      registerExporter(
        docExporter({
          vaultId,
          path,
          doc: () => viewRef.current?.state.doc ?? null,
          images: () => imagesRef.current,
          pages: () => printRef.current(),
        }),
      ),
    [vaultId, path],
  );

  // The page number fields show what the layout says: the page they are on in the body, the first page in the header or
  // footer of the sheet (the pages' own are drawn by the cuts with their number), and the number of pages for the total. The
  // text of the node (its cached result) is not touched: only the command "Update fields" writes it.
  useEffect(() => {
    const root = sheet.current;
    if (!root) return;
    const body = viewRef.current;
    const map = truth && !layoutStopped ? truth.result.map : null;
    for (const el of root.querySelectorAll<HTMLElement>('.td-field')) {
      if (el.closest('.td-cut')) continue;
      const instr = (el.getAttribute('data-instr') ?? '').trim().split(/\s+/)[0]?.toUpperCase();
      let text: string | null = null;
      if (instr === 'NUMPAGES') text = String(pages);
      else if (instr === 'SECTIONPAGES')
        text = String(truth && map && body ? sectionPagesAt(truth, safePos(body, el)) : pages);
      else if (instr === 'PAGE') {
        const inBody = !el.closest('.td-hf') && body;
        text = inBody
          ? (pageLabelIn(truth, safePos(body, el)) ?? String(estimatePage(safePos(body, el))))
          : (map?.pages[0]?.label ?? '1');
      }
      if (text !== null && el.textContent !== text) el.textContent = text;
    }
  });

  // ---- find and replace ----
  const findRef = useRef<OfficeFind | null>(null);
  useEffect(() => {
    findRef.current = docFind(viewRef);
  }, []);
  const find = useMemo<OfficeFind>(
    () => ({
      search: (q) => findRef.current?.search(q) ?? Promise.resolve({ count: 0, current: -1 }),
      next: () => findRef.current?.next(),
      prev: () => findRef.current?.prev(),
      replace: (w, all) => findRef.current?.replace(w, all) ?? Promise.resolve(0),
    }),
    [],
  );
  const closeFind = useCallback(() => {
    const v = viewRef.current;
    setFindOpen(null);
    if (!v) return;
    selectCurrent(v);
    clearFind(v);
    v.focus();
  }, []);

  // What the generic commands (office:undo, office:redo, office:find, the palette) act on while this tab is
  // in front. Inside the page the keys stay ProseMirror's own history keymap (editing.ts, Mod-z / Mod-y):
  // the editor is a text field, which the global hotkeys leave alone (textFieldHasFocus).
  const canRef = useRef({ undo: ui.canUndo, redo: ui.canRedo });
  useEffect(() => {
    canRef.current = { undo: ui.canUndo, redo: ui.canRedo };
  });
  useEffect(
    () =>
      registerOffice({
        kind: 'textdoc',
        path,
        readOnly: () => live.current.locked,
        canUndo: () => canRef.current.undo,
        canRedo: () => canRef.current.redo,
        undo: () => run(undo),
        redo: () => run(redo),
        find,
        openFind: (replace) => setFindOpen((o) => ({ replace, n: (o?.n ?? 0) + 1 })),
      }),
    [path, run, find],
  );

  // ---- links and pictures ----
  const onLink = async (): Promise<void> => {
    const view = activeView();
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
    // a header or footer cannot hold a picture: the engine would refuse every later save
    if (activeView() !== viewRef.current) return setNotice(t('office.textdoc.hf.noImages'));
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

  /** A new width in points for the selected picture, keeping its proportions. */
  const onImageWidth = (pts: number): void => {
    const view = activeView();
    const sel = view?.state.selection;
    if (!view || !(sel instanceof NodeSelection) || sel.node.type.name !== 'image') return;
    const a = sel.node.attrs as { width: number | null; height: number | null };
    const w = Math.min(1584, Math.max(8, pts));
    const ratio = a.width && a.height ? a.height / a.width : 0;
    const tr = view.state.tr.setNodeMarkup(sel.from, undefined, {
      ...sel.node.attrs,
      width: Math.round(w * 10) / 10,
      ...(ratio > 0 ? { height: Math.round(w * ratio * 10) / 10 } : {}),
    });
    // the picture stays selected: setNodeMarkup replaces the node and the selection would fall to text
    view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, sel.from)));
  };

  // ---- the document actions (commands.ts) ----
  const hfEnter = useCallback((kind: HFKind, slot?: HFSlot) => {
    const m = hfRef.current;
    setHfEditing({ kind, slot: slot ?? displaySlot(m, kind) });
  }, []);
  const hfLeave = useCallback(() => {
    setHfEditing(null);
    focused.current = null;
    setHfState(null);
    viewRef.current?.focus();
  }, []);

  const applyStyle = useCallback(
    (style: StyleDef) => {
      if (style.kind === 'character') run(applyCharacterStyle(style));
      else run(setParagraphStyle(style.id, style.heading ?? 0, style.default ?? false));
    },
    [run],
  );

  const createStyle = useCallback(async () => {
    const view = activeView();
    if (!view) return;
    const name = await dialog.prompt(
      t('office.textdoc.styleDialog.createTitle'),
      '',
      t('office.textdoc.styleDialog.name'),
    );
    if (name === null) return;
    if (name.trim() === '') return setNotice(t('office.textdoc.styleDialog.nameEmpty'));
    if (nameTaken(stylesRef.current, name))
      return setNotice(t('office.textdoc.styleDialog.nameTaken'));
    const def = styleFromSelection(view.state, name, stylesRef.current);
    setStyles(upsert(stylesRef.current, def));
    run(setParagraphStyle(def.id, 0, false));
    setPane('styles');
  }, [activeView, run, setStyles, t]);

  const updateStyle = useCallback(
    (style: StyleDef) => {
      const view = activeView();
      if (!view) return;
      setStyles(upsert(stylesRef.current, updateFromSelection(view.state, style)));
    },
    [activeView, setStyles],
  );

  const insertToc = useCallback(async () => {
    const view = viewRef.current;
    if (!view) return;
    // the page of each heading comes from the true layout (the estimate when it cannot be made)
    const snap = await freshReal();
    const r = tocTransaction(view.state, {
      pageOf: (pos) => pageLabelIn(snap, pos) ?? estimatePage(pos),
      textWidth: page.w - page.left - page.right,
    });
    if ('problem' in r) return setNotice(t(`office.textdoc.toc.${r.problem}`));
    // the TOC1... styles the file lacks are added with it (SaveDocxFull.styles)
    const add = missingTocStyles(stylesRef.current, tocLevels(view.state.doc));
    if (add.length > 0) setStyles([...stylesRef.current, ...add]);
    view.dispatch(r.tr.scrollIntoView());
    view.focus();
  }, [freshReal, pageLabelIn, estimatePage, page.w, page.left, page.right, setStyles, t]);

  const updateFields = useCallback(async () => {
    const view = viewRef.current;
    if (!view) return;
    const snap = await freshReal();
    const map = snap && !snap.result.map.truncated ? snap.result.map : null;
    const total = String(map ? map.pages.length : pages);
    const tr = view.state.tr;
    view.state.doc.descendants((n, pos) => {
      if (n.type.name !== 'field') return true;
      const instr = String(n.attrs.instr).trim().split(/\s+/)[0]?.toUpperCase();
      let result: string | null = null;
      if (instr === 'PAGE') result = pageLabelIn(snap, pos) ?? String(estimatePage(pos));
      else if (instr === 'NUMPAGES') result = total;
      else if (instr === 'SECTIONPAGES')
        result = String(map && snap ? sectionPagesAt(snap, pos) : total);
      if (result !== null && n.attrs.result !== result)
        tr.setNodeMarkup(pos, undefined, { ...n.attrs, result });
      return false;
    });
    if (tr.steps.length > 0) view.dispatch(tr);
    // a field in a header or footer shows the page it is drawn on: its text stays as it was
  }, [freshReal, pageLabelIn, estimatePage, pages]);

  const goTo = useCallback((item: OutlineItem) => {
    const v = viewRef.current;
    if (!v) return;
    focused.current = null;
    // the start of the heading's text
    const pos = Math.min(item.pos + 1, v.state.doc.content.size);
    v.dispatch(
      v.state.tr.setSelection(TextSelection.near(v.state.doc.resolve(pos))).scrollIntoView(),
    );
    v.focus();
  }, []);

  // ---- comments ----
  const nowIso = (): string => new Date().toISOString().replace(/\.\d{3}Z$/, 'Z');

  const setComments = useCallback(
    (next: DocComment[]) => {
      commentsRef.current = next;
      commentsTouched.current = true;
      setCommentsState(next);
      emit();
    },
    [emit],
  );

  const startComment = useCallback(async () => {
    const view = viewRef.current;
    if (!view || live.current.locked) return;
    // the author signs it: the account's name, else the one the user typed once
    if ((await ensureAuthor()) === null) return;
    const sel = view.state.selection;
    setComposer({ from: sel.from, to: sel.to });
    setPane('comments');
  }, [setComposer]);

  const submitComment = useCallback(
    (text: string) => {
      const view = viewRef.current;
      const range = composerRef.current;
      setComposer(null);
      if (!view || !range) return;
      const id = newCommentId();
      const tr = addCommentTransaction(view.state, range, id);
      if (!tr) return setNotice(t('office.textdoc.comments.noTarget'));
      const author = authorName() || 'Unknown';
      const c: DocComment = {
        id,
        author,
        text,
        date: nowIso(),
        ...(initialsOf(author) ? { initials: initialsOf(author) } : {}),
      };
      // the list first: the dispatch below saves with it
      commentsRef.current = [...commentsRef.current, c];
      commentsTouched.current = true;
      setCommentsState(commentsRef.current);
      view.dispatch(tr);
      setActiveComment(id);
    },
    [setComposer, t],
  );

  const replyComment = useCallback(
    (parentId: string, text: string) => {
      const author = authorName() || 'Unknown';
      setComments([
        ...commentsRef.current,
        {
          id: newCommentId(),
          author,
          text,
          date: nowIso(),
          parentId,
          ...(initialsOf(author) ? { initials: initialsOf(author) } : {}),
        },
      ]);
    },
    [setComments],
  );

  const toggleDone = useCallback(
    (id: string) =>
      setComments(
        commentsRef.current.map((c) => {
          if (c.id !== id) return c;
          const { done, ...rest } = c;
          return done ? rest : { ...rest, done: true };
        }),
      ),
    [setComments],
  );

  const deleteComment = useCallback(
    (id: string) => {
      const view = viewRef.current;
      const target = commentsRef.current.find((c) => c.id === id);
      if (!view || !target) return;
      // the comment and every reply under it, at any depth
      const gone = new Set([id]);
      for (let grew = true; grew;) {
        grew = false;
        for (const c of commentsRef.current)
          if (c.parentId && gone.has(c.parentId) && !gone.has(c.id)) grew = gone.add(c.id).size > 0;
      }
      if (target.parentId) return setComments(commentsRef.current.filter((c) => !gone.has(c.id)));
      // a thread goes with its anchor; the list keeps it, so an undo that brings the text back brings it back
      commentsTouched.current = true;
      const onPage = anchorIds(view.state.doc).has(id);
      // a thread the body does not anchor (its anchor is in a note) is dropped by name: nothing to unanchor
      if (!onPage) {
        removedThreads.current.add(id);
        setRemovedShown(new Set(removedThreads.current));
      }
      view.dispatch(removeCommentTransaction(view.state, [...gone]));
      if (!onPage) setComments(commentsRef.current);
      else emit();
    },
    [emit, setComments],
  );

  const goToComment = useCallback((id: string) => {
    const v = viewRef.current;
    if (!v) return;
    setActiveComment(id);
    const range = commentPosition(v.state.doc, id);
    if (!range) return;
    focused.current = null;
    v.dispatch(
      v.state.tr
        .setSelection(TextSelection.create(v.state.doc, range.from, range.to))
        .scrollIntoView(),
    );
    v.focus();
  }, []);

  // ---- tracked changes ----
  const toggleTracking = useCallback(async () => {
    if (live.current.locked) return;
    if (!trackRef.current && (await ensureAuthor()) === null) return;
    trackRef.current = !trackRef.current;
    trackTouched.current = true;
    setTrackingState(trackRef.current);
    emit();
  }, [emit]);

  const goToRevision = useCallback((r: Revision) => {
    const v = viewRef.current;
    if (!v) return;
    focused.current = null;
    const pos = Math.min(r.from + (r.pos === undefined ? 0 : 1), v.state.doc.content.size);
    v.dispatch(
      v.state.tr.setSelection(TextSelection.near(v.state.doc.resolve(pos))).scrollIntoView(),
    );
    v.focus();
  }, []);

  const stepRevision = useCallback(
    (dir: 1 | -1) => {
      const v = viewRef.current;
      if (!v) return;
      const r = adjacentRevision(v.state.doc, v.state.selection.from, dir);
      if (r) goToRevision(r);
    },
    [goToRevision],
  );

  /** The revision under the cursor (or the next one after it): what accept and reject act on. */
  const currentRevision = useCallback((): Revision | null => {
    const v = viewRef.current;
    if (!v) return null;
    const pos = v.state.selection.from;
    const list = listRevisions(v.state.doc);
    return (
      list.find((r) => r.from <= pos && pos <= r.to) ??
      list.find((r) => r.from >= pos) ??
      list[0] ??
      null
    );
  }, []);

  const resolveOne = useCallback((r: Revision, how: 'accept' | 'reject') => {
    const v = viewRef.current;
    if (!v || live.current.locked) return;
    const tr = resolveRevision(v.state, r.key, how);
    if (tr) v.dispatch(tr);
  }, []);

  const resolveEvery = useCallback((how: 'accept' | 'reject') => {
    const v = viewRef.current;
    if (!v || live.current.locked) return;
    const tr = resolveAll(v.state, how);
    if (tr) v.dispatch(tr);
  }, []);

  // ---- footnotes and endnotes ----
  const addNote = useCallback(
    (kind: NoteKind) => {
      const view = viewRef.current;
      if (!view || live.current.locked) return;
      const r = insertNote(view.state, notesRef.current, kind);
      if (!r) return;
      // the model first: the dispatch below saves with it
      setNotes(r.model);
      focusNote.current = r.id;
      view.dispatch(r.tr);
    },
    [setNotes],
  );

  const noteChanged = useCallback(
    (kind: NoteKind, id: string, doc: PMNode) => {
      setNotes(setNoteDoc(notesRef.current, kind, id, doc));
      emit();
    },
    [emit, setNotes],
  );
  const noteView = useCallback((id: string, v: EditorView | null) => {
    if (v) {
      noteViews.current.set(id, v);
      if (focusNote.current === id) {
        focusNote.current = null;
        v.focus();
      }
    } else noteViews.current.delete(id);
  }, []);
  const noteFocus = useCallback((v: EditorView) => {
    focused.current = v;
    setHfState(v.state);
  }, []);
  const noteTransaction = useCallback((v: EditorView) => setHfState(v.state), []);

  const altText = useCallback(async () => {
    const view = activeView();
    const sel = view?.state.selection;
    if (!view || !(sel instanceof NodeSelection) || sel.node.type.name !== 'image') return;
    const input = await dialog.prompt(
      t('office.textdoc.imageAltTitle'),
      String(sel.node.attrs.alt ?? ''),
      t('office.textdoc.imageAltLabel'),
    );
    if (input === null) return;
    // the position may have moved while the dialog was open: read the selection again
    const now = view.state.selection;
    if (!(now instanceof NodeSelection) || now.node.type.name !== 'image') return;
    const tr = view.state.tr.setNodeMarkup(now.from, undefined, { ...now.node.attrs, alt: input });
    view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, now.from)));
  }, [activeView, t]);

  // ---- sections: section breaks and the page setup (ADR-0083) ----
  const addBreak = useCallback(
    (type: BreakType) => {
      const view = viewRef.current;
      if (!view || live.current.locked) return;
      const r = sectionBreak(view.state, sectionsRef.current, type);
      if (!r) return;
      // the model first: the dispatch below saves with it
      setSections(r.model);
      view.dispatch(r.tr);
      view.focus();
    },
    [setSections],
  );

  const applyPageSetup = useCallback(
    (id: string, patch: SectionPatch) => {
      setDlg(null);
      if (live.current.locked || Object.keys(patch).length === 0) return;
      setSections(editSection(sectionsRef.current, id, patch));
      emit();
    },
    [emit, setSections],
  );

  const removeSectionBreak = useCallback(
    (id: string) => {
      setDlg(null);
      const view = viewRef.current;
      if (!view || live.current.locked) return;
      const r = removeBreak(view.state, sectionsRef.current, id);
      if (!r) return;
      setSections(r.model);
      view.dispatch(r.tr);
    },
    [setSections],
  );

  const canAct = (a: TextDocAction): boolean => {
    const { ui: u, source: src, styles: list } = latest.current;
    const editable = !live.current.locked;
    switch (a) {
      case 'styles-pane':
      case 'outline-pane':
      case 'comments-pane':
      case 'review-pane':
      case 'review-markup':
      case 'author-name':
      case 'print-preview':
        return true;
      case 'page-setup':
        return editable && activeView() === viewRef.current && !preview;
      case 'section-break-next':
      case 'section-break-continuous':
      case 'section-break-even':
      case 'section-break-odd':
        return editable && activeView() === viewRef.current && !preview && canBreak(src);
      case 'comment-new':
        return editable && activeView() === viewRef.current;
      case 'track-changes':
        return editable;
      case 'review-accept':
      case 'review-reject':
        return editable && currentRevision() !== null;
      case 'review-accept-all':
      case 'review-reject-all':
        return editable && currentRevision() !== null;
      case 'review-next':
      case 'review-prev':
        return currentRevision() !== null;
      case 'footnote-insert':
      case 'endnote-insert':
        return (
          editable && activeView() === viewRef.current && src.selection.$to.parent.inlineContent
        );
      case 'table-col-wider':
      case 'table-col-narrower':
        return editable && u.inTable;
      case 'table-merge':
        return editable && u.inTable && canMerge(src);
      case 'table-split':
        return editable && u.inTable && canSplit(src);
      case 'table-header-row':
        return editable && u.inTable;
      case 'image-alt':
        return (
          editable &&
          src.selection instanceof NodeSelection &&
          src.selection.node.type.name === 'image'
        );
      case 'style-update':
      case 'style-edit':
        return (
          editable && list.some((x) => x.id === styleIdOf(src, list) && x.kind === 'paragraph')
        );
      case 'editable-copy':
        return false; // the tab's own registration answers it
      default:
        return editable;
    }
  };

  const act = (a: TextDocAction): void => {
    const { ui: u, source: src, styles: list } = latest.current;
    const view = activeView();
    switch (a) {
      case 'bold':
      case 'italic':
      case 'underline':
      case 'strike':
        return run(TOGGLES[a]);
      case 'superscript':
        return run(toggleSup);
      case 'subscript':
        return run(toggleSub);
      case 'size-up':
        return run(bumpFontSize(1));
      case 'size-down':
        return run(bumpFontSize(-1));
      case 'highlight':
        return run(setHighlight(u.highlight === '' ? 'yellow' : null));
      case 'clear-format':
        return run(clearFormatting);
      case 'align-left':
      case 'align-center':
      case 'align-right':
      case 'align-justify':
        return run(setAlign(a.slice(6) as 'left'));
      case 'line-single':
        return run(setLineSpacing({ kind: 'lines', value: 1 }));
      case 'line-1-5':
        return run(setLineSpacing({ kind: 'lines', value: 1.5 }));
      case 'line-double':
        return run(setLineSpacing({ kind: 'lines', value: 2 }));
      case 'paragraph':
        return setDlg({ kind: 'paragraph' });
      case 'keep-next':
        return run(toggleKeepNext);
      case 'keep-lines':
        return run(toggleKeepLines);
      case 'page-break-before':
        return run(togglePageBreakBefore);
      case 'styles-pane':
        return setPane((p) => (p === 'styles' ? null : 'styles'));
      case 'outline-pane':
        return setPane((p) => (p === 'outline' ? null : 'outline'));
      case 'style-create':
        return void createStyle();
      case 'style-update': {
        const cur = list.find((x) => x.id === styleIdOf(src, list));
        return cur ? updateStyle(cur) : undefined;
      }
      case 'style-edit': {
        const cur = list.find((x) => x.id === styleIdOf(src, list));
        return cur ? setDlg({ kind: 'style', style: cur }) : undefined;
      }
      case 'header-edit':
        return hfEnter('header');
      case 'footer-edit':
        return hfEnter('footer');
      case 'insert-page-number':
        return run(insertField('PAGE'));
      case 'insert-page-count':
        return run(insertField('NUMPAGES'));
      case 'first-page-different':
        return setHf(withFlags(hfRef.current, { titlePg: !hfRef.current.titlePg }));
      case 'odd-even-different':
        return setHf(withFlags(hfRef.current, { evenAndOdd: !hfRef.current.evenAndOdd }));
      case 'table-merge':
        return run(mergeSelectedCells);
      case 'table-split':
        return run(splitSelectedCell);
      case 'table-header-row':
        return run(toggleHeaderRow);
      case 'image-alt':
        return void altText();
      case 'comment-new':
        return void startComment();
      case 'comments-pane':
        return setPane((p) => (p === 'comments' ? null : 'comments'));
      case 'author-name':
        return void askAuthor();
      case 'track-changes':
        return void toggleTracking();
      case 'review-pane':
        return setPane((p) => (p === 'revisions' ? null : 'revisions'));
      case 'review-accept':
      case 'review-reject': {
        const r = currentRevision();
        return r ? resolveOne(r, a === 'review-accept' ? 'accept' : 'reject') : undefined;
      }
      case 'review-accept-all':
        return resolveEvery('accept');
      case 'review-reject-all':
        return resolveEvery('reject');
      case 'review-next':
        return stepRevision(1);
      case 'review-prev':
        return stepRevision(-1);
      case 'review-markup':
        return setMarkup((m) => (m === 'all' ? 'final' : 'all'));
      case 'footnote-insert':
        return addNote('footnote');
      case 'endnote-insert':
        return addNote('endnote');
      case 'table-col-wider':
        return run(resizeColumn(COLUMN_STEP));
      case 'table-col-narrower':
        return run(resizeColumn(-COLUMN_STEP));
      case 'page-setup':
        return setDlg({ kind: 'page' });
      case 'section-break-next':
        return addBreak('nextPage');
      case 'section-break-continuous':
        return addBreak('continuous');
      case 'section-break-even':
        return addBreak('evenPage');
      case 'section-break-odd':
        return addBreak('oddPage');
      case 'print-preview':
        return setPreview((p) => !p);
      case 'toc-insert':
        return void insertToc();
      case 'fields-update':
        return void updateFields();
      case 'editable-copy':
        return;
    }
    void view;
  };
  const actRef = useRef({ can: canAct, run: act });
  useEffect(() => {
    actRef.current = { can: canAct, run: act };
  });
  useEffect(
    () =>
      registerTextDoc({
        path,
        can: (a) => actRef.current.can(a),
        run: (a) => actRef.current.run(a),
      }),
    [path],
  );

  const applyParagraph = (patch: ParagraphPatch): void => {
    setDlg(null);
    run(setParagraph(patch));
  };

  const hfFocus = useCallback((v: EditorView) => {
    focused.current = v;
    setHfState(v.state);
  }, []);
  const hfTransaction = useCallback(
    (kind: HFKind, slot: HFSlot, v: EditorView, changed: boolean) => {
      setHfState(v.state);
      if (changed) setHf(withPartDoc(hfRef.current, kind, slot, v.state.doc));
      else bump();
    },
    [setHf],
  );
  const hfView = useCallback((kind: HFKind, v: EditorView | null) => {
    hfViews.current[kind] = v;
    if (!v && focused.current?.isDestroyed) {
      focused.current = null;
      setHfState(null);
    }
  }, []);

  // the part on show for each kind, and the one being edited
  const slotOf = (kind: HFKind): HFSlot =>
    hfEditing?.kind === kind ? hfEditing.slot : displaySlot(hf, kind);
  const zone = (kind: HFKind) => {
    const slot = slotOf(kind);
    return (
      <HeaderFooterZone
        kind={kind}
        part={hf[kind][slot]}
        viewKey={`${kind}:${slot}:${session.token}`}
        locked={locked}
        editing={hfEditing?.kind === kind}
        token={session.token}
        images={images}
        onEnter={() => hfEnter(kind, slot)}
        onExit={hfLeave}
        onFocus={hfFocus}
        onTransaction={(v, changed) => hfTransaction(kind, slot, v, changed)}
        onView={(v) => hfView(kind, v)}
      />
    );
  };

  // what the review panes and the notes areas show
  const shownComments = useMemo(
    () => visibleComments(comments, anchorIds(state.doc), baseline, removedShown),
    [comments, state.doc, baseline, removedShown],
  );
  const revisions = useMemo(
    () => (pane === 'revisions' ? listRevisions(state.doc) : []),
    [pane, state.doc],
  );
  const revisionCount = useMemo(() => listRevisions(state.doc).length, [state.doc]);
  const footnotes = useMemo(
    () => referencedNotes(state.doc, notes, 'footnote'),
    [state.doc, notes],
  );
  const endnotes = useMemo(() => referencedNotes(state.doc, notes, 'endnote'), [state.doc, notes]);
  const noteProps = {
    locked,
    token: session.token,
    viewKey: session.token,
    onChange: noteChanged,
    onFocus: noteFocus,
    onTransaction: noteTransaction,
    onView: noteView,
  };

  // The sheet is as wide as the widest page, and as tall at the top and bottom as the first and the last page need (a header
  // taller than its margin pushes the text down).
  const widest = Math.max(...sl.infos.map((i) => i.pageW));
  const drawn = layout && !layout.result.map.truncated ? layout.result.map.pages : null;
  const vars = {
    '--td-page-w': twipToPx(widest) + 'px',
    '--td-page-h': pageHeightPx + 'px',
    '--td-mt': (drawn?.[0] ? drawn[0].topInset : twipToPx(page.top)) + 'px',
    '--td-mr': twipToPx(widest - page.w + page.right) + 'px',
    '--td-mb':
      (drawn?.length ? drawn[drawn.length - 1]!.bottomInset : twipToPx(page.bottom)) + 'px',
    '--td-ml': twipToPx(page.left) + 'px',
  } as CSSProperties;

  // the section the page setup is for (the one the cursor is in)
  const pageSetupAt = dlg?.kind === 'page' ? sectionAtSelection(state, sectionsModel) : null;

  const editingSlots: HFSlot[] = HF_SLOTS.filter(
    (x) => x === 'default' || (x === 'first' && hf.titlePg) || (x === 'even' && hf.evenAndOdd),
  );

  return (
    <div className="td-root">
      <Toolbar
        ui={ui}
        styles={styles}
        documentFonts={documentFonts}
        paragraph={paragraph}
        table={tableInfo}
        image={imageInfo}
        pane={pane}
        review={{
          tracking,
          markup,
          comments: shownComments.filter((c) => !c.parentId).length,
          revisions: revisionCount,
        }}
        disabled={locked || preview}
        preview={preview}
        imageBlocked={hfEditing !== null || hfState !== null}
        zoom={zoom}
        pages={pages}
        run={run}
        act={act}
        onLink={() => void onLink()}
        onImage={(f) => void onImage(f)}
        onImageWidth={onImageWidth}
        onZoom={setZoom}
      />
      {hfEditing && (
        <OfficeToolbar label={t('office.textdoc.hf.toolbar')} className="td-hf-bar">
          <ToolGroup>
            <ToolSelect
              label={t('office.textdoc.hf.part')}
              value={hfEditing.slot}
              onChange={(v) => hfEnter(hfEditing.kind, v as HFSlot)}
            >
              {editingSlots.map((x) => (
                <option key={x} value={x}>
                  {t(`office.textdoc.hf.slots.${x}`)}
                </option>
              ))}
            </ToolSelect>
            <label className="td-check">
              <input
                type="checkbox"
                checked={hf.titlePg}
                disabled={locked}
                onChange={() => act('first-page-different')}
              />
              {t('office.textdoc.hf.firstDifferent')}
            </label>
            <label className="td-check">
              <input
                type="checkbox"
                checked={hf.evenAndOdd}
                disabled={locked}
                onChange={() => act('odd-even-different')}
              />
              {t('office.textdoc.hf.oddEvenDifferent')}
            </label>
          </ToolGroup>
          <ToolGroup>
            <ToolButton
              label={t('office.textdoc.pageNumberInsert')}
              disabled={locked}
              onClick={() => act('insert-page-number')}
            >
              #
            </ToolButton>
            <ToolButton
              label={t('office.textdoc.pageCountInsert')}
              disabled={locked}
              onClick={() => act('insert-page-count')}
            >
              ##
            </ToolButton>
            <ToolButton
              label={t('office.textdoc.hf.close')}
              keepSelection={false}
              onClick={hfLeave}
            >
              ×
            </ToolButton>
          </ToolGroup>
        </OfficeToolbar>
      )}
      {findOpen && (
        <FindBar
          key={findOpen.n}
          find={find}
          readOnly={locked}
          focusReplace={findOpen.replace}
          onClose={closeFind}
        />
      )}
      {notice !== '' && (
        <div className="banner" role="alert">
          <span>{notice}</span>
          <button onClick={() => setNotice('')}>{t('office.textdoc.dismiss')}</button>
        </div>
      )}
      {preview && (
        <PagePreview
          ctx={
            real && !real.result.map.truncated ? pagesContextOf(real.result, real.doc, scope) : null
          }
          images={images}
          zoom={zoom}
          onClose={() => setPreview(false)}
        />
      )}
      {cutMode === 'blocks' && pages > 1 && (
        <div className="banner" role="status" data-testid="textdoc-cut-fallback">
          <span>{t('office.textdoc.page.blocksOnly')}</span>
        </div>
      )}
      {layoutStopped && (
        <div className="banner" role="status" data-testid="textdoc-layout-stopped">
          <span>{t('office.textdoc.page.tooLong')}</span>
        </div>
      )}
      <div className="td-main" hidden={preview}>
        <div className="td-scroll">
          <div className="td-zoom" style={{ zoom: zoom / 100 }}>
            <div
              className={`td-sheet ${scope}${markup === 'final' ? ' td-markup-final' : ''}${drawn ? ' td-paged' : ''}`}
              ref={sheet}
              style={vars}
            >
              {zone('header')}
              <div className="td-paper" ref={host} style={vars} data-testid="textdoc-paper" />
              <NotesZone kind="footnote" notes={footnotes} {...noteProps} />
              <NotesZone kind="endnote" notes={endnotes} {...noteProps} />
              {zone('footer')}
            </div>
          </div>
        </div>
        {pane === 'styles' && (
          <StylesPane
            styles={styles}
            current={styleIdOf(source, styles)}
            disabled={locked}
            onApply={applyStyle}
            onCreate={() => void createStyle()}
            onUpdate={updateStyle}
            onEdit={(style) => setDlg({ kind: 'style', style })}
            onClose={() => setPane(null)}
          />
        )}
        {pane === 'outline' && (
          <OutlinePane items={outline} onGo={goTo} onClose={() => setPane(null)} />
        )}
        {pane === 'comments' && (
          <CommentsPane
            comments={shownComments}
            activeId={activeComment}
            readOnly={locked}
            composing={composer !== null}
            canCompose={!locked}
            onCompose={() => void startComment()}
            onCancelCompose={() => setComposer(null)}
            onSubmitNew={submitComment}
            onReply={replyComment}
            onToggleDone={toggleDone}
            onDelete={deleteComment}
            onGo={goToComment}
            onClose={() => setPane(null)}
            testId="textdoc-comments-pane"
          />
        )}
        {pane === 'revisions' && (
          <RevisionsPane
            revisions={revisions}
            tracking={tracking}
            markup={markup}
            disabled={locked}
            onTracking={() => void toggleTracking()}
            onMarkup={setMarkup}
            onGo={goToRevision}
            onResolve={resolveOne}
            onResolveAll={resolveEvery}
            onStep={stepRevision}
            onClose={() => setPane(null)}
          />
        )}
      </div>
      {dlg?.kind === 'paragraph' && (
        <ParagraphDialog info={paragraph} onApply={applyParagraph} onClose={() => setDlg(null)} />
      )}
      {dlg?.kind === 'page' && pageSetupAt !== null && (
        <PageSetupDialog
          key={pageSetupAt.id}
          info={sl.infos[pageSetupAt.index]!}
          position={{ index: pageSetupAt.index, count: sl.ids.length }}
          onApply={(patch) => applyPageSetup(pageSetupAt.id, patch)}
          onRemoveBreak={
            pageSetupAt.id !== sectionsModel.finalId
              ? () => removeSectionBreak(pageSetupAt.id)
              : null
          }
          onClose={() => setDlg(null)}
        />
      )}
      {dlg?.kind === 'style' && (
        <StyleDialog
          style={dlg.style}
          styles={styles}
          onClose={() => setDlg(null)}
          onApply={(next) => {
            setDlg(null);
            setStyles(upsert(stylesRef.current, next));
          }}
        />
      )}
    </div>
  );
}

/**
 * The review and column keys. The registry holds the global hotkeys back while a text field has the focus
 * (the page is one), so the page answers these itself, through the same commands.
 */
const PAGE_COMMANDS = new Set([
  'textdoc:comment-new',
  'textdoc:track-changes',
  'textdoc:footnote-insert',
  'textdoc:endnote-insert',
  'textdoc:table-col-wider',
  'textdoc:table-col-narrower',
  'textdoc:section-break-next',
]);

function pageCommand(event: KeyboardEvent): ReturnType<typeof commandById.get> | null {
  const index = comboIndex(currentCombos(useSettings.getState().hotkeys));
  for (const combo of combosFromEvent(event)) {
    for (const id of index.get(normalizeCombo(combo)) ?? []) {
      const c = commandById.get(id);
      if (c && PAGE_COMMANDS.has(id) && isEnabled(c)) return c;
    }
  }
  return null;
}

const TOGGLES = {
  bold: toggleBold,
  italic: toggleItalic,
  underline: toggleUnderline,
  strike: toggleStrike,
} as const;

/** The id of the paragraph style at the cursor (the style of the block, or the default of its kind). */
function styleIdOf(state: EditorState, styles: readonly StyleDef[]): string {
  return styleValue(toolbarState(state), styles);
}

/** The position of a node of the page in the document; 0 for one the view cannot place. */
/** The ids of the comments the engine handed over. */
const comments0 = (res: OfficeModel.DocxOpenResult): string[] =>
  (res.comments ?? []).map((c) => c.id);

/** The number of pages of the section a position is in. */
function sectionPagesAt(snap: Snapshot, pos: number): number {
  const section = snap.result.blockSection[locate(snap.doc, pos).block] ?? 0;
  return snap.result.map.sectionPages[section] ?? snap.result.map.pages.length;
}

function safePos(view: EditorView, el: HTMLElement): number {
  try {
    return view.posAtDOM(el, 0);
  } catch {
    return 0;
  }
}
