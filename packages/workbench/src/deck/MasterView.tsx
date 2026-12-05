// The schema view (ADR-0087): the slide master and its layouts, edited on the same stage as the slides. On the
// left the outline (master, then each layout with its thumbnail: pick, drag to reorder, add, duplicate, rename,
// delete); in the middle the part on the stage, with the handles, guides and in-place text of a slide; on the
// right the format and selection panes and the master's text styles. The view works on a projection of the
// deck (schema.ts) in a store of its own, which is only a work buffer: what it changes is handed to the deck's
// store as one step of its history, so there is a single undo, and a change that arrives from elsewhere
// (undo, a reload, what the core resolved at a save) is projected again.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useStore } from 'zustand';
import { Icon } from '../shell/icons';
import { OfficeToolbar, ToolGroup, ToolSelect, ToolSeparator } from '../office/ui/OfficeToolbar';
import { dialog } from '../ui/dialogs';
import { deckActions, type DeckActions } from './actions';
import { DECK_MASTER_ACTIONS, type DeckAction } from './controller';
import { FormatPane } from './FormatPane';
import { FormatGroups } from './FormatRow';
import type { MediaCache } from './media';
import { addShape, mapShapes, px, slideIndex, type Deck } from './model';
import { SelectionPane } from './SelectionPane';
import { SlideRender } from './SlideRender';
import { ShapeGallery } from './ShapeGallery';
import { Stage } from './Stage';
import { canDeckAction, runDeckAction } from './runAction';
import {
  LAYOUT_PLACEHOLDERS,
  MASTER_PLACEHOLDERS,
  cleanName,
  deleteLayout,
  duplicateLayout,
  findLayout,
  isMasterId,
  layoutUse,
  mergeSchema,
  moveLayout,
  newPlaceholder,
  projectSchema,
  readOnlyReason,
  renameLayout,
  setShowMasterShapes,
  setTextStyle,
  type PlaceholderType,
} from './schema';
import { createDeckStore, type DeckStore } from './store';
import { Btn } from './Toolbar';
import { TextStylesPane } from './TextStylesPane';

const THUMB_W = 150;

/** The actions of the slide editor that make sense on a master or a layout. */
const SCHEMA_ACTION =
  /^(bold|italic|underline|strike|size-|align-|bullets|numbering|indent-|clear-format|arrange-|insert-textbox|format-pane|selection-pane|slide-background)/;

/** What the view gives the commands while it is open (DeckView routes the commands to it). */
export interface MasterApi {
  /** The projection's store: the actions of the text, the shapes and the panes work on it. */
  ds: DeckStore;
  actions: DeckActions;
  can(a: DeckAction): boolean;
  run(a: DeckAction): void;
}

export function MasterView({
  real,
  media,
  readOnly,
  onApi,
}: {
  /** The deck's store: its history is the one history. */
  real: DeckStore;
  media: MediaCache;
  readOnly: boolean;
  /** Hands the view to the commands (null when it closes). */
  onApi: (api: MasterApi | null) => void;
}) {
  const { t } = useTranslation();
  const [pds] = useState(() => {
    const s = createDeckStore(projectSchema(real.store.getState().deck));
    // the view opens on the layout of the slide in front
    const { deck, slideId } = real.store.getState();
    const layoutId = deck.slides.find((x) => x.id === slideId)?.layoutId;
    if (layoutId) s.setSlide(layoutId);
    s.setPane('format');
    return s;
  });
  const base = useRef<Deck>(pds.store.getState().deck);
  /** True while the view writes to the deck's store: its own change is not projected again. */
  const writing = useRef(false);
  /** A change from elsewhere waits for the gesture or the text in progress to end. */
  const stale = useRef(false);
  const readOnlyRef = useRef(readOnly);
  useEffect(() => {
    readOnlyRef.current = readOnly;
  });
  const actions = useMemo(() => deckActions(pds, media), [pds, media]);
  const history = useMemo(() => deckActions(real, media), [real, media]);

  const deck = useStore(real.store, (s) => s.deck);
  const canUndo = useStore(real.store, (s) => s.canUndo);
  const canRedo = useStore(real.store, (s) => s.canRedo);
  const pdeck = useStore(pds.store, (s) => s.deck);
  const target = useStore(pds.store, (s) => s.slideId);
  const selection = useStore(pds.store, (s) => s.selection);
  const pane = useStore(pds.store, (s) => s.pane);
  const reason = readOnlyReason(deck, target);
  const isMaster = isMasterId(deck, target);
  const found = findLayout(deck, target);
  const master = deck.masters.find((m) => m.id === (isMaster ? target : found?.master.id));
  const off = readOnly || reason !== '';

  /** Projects the deck again; the selection stays where its shapes still are. */
  const reload = useCallback(
    (focus?: string): void => {
      const s = pds.store.getState();
      const keep = s.selection;
      const proj = projectSchema(real.store.getState().deck);
      base.current = proj;
      pds.load(proj);
      if (focus && slideIndex(proj, focus) >= 0) {
        pds.setSlide(focus);
        return;
      }
      const slide = proj.slides.find((x) => x.id === pds.store.getState().slideId);
      // a shape the core renumbered at a save is the one at the same place of the tree
      const was = s.deck.slides.find((x) => x.id === s.slideId)?.shapes ?? [];
      const alive = keep.flatMap((id) => {
        if (slide?.shapes.some((x) => x.id === id)) return [id];
        const at = was.findIndex((x) => x.id === id);
        const same = slide?.shapes[at];
        return same && same.kind === was[at]?.kind ? [same.id] : [];
      });
      if (alive.length > 0) pds.select(alive);
    },
    [pds, real],
  );

  /** A change of the deck outside the shapes of the stage (the list of layouts, a name, a style): one step. */
  const commit = useCallback(
    (
      label: string,
      fn: (d: Deck) => Deck,
      opts: { mergeKey?: string; focus?: string } = {},
    ): void => {
      writing.current = true;
      try {
        real.edit(label, fn, opts.mergeKey ? { mergeKey: opts.mergeKey } : {});
      } finally {
        writing.current = false;
      }
      reload(opts.focus);
    },
    [real, reload],
  );

  // What the stage changes goes to the deck as one step (a drag, a burst of typing, a nudge fold by their key).
  useEffect(
    () =>
      pds.store.subscribe((s, prev) => {
        if (s.revision !== prev.revision) {
          writing.current = true;
          try {
            const label = s.undoLabel || 'schema';
            // what the stage folds into one step (a drag, typing) folds in the deck's history too
            real.edit(label, (d) => mergeSchema(d, s.committed, base.current), {
              ...(s.undoMergeKey ? { mergeKey: `master:${s.undoMergeKey}` } : {}),
            });
          } finally {
            writing.current = false;
          }
          base.current = s.committed;
        }
        // a change from elsewhere that waited for the text or the gesture in progress
        if (stale.current && s.editing === null && s.deck === s.committed) {
          stale.current = false;
          reload();
        }
      }),
    [pds, real, reload],
  );

  // What arrives from elsewhere (undo and redo, a reload from disk, the placeholders and styles the core resolved
  // at a save) is projected again, unless a gesture or the text being typed would be lost: then it waits.
  useEffect(
    () =>
      real.store.subscribe((s, prev) => {
        if (writing.current || s.deck.masters === prev.deck.masters) return;
        const p = pds.store.getState();
        if (p.editing !== null || p.deck !== p.committed) stale.current = true;
        else reload();
      }),
    [pds, real, reload],
  );

  // ---- the list of layouts -----------------------------------------------------------------------------

  const refuse = useCallback(
    async (why: string, count?: number): Promise<void> => {
      await dialog.alert(
        t('office.deck.master.layouts'),
        why === 'in-use'
          ? t('office.deck.master.errInUse', { count: count ?? 0 })
          : why === 'last'
            ? t('office.deck.master.errLast')
            : t('office.deck.master.errReadOnly'),
      );
    },
    [t],
  );

  const addLayout = useCallback((): void => {
    const d = real.store.getState().deck;
    const id = pds.store.getState().slideId;
    const at = findLayout(d, id);
    const src = at?.layout ?? d.masters.find((m) => m.id === id)?.layouts[0];
    if (!src) return;
    const r = duplicateLayout(d, src.id, t('office.deck.master.newName'));
    if (r) commit('addLayout', () => r.deck, { focus: r.id });
    else void refuse('read-only');
  }, [real, pds, commit, refuse, t]);

  const duplicate = useCallback((): void => {
    const d = real.store.getState().deck;
    const at = findLayout(d, pds.store.getState().slideId);
    if (!at) return;
    const r = duplicateLayout(
      d,
      at.layout.id,
      t('office.deck.master.copyName', { name: at.layout.name ?? '' }),
    );
    if (r) commit('duplicateLayout', () => r.deck, { focus: r.id });
    else void refuse('read-only');
  }, [real, pds, commit, refuse, t]);

  const rename = useCallback(async (): Promise<void> => {
    const at = findLayout(real.store.getState().deck, pds.store.getState().slideId);
    if (!at || at.master.readOnly || at.layout.readOnly) return;
    const name = await dialog.prompt(
      t('office.deck.master.rename'),
      at.layout.name ?? '',
      t('office.deck.master.name'),
    );
    if (name === null || cleanName(name) === '') return;
    commit('renameLayout', (d) => renameLayout(d, at.layout.id, name));
  }, [real, pds, commit, t]);

  const remove = useCallback(async (): Promise<void> => {
    const d = real.store.getState().deck;
    const at = findLayout(d, pds.store.getState().slideId);
    if (!at) return;
    const r = deleteLayout(d, at.layout.id);
    if ('refused' in r) {
      await refuse(r.refused, r.count);
      return;
    }
    const ok = await dialog.confirm(
      t('office.deck.master.delete'),
      t('office.deck.master.deleteConfirm', { name: at.layout.name ?? '' }),
      true,
    );
    if (ok) commit('deleteLayout', () => r.deck, { focus: r.next });
  }, [real, pds, commit, refuse, t]);

  const move = useCallback(
    (by: number): void => {
      const d = real.store.getState().deck;
      const id = pds.store.getState().slideId;
      const at = findLayout(d, id);
      if (!at) return;
      commit('moveLayout', (x) => moveLayout(x, id, at.index + by), { focus: id });
    },
    [real, pds, commit],
  );

  const addPlaceholder = useCallback(
    (type: PlaceholderType): void => {
      const s = pds.store.getState();
      const slide = s.deck.slides.find((x) => x.id === s.slideId);
      const d = real.store.getState().deck;
      if (!slide || readOnlyRef.current || readOnlyReason(d, slide.id) !== '') return;
      const master = isMasterId(d, slide.id);
      if (master && !(MASTER_PLACEHOLDERS as readonly string[]).includes(type)) return;
      const shape = newPlaceholder(s.deck, slide.shapes, type, master);
      pds.edit('addPlaceholder', (x) => addShape(x, slide.id, shape), { select: [shape.id] });
    },
    [pds, real],
  );

  // ---- what the commands reach -------------------------------------------------------------------------

  useEffect(() => {
    const writable = (): boolean => {
      const d = real.store.getState().deck;
      return !readOnlyRef.current && readOnlyReason(d, pds.store.getState().slideId) === '';
    };
    const layoutAt = () => findLayout(real.store.getState().deck, pds.store.getState().slideId);
    const api: MasterApi = {
      ds: pds,
      actions,
      can(a) {
        if (DECK_MASTER_ACTIONS.has(a)) {
          const at = layoutAt();
          switch (a) {
            case 'master-close':
            case 'master-text-styles':
              return true;
            case 'layout-add':
            case 'placeholder-add':
              return writable();
            case 'layout-duplicate':
            case 'layout-rename':
            case 'layout-delete':
              return !!at && writable();
            case 'layout-move-up':
              return !!at && writable() && at.index > 0;
            case 'layout-move-down':
              return !!at && writable() && at.index < at.master.layouts.length - 1;
            default:
              return false;
          }
        }
        if (!SCHEMA_ACTION.test(a)) return false;
        return canDeckAction(pds, a, !writable());
      },
      run(a) {
        switch (a) {
          case 'master-close':
            real.setView('normal');
            return;
          case 'master-text-styles': {
            const cur = pds.store.getState().pane;
            pds.setPane(cur === 'styles' ? 'format' : 'styles');
            return;
          }
          case 'layout-add':
            return addLayout();
          case 'layout-duplicate':
            return duplicate();
          case 'layout-rename':
            void rename();
            return;
          case 'layout-delete':
            void remove();
            return;
          case 'layout-move-up':
            return move(-1);
          case 'layout-move-down':
            return move(1);
          case 'placeholder-add':
            return addPlaceholder('body');
          default:
            if (SCHEMA_ACTION.test(a))
              runDeckAction(pds, actions, a, {
                pickPicture: () => undefined,
                compose: () => undefined,
                pickMedia: () => undefined,
              });
        }
      },
    };
    onApi(api);
    return () => onApi(null);
  }, [pds, real, actions, onApi, addLayout, duplicate, rename, remove, move, addPlaceholder]);

  // ---- the part ---------------------------------------------------------------------------------------

  const name = (id: string, fallback: string): string => {
    const m = deck.masters.find((x) => x.id === id);
    if (m) return m.name || fallback;
    return findLayout(deck, id)?.layout.name || fallback;
  };
  const stageName = isMaster
    ? name(target, t('office.deck.master.master'))
    : name(target, t('office.deck.master.layout'));
  const picked =
    selection.length === 1
      ? pdeck.slides.find((s) => s.id === target)?.shapes.find((s) => s.id === selection[0])
      : undefined;
  const types = isMaster ? MASTER_PLACEHOLDERS : LAYOUT_PLACEHOLDERS;
  const [dragging, setDragging] = useState<string | null>(null);

  const outline = deck.masters.flatMap((m, mi) => [
    {
      id: m.id,
      label: m.name || t('office.deck.master.master'),
      master: true,
      lock: !!m.readOnly,
      mi,
    },
    ...m.layouts.map((l, li) => ({
      id: l.id,
      label: l.name || t('office.deck.master.layoutN', { n: li + 1 }),
      master: false,
      lock: !!(m.readOnly || l.readOnly),
      mi,
    })),
  ]);

  return (
    <div
      className="pp-master"
      data-testid="deck-master-view"
      role="region"
      aria-label={t('office.deck.master.label')}
    >
      <OfficeToolbar className="cv-toolbar pp-toolbar" label={t('office.deck.master.tools')}>
        <Btn
          label={t('office.deck.master.close')}
          onClick={() => real.setView('normal')}
          testId="deck-master-close"
        >
          <Icon name="close" size={16} /> {t('office.deck.master.closeShort')}
        </Btn>
        <ToolSeparator className="cv-sep" />
        <Btn
          label={t('office.deck.undo')}
          onClick={() => history.undo()}
          disabled={readOnly || !canUndo}
        >
          <Icon name="undo" />
        </Btn>
        <Btn
          label={t('office.deck.redo')}
          onClick={() => history.redo()}
          disabled={readOnly || !canRedo}
        >
          <Icon name="redo" />
        </Btn>
        <ToolSeparator className="cv-sep" />
        <ToolGroup label={t('office.deck.master.layouts')}>
          <Btn
            label={t('office.deck.master.add')}
            onClick={addLayout}
            disabled={readOnly || (!isMaster && !found)}
            testId="deck-layout-add"
          >
            <Icon name="plus" size={16} /> {t('office.deck.master.addShort')}
          </Btn>
          <Btn
            label={t('office.deck.master.duplicate')}
            onClick={duplicate}
            disabled={off || !found}
            testId="deck-layout-duplicate"
          >
            {t('office.deck.duplicateShort')}
          </Btn>
          <Btn
            label={t('office.deck.master.rename')}
            onClick={() => void rename()}
            disabled={off || !found}
            testId="deck-layout-rename"
          >
            <Icon name="edit" size={16} />
          </Btn>
          <Btn
            label={t('office.deck.master.delete')}
            onClick={() => void remove()}
            disabled={off || !found}
            testId="deck-layout-delete"
          >
            <Icon name="delete" size={16} />
          </Btn>
          <Btn
            label={t('office.deck.master.up')}
            onClick={() => move(-1)}
            disabled={off || !found || found.index === 0}
          >
            <Icon name="arrowUp" size={16} />
          </Btn>
          <Btn
            label={t('office.deck.master.down')}
            onClick={() => move(1)}
            disabled={off || !found || found.index >= (found?.master.layouts.length ?? 1) - 1}
          >
            <Icon name="arrowDown" size={16} />
          </Btn>
        </ToolGroup>
        <ToolSeparator className="cv-sep" />
        <Btn label={t('office.deck.addText')} onClick={() => actions.addTextbox()} disabled={off}>
          {t('office.deck.textShort')}
        </Btn>
        <ShapeGallery disabled={off} onPick={(g) => actions.addShape(g)} />
        <ToolSelect
          label={t('office.deck.master.placeholder')}
          disabled={off}
          value=""
          onChange={(v) => v && addPlaceholder(v as PlaceholderType)}
        >
          <option value="">{t('office.deck.master.placeholderShort')}</option>
          {types.map((p) => (
            <option key={p} value={p}>
              {t(`office.deck.master.phType_${p}`)}
            </option>
          ))}
        </ToolSelect>
        <ToolSeparator className="cv-sep" />
        <FormatGroups ds={pds} actions={actions} readOnly={off} />
        <ToolSeparator className="cv-sep" />
        <Btn
          label={t('office.deck.formatPane')}
          pressed={pane === 'format'}
          onClick={() => pds.setPane('format')}
        >
          {t('office.deck.formatShort')}
        </Btn>
        <Btn
          label={t('office.deck.selectionPane')}
          pressed={pane === 'selection'}
          onClick={() => pds.setPane('selection')}
        >
          {t('office.deck.selectionShort')}
        </Btn>
        <Btn
          label={t('office.deck.master.textStyles')}
          pressed={pane === 'styles'}
          onClick={() => pds.setPane('styles')}
          testId="deck-master-styles-button"
        >
          {t('office.deck.master.textStylesShort')}
        </Btn>
      </OfficeToolbar>
      {reason !== '' && (
        <p className="pp-master-note" role="status" data-testid="deck-master-readonly">
          {t('office.deck.master.readOnly', { reason })}
        </p>
      )}
      <div className="pp-main">
        <nav
          className="pp-master-outline"
          aria-label={t('office.deck.master.outline')}
          data-testid="deck-master-outline"
        >
          <ul>
            {outline.map((o) => {
              const ps = pdeck.slides.find((s) => s.id === o.id);
              return (
                <li key={o.id} className={o.master ? 'pp-mo-master' : 'pp-mo-layout'}>
                  <button
                    type="button"
                    className="pp-mo-item"
                    aria-current={o.id === target ? 'true' : undefined}
                    data-testid="deck-master-item"
                    data-kind={o.master ? 'master' : 'layout'}
                    title={o.label}
                    draggable={!o.master && !off}
                    onClick={() => pds.setSlide(o.id)}
                    onDragStart={(e) => {
                      if (o.master) return;
                      e.dataTransfer.effectAllowed = 'move';
                      e.dataTransfer.setData('text/plain', o.id);
                      setDragging(o.id);
                    }}
                    onDragEnd={() => setDragging(null)}
                    onDragOver={(e) => {
                      if (dragging && !o.master) e.preventDefault();
                    }}
                    onDrop={(e) => {
                      e.preventDefault();
                      const from = dragging;
                      setDragging(null);
                      const to = findLayout(deck, o.id);
                      if (!from || !to || from === o.id) return;
                      commit('moveLayout', (x) => moveLayout(x, from, to.index), { focus: from });
                    }}
                  >
                    {ps && (
                      <SlideRender
                        deck={pdeck}
                        slide={ps}
                        index={0}
                        media={media}
                        scale={THUMB_W / px(pdeck.slideW)}
                      />
                    )}
                    <span className="pp-mo-name">
                      {o.label}
                      {o.lock && (
                        <>
                          {' '}
                          <Icon name="lock" size={12} />
                          <span className="sr-only">{t('office.deck.master.locked')}</span>
                        </>
                      )}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </nav>
        <div className="pp-center">
          <Stage
            ds={pds}
            media={media}
            readOnly={off}
            label={t('office.deck.master.stage', { name: stageName })}
          />
        </div>
        <aside className="pp-side">
          <section className="pp-pane pp-part" aria-label={t('office.deck.master.part')}>
            <h2 className="pp-pane-title">{stageName}</h2>
            {found && (
              <>
                <label className="pp-row">
                  <span>{t('office.deck.master.name')}</span>
                  <input
                    key={found.layout.id + (found.layout.name ?? '')}
                    type="text"
                    aria-label={t('office.deck.master.name')}
                    defaultValue={found.layout.name ?? ''}
                    disabled={off}
                    maxLength={255}
                    data-testid="deck-layout-name"
                    onBlur={(e) => {
                      const v = cleanName(e.target.value);
                      if (v !== '' && v !== (found.layout.name ?? ''))
                        commit('renameLayout', (d) => renameLayout(d, found.layout.id, v));
                    }}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') e.currentTarget.blur();
                      else if (e.key === 'Escape') {
                        e.currentTarget.value = found.layout.name ?? '';
                        e.currentTarget.blur();
                      }
                    }}
                  />
                </label>
                <label className="pp-row">
                  <input
                    type="checkbox"
                    checked={found.layout.showMasterShapes}
                    disabled={off}
                    onChange={(e) =>
                      commit('showMasterShapes', (d) =>
                        setShowMasterShapes(d, found.layout.id, e.target.checked),
                      )
                    }
                  />
                  <span>{t('office.deck.master.showMaster')}</span>
                </label>
                <p className="pp-hint">
                  {t('office.deck.master.usedBy', { count: layoutUse(deck, found.layout.id) })}
                </p>
              </>
            )}
            {picked?.kind === 'placeholder' && picked.ph && (
              <label className="pp-row">
                <span>{t('office.deck.master.type')}</span>
                <select
                  aria-label={t('office.deck.master.type')}
                  value={picked.ph.type ?? ''}
                  disabled={off}
                  onChange={(e) =>
                    pds.edit('placeholderType', (d) =>
                      mapShapes(d, target, [picked.id], (s) => ({
                        ...s,
                        ph: { ...s.ph, type: e.target.value },
                      })),
                    )
                  }
                >
                  {!(types as readonly string[]).includes(picked.ph.type ?? '') && (
                    <option value={picked.ph.type ?? ''}>
                      {t(`office.deck.master.phType_${picked.ph.type || 'obj'}`, {
                        defaultValue: picked.ph.type ?? '',
                      })}
                    </option>
                  )}
                  {types.map((p) => (
                    <option key={p} value={p}>
                      {t(`office.deck.master.phType_${p}`)}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </section>
          {pane === 'styles' ? (
            <TextStylesPane
              deck={deck}
              master={master}
              readOnly={readOnly}
              onChange={(style, level, patch, mergeKey) =>
                master &&
                commit('textStyles', (d) => setTextStyle(d, master.id, style, level, patch), {
                  ...(mergeKey
                    ? { mergeKey: `style:${master.id}:${style}:${level}:${mergeKey}` }
                    : {}),
                })
              }
            />
          ) : pane === 'selection' ? (
            <SelectionPane ds={pds} actions={actions} readOnly={off} />
          ) : (
            <FormatPane
              ds={pds}
              actions={actions}
              readOnly={off}
              pickPicture={() => undefined}
              media={media}
              schema
            />
          )}
        </aside>
      </div>
    </div>
  );
}
