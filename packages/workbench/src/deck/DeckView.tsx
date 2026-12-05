// The slide deck editor (ADR-0077), lazy-loaded by NoteView. The bytes load through
// useBinaryDocument (hash, conflicts, external changes); the core opens them into the model, which
// then lives here: every change is a command on the tab's undo stack and saves the whole deck back
// through PptxAPI.SavePptx, which patches only the slides that changed. A protected presentation, or
// a read-only vault, opens for reading and presenting only.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import { useBinaryDocument } from '../editor/useBinaryDocument';
import { displayPath } from '../embeds/media';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { ErrorBoundary } from '../ui/ErrorBoundary';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { errorCodeOf, errorMessage } from '../util/errors';
import { registerOffice } from '../office/controller';
import { DocumentBanners } from '../office/ui/DocumentBanners';
import { FindBar } from '../office/ui/FindBar';
import type { OfficeFind } from '../office/types';
import { registerExporter } from '../office/exporters';
import { deckActions } from './actions';
import { getClip } from './clipboard';
import { createDeckFind } from './findController';
import { FormatPane } from './FormatPane';
import { SelectionPane } from './SelectionPane';
import { SlideSorter } from './SlideSorter';
import { canDeckAction, runDeckAction } from './runAction';
import { deckExporter } from './exporter';
import { DECK_MASTER_ACTIONS, registerDeck, type DeckController } from './controller';
import { MasterView, type MasterApi } from './MasterView';
import { MEDIA_ACCEPT, type MediaKind } from './mediaOps';
import './deck.css';
import { MediaCache } from './media';
import { createCommentSync, type CommentSync } from './comments';
import { DeckComments } from './DeckComments';
import { DesignPane } from './DesignPane';
import { buildIdMap, slideIndex, type Deck } from './model';
import { NotesPanel } from './NotesPanel';
import { Present } from './Present';
import { Stage } from './Stage';
import { useStore } from 'zustand';
import { createDeckStore, type DeckStore } from './store';
import { Thumbnails } from './Thumbnails';
import { Toolbar } from './Toolbar';

/** Ends a core session; a failure to do so is not worth telling the user (the core drops it at exit). */
function closeQuietly(token: string): void {
  try {
    void api.pptx.closePptx(token).catch(() => undefined);
  } catch {
    /* no bridge (the page is going away) */
  }
}

interface Opened {
  token: string;
  ds: DeckStore;
  media: MediaCache;
  /** What the comments of a save send (see comments.ts). */
  sync: CommentSync;
  readOnly: boolean;
  reason: string;
}

export function DeckView({ vaultId, path }: { vaultId: string; path: string }) {
  const { t } = useTranslation();
  const doc = useBinaryDocument(vaultId, path);
  const docRef = useRef(doc);
  useEffect(() => {
    docRef.current = doc;
  });
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const [opened, setOpened] = useState<{ version: number; value: Opened } | null>(null);
  const [failed, setFailed] = useState<{ version: number; error: string } | null>(null);
  const [show, setShow] = useState<{ deck: Deck; start: number; media: MediaCache } | null>(null);
  const [saveProblem, setSaveProblem] = useState('');
  /** A new comment is being written in the comments pane. */
  const [composing, setComposing] = useState(false);
  /** A theme change is on its way to the core and back. */
  const [themeBusy, setThemeBusy] = useState(false);
  const themeBusyRef = useRef(false);
  /** The search bar: shown, with the replace field in front when asked (n makes a new request focus it). */
  const [findOpen, setFindOpen] = useState<{ replace: boolean; n: number } | null>(null);
  const changePicture = useRef<HTMLInputElement>(null);
  const videoInput = useRef<HTMLInputElement>(null);
  const audioInput = useRef<HTMLInputElement>(null);
  /** The schema view while it is open: the commands of the text and the shapes go to its stage. */
  const masterApi = useRef<MasterApi | null>(null);
  const onMasterApi = useCallback((a: MasterApi | null): void => {
    masterApi.current = a;
  }, []);
  const pickMedia = useCallback((kind: MediaKind): void => {
    (kind === 'video' ? videoInput : audioInput).current?.click();
  }, []);
  /** The masters of the last deck the core has seen: a save that changed them adopts what the core resolved. */
  const lastMasters = useRef<Deck['masters'] | null>(null);
  const store = useRef<DeckStore | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const { status, version } = doc;

  // The core's session for the bytes on screen: opened when they load or are replaced from disk
  // (version), closed after the pending save has used it.
  useEffect(() => {
    if (status !== 'ready') return;
    let cancelled = false;
    let token = '';
    let media: MediaCache | null = null;
    void (async () => {
      try {
        const res = await api.pptx.openPptx(encodeBase64(docRef.current.data));
        token = res.token;
        if (cancelled) {
          closeQuietly(token);
          token = '';
          return;
        }
        const deck = res.deck as unknown as Deck;
        const tk = token;
        media = new MediaCache((owner, rId) => api.pptx.readMedia(tk, owner, rId));
        // A reload from disk replaces the model: the history starts over, so an undo can never
        // bring back what the file no longer has.
        if (store.current) store.current.load(deck);
        else store.current = createDeckStore(deck);
        lastMasters.current = deck.masters;
        const sync = createCommentSync();
        sync.reset(deck);
        setFailed(null);
        setOpened({
          version,
          value: {
            token,
            ds: store.current,
            media,
            sync,
            readOnly: res.readOnly,
            reason: res.reason ?? '',
          },
        });
      } catch (e) {
        if (!cancelled) setFailed({ version, error: errorMessage(e) });
      }
    })();
    return () => {
      cancelled = true;
      const id = token;
      const m = media;
      if (!id) return;
      void docRef.current
        .current()
        .catch(() => undefined)
        .finally(() => {
          m?.dispose();
          closeQuietly(id);
        });
    };
  }, [status, version]);

  const session = opened?.version === version ? opened.value : null;
  // while a theme change is on its way to the core and back the deck is read-only (stage, thumbnails, panes,
  // commands, shortcuts, clipboard): an edit made meanwhile would be lost when the returned deck replaces the model
  const readOnly = !session || session.readOnly || vaultReadOnly || themeBusy;
  const actions = useMemo(
    () => (session ? deckActions(session.ds, session.media) : null),
    [session],
  );
  const find = useMemo<OfficeFind | null>(
    () => (session && actions ? createDeckFind(session.ds, actions) : null),
    [session, actions],
  );
  const { markDirty } = doc;

  // Every change of the model saves the deck: the serializer runs inside the document's save queue
  // (one at a time, and once per revision), and adopts the ids the core assigned.
  useEffect(() => {
    if (!session || session.readOnly || vaultReadOnly) return;
    const { ds, token, sync } = session;
    let cache: { rev: number; p: Promise<Uint8Array> } | null = null;
    const run = async (): Promise<Uint8Array> => {
      // The confirmed model, never the preview of a gesture in progress.
      const sent = ds.store.getState().committed;
      // the comments go only on the slides where they changed
      const wire = sync.forSave(sent);
      try {
        const res = await api.pptx.savePptx(token, JSON.stringify(wire));
        sync.reset(res.deck);
        const saved = res.deck as unknown as Deck;
        // the placeholders and styles the core resolved are adopted when the save carried a change to a master or layout
        const schemaChanged = wire.masters !== lastMasters.current;
        lastMasters.current = wire.masters;
        ds.adopt(buildIdMap(wire, saved), schemaChanged ? saved : undefined);
        // a reset the save carried is done: it is not asked for again with the next save
        if (sent.slides.some((s) => s.reset)) ds.clearResets();
        setSaveProblem('');
        return decodeBase64(res.data);
      } catch (e) {
        setSaveProblem(errorCodeOf(e));
        throw e;
      }
    };
    const serialize = (): Promise<Uint8Array> => {
      const rev = ds.store.getState().revision;
      if (cache && cache.rev === rev) return cache.p;
      const prev = cache?.p ?? Promise.resolve(new Uint8Array(0));
      const p = prev.then(run, run);
      const mine = { rev, p };
      cache = mine;
      p.catch(() => {
        if (cache === mine) cache = null; // a failed save is tried again
      });
      return p;
    };
    return ds.store.subscribe((s, prev) => {
      if (s.revision !== prev.revision) markDirty(() => serialize());
    });
  }, [session, vaultReadOnly, markDirty]);

  // What the palette commands act on while this tab is in front.
  const sessionRef = useRef(session);
  useEffect(() => {
    sessionRef.current = session;
  });
  const present = useCallback((fromStart: boolean): void => {
    const s = sessionRef.current;
    if (!s) return;
    const { deck, slideId } = s.ds.store.getState();
    setShow({
      deck,
      start: fromStart ? 0 : Math.max(slideIndex(deck, slideId), 0),
      media: s.media,
    });
  }, []);
  const readOnlyRef = useRef(readOnly);
  useEffect(() => {
    readOnlyRef.current = readOnly;
  });
  /**
   * A change of the theme: the core works on the file it holds, so what is pending is saved first, then it is
   * asked, and the deck it reads back replaces the model (the colors of the slides that follow the theme have
   * changed). The history starts over, as for a reload: the steps before cannot be replayed on another theme.
   */
  const changeTheme = useCallback(
    async (call: (token: string) => Promise<{ data: string; deck: unknown }>): Promise<void> => {
      const s = sessionRef.current;
      if (!s || readOnlyRef.current || themeBusyRef.current) return;
      themeBusyRef.current = true;
      setThemeBusy(true);
      try {
        if (!(await docRef.current.flush())) throw new Error(t('office.deck.design.saveFirst'));
        const res = await call(s.token);
        const deck = res.deck as Deck;
        s.sync.reset(deck);
        s.ds.load(deck);
        lastMasters.current = deck.masters;
        docRef.current.markDirty(() => Promise.resolve(decodeBase64(res.data)));
      } catch (e) {
        await dialog.error(e);
      } finally {
        themeBusyRef.current = false;
        setThemeBusy(false);
      }
    },
    [t],
  );
  const findRef = useRef(find);
  useEffect(() => {
    findRef.current = find;
  });
  useEffect(() => {
    const act = (): ReturnType<typeof deckActions> | null =>
      sessionRef.current ? deckActions(sessionRef.current.ds, sessionRef.current.media) : null;
    const ro = (): boolean =>
      !sessionRef.current || sessionRef.current.readOnly || vaultReadOnly || themeBusyRef.current;
    /** The thumbnails or the sequence view have the focus: the clipboard is about slides. */
    const onSlides = (): boolean =>
      !!document.activeElement?.closest('.pp-thumbs, .pp-sorter') &&
      !!root.current?.contains(document.activeElement);
    const c: DeckController = {
      path,
      readOnly: ro,
      addSlide: () => act()?.addSlide(),
      duplicateSlide: () => act()?.duplicateSlide(),
      deleteSlide: () => act()?.deleteSlide(),
      present,
      can: (a) => {
        const s = sessionRef.current;
        if (!s) return false;
        const m = masterApi.current;
        if (DECK_MASTER_ACTIONS.has(a)) return !!m && m.can(a);
        // with the schema view open the text, shape and pane commands act on its stage, and the slide ones do not apply
        if (m && s.ds.store.getState().view === 'master') {
          return a === 'master-view' || a === 'view-normal' || m.can(a);
        }
        return canDeckAction(s.ds, a, ro());
      },
      run: (a) => {
        const s = sessionRef.current;
        const x = act();
        if (!s || !x) return;
        const m = masterApi.current;
        if (m && (DECK_MASTER_ACTIONS.has(a) || s.ds.store.getState().view === 'master')) {
          if (a === 'master-view' || a === 'view-normal') s.ds.setView('normal');
          else m.run(a);
          return;
        }
        runDeckAction(s.ds, x, a, {
          pickPicture: () => changePicture.current?.click(),
          compose: () => {
            s.ds.setPane('comments');
            setComposing(true);
          },
          pickMedia: (kind) => pickMedia(kind),
        });
      },
    };
    const offDeck = registerDeck(c);
    // undo and redo are the generic office:undo / office:redo
    const offOffice = registerOffice({
      kind: 'deck',
      path,
      readOnly: () => c.readOnly(),
      canUndo: () => !!sessionRef.current?.ds.store.getState().canUndo,
      canRedo: () => !!sessionRef.current?.ds.store.getState().canRedo,
      undo: () => act()?.undo(),
      redo: () => act()?.redo(),
      find: {
        search: (q) => findRef.current?.search(q) ?? Promise.resolve({ count: 0, current: -1 }),
        next: () => findRef.current?.next(),
        prev: () => findRef.current?.prev(),
        replace: (r, all) => findRef.current?.replace(r, all) ?? Promise.resolve(0),
      },
      openFind: (replace) => setFindOpen((o) => ({ replace, n: (o?.n ?? 0) + 1 })),
      clipboard: {
        copy: () => {
          const x = act();
          if (onSlides()) x?.copySlides(false);
          else void x?.copyShapes(false);
        },
        cut: () => {
          const x = act();
          if (onSlides()) x?.copySlides(true);
          else void x?.copyShapes(true);
        },
        paste: () => {
          const x = act();
          if (getClip()?.kind === 'slides') void x?.pasteSlides();
          else void x?.pasteShapes();
        },
      },
    });
    return () => {
      offDeck();
      offOffice();
    };
  }, [present, vaultReadOnly, path, pickMedia]);

  // The PDF export (deck:export-pdf) of the deck in front, from the live model.
  useEffect(
    () =>
      registerExporter(
        deckExporter({
          path,
          live: () => {
            const s = sessionRef.current;
            return s ? { deck: s.ds.store.getState().deck, media: s.media } : null;
          },
        }),
      ),
    [path],
  );

  const keepBoth = async (): Promise<void> => {
    try {
      const copy = await doc.keepBoth();
      if (copy)
        await dialog.alert(t('editor.keptBothTitle'), t('office.deck.keptBoth', { path: copy }));
    } catch (e) {
      await dialog.error(e);
    }
  };

  const focusStage = (): void =>
    root.current?.querySelector<HTMLElement>('.pp-stage-area')?.focus();

  return (
    <div ref={root} className="note-view pp-view" data-testid="deck-view">
      <div className="note-header">
        <span className="path" title={path}>
          {displayPath(path)}
        </span>
        <span className={`save-state ${doc.save}`} aria-live="polite">
          {doc.save === 'conflict' ? '' : t(`office.save.${doc.save}`)}
        </span>
      </div>
      <DocumentBanners
        path={path}
        banners={[
          doc.save === 'conflict' && {
            kind: 'conflict',
            text: t('office.deck.conflict'),
            onReload: () => void doc.reload(),
            onOverwrite: () => void doc.overwrite(),
            onKeepBoth: () => void keepBoth(),
          },
          doc.save === 'error' &&
            !!doc.error &&
            saveProblem === 'invalid-document' && {
              kind: 'error',
              text: t('office.deck.saveInvalid', { error: doc.error }),
              actions: (
                <>
                  <button onClick={() => session?.ds.undo()}>{t('office.deck.undo')}</button>
                  <button onClick={() => void doc.reload()}>{t('editor.reload')}</button>
                </>
              ),
            },
          doc.save === 'error' &&
            !!doc.error &&
            saveProblem !== 'invalid-document' && {
              kind: 'error',
              text: t('office.deck.saveFailed', { error: doc.error }),
            },
          doc.status === 'error' && { kind: 'error', text: doc.error },
          failed?.version === version && {
            kind: 'error',
            text: t('office.deck.openFailed', { error: failed.error }),
            openOutside: true,
          },
          !!session?.readOnly && {
            kind: 'status',
            text: t('office.deck.readOnlyFile', { reason: session.reason }),
            openOutside: true,
          },
          !!session &&
            !session.readOnly &&
            vaultReadOnly && {
              kind: 'status',
              text: t('office.deck.readOnlyVault'),
              openOutside: true,
            },
        ]}
      />
      {!session && failed?.version !== version && doc.status !== 'error' && (
        <p className="muted pp-loading">{t('office.loading')}</p>
      )}
      {session && actions && findOpen && find && (
        <FindBar
          key={findOpen.n}
          find={find}
          readOnly={readOnly}
          focusReplace={findOpen.replace}
          onClose={() => {
            setFindOpen(null);
            focusStage();
          }}
        />
      )}
      {session && actions && (
        <ErrorBoundary scope="view" resetKey={path}>
          <input
            ref={videoInput}
            type="file"
            hidden
            accept={MEDIA_ACCEPT.video}
            data-testid="deck-video-input"
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = '';
              if (f) void actions.addMedia('video', f).catch((err: unknown) => dialog.error(err));
            }}
          />
          <input
            ref={audioInput}
            type="file"
            hidden
            accept={MEDIA_ACCEPT.audio}
            data-testid="deck-audio-input"
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = '';
              if (f) void actions.addMedia('audio', f).catch((err: unknown) => dialog.error(err));
            }}
          />
          <input
            ref={changePicture}
            type="file"
            hidden
            accept="image/png,image/jpeg,image/gif"
            data-testid="deck-change-picture-input"
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = '';
              if (f) void actions.changePicture(f).catch((err: unknown) => dialog.error(err));
            }}
          />
          <Workspace
            key={session.token}
            session={session}
            actions={actions}
            readOnly={readOnly}
            focusStage={focusStage}
            pickPicture={() => changePicture.current?.click()}
            composing={composing}
            setComposing={setComposing}
            themeBusy={themeBusy}
            changeTheme={changeTheme}
            present={present}
            find={!!findOpen}
            onFind={() => setFindOpen((o) => (o ? null : { replace: false, n: 1 }))}
            pickMedia={pickMedia}
            onMasterApi={onMasterApi}
          />
        </ErrorBoundary>
      )}
      {show && (
        <Present
          deck={show.deck}
          start={show.start}
          media={show.media}
          onClose={() => setShow(null)}
        />
      )}
    </div>
  );
}

function Workspace({
  session,
  actions,
  readOnly,
  focusStage,
  pickPicture,
  composing,
  setComposing,
  themeBusy,
  changeTheme,
  present,
  find,
  onFind,
  pickMedia,
  onMasterApi,
}: {
  session: Opened;
  actions: ReturnType<typeof deckActions>;
  readOnly: boolean;
  focusStage: () => void;
  pickPicture: () => void;
  composing: boolean;
  setComposing: (on: boolean) => void;
  themeBusy: boolean;
  changeTheme: (call: (token: string) => Promise<{ data: string; deck: unknown }>) => Promise<void>;
  present: (fromStart: boolean) => void;
  find: boolean;
  onFind: () => void;
  pickMedia: (kind: MediaKind) => void;
  onMasterApi: (api: MasterApi | null) => void;
}) {
  const { ds, media } = session;
  const view = useStore(ds.store, (s) => s.view);
  if (view === 'master')
    return <MasterView real={ds} media={media} readOnly={readOnly} onApi={onMasterApi} />;
  return (
    <>
      <Toolbar
        ds={ds}
        actions={actions}
        readOnly={readOnly}
        present={present}
        find={find}
        onFind={onFind}
        pickMedia={pickMedia}
      />
      <WorkspaceMain
        session={session}
        actions={actions}
        readOnly={readOnly}
        focusStage={focusStage}
        pickPicture={pickPicture}
        composing={composing}
        setComposing={setComposing}
        themeBusy={themeBusy}
        changeTheme={changeTheme}
      />
    </>
  );
}

function WorkspaceMain({
  session,
  actions,
  readOnly,
  focusStage,
  pickPicture,
  composing,
  setComposing,
  themeBusy,
  changeTheme,
}: {
  session: Opened;
  actions: ReturnType<typeof deckActions>;
  readOnly: boolean;
  focusStage: () => void;
  pickPicture: () => void;
  composing: boolean;
  setComposing: (on: boolean) => void;
  themeBusy: boolean;
  changeTheme: (call: (token: string) => Promise<{ data: string; deck: unknown }>) => Promise<void>;
}) {
  const { ds, media } = session;
  const view = useStore(ds.store, (s) => s.view);
  const pane = useStore(ds.store, (s) => s.pane);
  return (
    <div className="pp-main">
      {view === 'normal' && (
        <Thumbnails
          ds={ds}
          actions={actions}
          media={media}
          readOnly={readOnly}
          focusStage={focusStage}
        />
      )}
      <div className="pp-center">
        {view === 'sorter' ? (
          <SlideSorter ds={ds} actions={actions} media={media} readOnly={readOnly} />
        ) : (
          <>
            <Stage ds={ds} media={media} readOnly={readOnly} />
            <NotesPanel ds={ds} readOnly={readOnly} />
          </>
        )}
      </div>
      {pane === 'comments' && (
        <DeckComments
          ds={ds}
          actions={actions}
          readOnly={readOnly}
          composing={composing}
          setComposing={setComposing}
        />
      )}
      {pane !== 'none' && pane !== 'comments' && (
        <aside className="pp-side">
          {pane === 'format' ? (
            <FormatPane
              ds={ds}
              actions={actions}
              readOnly={readOnly}
              pickPicture={pickPicture}
              media={media}
            />
          ) : pane === 'design' ? (
            <DesignPane
              ds={ds}
              readOnly={readOnly}
              busy={themeBusy}
              onApply={(id) => void changeTheme((tk) => api.pptx.applyPptxTheme(tk, id))}
              onColors={(colors) =>
                void changeTheme((tk) => api.pptx.setPptxThemeColors(tk, colors))
              }
              onFonts={(major, minor) =>
                void changeTheme((tk) => api.pptx.setPptxThemeFonts(tk, major, minor))
              }
            />
          ) : (
            <SelectionPane ds={ds} actions={actions} readOnly={readOnly} />
          )}
        </aside>
      )}
    </div>
  );
}
