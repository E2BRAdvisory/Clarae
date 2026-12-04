// The slide deck editor (ADR-0077), lazy-loaded by NoteView. The bytes load through
// useBinaryDocument (hash, conflicts, external changes); the core opens them into the model, which
// then lives here: every change is a command on the tab's undo stack and saves the whole deck back
// through PptxAPI.SavePptx, which patches only the slides that changed. A protected presentation, or
// a read-only vault, opens for reading and presenting only.
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../app/api';
import { downloadVaultFile, openExternally } from '../app/openFile';
import { useBinaryDocument } from '../editor/useBinaryDocument';
import { displayPath } from '../embeds/media';
import { useCan } from '../platform';
import { infoOf, useSync } from '../state/sync';
import { dialog } from '../ui/dialogs';
import { ErrorBoundary } from '../ui/ErrorBoundary';
import { decodeBase64, encodeBase64 } from '../util/base64';
import { errorCodeOf, errorMessage } from '../util/errors';
import { registerExporter } from '../office/exporters';
import { deckActions } from './actions';
import { deckExporter } from './exporter';
import { registerDeck, type DeckController } from './controller';
import './deck.css';
import { MediaCache } from './media';
import { buildIdMap, slideIndex, type Deck } from './model';
import { NotesPanel } from './NotesPanel';
import { Present } from './Present';
import { Stage } from './Stage';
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
  const desktop = useCan('openWithSystemApp');
  const vaultReadOnly = useSync((s) => infoOf(s, vaultId).readOnly);
  const [opened, setOpened] = useState<{ version: number; value: Opened } | null>(null);
  const [failed, setFailed] = useState<{ version: number; error: string } | null>(null);
  const [show, setShow] = useState<{ deck: Deck; start: number; media: MediaCache } | null>(null);
  const [saveProblem, setSaveProblem] = useState('');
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
        setFailed(null);
        setOpened({
          version,
          value: {
            token,
            ds: store.current,
            media,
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
  const readOnly = !session || session.readOnly || vaultReadOnly;
  const actions = useMemo(() => (session ? deckActions(session.ds) : null), [session]);
  const { markDirty } = doc;

  // Every change of the model saves the deck: the serializer runs inside the document's save queue
  // (one at a time, and once per revision), and adopts the ids the core assigned.
  useEffect(() => {
    if (!session || session.readOnly || vaultReadOnly) return;
    const { ds, token } = session;
    let cache: { rev: number; p: Promise<Uint8Array> } | null = null;
    const run = async (): Promise<Uint8Array> => {
      // The confirmed model, never the preview of a gesture in progress.
      const sent = ds.store.getState().committed;
      try {
        const res = await api.pptx.savePptx(token, JSON.stringify(sent));
        ds.adopt(buildIdMap(sent, res.deck));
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
  useEffect(() => {
    const act = (): ReturnType<typeof deckActions> | null =>
      sessionRef.current ? deckActions(sessionRef.current.ds) : null;
    const c: DeckController = {
      path,
      readOnly: () => !sessionRef.current || sessionRef.current.readOnly || vaultReadOnly,
      canUndo: () => !!sessionRef.current?.ds.store.getState().canUndo,
      canRedo: () => !!sessionRef.current?.ds.store.getState().canRedo,
      undo: () => act()?.undo(),
      redo: () => act()?.redo(),
      addSlide: () => act()?.addSlide(),
      duplicateSlide: () => act()?.duplicateSlide(),
      deleteSlide: () => act()?.deleteSlide(),
      present,
    };
    return registerDeck(c);
  }, [present, vaultReadOnly, path]);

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

  const openOutside = (
    <button onClick={() => void (desktop ? openExternally(path) : downloadVaultFile(path))}>
      {desktop ? t('openFile.openWithApp') : t('openFile.download')}
    </button>
  );

  const focusStage = (): void =>
    root.current?.querySelector<HTMLElement>('.pp-stage-area')?.focus();

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (!session || readOnly || !(e.ctrlKey || e.metaKey) || e.altKey) return;
    // Text fields undo their own text; the model follows through their change events.
    const el = e.target as HTMLElement;
    if (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT' || el.tagName === 'SELECT') return;
    const k = e.key.toLowerCase();
    if (k === 'z' && !e.shiftKey) session.ds.undo();
    else if ((k === 'z' && e.shiftKey) || k === 'y') session.ds.redo();
    else return;
    e.preventDefault();
    e.stopPropagation();
  };

  return (
    <div ref={root} className="note-view pp-view" data-testid="deck-view" onKeyDown={onKeyDown}>
      <div className="note-header">
        <span className="path" title={path}>
          {displayPath(path)}
        </span>
        <span className={`save-state ${doc.save}`} aria-live="polite">
          {doc.save === 'conflict' ? '' : t(`office.save.${doc.save}`)}
        </span>
      </div>
      {doc.save === 'conflict' && (
        <div className="banner" role="alert">
          <span>{t('office.deck.conflict')}</span>
          <button onClick={() => void doc.reload()}>{t('editor.reload')}</button>
          <button onClick={() => void doc.overwrite()}>{t('editor.overwrite')}</button>
          <button onClick={() => void keepBoth()}>{t('editor.keepBoth')}</button>
        </div>
      )}
      {doc.save === 'error' && doc.error && saveProblem === 'invalid-document' && (
        <div className="banner" role="alert">
          <span>{t('office.deck.saveInvalid', { error: doc.error })}</span>
          <button onClick={() => session?.ds.undo()}>{t('office.deck.undo')}</button>
          <button onClick={() => void doc.reload()}>{t('editor.reload')}</button>
        </div>
      )}
      {doc.save === 'error' && doc.error && saveProblem !== 'invalid-document' && (
        <div className="banner" role="alert">
          {t('office.deck.saveFailed', { error: doc.error })}
        </div>
      )}
      {doc.status === 'error' && (
        <div className="banner" role="alert">
          {doc.error}
        </div>
      )}
      {failed?.version === version && (
        <div className="banner" role="alert">
          <span>{t('office.deck.openFailed', { error: failed.error })}</span>
          {openOutside}
        </div>
      )}
      {session?.readOnly && (
        <div className="banner" role="status">
          <span>{t('office.deck.readOnlyFile', { reason: session.reason })}</span>
          {openOutside}
        </div>
      )}
      {session && !session.readOnly && vaultReadOnly && (
        <div className="banner" role="status">
          <span>{t('office.deck.readOnlyVault')}</span>
          {openOutside}
        </div>
      )}
      {!session && failed?.version !== version && doc.status !== 'error' && (
        <p className="muted pp-loading">{t('office.loading')}</p>
      )}
      {session && actions && (
        <ErrorBoundary scope="view" resetKey={path}>
          <Toolbar ds={session.ds} actions={actions} readOnly={readOnly} present={present} />
          <Workspace
            key={session.token}
            session={session}
            actions={actions}
            readOnly={readOnly}
            focusStage={focusStage}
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
}: {
  session: Opened;
  actions: ReturnType<typeof deckActions>;
  readOnly: boolean;
  focusStage: () => void;
}) {
  const { ds, media } = session;
  return (
    <div className="pp-main">
      <Thumbnails
        ds={ds}
        actions={actions}
        media={media}
        readOnly={readOnly}
        focusStage={focusStage}
      />
      <div className="pp-center">
        <Stage ds={ds} media={media} readOnly={readOnly} />
        <NotesPanel ds={ds} readOnly={readOnly} />
      </div>
    </div>
  );
}
